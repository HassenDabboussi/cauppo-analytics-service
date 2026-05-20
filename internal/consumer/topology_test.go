package consumer

import (
	"testing"

	amqp "github.com/rabbitmq/amqp091-go"
)

type exchangeDeclaration struct {
	name string
	kind string
}

type queueDeclaration struct {
	name string
	args amqp.Table
}

type queueBinding struct {
	queue      string
	routingKey string
	exchange   string
}

type topologySpyChannel struct {
	exchanges []exchangeDeclaration
	queues    []queueDeclaration
	bindings  []queueBinding
}

func (spy *topologySpyChannel) ExchangeDeclare(name string, kind string, durable bool, autoDelete bool, internal bool, noWait bool, args amqp.Table) error {
	spy.exchanges = append(spy.exchanges, exchangeDeclaration{name: name, kind: kind})
	return nil
}

func (spy *topologySpyChannel) QueueDeclare(name string, durable bool, autoDelete bool, exclusive bool, noWait bool, args amqp.Table) (amqp.Queue, error) {
	spy.queues = append(spy.queues, queueDeclaration{name: name, args: args})
	return amqp.Queue{Name: name}, nil
}

func (spy *topologySpyChannel) QueueBind(name string, key string, exchange string, noWait bool, args amqp.Table) error {
	spy.bindings = append(spy.bindings, queueBinding{
		queue:      name,
		routingKey: key,
		exchange:   exchange,
	})
	return nil
}

func TestDeclareTopologyDeclaresRequiredExchangesQueuesAndBindings(t *testing.T) {
	spy := &topologySpyChannel{}

	if err := DeclareTopology(spy); err != nil {
		t.Fatalf("DeclareTopology returned error: %v", err)
	}

	if len(spy.exchanges) != 6 {
		t.Fatalf("exchange declarations = %d, want %d", len(spy.exchanges), 6)
	}

	if len(spy.queues) != 2 {
		t.Fatalf("queue declarations = %d, want %d", len(spy.queues), 2)
	}

	if spy.queues[0].name != AnalyticsQueueName {
		t.Fatalf("primary queue name = %q, want %q", spy.queues[0].name, AnalyticsQueueName)
	}

	if got := spy.queues[0].args["x-dead-letter-exchange"]; got != AnalyticsDeadLetterExchangeName {
		t.Fatalf("primary queue dead-letter exchange = %v, want %q", got, AnalyticsDeadLetterExchangeName)
	}

	if spy.queues[1].name != AnalyticsDeadLetterQueueName {
		t.Fatalf("dead-letter queue name = %q, want %q", spy.queues[1].name, AnalyticsDeadLetterQueueName)
	}

	expectedBindings := len(RequiredBindings()) + 1
	if len(spy.bindings) != expectedBindings {
		t.Fatalf("binding count = %d, want %d", len(spy.bindings), expectedBindings)
	}

	if spy.bindings[0].queue != AnalyticsDeadLetterQueueName || spy.bindings[0].exchange != AnalyticsDeadLetterExchangeName || spy.bindings[0].routingKey != "#" {
		t.Fatalf("dead-letter binding = %#v, want dlq bound to %q with #", spy.bindings[0], AnalyticsDeadLetterExchangeName)
	}

	lastBinding := spy.bindings[len(spy.bindings)-1]
	if lastBinding.queue != AnalyticsQueueName {
		t.Fatalf("last primary binding queue = %q, want %q", lastBinding.queue, AnalyticsQueueName)
	}
}
