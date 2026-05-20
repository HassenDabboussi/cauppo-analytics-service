package consumer

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const defaultReconnectDelay = time.Second

type Processor interface {
	Process(ctx context.Context, routingKey string, envelope RawEnvelope) error
}

type amqpConnection interface {
	OpenChannel() (amqpChannel, error)
	NotifyClose(receiver chan *amqp.Error) chan *amqp.Error
	IsClosed() bool
}

type amqpChannel interface {
	topologyChannel
	Qos(prefetchCount int, prefetchSize int, global bool) error
	Consume(queue string, consumer string, autoAck bool, exclusive bool, noLocal bool, noWait bool, args amqp.Table) (<-chan amqp.Delivery, error)
	NotifyClose(receiver chan *amqp.Error) chan *amqp.Error
	Close() error
}

type rabbitConnection struct {
	connection *amqp.Connection
}

func newRabbitConnection(connection *amqp.Connection) *rabbitConnection {
	return &rabbitConnection{connection: connection}
}

func (c *rabbitConnection) OpenChannel() (amqpChannel, error) {
	channel, err := c.connection.Channel()
	if err != nil {
		return nil, err
	}

	return &rabbitChannel{channel: channel}, nil
}

func (c *rabbitConnection) NotifyClose(receiver chan *amqp.Error) chan *amqp.Error {
	return c.connection.NotifyClose(receiver)
}

func (c *rabbitConnection) IsClosed() bool {
	return c == nil || c.connection == nil || c.connection.IsClosed()
}

type rabbitChannel struct {
	channel *amqp.Channel
}

func (c *rabbitChannel) ExchangeDeclare(name string, kind string, durable bool, autoDelete bool, internal bool, noWait bool, args amqp.Table) error {
	return c.channel.ExchangeDeclare(name, kind, durable, autoDelete, internal, noWait, args)
}

func (c *rabbitChannel) QueueDeclare(name string, durable bool, autoDelete bool, exclusive bool, noWait bool, args amqp.Table) (amqp.Queue, error) {
	return c.channel.QueueDeclare(name, durable, autoDelete, exclusive, noWait, args)
}

func (c *rabbitChannel) QueueBind(name string, key string, exchange string, noWait bool, args amqp.Table) error {
	return c.channel.QueueBind(name, key, exchange, noWait, args)
}

func (c *rabbitChannel) Qos(prefetchCount int, prefetchSize int, global bool) error {
	return c.channel.Qos(prefetchCount, prefetchSize, global)
}

func (c *rabbitChannel) Consume(queue string, consumer string, autoAck bool, exclusive bool, noLocal bool, noWait bool, args amqp.Table) (<-chan amqp.Delivery, error) {
	return c.channel.Consume(queue, consumer, autoAck, exclusive, noLocal, noWait, args)
}

func (c *rabbitChannel) NotifyClose(receiver chan *amqp.Error) chan *amqp.Error {
	return c.channel.NotifyClose(receiver)
}

func (c *rabbitChannel) Close() error {
	return c.channel.Close()
}

type Service struct {
	connection     amqpConnection
	processor      Processor
	reconnectDelay time.Duration

	mu      sync.Mutex
	started bool

	brokerConnected atomic.Bool
	consumerActive  atomic.Bool
}

func NewService(connection *amqp.Connection, processor Processor) *Service {
	return newService(newRabbitConnection(connection), processor, defaultReconnectDelay)
}

func newService(connection amqpConnection, processor Processor, reconnectDelay time.Duration) *Service {
	if reconnectDelay <= 0 {
		reconnectDelay = defaultReconnectDelay
	}

	return &Service{
		connection:     connection,
		processor:      processor,
		reconnectDelay: reconnectDelay,
	}
}

func (s *Service) Start(ctx context.Context) error {
	if s == nil {
		return fmt.Errorf("consumer service is required")
	}
	if s.connection == nil {
		return fmt.Errorf("consumer connection is required")
	}
	if s.processor == nil {
		return fmt.Errorf("consumer processor is required")
	}

	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return nil
	}
	s.started = true
	s.mu.Unlock()

	deliveries, closeNotifications, channel, err := s.openSession()
	if err != nil {
		s.mu.Lock()
		s.started = false
		s.mu.Unlock()
		s.brokerConnected.Store(!s.connection.IsClosed())
		s.consumerActive.Store(false)
		return err
	}

	s.brokerConnected.Store(true)
	s.consumerActive.Store(true)
	go s.run(ctx, deliveries, closeNotifications, channel)
	return nil
}

func (s *Service) run(ctx context.Context, deliveries <-chan amqp.Delivery, closeNotifications <-chan *amqp.Error, channel amqpChannel) {
	connectionClosed := s.connection.NotifyClose(make(chan *amqp.Error, 1))
	defer channel.Close()

	for {
		select {
		case <-ctx.Done():
			s.consumerActive.Store(false)
			return
		case <-connectionClosed:
			s.brokerConnected.Store(false)
			s.consumerActive.Store(false)
			return
		case closeErr := <-closeNotifications:
			s.consumerActive.Store(false)
			if ctx.Err() != nil || s.connection.IsClosed() {
				s.brokerConnected.Store(!s.connection.IsClosed())
				return
			}
			if closeErr == nil {
				return
			}

			if err := s.waitForReconnect(ctx); err != nil {
				return
			}

			if err := channel.Close(); err != nil {
				// Ignore close races; the next openSession call is authoritative.
			}

			var err error
			deliveries, closeNotifications, channel, err = s.openSession()
			if err != nil {
				s.brokerConnected.Store(!s.connection.IsClosed())
				return
			}
			s.brokerConnected.Store(true)
			s.consumerActive.Store(true)
		case delivery, ok := <-deliveries:
			if !ok {
				s.consumerActive.Store(false)
				if err := s.waitForReconnect(ctx); err != nil {
					return
				}

				if err := channel.Close(); err != nil {
					// Ignore close races; the next openSession call is authoritative.
				}

				var err error
				deliveries, closeNotifications, channel, err = s.openSession()
				if err != nil {
					s.brokerConnected.Store(!s.connection.IsClosed())
					return
				}
				s.brokerConnected.Store(true)
				s.consumerActive.Store(true)
				continue
			}

			s.handleDelivery(ctx, delivery)
		}
	}
}

func (s *Service) openSession() (<-chan amqp.Delivery, <-chan *amqp.Error, amqpChannel, error) {
	channel, err := s.connection.OpenChannel()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open consumer channel: %w", err)
	}

	if err := DeclareTopology(channel); err != nil {
		channel.Close()
		return nil, nil, nil, fmt.Errorf("declare consumer topology: %w", err)
	}

	if err := channel.Qos(32, 0, false); err != nil {
		channel.Close()
		return nil, nil, nil, fmt.Errorf("configure consumer qos: %w", err)
	}

	deliveries, err := channel.Consume(AnalyticsQueueName, "", false, false, false, false, nil)
	if err != nil {
		channel.Close()
		return nil, nil, nil, fmt.Errorf("start consumer: %w", err)
	}

	return deliveries, channel.NotifyClose(make(chan *amqp.Error, 1)), channel, nil
}

func (s *Service) handleDelivery(ctx context.Context, delivery amqp.Delivery) {
	envelope, err := ParseEnvelope(delivery.Body, delivery.RoutingKey)
	if err != nil {
		_ = delivery.Nack(false, false)
		return
	}

	if err := s.processor.Process(ctx, delivery.RoutingKey, envelope); err != nil {
		_ = delivery.Nack(false, false)
		return
	}

	_ = delivery.Ack(false)
}

func (s *Service) waitForReconnect(ctx context.Context) error {
	timer := time.NewTimer(s.reconnectDelay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *Service) BrokerConnected() bool {
	if s == nil {
		return false
	}

	return s.brokerConnected.Load()
}

func (s *Service) ConsumerActive() bool {
	if s == nil {
		return false
	}

	return s.consumerActive.Load()
}

type NoOpProcessor struct{}

func (NoOpProcessor) Process(context.Context, string, RawEnvelope) error {
	return nil
}

var errProcessorRejected = errors.New("processor rejected event")
