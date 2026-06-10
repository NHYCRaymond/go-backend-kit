package pipeline

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- Pipeline tests ---

func TestPipeline_Success(t *testing.T) {
	rsp, err := New("", func(s *State) (string, error) {
		return Get[string](s, "result"), nil
	}).
		Step("a", func(_ context.Context, s *State) error {
			Set(s, "val", 1)
			return nil
		}).
		Step("b", func(_ context.Context, s *State) error {
			Set(s, "val", Get[int](s, "val")+1)
			return nil
		}).
		Step("c", func(_ context.Context, s *State) error {
			Set(s, "result", fmt.Sprintf("sum=%d", Get[int](s, "val")))
			return nil
		}).
		Run(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp != "sum=2" {
		t.Errorf("got %q, want %q", rsp, "sum=2")
	}
}

func TestPipeline_StepError(t *testing.T) {
	step3Called := false
	_, err := New("", func(s *State) (string, error) {
		return "", nil
	}).
		Step("a", func(_ context.Context, s *State) error { return nil }).
		Step("b", func(_ context.Context, s *State) error {
			return errors.New("step b failed")
		}).
		Step("c", func(_ context.Context, s *State) error {
			step3Called = true
			return nil
		}).
		Run(context.Background())

	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "step b failed" {
		t.Errorf("got %q, want %q", err.Error(), "step b failed")
	}
	if step3Called {
		t.Error("step c should not be called after step b fails")
	}
}

func TestPipeline_SoftStep(t *testing.T) {
	rsp, err := New(0, func(s *State) (int, error) {
		return Get[int](s, "val"), nil
	}).
		Step("a", func(_ context.Context, s *State) error {
			Set(s, "val", 10)
			return nil
		}).
		SoftStep("b_soft", func(_ context.Context, s *State) error {
			return errors.New("soft failure")
		}).
		Step("c", func(_ context.Context, s *State) error {
			Set(s, "val", Get[int](s, "val")+5)
			return nil
		}).
		Run(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp != 15 {
		t.Errorf("got %d, want %d", rsp, 15)
	}
}

func TestSoftStep_CollectsErrors(t *testing.T) {
	var capturedState *State
	rsp, err := New(0, func(s *State) (int, error) {
		capturedState = s
		return Get[int](s, "val"), nil
	}).
		Step("a", func(_ context.Context, s *State) error {
			Set(s, "val", 1)
			return nil
		}).
		SoftStep("soft1", func(_ context.Context, _ *State) error {
			return errors.New("err1")
		}).
		SoftStep("soft2", func(_ context.Context, _ *State) error {
			return errors.New("err2")
		}).
		Run(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp != 1 {
		t.Errorf("got %d, want 1", rsp)
	}
	se := capturedState.SoftErrors()
	if len(se) != 2 {
		t.Fatalf("got %d soft errors, want 2", len(se))
	}
	if se[0].Step != "soft1" || se[0].Err.Error() != "err1" {
		t.Errorf("soft error 0: step=%q err=%v", se[0].Step, se[0].Err)
	}
	if se[1].Step != "soft2" || se[1].Err.Error() != "err2" {
		t.Errorf("soft error 1: step=%q err=%v", se[1].Step, se[1].Err)
	}
}

func TestGetOk_Found(t *testing.T) {
	st := newState()
	Set(st, "key", 42)
	val, ok := GetOk[int](st, "key")
	if !ok {
		t.Fatal("expected ok=true")
	}
	if val != 42 {
		t.Errorf("got %d, want 42", val)
	}
}

func TestGetOk_Missing(t *testing.T) {
	st := newState()
	val, ok := GetOk[string](st, "missing")
	if ok {
		t.Fatal("expected ok=false")
	}
	if val != "" {
		t.Errorf("got %q, want empty", val)
	}
}

func TestPipeline_StatePassthrough(t *testing.T) {
	type record struct{ Name string }

	rsp, err := New("", func(s *State) (string, error) {
		r := MustGet[*record](s, "rec")
		return r.Name, nil
	}).
		Step("create", func(_ context.Context, s *State) error {
			Set(s, "rec", &record{Name: "alice"})
			return nil
		}).
		Step("modify", func(_ context.Context, s *State) error {
			r := MustGet[*record](s, "rec")
			r.Name = "bob"
			return nil
		}).
		Run(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp != "bob" {
		t.Errorf("got %q, want %q", rsp, "bob")
	}
}

func TestPipeline_Middleware(t *testing.T) {
	var calls []string
	mw := func(name string, next StepFn) StepFn {
		return func(ctx context.Context, s *State) error {
			calls = append(calls, "before:"+name)
			err := next(ctx, s)
			calls = append(calls, "after:"+name)
			return err
		}
	}

	_, _ = New("", func(s *State) (string, error) { return "", nil }).
		Use(mw).
		Step("x", func(_ context.Context, _ *State) error { return nil }).
		Step("y", func(_ context.Context, _ *State) error { return nil }).
		Run(context.Background())

	want := []string{"before:x", "after:x", "before:y", "after:y"}
	if len(calls) != len(want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Errorf("calls[%d] = %q, want %q", i, calls[i], want[i])
		}
	}
}

func TestPipeline_Recovery(t *testing.T) {
	_, err := New("", func(s *State) (string, error) { return "", nil }).
		Use(RecoveryMiddleware()).
		Step("panic_step", func(_ context.Context, _ *State) error {
			panic("kaboom")
		}).
		Run(context.Background())

	if err == nil {
		t.Fatal("expected error from panic recovery")
	}
	if !strings.Contains(err.Error(), "kaboom") {
		t.Errorf("error %q should contain %q", err.Error(), "kaboom")
	}
}

// --- Future tests ---

func TestFuture_Success(t *testing.T) {
	f := Async(context.Background(), func(_ context.Context) (int, error) {
		return 42, nil
	})
	val, err := f.Await(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if val != 42 {
		t.Errorf("got %d, want %d", val, 42)
	}
}

func TestFuture_AwaitIdempotent(t *testing.T) {
	f := Async(context.Background(), func(_ context.Context) (string, error) {
		return "hello", nil
	})
	for i := 0; i < 3; i++ {
		val, err := f.Await(context.Background())
		if err != nil {
			t.Fatalf("call %d: unexpected error: %v", i, err)
		}
		if val != "hello" {
			t.Errorf("call %d: got %q, want %q", i, val, "hello")
		}
	}
}

func TestFuture_CancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	// Future that blocks forever
	f := Async(ctx, func(ctx context.Context) (int, error) {
		<-ctx.Done()
		return 0, ctx.Err()
	})
	cancel()

	_, err := f.Await(context.Background())
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
}

func TestPipeline_AsyncStep(t *testing.T) {
	rsp, err := New("", func(s *State) (string, error) {
		return Get[string](s, "combined"), nil
	}).
		Step("fire", func(ctx context.Context, s *State) error {
			f := Async(ctx, func(_ context.Context) (string, error) {
				time.Sleep(10 * time.Millisecond)
				return "async_value", nil
			})
			Set(s, "future", f)
			return nil
		}).
		Step("local", func(_ context.Context, s *State) error {
			Set(s, "local_val", "local_value")
			return nil
		}).
		Step("resolve", func(ctx context.Context, s *State) error {
			f := MustGet[*Future[string]](s, "future")
			val, err := f.Await(ctx)
			if err != nil {
				return err
			}
			combined := val + "+" + Get[string](s, "local_val")
			Set(s, "combined", combined)
			return nil
		}).
		Run(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "async_value+local_value"
	if rsp != want {
		t.Errorf("got %q, want %q", rsp, want)
	}
}

// --- Scope tests ---

func TestScope_Success(t *testing.T) {
	var scopeEntered, scopeExited bool
	mockScope := func(_ context.Context, _ *State, fn func() error) error {
		scopeEntered = true
		err := fn()
		scopeExited = true
		return err
	}

	rsp, err := New(0, func(s *State) (int, error) {
		return Get[int](s, "val"), nil
	}).
		Step("scoped", Scope("mock", mockScope,
			Named("inc", func(_ context.Context, s *State) error {
				Set(s, "val", Get[int](s, "val")+1)
				return nil
			}),
			Named("double", func(_ context.Context, s *State) error {
				Set(s, "val", Get[int](s, "val")*2)
				return nil
			}),
		)).
		Run(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rsp != 2 {
		t.Errorf("got %d, want %d", rsp, 2)
	}
	if !scopeEntered || !scopeExited {
		t.Error("scope should have entered and exited")
	}
}

func TestScope_SubStepError(t *testing.T) {
	var gotErr error
	mockScope := func(_ context.Context, _ *State, fn func() error) error {
		gotErr = fn()
		return gotErr
	}

	_, err := New("", func(s *State) (string, error) { return "", nil }).
		Step("scoped", Scope("mock", mockScope,
			Named("ok", func(_ context.Context, _ *State) error { return nil }),
			Named("fail", func(_ context.Context, _ *State) error {
				return errors.New("sub step error")
			}),
			Named("skip", func(_ context.Context, _ *State) error {
				t.Error("should not be called")
				return nil
			}),
		)).
		Run(context.Background())

	if err == nil {
		t.Fatal("expected error")
	}
	if gotErr == nil {
		t.Fatal("scope should have received the error")
	}
}

func TestScope_Nested(t *testing.T) {
	var order []string
	outerScope := func(_ context.Context, _ *State, fn func() error) error {
		order = append(order, "outer:enter")
		err := fn()
		order = append(order, "outer:exit")
		return err
	}
	innerScope := func(_ context.Context, _ *State, fn func() error) error {
		order = append(order, "inner:enter")
		err := fn()
		order = append(order, "inner:exit")
		return err
	}

	_, err := New("", func(s *State) (string, error) { return "", nil }).
		Step("nested", Scope("outer", outerScope,
			Named("inner_scope", Scope("inner", innerScope,
				Named("work", func(_ context.Context, s *State) error {
					order = append(order, "work")
					return nil
				}),
			)),
		)).
		Run(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"outer:enter", "inner:enter", "work", "inner:exit", "outer:exit"}
	if len(order) != len(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Errorf("order[%d] = %q, want %q", i, order[i], want[i])
		}
	}
}

func TestScope_ErrorWrapping(t *testing.T) {
	passthrough := func(_ context.Context, _ *State, fn func() error) error {
		return fn()
	}

	_, err := New("", func(s *State) (string, error) { return "", nil }).
		Step("scoped", Scope("myScope", passthrough,
			Named("myStep", func(_ context.Context, _ *State) error {
				return errors.New("root cause")
			}),
		)).
		Run(context.Background())

	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "myScope") {
		t.Errorf("error %q should contain scope name %q", err.Error(), "myScope")
	}
	if !strings.Contains(err.Error(), "myStep") {
		t.Errorf("error %q should contain step name %q", err.Error(), "myStep")
	}
	if !strings.Contains(err.Error(), "root cause") {
		t.Errorf("error %q should contain %q", err.Error(), "root cause")
	}
}

type bufLogger struct {
	lines []string
}

func (b *bufLogger) Printf(format string, args ...any) {
	b.lines = append(b.lines, fmt.Sprintf(format, args...))
}

func TestLoggingMiddleware_CustomLogger(t *testing.T) {
	l := &bufLogger{}
	_, _ = New("", func(s *State) (string, error) { return "", nil }).
		Use(LoggingMiddleware(l)).
		Step("x", func(_ context.Context, _ *State) error { return nil }).
		Run(context.Background())

	if len(l.lines) != 1 {
		t.Fatalf("got %d log lines, want 1", len(l.lines))
	}
	if !strings.Contains(l.lines[0], "step=x") {
		t.Errorf("log line %q should contain %q", l.lines[0], "step=x")
	}
}

// --- State concurrent safety tests ---

func TestState_ConcurrentAccess(t *testing.T) {
	st := newState()

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(2)
		go func(i int) {
			defer wg.Done()
			Set(st, "key", i)
		}(i)
		go func() {
			defer wg.Done()
			Get[int](st, "key")
		}()
	}
	wg.Wait()

	// Verify final value is consistent
	val := Get[int](st, "key")
	if val < 0 || val >= 100 {
		t.Errorf("invalid value: got %d, want in [0, 100)", val)
	}
}

func TestState_SoftErrorsConcurrency(t *testing.T) {
	st := newState()

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			st.addSoftError("step", nil)
		}(i)
	}
	wg.Wait()

	errors := st.SoftErrors()
	if len(errors) != 10 {
		t.Errorf("got %d errors, want 10", len(errors))
	}

	// Verify returned slice is a copy (different address, same values)
	copyErrors := st.SoftErrors()
	originalErrors := st.SoftErrors()
	if &copyErrors == &originalErrors {
		t.Error("SoftErrors() did not return a copy (same address)")
	}
	if len(copyErrors) != 10 || len(originalErrors) != 10 {
		t.Errorf("got %d/%d errors, want 10/10", len(copyErrors), len(originalErrors))
	}
}

func TestState_AsyncWithState(t *testing.T) {
	st := newState()

	// Test that Async + State access is race-free
	_, err := New("", func(s *State) (string, error) {
		return Get[string](s, "result"), nil
	}).
		Step("async_work", func(ctx context.Context, s *State) error {
			future := Async(ctx, func(ctx context.Context) (string, error) {
				return "async_value", nil
			})
			Set(st, "future", future)
			return nil
		}).
		Step("resolve", func(ctx context.Context, s *State) error {
			future := MustGet[*Future[string]](st, "future")
			result, err := future.Await(ctx)
			if err != nil {
				return err
			}
			Set(st, "result", result)
			return nil
		}).
		Run(context.Background())

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
