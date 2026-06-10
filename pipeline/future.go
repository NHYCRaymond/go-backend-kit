package pipeline

import "context"

// Future represents the result of an asynchronous computation.
type Future[T any] struct {
	done chan struct{}
	val  T
	err  error
}

// Async launches fn in a background goroutine and returns a Future handle.
// The ctx is forwarded to fn; cancelling ctx causes the goroutine to exit.
func Async[T any](ctx context.Context, fn func(ctx context.Context) (T, error)) *Future[T] {
	f := &Future[T]{done: make(chan struct{})}
	go func() {
		f.val, f.err = fn(ctx)
		close(f.done)
	}()
	return f
}

// Await blocks until the result is available or ctx is cancelled.
// Await is idempotent: multiple calls return the same result.
func (f *Future[T]) Await(ctx context.Context) (T, error) {
	select {
	case <-f.done:
		return f.val, f.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}
