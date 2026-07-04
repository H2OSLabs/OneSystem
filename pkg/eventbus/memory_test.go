package eventbus

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMemoryBus_Subscribe_Publish tests basic subscribe and publish functionality.
func TestMemoryBus_Subscribe_Publish(t *testing.T) {
	bus := NewMemoryBus()
	defer bus.Close()

	var received atomic.Bool
	received.Store(false)

	wg := sync.WaitGroup{}
	wg.Add(1)

	topic := "test.topic"
	expectedEvent := "hello world"

	err := bus.Subscribe(topic, func(ctx context.Context, event interface{}) error {
		defer wg.Done()
		assert.Equal(t, expectedEvent, event)
		received.Store(true)
		return nil
	})
	require.NoError(t, err)

	err = bus.Publish(context.Background(), topic, expectedEvent)
	require.NoError(t, err)

	// Wait with timeout
	c := make(chan struct{})
	go func() {
		defer close(c)
		wg.Wait()
	}()

	select {
	case <-c:
		assert.True(t, received.Load())
	case <-time.After(1 * time.Second):
		t.Fatal("Timeout waiting for event handler")
	}
}

// TestMemoryBus_MultipleSubscribers tests multiple subscribers for the same topic.
func TestMemoryBus_MultipleSubscribers(t *testing.T) {
	bus := NewMemoryBus()
	defer bus.Close()

	topic := "multi.topic"
	count := 5
	var receivedCount atomic.Int32

	wg := sync.WaitGroup{}
	wg.Add(count)

	for i := 0; i < count; i++ {
		err := bus.Subscribe(topic, func(ctx context.Context, event interface{}) error {
			defer wg.Done()
			receivedCount.Add(1)
			return nil
		})
		require.NoError(t, err)
	}

	err := bus.Publish(context.Background(), topic, "data")
	require.NoError(t, err)

	c := make(chan struct{})
	go func() {
		defer close(c)
		wg.Wait()
	}()

	select {
	case <-c:
		assert.Equal(t, int32(count), receivedCount.Load())
	case <-time.After(1 * time.Second):
		t.Fatal("Timeout waiting for all handlers")
	}
}

// TestMemoryBus_NoSubscribers tests publishing to a topic with no subscribers.
func TestMemoryBus_NoSubscribers(t *testing.T) {
	bus := NewMemoryBus()
	defer bus.Close()

	// Should not panic or error
	err := bus.Publish(context.Background(), "no.subscriber.topic", "data")
	require.NoError(t, err)
}

// TestMemoryBus_Concurrency tests concurrent publishing and subscribing.
func TestMemoryBus_Concurrency(t *testing.T) {
	bus := NewMemoryBus()
	defer bus.Close()

	topic := "concurrent.topic"
	var receivedCount atomic.Int32

	subCount := 10
	pubCount := 10

	setupWg := sync.WaitGroup{}
	setupWg.Add(subCount)

	// Start subscribers first and wait for them to be ready
	for i := 0; i < subCount; i++ {
		go func() {
			defer setupWg.Done()
			err := bus.Subscribe(topic, func(ctx context.Context, event interface{}) error {
				receivedCount.Add(1)
				return nil
			})
			assert.NoError(t, err)
		}()
	}
	setupWg.Wait() // Ensure all subscribers are registered

	// Start publishers
	pubWg := sync.WaitGroup{}
	pubWg.Add(pubCount)

	for i := 0; i < pubCount; i++ {
		go func() {
			defer pubWg.Done()
			_ = bus.Publish(context.Background(), topic, "data")
		}()
	}

	pubWg.Wait()

	// Wait for eventual consistency (handlers are async)
	expectedEvents := int32(subCount * pubCount)
	start := time.Now()
	for time.Since(start) < 2*time.Second {
		if receivedCount.Load() == expectedEvents {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	assert.Equal(t, expectedEvents, receivedCount.Load())
}
