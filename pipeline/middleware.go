package pipeline

import (
	"context"
	"fmt"
	"log"
	"time"
)

// Middleware wraps a step function with cross-cutting logic.
type Middleware func(name string, next StepFn) StepFn

// Logger is the interface for pipeline step logging.
type Logger interface {
	Printf(format string, args ...any)
}

type stdLogger struct{}

func (stdLogger) Printf(format string, args ...any) { log.Printf(format, args...) }

// LoggingMiddleware logs step name, duration, and any error.
// An optional Logger can be provided; if omitted, stdlib log is used.
func LoggingMiddleware(loggers ...Logger) Middleware {
	var l Logger = stdLogger{}
	if len(loggers) > 0 && loggers[0] != nil {
		l = loggers[0]
	}
	return func(name string, next StepFn) StepFn {
		return func(ctx context.Context, s *State) error {
			start := time.Now()
			err := next(ctx, s)
			dur := time.Since(start)
			if err != nil {
				l.Printf("[pipeline] step=%s duration=%s error=%v", name, dur, err)
			} else {
				l.Printf("[pipeline] step=%s duration=%s ok", name, dur)
			}
			return err
		}
	}
}

// RecoveryMiddleware catches panics and converts them to errors.
func RecoveryMiddleware() Middleware {
	return func(name string, next StepFn) StepFn {
		return func(ctx context.Context, s *State) (retErr error) {
			defer func() {
				if r := recover(); r != nil {
					retErr = fmt.Errorf("pipeline step %q panicked: %v", name, r)
				}
			}()
			return next(ctx, s)
		}
	}
}

// MetricsRecorder records step execution metrics.
type MetricsRecorder interface {
	RecordStep(ctx context.Context, step string, duration time.Duration, err error)
}

// DefaultMiddleware returns the standard middleware stack (recovery + logging)
// with optional extras appended. The caller decides which middleware to include.
//
//	mw := pipeline.DefaultMiddleware(
//	    pipeline.MetricsMiddleware(recorder),
//	    // pipeline.TracingMiddleware(tracer),
//	)
func DefaultMiddleware(extras ...Middleware) []Middleware {
	base := []Middleware{
		RecoveryMiddleware(),
		LoggingMiddleware(),
	}
	return append(base, extras...)
}

// MetricsMiddleware records step duration and errors via a MetricsRecorder.
// If r is nil, the middleware is a no-op passthrough.
func MetricsMiddleware(r MetricsRecorder) Middleware {
	return func(name string, next StepFn) StepFn {
		if r == nil {
			return next
		}
		return func(ctx context.Context, s *State) error {
			start := time.Now()
			err := next(ctx, s)
			r.RecordStep(ctx, name, time.Since(start), err)
			return err
		}
	}
}
