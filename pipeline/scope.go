package pipeline

import (
	"context"
	"fmt"
)

// NamedStep is a step with a name, used inside a Scope.
type NamedStep struct {
	Name string
	Fn   StepFn
}

// Named creates a NamedStep.
func Named(name string, fn StepFn) NamedStep {
	return NamedStep{Name: name, Fn: fn}
}

// ScopeFunc controls the setup/teardown lifecycle around sub-steps.
// Implementations must call fn() to execute the sub-steps, then handle
// commit/rollback or lock release based on the returned error.
type ScopeFunc func(ctx context.Context, st *State, fn func() error) error

// Scope wraps sub-steps in a lifecycle managed by scope (e.g. transaction, lock).
// From the Pipeline's perspective, the entire Scope is a single atomic step.
func Scope(name string, scope ScopeFunc, steps ...NamedStep) StepFn {
	return func(ctx context.Context, st *State) error {
		return scope(ctx, st, func() error {
			for _, s := range steps {
				if err := s.Fn(ctx, st); err != nil {
					return fmt.Errorf("scope[%s].%s: %w", name, s.Name, err)
				}
			}
			return nil
		})
	}
}
