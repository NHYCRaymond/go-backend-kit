package pipeline

import "context"

// StepFn is the signature for a pipeline step function.
type StepFn func(ctx context.Context, s *State) error

type step struct {
	name string
	fn   StepFn
	soft bool
}

// Pipeline orchestrates a series of named steps and produces a typed response.
type Pipeline[Rsp any] struct {
	steps      []step
	middleware []Middleware
	initKV     []kv
	emptyResp  Rsp
	buildFn    func(*State) (Rsp, error)
}

type kv struct {
	key string
	val any
}

// New creates a Pipeline that returns emptyResp on failure and calls build on success.
func New[Rsp any](empty Rsp, build func(*State) (Rsp, error)) *Pipeline[Rsp] {
	return &Pipeline[Rsp]{emptyResp: empty, buildFn: build}
}

// With creates a Pipeline with pre-applied middleware.
// Use this when middleware is managed centrally (e.g. injected into a service).
// Additional middleware can still be added via Use().
func With[Rsp any](mw []Middleware, empty Rsp, build func(*State) (Rsp, error)) *Pipeline[Rsp] {
	return &Pipeline[Rsp]{emptyResp: empty, buildFn: build, middleware: mw}
}

// Step adds a required step. If it fails, the pipeline stops.
func (p *Pipeline[Rsp]) Step(name string, fn StepFn) *Pipeline[Rsp] {
	p.steps = append(p.steps, step{name: name, fn: fn})
	return p
}

// SoftStep adds an optional step. If it fails, the error is logged but the pipeline continues.
func (p *Pipeline[Rsp]) SoftStep(name string, fn StepFn) *Pipeline[Rsp] {
	p.steps = append(p.steps, step{name: name, fn: fn, soft: true})
	return p
}

// Use registers middleware that wraps each step.
func (p *Pipeline[Rsp]) Use(mw ...Middleware) *Pipeline[Rsp] {
	p.middleware = append(p.middleware, mw...)
	return p
}

// Set pre-populates a State key before execution.
func (p *Pipeline[Rsp]) Set(key string, val any) *Pipeline[Rsp] {
	p.initKV = append(p.initKV, kv{key: key, val: val})
	return p
}

// Run executes all steps and returns the built response.
func (p *Pipeline[Rsp]) Run(ctx context.Context) (Rsp, error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	st := newState()
	for _, pair := range p.initKV {
		st.values.Store(pair.key, pair.val)
	}

	for _, s := range p.steps {
		fn := p.wrap(s.name, s.fn)
		if err := fn(ctx, st); err != nil {
			if s.soft {
				st.addSoftError(s.name, err)
				continue
			}
			return p.emptyResp, err
		}
	}
	return p.buildFn(st)
}

func (p *Pipeline[Rsp]) wrap(name string, fn StepFn) StepFn {
	for i := len(p.middleware) - 1; i >= 0; i-- {
		fn = p.middleware[i](name, fn)
	}
	return fn
}
