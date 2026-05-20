package analytics

func DefaultTransactionalEventHandlers(restaurantReader RestaurantAnalyticsContextReader, liveWriter ManagerLiveCounterWriter) map[string]TransactionalEventHandler {
	orderHandlerFactory := NewOrderEventHandlerFactory(restaurantReader, liveWriter)
	projectionHandlerFactory := NewProjectionEventHandlerFactory(restaurantReader)

	return map[string]TransactionalEventHandler{
		"order.created":           orderHandlerFactory.OrderCreatedHandler(),
		"order.status_changed":    orderHandlerFactory.OrderStatusChangedHandler(),
		"order.cancelled":         orderHandlerFactory.OrderCancelledHandler(),
		"order.paid":              orderHandlerFactory.OrderPaidHandler(),
		"promo.redeemed":          orderHandlerFactory.PromoRedeemedHandler(),
		"restaurant.created":      projectionHandlerFactory.RestaurantLifecycleHandler("restaurant_created"),
		"restaurant.updated":      projectionHandlerFactory.RestaurantLifecycleHandler("restaurant_updated"),
		"restaurant.deleted":      projectionHandlerFactory.RestaurantLifecycleHandler("restaurant_deleted"),
		"restaurant.mode_changed": projectionHandlerFactory.RestaurantLifecycleHandler("restaurant_mode_changed"),
		"staff.created":           projectionHandlerFactory.StaffLifecycleHandler("staff_created"),
		"staff.updated":           projectionHandlerFactory.StaffLifecycleHandler("staff_updated"),
		"staff.deactivated":       projectionHandlerFactory.StaffLifecycleHandler("staff_deactivated"),
		"staff.reactivated":       projectionHandlerFactory.StaffLifecycleHandler("staff_reactivated"),
		"staff.deleted":           projectionHandlerFactory.StaffLifecycleHandler("staff_deleted"),
		"menu_item.created":       projectionHandlerFactory.MenuItemLifecycleHandler(),
		"menu_item.updated":       projectionHandlerFactory.MenuItemLifecycleHandler(),
		"menu_item.deleted":       projectionHandlerFactory.MenuItemLifecycleHandler(),
		"category.created":        projectionHandlerFactory.CategoryLifecycleHandler("category_created"),
		"category.updated":        projectionHandlerFactory.CategoryLifecycleHandler("category_updated"),
		"category.deleted":        projectionHandlerFactory.CategoryLifecycleHandler("category_deleted"),
		"extra.created":           projectionHandlerFactory.ExtraLifecycleHandler(),
		"extra.updated":           projectionHandlerFactory.ExtraLifecycleHandler(),
		"extra.deleted":           projectionHandlerFactory.ExtraLifecycleHandler(),
		"feedback.submitted":      projectionHandlerFactory.FeedbackSubmittedHandler(),
	}
}
