package eventbus

import "context"

// Handler is the function signature for event subscribers.
type Handler func(ctx context.Context, event interface{}) error

// Bus defines the interface for an event bus.
type Bus interface {
	// Publish sends an event to a topic.
	Publish(ctx context.Context, topic string, event interface{}) error

	// Subscribe registers a handler for a topic.
	Subscribe(topic string, handler Handler) error

	// Close cleans up resources.
	Close() error
}
