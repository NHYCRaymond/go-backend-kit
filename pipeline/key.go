package pipeline

// Key is a typed, named slot in State. It binds a string key to a value type T,
// so steps read and write through compile-time-checked accessors instead of raw
// strings. This closes the two holes of the bare Set/Get API:
//
//   - Mistyped keys and mismatched value types become impossible: a Key[*User]
//     can only Set/Get a *User, and the string lives in exactly one place.
//   - Required dependencies use GetOrErr to fail at the step that needs them,
//     rather than drifting downstream as a zero value.
//
// Declare keys once, package-level, alongside the steps that share them:
//
//	var UserKey = pipeline.NewKey[*User]("user")
//
//	// producing step
//	UserKey.Set(s, u)
//
//	// consuming step
//	u, err := UserKey.GetOrErr(s)
type Key[T any] struct {
	name string
}

// NewKey creates a typed key bound to the given State key string.
func NewKey[T any](name string) Key[T] {
	return Key[T]{name: name}
}

// Name returns the underlying State key string.
func (k Key[T]) Name() string { return k.name }

// Set stores v under this key.
func (k Key[T]) Set(s *State, v T) { Set(s, k.name, v) }

// Get returns the value, or the zero value of T if absent or mistyped.
// A type mismatch is logged via the package logger.
func (k Key[T]) Get(s *State) T { return Get[T](s, k.name) }

// GetOk returns the value and whether the key was present.
func (k Key[T]) GetOk(s *State) (T, bool) { return GetOk[T](s, k.name) }

// MustGet returns the value, panicking if the key is absent.
// Use inside steps where a missing required dependency is a programmer error.
func (k Key[T]) MustGet(s *State) T { return MustGet[T](s, k.name) }

// GetOrErr returns the value, or an error if the key is absent or mistyped.
// Prefer this for required dependencies so failures surface at the consuming step.
func (k Key[T]) GetOrErr(s *State) (T, error) { return GetOrErr[T](s, k.name) }
