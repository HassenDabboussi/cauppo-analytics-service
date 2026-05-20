package consumer

import (
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	AnalyticsQueueName              = "analytics.events.v1"
	AnalyticsDeadLetterQueueName    = "analytics.events.v1.dlq"
	AnalyticsDeadLetterExchangeName = "analytics.events.dlx"
)

type Binding struct {
	Exchange   string
	RoutingKey string
}

type topologyChannel interface {
	ExchangeDeclare(name string, kind string, durable bool, autoDelete bool, internal bool, noWait bool, args amqp.Table) error
	QueueDeclare(name string, durable bool, autoDelete bool, exclusive bool, noWait bool, args amqp.Table) (amqp.Queue, error)
	QueueBind(name string, key string, exchange string, noWait bool, args amqp.Table) error
}

var analyticsBindings = []Binding{
	{Exchange: "cauppo.orders", RoutingKey: "order.created"},
	{Exchange: "cauppo.orders", RoutingKey: "order.status_changed"},
	{Exchange: "cauppo.orders", RoutingKey: "order.cancelled"},
	{Exchange: "cauppo.orders", RoutingKey: "order.paid"},
	{Exchange: "cauppo.orders", RoutingKey: "promo.redeemed"},
	{Exchange: "cauppo.users", RoutingKey: "staff.created"},
	{Exchange: "cauppo.users", RoutingKey: "staff.updated"},
	{Exchange: "cauppo.users", RoutingKey: "staff.deactivated"},
	{Exchange: "cauppo.users", RoutingKey: "staff.reactivated"},
	{Exchange: "cauppo.users", RoutingKey: "staff.deleted"},
	{Exchange: "cauppo.restaurants", RoutingKey: "restaurant.created"},
	{Exchange: "cauppo.restaurants", RoutingKey: "restaurant.updated"},
	{Exchange: "cauppo.restaurants", RoutingKey: "restaurant.deleted"},
	{Exchange: "cauppo.restaurants", RoutingKey: "restaurant.mode_changed"},
	{Exchange: "cauppo.menu", RoutingKey: "menu_item.created"},
	{Exchange: "cauppo.menu", RoutingKey: "menu_item.updated"},
	{Exchange: "cauppo.menu", RoutingKey: "menu_item.deleted"},
	{Exchange: "cauppo.menu", RoutingKey: "category.created"},
	{Exchange: "cauppo.menu", RoutingKey: "category.updated"},
	{Exchange: "cauppo.menu", RoutingKey: "category.deleted"},
	{Exchange: "cauppo.menu", RoutingKey: "extra.created"},
	{Exchange: "cauppo.menu", RoutingKey: "extra.updated"},
	{Exchange: "cauppo.menu", RoutingKey: "extra.deleted"},
	{Exchange: "cauppo.feedback", RoutingKey: "feedback.submitted"},
}

func RequiredBindings() []Binding {
	return append([]Binding(nil), analyticsBindings...)
}

func DeclareTopology(channel topologyChannel) error {
	if channel == nil {
		return fmt.Errorf("consumer topology channel is required")
	}

	declaredExchanges := map[string]struct{}{
		AnalyticsDeadLetterExchangeName: {},
	}

	if err := channel.ExchangeDeclare(AnalyticsDeadLetterExchangeName, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead-letter exchange: %w", err)
	}

	for _, binding := range analyticsBindings {
		if _, ok := declaredExchanges[binding.Exchange]; ok {
			continue
		}

		if err := channel.ExchangeDeclare(binding.Exchange, "topic", true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare upstream exchange %s: %w", binding.Exchange, err)
		}

		declaredExchanges[binding.Exchange] = struct{}{}
	}

	queueArgs := amqp.Table{
		"x-dead-letter-exchange": AnalyticsDeadLetterExchangeName,
	}
	if _, err := channel.QueueDeclare(AnalyticsQueueName, true, false, false, false, queueArgs); err != nil {
		return fmt.Errorf("declare analytics queue: %w", err)
	}
	if _, err := channel.QueueDeclare(AnalyticsDeadLetterQueueName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare analytics dead-letter queue: %w", err)
	}
	if err := channel.QueueBind(AnalyticsDeadLetterQueueName, "#", AnalyticsDeadLetterExchangeName, false, nil); err != nil {
		return fmt.Errorf("bind analytics dead-letter queue: %w", err)
	}

	for _, binding := range analyticsBindings {
		if err := channel.QueueBind(AnalyticsQueueName, binding.RoutingKey, binding.Exchange, false, nil); err != nil {
			return fmt.Errorf("bind analytics queue to %s/%s: %w", binding.Exchange, binding.RoutingKey, err)
		}
	}

	return nil
}
