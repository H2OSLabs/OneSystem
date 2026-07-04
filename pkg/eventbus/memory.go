package eventbus

import (
	"context"
	"sync"
)

// MemoryBus is an in-memory implementation of the Bus interface.
type MemoryBus struct {
	handlers map[string][]Handler
	mu       sync.RWMutex
}

// NewMemoryBus creates a new MemoryBus.
func NewMemoryBus() *MemoryBus {
	return &MemoryBus{
		handlers: make(map[string][]Handler),
	}
}

// Subscribe registers a handler for a topic.
func (b *MemoryBus) Subscribe(topic string, handler Handler) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.handlers[topic] = append(b.handlers[topic], handler)
	return nil
}

// Publish sends an event to a topic asynchronously.
func (b *MemoryBus) Publish(ctx context.Context, topic string, event interface{}) error {
	b.mu.RLock()
	handlersSlice := b.handlers[topic]
	handlers := make([]Handler, len(handlersSlice))
	copy(handlers, handlersSlice)
	b.mu.RUnlock()

	if len(handlers) == 0 {
		return nil
	}

	// Create a safe copy of handlers to avoid race conditions if subscribers change during iteration
	// logic: The slice itself is a copy of the slice header, but the underlying array is shared.
	// However, 'append' in Subscribe usually creates a new array if capacity is exceeded, or we might just relying on the fact that we don't modify existing entries in the slice, only append.
	// Ideally, for high concurrency, we might want to copy the slice.
	// For MVP, holding the lock briefly to get the slice is fine, but iterating and calling handlers (which might take time) inside the lock is bad.
	// So we already released the lock.
	// CAUTION: If Subscribe appends to the slice *while* we are iterating, the underlying array might change or we might miss the new handler.
	// Since we already read the slice header 'handlers', we are iterating over the snapshot at that moment. This is safe for concurrent Read/Write.

	// Use a WaitGroup to wait for all handlers to complete if we wanted synchronous behavior,
	// but the requirement implies "Go Channel based" which usually means async or decoupled.
	// Here we launch a goroutine per handler to ensure non-blocking publish.
	// For better error handling or tracing, we might want to capture the context.

	for _, h := range handlers {
		go func(handler Handler) {
			// Use a detached context so async handlers aren't canceled when the
			// originating HTTP request completes (context.Background inherits no deadline).
			_ = handler(context.Background(), event)
		}(h)
	}

	return nil
}

// Close cleans up resources.
func (b *MemoryBus) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.handlers = make(map[string][]Handler)
	return nil
}
