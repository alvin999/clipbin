package transform

import (
	"fmt"
	"regexp"
	"strings"
)

// Transformer defines a named text transformation unit.
type Transformer interface {
	ID() string
	Name() string
	Description() string
	Transform(input string) (string, error)
}

type funcTransformer struct {
	id          string
	name        string
	description string
	fn          func(string) (string, error)
}

// NewFunc creates a Transformer backed by a pure transformation function.
func NewFunc(id, name, description string, fn func(string) (string, error)) Transformer {
	return &funcTransformer{
		id:          id,
		name:        name,
		description: description,
		fn:          fn,
	}
}

func (f *funcTransformer) ID() string          { return f.id }
func (f *funcTransformer) Name() string        { return f.name }
func (f *funcTransformer) Description() string { return f.description }
func (f *funcTransformer) Transform(input string) (string, error) {
	return f.fn(input)
}

// NewRegex creates a Transformer that replaces all matches of pattern with replacement.
func NewRegex(id, name, description, pattern, replacement string) (Transformer, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex pattern %q: %w", pattern, err)
	}
	return NewFunc(id, name, description, func(input string) (string, error) {
		return re.ReplaceAllString(input, replacement), nil
	}), nil
}

// Registry maintains an ordered collection of Transformers.
type Registry struct {
	order []string
	items map[string]Transformer
}

// NewRegistry creates an empty Transformer registry.
func NewRegistry() *Registry {
	return &Registry{
		items: make(map[string]Transformer),
	}
}

// Register adds or replaces a Transformer in the registry while preserving insertion order for new IDs.
func (r *Registry) Register(t Transformer) {
	if t == nil {
		return
	}
	id := t.ID()
	if _, exists := r.items[id]; !exists {
		r.order = append(r.order, id)
	}
	r.items[id] = t
}

// Get looks up a Transformer by ID.
func (r *Registry) Get(id string) (Transformer, bool) {
	t, ok := r.items[id]
	return t, ok
}

// List returns all registered Transformers in registration order.
func (r *Registry) List() []Transformer {
	out := make([]Transformer, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.items[id])
	}
	return out
}

// Filter returns Transformers whose ID, Name, or Description matches query (case-insensitive).
func (r *Registry) Filter(query string) []Transformer {
	q := strings.TrimSpace(strings.ToLower(query))
	if q == "" {
		return r.List()
	}
	out := make([]Transformer, 0, len(r.order))
	for _, id := range r.order {
		t := r.items[id]
		if strings.Contains(strings.ToLower(t.ID()), q) ||
			strings.Contains(strings.ToLower(t.Name()), q) ||
			strings.Contains(strings.ToLower(t.Description()), q) {
			out = append(out, t)
		}
	}
	return out
}
