package pipeline

import (
	"fmt"
	"sync"
)

// SoftError records a non-fatal error from a SoftStep.
type SoftError struct {
	Step string
	Err  error
}

// State carries data between pipeline steps via typed key-value pairs.
// State is thread-safe for concurrent reads and writes.
type State struct {
	values     sync.Map
	softErrors []SoftError
	mu         sync.RWMutex
}

func newState() *State {
	return &State{values: sync.Map{}, softErrors: nil}
}

// SoftErrors returns a copy of all non-fatal errors collected from SoftSteps.
func (s *State) SoftErrors() []SoftError {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]SoftError(nil), s.softErrors...)
}

func (s *State) addSoftError(step string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.softErrors = append(s.softErrors, SoftError{Step: step, Err: err})
}

// Get retrieves a typed value from State. Returns the zero value if the key is missing.
func Get[T any](s *State, key string) T {
	v, ok := s.values.Load(key)
	if !ok {
		var zero T
		return zero
	}
	return safeTypeAssert[T](v)
}

// GetOk retrieves a typed value. Returns (zero, false) if key is missing.
func GetOk[T any](s *State, key string) (T, bool) {
	v, ok := s.values.Load(key)
	if !ok {
		var zero T
		return zero, false
	}
	return safeTypeAssert[T](v), true
}

// Set stores a typed value in State.
func Set[T any](s *State, key string, val T) {
	s.values.Store(key, val)
}

// MustGet retrieves a typed value from State. Panics if the key is missing.
// Use GetOrErr in build functions (response builders) where panics are unrecoverable.
func MustGet[T any](s *State, key string) T {
	v, ok := s.values.Load(key)
	if !ok {
		panic(fmt.Sprintf("pipeline.State: key %q not found", key))
	}
	return safeTypeAssert[T](v)
}

// GetOrErr retrieves a typed value from State, returning an error if the key
// is missing or the type assertion fails. Use this in build functions (response
// builders) where panics would crash the server.
func GetOrErr[T any](s *State, key string) (T, error) {
	v, ok := s.values.Load(key)
	if !ok {
		var zero T
		return zero, fmt.Errorf("pipeline.State: key %q not found", key)
	}
	return typeAssert[T](v)
}

// typeAssert performs a strict type assertion, returning an error on failure.
func typeAssert[T any](v any) (T, error) {
	if v == nil {
		var zero T
		return zero, nil
	}
	t, ok := v.(T)
	if !ok {
		var zero T
		return zero, fmt.Errorf("pipeline.State: type mismatch: want %T, got %T", zero, v)
	}
	return t, nil
}

// pkgLogger is the package-level logger used for internal warnings such as
// type-assertion mismatches in Get/GetOk. Override it once at init via SetLogger.
var pkgLogger Logger = stdLogger{}

// SetLogger overrides the package-level logger used for internal warnings.
// It should be called once at startup, before any pipeline runs concurrently.
func SetLogger(l Logger) {
	if l != nil {
		pkgLogger = l
	}
}

// safeTypeAssert performs a type assertion, returning the zero value of T on a
// type mismatch. Unlike a bare assertion, a mismatch is logged rather than
// silently swallowed, so a wrong Get[T] surfaces at its origin instead of
// detonating later as a nil dereference.
func safeTypeAssert[T any](v any) T {
	t, err := typeAssert[T](v)
	if err != nil {
		pkgLogger.Printf("[pipeline] %v (returning zero value)", err)
	}
	return t
}
