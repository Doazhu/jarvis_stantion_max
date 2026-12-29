package tools

import (
	"context"
	"errors"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	DefaultMaxDepth         = 2
	DefaultMaxResponseBytes = 4096
	MaxToolTimeout          = 30 * time.Second
)

var (
	ErrToolNotAllowed  = errors.New("tool_not_allowed")
	ErrDepthLimit      = errors.New("tool_depth_limit")
	ErrResponseTooLong = errors.New("tool_response_too_large")
	ErrToolPanic       = errors.New("tool_panic")
)

type depthKey struct{}

func Depth(ctx context.Context) int {
	if n, ok := ctx.Value(depthKey{}).(int); ok {
		return n
	}
	return 0
}

func WithDepth(ctx context.Context, depth int) context.Context {
	return context.WithValue(ctx, depthKey{}, depth)
}

type ToolFunc func(ctx context.Context, args map[string]any) (string, error)

type ToolSpec struct {
	Name             string
	Timeout          time.Duration
	MaxDepth         int
	MaxResponseBytes int
	NonReentrant     bool
	Handler          ToolFunc
}

type Registry struct {
	mu    sync.RWMutex
	specs map[string]ToolSpec
}

func NewRegistry() *Registry {
	return &Registry{specs: make(map[string]ToolSpec)}
}

func (r *Registry) Register(spec ToolSpec) error {
	if spec.Name == "" || spec.Handler == nil {
		return ErrConfigInvalid
	}
	if spec.Timeout <= 0 || spec.Timeout > MaxToolTimeout {
		spec.Timeout = 5 * time.Second
	}
	if spec.MaxDepth <= 0 {
		spec.MaxDepth = DefaultMaxDepth
	}
	if spec.MaxResponseBytes <= 0 {
		spec.MaxResponseBytes = DefaultMaxResponseBytes
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.specs[spec.Name]; exists {
		return ErrConfigInvalid
	}
	r.specs[spec.Name] = spec
	return nil
}

func (r *Registry) Allowed(name string) bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	_, ok := r.specs[name]
	r.mu.RUnlock()
	return ok
}

func (r *Registry) Execute(ctx context.Context, name string, args map[string]any) (out string, err error) {
	if r == nil {
		return "", ErrToolNotAllowed
	}
	r.mu.RLock()
	spec, ok := r.specs[name]
	r.mu.RUnlock()
	if !ok {
		return "", ErrToolNotAllowed
	}
	d := Depth(ctx)
	if d >= spec.MaxDepth {
		return "", ErrDepthLimit
	}
	nextDepth := d + 1
	if spec.NonReentrant {
		nextDepth = spec.MaxDepth
	}
	callCtx, cancel := context.WithTimeout(WithDepth(ctx, nextDepth), spec.Timeout)
	defer cancel()
	defer func() {
		if recover() != nil {
			out = ""
			err = ErrToolPanic
		}
	}()
	out, err = spec.Handler(callCtx, args)
	if err != nil {
		return "", err
	}
	if len(out) > spec.MaxResponseBytes {
		return truncateUTF8(out, spec.MaxResponseBytes), nil
	}
	return out, nil
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	s = s[:maxBytes]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
