package adapters

import "testing"

// saveRegistry swaps in a fresh registry and returns a restore function.
func saveRegistry() func() {
	orig := registry
	registry = map[string]Adapter{}
	return func() { registry = orig }
}

func TestGet_unknown(t *testing.T) {
	defer saveRegistry()()
	if _, ok := Get("unknown"); ok {
		t.Error("Get(unknown) should return false")
	}
}

func TestRegisterAndGet(t *testing.T) {
	defer saveRegistry()()
	Register(NewCodexAdapter())
	a, ok := Get("codex")
	if !ok {
		t.Fatal("expected to find registered adapter")
	}
	if a.Name() != "codex" {
		t.Errorf("Name() = %q, want %q", a.Name(), "codex")
	}
}

func TestRegister_overwrites(t *testing.T) {
	defer saveRegistry()()
	Register(NewCodexAdapter())
	Register(NewCodexAdapter()) // second registration should not panic or duplicate
	all := All()
	if len(all) != 1 {
		t.Errorf("expected 1 adapter after double-register, got %d", len(all))
	}
}

func TestAll_sortedAlphabetically(t *testing.T) {
	defer saveRegistry()()
	Register(NewCodexAdapter())
	Register(NewClaudeAdapter())
	all := All()
	if len(all) != 2 {
		t.Fatalf("expected 2 adapters, got %d", len(all))
	}
	if all[0].Name() != "claude" || all[1].Name() != "codex" {
		t.Errorf("expected [claude codex], got [%s %s]", all[0].Name(), all[1].Name())
	}
}

func TestAll_empty(t *testing.T) {
	defer saveRegistry()()
	if got := All(); len(got) != 0 {
		t.Errorf("expected empty slice, got %d adapters", len(got))
	}
}
