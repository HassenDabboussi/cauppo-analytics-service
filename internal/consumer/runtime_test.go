package consumer

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

type runtimeSpyProcessor struct {
	mu        sync.Mutex
	routing   []string
	envelopes []RawEnvelope
	err       error
}

func (p *runtimeSpyProcessor) Process(_ context.Context, routingKey string, envelope RawEnvelope) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.routing = append(p.routing, routingKey)
	p.envelopes = append(p.envelopes, envelope)
	return p.err
}

type runtimeSpyConnection struct {
	mu          sync.Mutex
	channels    []*runtimeSpyChannel
	openCount   int
	closeNotify chan *amqp.Error
	isClosed    bool
}

func newRuntimeSpyConnection(channels ...*runtimeSpyChannel) *runtimeSpyConnection {
	return &runtimeSpyConnection{
		channels:    channels,
		closeNotify: make(chan *amqp.Error, 1),
	}
}

func (c *runtimeSpyConnection) OpenChannel() (amqpChannel, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.openCount >= len(c.channels) {
		return nil, errors.New("no more channels configured")
	}

	channel := c.channels[c.openCount]
	c.openCount++
	return channel, nil
}

func (c *runtimeSpyConnection) NotifyClose(receiver chan *amqp.Error) chan *amqp.Error {
	return c.closeNotify
}

func (c *runtimeSpyConnection) IsClosed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.isClosed
}

type runtimeSpyChannel struct {
	topologySpyChannel
	qosCalls          []int
	consumeQueueNames []string
	deliveries        chan amqp.Delivery
	closeNotify       chan *amqp.Error
	closed            bool
}

func newRuntimeSpyChannel() *runtimeSpyChannel {
	return &runtimeSpyChannel{
		deliveries:  make(chan amqp.Delivery, 8),
		closeNotify: make(chan *amqp.Error, 1),
	}
}

func (c *runtimeSpyChannel) Qos(prefetchCount int, prefetchSize int, global bool) error {
	c.qosCalls = append(c.qosCalls, prefetchCount)
	return nil
}

func (c *runtimeSpyChannel) Consume(queue string, consumer string, autoAck bool, exclusive bool, noLocal bool, noWait bool, args amqp.Table) (<-chan amqp.Delivery, error) {
	c.consumeQueueNames = append(c.consumeQueueNames, queue)
	return c.deliveries, nil
}

func (c *runtimeSpyChannel) NotifyClose(receiver chan *amqp.Error) chan *amqp.Error {
	return c.closeNotify
}

func (c *runtimeSpyChannel) Close() error {
	c.closed = true
	return nil
}

type runtimeSpyAcknowledger struct {
	mu        sync.Mutex
	acks      int
	nacks     int
	requeues  []bool
	multiples []bool
}

func (a *runtimeSpyAcknowledger) Ack(tag uint64, multiple bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.acks++
	a.multiples = append(a.multiples, multiple)
	return nil
}

func (a *runtimeSpyAcknowledger) Nack(tag uint64, multiple bool, requeue bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nacks++
	a.multiples = append(a.multiples, multiple)
	a.requeues = append(a.requeues, requeue)
	return nil
}

func (a *runtimeSpyAcknowledger) Reject(tag uint64, requeue bool) error {
	return nil
}

func TestServiceStartDeclaresTopologyAndAcknowledgesProcessedMessages(t *testing.T) {
	channel := newRuntimeSpyChannel()
	connection := newRuntimeSpyConnection(channel)
	processor := &runtimeSpyProcessor{}
	service := newService(connection, processor, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := service.Start(ctx); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	acknowledger := &runtimeSpyAcknowledger{}
	channel.deliveries <- amqp.Delivery{
		Acknowledger: acknowledger,
		DeliveryTag:  1,
		RoutingKey:   "order.created",
		Body: []byte(`{
			"eventId": "evt-001",
			"eventType": "order.created",
			"eventVersion": "1.0.0",
			"source": "order-service",
			"occurredAt": "2026-05-18T08:00:00Z",
			"traceId": "trace-001",
			"tenant": {"restaurantId":"rest-001"},
			"payload": {"orderId":"ord-001"}
		}`),
	}

	runtimeWaitFor(t, func() bool {
		processor.mu.Lock()
		defer processor.mu.Unlock()
		return len(processor.routing) == 1
	})

	if len(channel.qosCalls) != 1 || channel.qosCalls[0] != 32 {
		t.Fatalf("qos calls = %#v, want one prefetch of 32", channel.qosCalls)
	}

	if len(channel.consumeQueueNames) != 1 || channel.consumeQueueNames[0] != AnalyticsQueueName {
		t.Fatalf("consume queues = %#v, want %q", channel.consumeQueueNames, AnalyticsQueueName)
	}

	if acknowledger.acks != 1 {
		t.Fatalf("acks = %d, want %d", acknowledger.acks, 1)
	}
	if acknowledger.nacks != 0 {
		t.Fatalf("nacks = %d, want %d", acknowledger.nacks, 0)
	}
}

func TestServiceNacksInvalidOrRejectedMessages(t *testing.T) {
	channel := newRuntimeSpyChannel()
	connection := newRuntimeSpyConnection(channel)
	processor := &runtimeSpyProcessor{err: errProcessorRejected}
	service := newService(connection, processor, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := service.Start(ctx); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	invalidAck := &runtimeSpyAcknowledger{}
	channel.deliveries <- amqp.Delivery{
		Acknowledger: invalidAck,
		DeliveryTag:  1,
		RoutingKey:   "order.created",
		Body:         []byte(`{"eventId":"evt-invalid"}`),
	}

	rejectedAck := &runtimeSpyAcknowledger{}
	channel.deliveries <- amqp.Delivery{
		Acknowledger: rejectedAck,
		DeliveryTag:  2,
		RoutingKey:   "order.created",
		Body: []byte(`{
			"eventId": "evt-002",
			"eventType": "order.created",
			"eventVersion": "1.0.0",
			"source": "order-service",
			"occurredAt": "2026-05-18T08:00:00Z",
			"traceId": "trace-002",
			"tenant": {"restaurantId":"rest-001"},
			"payload": {"orderId":"ord-002"}
		}`),
	}

	runtimeWaitFor(t, func() bool {
		return invalidAck.nacks == 1 && rejectedAck.nacks == 1
	})

	if invalidAck.requeues[0] {
		t.Fatal("invalid message was requeued, want dead-letter behavior")
	}
	if rejectedAck.requeues[0] {
		t.Fatal("rejected message was requeued, want dead-letter behavior")
	}
}

func TestServiceReconnectsAfterChannelClose(t *testing.T) {
	firstChannel := newRuntimeSpyChannel()
	secondChannel := newRuntimeSpyChannel()
	connection := newRuntimeSpyConnection(firstChannel, secondChannel)
	processor := &runtimeSpyProcessor{}
	service := newService(connection, processor, 10*time.Millisecond)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := service.Start(ctx); err != nil {
		t.Fatalf("Start returned error: %v", err)
	}

	firstChannel.closeNotify <- &amqp.Error{Code: 504, Reason: "channel closed"}

	runtimeWaitFor(t, func() bool {
		connection.mu.Lock()
		defer connection.mu.Unlock()
		return connection.openCount >= 2
	})
}

func runtimeWaitFor(t *testing.T, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("condition was not satisfied before timeout")
}
