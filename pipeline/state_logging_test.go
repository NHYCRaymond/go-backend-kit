package pipeline

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// captureLogger collects formatted log lines for assertions.
type captureLogger struct {
	mu    sync.Mutex
	lines []string
}

func (c *captureLogger) Printf(format string, args ...any) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, fmt.Sprintf(format, args...))
}

func (c *captureLogger) joined() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.lines, "\n")
}

func withCaptureLogger(t *testing.T) *captureLogger {
	t.Helper()
	cap := &captureLogger{}
	prev := pkgLogger
	SetLogger(cap)
	t.Cleanup(func() { pkgLogger = prev })
	return cap
}

func TestGet_LogsOnTypeMismatch(t *testing.T) {
	cap := withCaptureLogger(t)

	s := newState()
	Set(s, "x", "a string")

	got := Get[int](s, "x") // wrong type: stored string, asked for int
	if got != 0 {
		t.Fatalf("want zero value on mismatch, got %d", got)
	}
	if !strings.Contains(cap.joined(), "type mismatch") {
		t.Fatalf("expected a type-mismatch log line, got: %q", cap.joined())
	}
}

func TestGet_DoesNotLogOnCorrectType(t *testing.T) {
	cap := withCaptureLogger(t)

	s := newState()
	Set(s, "x", 42)

	if got := Get[int](s, "x"); got != 42 {
		t.Fatalf("want 42, got %d", got)
	}
	if cap.joined() != "" {
		t.Fatalf("expected no log on correct type, got: %q", cap.joined())
	}
}

func TestGet_DoesNotLogOnMissingKey(t *testing.T) {
	cap := withCaptureLogger(t)

	s := newState()
	if got := Get[int](s, "absent"); got != 0 {
		t.Fatalf("want zero for missing key, got %d", got)
	}
	if cap.joined() != "" {
		t.Fatalf("missing key is not an error; expected no log, got: %q", cap.joined())
	}
}
