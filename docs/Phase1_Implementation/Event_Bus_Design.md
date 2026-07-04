# Event Bus Design and Implementation Plan

## Goal
Implement a generic Event Bus interface with a default in-memory (Go Channel) implementation. The design supports future extensibility to switch to or add external Message Queues (e.g., Kafka, RabbitMQ, NATS) without changing the core application logic.

## Design

### Interfaces (`pkg/eventbus/interfaces.go`)

The core abstraction is the `Bus` interface:

```go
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
```

### In-Memory Implementation (`pkg/eventbus/memory.go`)

The default implementation uses Go channels and goroutines for asynchronous event dispatching.

- **Structure**:
  - Maintains a map of `topic -> []Handler`.
  - Uses `sync.RWMutex` for thread-safe subscription management.
- **Publishing**:
  - Asynchronous: `Publish` launches a goroutine to notify subscribers.
  - This prevents the publisher from blocking if handlers are slow.
  - *Future optimization*: Use a worker pool or per-subscriber buffered channels if concurrency becomes an issue.

## Usage Example

```go
bus := eventbus.NewMemoryBus()

// Subscribe
bus.Subscribe("resource.created", func(ctx context.Context, event interface{}) error {
    fmt.Println("Resource created:", event)
    return nil
})

// Publish
bus.Publish(context.Background(), "resource.created", MyEvent{ID: "123"})
```

## Future Extensibility

To add an external MQ (e.g., Kafka):
1.  Implement the `Bus` interface in a new file (e.g., `pkg/eventbus/kafka.go`).
2.  Update the initialization logic to use the `KafkaBus` instead of `MemoryBus` based on configuration.
3.  The rest of the application (subscribers/publishers) remains unchanged as they depend on the `Bus` interface.
