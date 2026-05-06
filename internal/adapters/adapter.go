package adapters

import (
	"context"
	"errors"
	"io"
	"sort"
)

var (
	ErrSkillNotFound   = errors.New("skill not found")
	ErrToolUnavailable = errors.New("tool unavailable")
	ErrNoNativeSkills  = errors.New("tool has no native skill concept")
)

type Skill struct {
	Name        string
	Description string
	Source      string // file path or "builtin"
}

type Adapter interface {
	Name() string
	ListSkills() ([]Skill, error)
	// Invoke runs the named skill. session is a tool-specific resumption ID
	// (e.g. Claude's --resume flag); pass "" for a fresh context.
	// Adapters that do not support sessions must ignore session silently.
	Invoke(ctx context.Context, skill string, extra []string, session string, stdin io.Reader, stdout, stderr io.Writer) (int, error)
}

var registry = map[string]Adapter{}

func Register(a Adapter) {
	registry[a.Name()] = a
}

func Get(name string) (Adapter, bool) {
	a, ok := registry[name]
	return a, ok
}

func All() []Adapter {
	names := make([]string, 0, len(registry))
	for n := range registry {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]Adapter, 0, len(names))
	for _, n := range names {
		out = append(out, registry[n])
	}
	return out
}
