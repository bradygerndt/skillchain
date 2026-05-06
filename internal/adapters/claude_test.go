package adapters

import (
	"os"
	"path/filepath"
	"testing"
)

// writeCommandMD writes a flat Claude command file matching ~/.claude/commands/<name>.md.
func writeCommandMD(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// writeSkillMD writes a Codex-style skill directory with a SKILL.md file.
// Used by Codex tests and cross-tool tests.
func writeSkillMD(t *testing.T, dir, skillName, content string) {
	t.Helper()
	skillDir := filepath.Join(dir, skillName)
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadCommandMD_withFrontmatter(t *testing.T) {
	dir := t.TempDir()
	writeCommandMD(t, dir, "review", "---\nname: review\ndescription: Review code\n---\nDo a review.")

	skill, err := loadCommandMD(filepath.Join(dir, "review.md"), "review")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if skill.Name != "review" {
		t.Errorf("Name = %q, want %q", skill.Name, "review")
	}
	if skill.Description != "Review code" {
		t.Errorf("Description = %q, want %q", skill.Description, "Review code")
	}
}

func TestLoadCommandMD_noFrontmatter(t *testing.T) {
	dir := t.TempDir()
	writeCommandMD(t, dir, "doc-sweep", "Perform a documentation sweep of the current project.")

	skill, err := loadCommandMD(filepath.Join(dir, "doc-sweep.md"), "doc-sweep")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if skill.Name != "doc-sweep" {
		t.Errorf("Name = %q, want %q", skill.Name, "doc-sweep")
	}
	if skill.Description != "Perform a documentation sweep of the current project." {
		t.Errorf("Description = %q", skill.Description)
	}
}

func TestLoadCommandMD_longFirstLineTruncated(t *testing.T) {
	dir := t.TempDir()
	long := "This is a very long first line that exceeds eighty characters and should be truncated with an ellipsis."
	writeCommandMD(t, dir, "verbose", long)

	skill, err := loadCommandMD(filepath.Join(dir, "verbose.md"), "verbose")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(skill.Description) > 80 {
		t.Errorf("Description not truncated: %q", skill.Description)
	}
}

func TestLoadCommandMD_fallbackName(t *testing.T) {
	dir := t.TempDir()
	writeCommandMD(t, dir, "my-skill", "---\ndescription: No name field\n---\nbody")

	skill, err := loadCommandMD(filepath.Join(dir, "my-skill.md"), "my-skill")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if skill.Name != "my-skill" {
		t.Errorf("Name = %q, want fallback %q", skill.Name, "my-skill")
	}
}

func TestLoadCommandMD_missingFile(t *testing.T) {
	_, err := loadCommandMD("/nonexistent/review.md", "review")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestLoadSkillMD_complete(t *testing.T) {
	dir := t.TempDir()
	writeSkillMD(t, dir, "review", "---\nname: review\ndescription: Review code\n---\nDo a review.")

	skill, err := loadSkillMD(filepath.Join(dir, "review", "SKILL.md"), "review")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if skill.Name != "review" {
		t.Errorf("Name = %q, want %q", skill.Name, "review")
	}
	if skill.Description != "Review code" {
		t.Errorf("Description = %q, want %q", skill.Description, "Review code")
	}
}

func TestLoadSkillMD_fallbackName(t *testing.T) {
	dir := t.TempDir()
	writeSkillMD(t, dir, "my-skill", "---\ndescription: No name field\n---\nbody")

	skill, err := loadSkillMD(filepath.Join(dir, "my-skill", "SKILL.md"), "my-skill")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if skill.Name != "my-skill" {
		t.Errorf("Name = %q, want fallback %q", skill.Name, "my-skill")
	}
}

func TestLoadSkillMD_missingFile(t *testing.T) {
	_, err := loadSkillMD("/nonexistent/SKILL.md", "x")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestClaudeListSkills_findsSkillsInDir(t *testing.T) {
	dir := t.TempDir()
	writeCommandMD(t, dir, "lint", "---\nname: lint\ndescription: Lint code\n---\n")
	writeCommandMD(t, dir, "format", "---\nname: format\ndescription: Format code\n---\n")

	a := &ClaudeAdapter{skillDirs: []string{dir}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	found := map[string]bool{}
	for _, s := range skills {
		found[s.Name] = true
	}
	if !found["lint"] || !found["format"] {
		t.Errorf("expected lint and format, got %v", found)
	}
}

func TestClaudeListSkills_projectOverridesGlobal(t *testing.T) {
	project := t.TempDir()
	global := t.TempDir()

	writeCommandMD(t, project, "review", "---\nname: review\ndescription: project version\n---\n")
	writeCommandMD(t, global, "review", "---\nname: review\ndescription: global version\n---\n")

	a := &ClaudeAdapter{skillDirs: []string{project, global}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, s := range skills {
		if s.Name == "review" && s.Description != "project version" {
			t.Errorf("expected project version to win, got %q", s.Description)
		}
	}
}

func TestClaudeListSkills_includesBuiltins(t *testing.T) {
	a := &ClaudeAdapter{skillDirs: []string{t.TempDir()}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	found := map[string]bool{}
	for _, s := range skills {
		found[s.Name] = true
	}
	for _, b := range claudeBuiltins {
		if !found[b.Name] {
			t.Errorf("expected builtin %q to appear in skills", b.Name)
		}
	}
}

func TestClaudeListSkills_builtinNotDuplicatedWhenFileExists(t *testing.T) {
	dir := t.TempDir()
	writeCommandMD(t, dir, "review", "---\nname: review\ndescription: custom review\n---\n")

	a := &ClaudeAdapter{skillDirs: []string{dir}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	count := 0
	for _, s := range skills {
		if s.Name == "review" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected review to appear exactly once, got %d", count)
	}
}

func TestClaudeBuildArgs_noSession(t *testing.T) {
	a := &ClaudeAdapter{}
	args := a.buildArgs("review", nil, "")
	if len(args) != 2 || args[0] != "-p" || args[1] != "/review" {
		t.Errorf("buildArgs() = %v, want [-p /review]", args)
	}
}

func TestClaudeBuildArgs_withExtra(t *testing.T) {
	a := &ClaudeAdapter{}
	args := a.buildArgs("review", []string{"focus on auth"}, "")
	if args[1] != "/review focus on auth" {
		t.Errorf("args[1] = %q, want %q", args[1], "/review focus on auth")
	}
}

func TestClaudeBuildArgs_withSession(t *testing.T) {
	a := &ClaudeAdapter{}
	args := a.buildArgs("review", nil, "abc123")
	want := []string{"-p", "/review", "--resume", "abc123"}
	if len(args) != len(want) {
		t.Fatalf("len(args) = %d, want %d: %v", len(args), len(want), args)
	}
	for i, v := range want {
		if args[i] != v {
			t.Errorf("args[%d] = %q, want %q", i, args[i], v)
		}
	}
}

func TestClaudeBuildArgs_sessionAndExtra(t *testing.T) {
	a := &ClaudeAdapter{}
	args := a.buildArgs("review", []string{"focus on auth"}, "abc123")
	want := []string{"-p", "/review focus on auth", "--resume", "abc123"}
	if len(args) != len(want) {
		t.Fatalf("len(args) = %d, want %d: %v", len(args), len(want), args)
	}
	for i, v := range want {
		if args[i] != v {
			t.Errorf("args[%d] = %q, want %q", i, args[i], v)
		}
	}
}

func TestClaudeListSkills_ignoresNonMDFiles(t *testing.T) {
	dir := t.TempDir()
	writeCommandMD(t, dir, "real-skill", "---\nname: real-skill\n---\n")
	os.WriteFile(filepath.Join(dir, "README"), []byte("ignored"), 0644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignored"), 0644)

	a := &ClaudeAdapter{skillDirs: []string{dir}}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range skills {
		if s.Name == "README" || s.Name == "notes" {
			t.Errorf("non-.md file should not be treated as a skill: %q", s.Name)
		}
	}
}
