package adapters

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCodexSkillMD(t *testing.T, dir, skillName, content string) {
	t.Helper()
	skillDir := filepath.Join(dir, skillName)
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCodexName(t *testing.T) {
	if NewCodexAdapter().Name() != "codex" {
		t.Error("expected name codex")
	}
}

func TestCodexListSkills_findsSkillsInDir(t *testing.T) {
	dir := t.TempDir()
	writeCodexSkillMD(t, dir, "review", "---\nname: review\ndescription: Review code\n---\n")
	writeCodexSkillMD(t, dir, "fix", "---\nname: fix\ndescription: Fix bugs\n---\n")

	a := &CodexAdapter{skillDirs: []string{dir}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	found := map[string]bool{}
	for _, s := range skills {
		found[s.Name] = true
	}
	if !found["review"] || !found["fix"] {
		t.Errorf("expected review and fix, got %v", found)
	}
}

func TestCodexListSkills_projectOverridesGlobal(t *testing.T) {
	project := t.TempDir()
	global := t.TempDir()
	writeCodexSkillMD(t, project, "review", "---\nname: review\ndescription: project\n---\n")
	writeCodexSkillMD(t, global, "review", "---\nname: review\ndescription: global\n---\n")

	a := &CodexAdapter{skillDirs: []string{project, global}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range skills {
		if s.Name == "review" && s.Description != "project" {
			t.Errorf("expected project version to win, got %q", s.Description)
		}
	}
}

func TestCodexListSkills_emptyDir(t *testing.T) {
	a := &CodexAdapter{skillDirs: []string{t.TempDir()}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(skills) != 0 {
		t.Errorf("expected empty list, got %d skills", len(skills))
	}
}

func TestCodexBuildArgs_basic(t *testing.T) {
	a := &CodexAdapter{}
	args := a.buildArgs("review", nil)
	want := []string{"exec", "--full-auto", "$review"}
	if len(args) != len(want) {
		t.Fatalf("args = %v, want %v", args, want)
	}
	for i, v := range want {
		if args[i] != v {
			t.Errorf("args[%d] = %q, want %q", i, args[i], v)
		}
	}
}

func TestCodexBuildArgs_withExtra(t *testing.T) {
	a := &CodexAdapter{}
	args := a.buildArgs("review", []string{"focus on security"})
	if args[2] != "$review focus on security" {
		t.Errorf("args[2] = %q, want %q", args[2], "$review focus on security")
	}
}

func TestCodexInvoke_skillNotFound(t *testing.T) {
	a := &CodexAdapter{skillDirs: []string{t.TempDir()}}
	code, err := a.Invoke(context.Background(), "missing", nil, "",
		strings.NewReader(""), io.Discard, io.Discard)
	if code != 127 {
		t.Errorf("expected exit 127, got %d", code)
	}
	if !errors.Is(err, ErrSkillNotFound) {
		t.Errorf("expected ErrSkillNotFound, got %v", err)
	}
}

func TestCodexInvoke_sessionIgnored(t *testing.T) {
	dir := t.TempDir()
	writeCodexSkillMD(t, dir, "review", "---\nname: review\n---\n")

	// Codex binary won't be present in CI, but we can verify session doesn't
	// affect the args — the _ parameter means it's silently discarded.
	a := &CodexAdapter{skillDirs: []string{dir}}
	args := a.buildArgs("review", nil)
	for _, arg := range args {
		if strings.Contains(arg, "resume") || strings.Contains(arg, "session") {
			t.Errorf("session should not appear in codex args, got: %v", args)
		}
	}
}

func TestCodexSkillDirs_projectFirst(t *testing.T) {
	dirs := codexSkillDirs()
	if len(dirs) == 0 {
		t.Fatal("expected at least one skill dir")
	}
	if dirs[0] != filepath.Join(".agents", "skills") {
		t.Errorf("first dir should be project-level, got %q", dirs[0])
	}
}

func TestCodexListSkills_ignoresNonDirs(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "not-a-skill.md"), []byte("ignored"), 0644)
	writeCodexSkillMD(t, dir, "real-skill", "---\nname: real-skill\n---\n")

	a := &CodexAdapter{skillDirs: []string{dir}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range skills {
		if s.Name == "not-a-skill" {
			t.Error("plain files should not be treated as skills")
		}
	}
}
