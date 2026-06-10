package pipeline

import "testing"

func TestKey_SetAndGet(t *testing.T) {
	k := NewKey[int]("count")
	s := newState()

	k.Set(s, 42)

	if got := k.Get(s); got != 42 {
		t.Fatalf("want 42, got %d", got)
	}
	if k.Name() != "count" {
		t.Fatalf("want name %q, got %q", "count", k.Name())
	}
}

func TestKey_GetOk(t *testing.T) {
	k := NewKey[string]("name")
	s := newState()

	if _, ok := k.GetOk(s); ok {
		t.Fatal("expected ok=false before Set")
	}

	k.Set(s, "ray")
	v, ok := k.GetOk(s)
	if !ok || v != "ray" {
		t.Fatalf("want (ray, true), got (%q, %v)", v, ok)
	}
}

func TestKey_GetOrErr_MissingKey(t *testing.T) {
	k := NewKey[int]("missing")
	s := newState()

	if _, err := k.GetOrErr(s); err == nil {
		t.Fatal("expected error for missing key")
	}
}

func TestKey_GetOrErr_Present(t *testing.T) {
	k := NewKey[int]("present")
	s := newState()
	k.Set(s, 7)

	v, err := k.GetOrErr(s)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v != 7 {
		t.Fatalf("want 7, got %d", v)
	}
}

func TestKey_MustGet_PanicsOnMissing(t *testing.T) {
	k := NewKey[int]("nope")
	s := newState()

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic for missing key")
		}
	}()
	_ = k.MustGet(s)
}
