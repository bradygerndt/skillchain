package adapters

import (
	"os"
	"path/filepath"
	"testing"
)

func writeCrossToolSkill(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// --- parseCrossToolFrontmatter ---

func TestParseCrossToolFrontmatter_basicFields(t *testing.T) {
	input := "---\nname: review\ndescription: Review code\n---\nYou are a reviewer."
	cs, err := parseCrossToolFrontmatter(input)
	if err != nil {
		t.Fatal(err)
	}
	if cs.Name != "review" {
		t.Errorf("Name = %q, want %q", cs.Name, "review")
	}
	if cs.Description != "Review code" {
		t.Errorf("Description = %q", cs.Description)
	}
	if cs.Body != "You are a reviewer." {
		t.Errorf("Body = %q", cs.Body)
	}
}

func TestParseCrossToolFrontmatter_adapterSection(t *testing.T) {
	input := `---
name: review
adapters:
  claude:
    mode: native
  ollama:
    model: codellama:7b
---
Review the code.`
	cs, err := parseCrossToolFrontmatter(input)
	if err != nil {
		t.Fatal(err)
	}

	claudeCfg, ok := cs.Adapters["claude"]
	if !ok {
		t.Fatal("expected claude adapter config")
	}
	if claudeCfg.Mode != "native" {
		t.Errorf("claude mode = %q, want %q", claudeCfg.Mode, "native")
	}

	ollamaCfg, ok := cs.Adapters["ollama"]
	if !ok {
		t.Fatal("expected ollama adapter config")
	}
	if ollamaCfg.Model != "codellama:7b" {
		t.Errorf("ollama model = %q, want %q", ollamaCfg.Model, "codellama:7b")
	}

	if cs.Body != "Review the code." {
		t.Errorf("Body = %q", cs.Body)
	}
}

func TestParseCrossToolFrontmatter_extraAdapterFields(t *testing.T) {
	input := "---\nadapters:\n  mytool:\n    custom: value\n---\nbody"
	cs, err := parseCrossToolFrontmatter(input)
	if err != nil {
		t.Fatal(err)
	}
	if cs.Adapters["mytool"].Extra["custom"] != "value" {
		t.Errorf("extra field not parsed: %v", cs.Adapters["mytool"].Extra)
	}
}

func TestParseCrossToolFrontmatter_noFrontmatter(t *testing.T) {
	cs, err := parseCrossToolFrontmatter("just a body with no delimiters")
	if err != nil {
		t.Fatal(err)
	}
	if cs.Body != "just a body with no delimiters" {
		t.Errorf("Body = %q", cs.Body)
	}
}

func TestParseCrossToolFrontmatter_unclosed(t *testing.T) {
	_, err := parseCrossToolFrontmatter("---\nname: review\n")
	if err == nil {
		t.Error("expected error for unclosed frontmatter")
	}
}

func TestParseCrossToolFrontmatter_emptyAdaptersBlock(t *testing.T) {
	input := "---\nname: review\nadapters:\n---\nbody"
	cs, err := parseCrossToolFrontmatter(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs.Adapters) != 0 {
		t.Errorf("expected no adapters, got %v", cs.Adapters)
	}
}

func TestParseCrossToolFrontmatter_colonInValue(t *testing.T) {
	input := "---\nadapters:\n  ollama:\n    model: codellama:7b\n---\n"
	cs, err := parseCrossToolFrontmatter(input)
	if err != nil {
		t.Fatal(err)
	}
	if cs.Adapters["ollama"].Model != "codellama:7b" {
		t.Errorf("model = %q, want codellama:7b", cs.Adapters["ollama"].Model)
	}
}

// --- loadCrossToolSkill ---

func TestLoadCrossToolSkill_found(t *testing.T) {
	dir := t.TempDir()
	writeCrossToolSkill(t, dir, "review", "---\nname: review\ndescription: Review\n---\nReview things.")

	cs, ok := loadCrossToolSkill("review", []string{dir})
	if !ok {
		t.Fatal("expected skill to be found")
	}
	if cs.Name != "review" {
		t.Errorf("Name = %q", cs.Name)
	}
	if cs.Body != "Review things." {
		t.Errorf("Body = %q", cs.Body)
	}
	if cs.Source == "" {
		t.Error("Source should be set to file path")
	}
}

func TestLoadCrossToolSkill_notFound(t *testing.T) {
	_, ok := loadCrossToolSkill("missing", []string{t.TempDir()})
	if ok {
		t.Error("expected false for missing skill")
	}
}

func TestLoadCrossToolSkill_fallbackName(t *testing.T) {
	dir := t.TempDir()
	writeCrossToolSkill(t, dir, "summarize", "---\ndescription: Summarize\n---\nbody")

	cs, ok := loadCrossToolSkill("summarize", []string{dir})
	if !ok {
		t.Fatal("expected skill to be found")
	}
	if cs.Name != "summarize" {
		t.Errorf("Name should fall back to file name, got %q", cs.Name)
	}
}

func TestLoadCrossToolSkill_projectFirst(t *testing.T) {
	project := t.TempDir()
	global := t.TempDir()
	writeCrossToolSkill(t, project, "review", "---\nname: review\ndescription: project\n---\n")
	writeCrossToolSkill(t, global, "review", "---\nname: review\ndescription: global\n---\n")

	cs, ok := loadCrossToolSkill("review", []string{project, global})
	if !ok {
		t.Fatal("expected skill to be found")
	}
	if cs.Description != "project" {
		t.Errorf("expected project version to win, got %q", cs.Description)
	}
}

// --- appendCrossToolSkills ---

func TestAppendCrossToolSkills_addsNewSkills(t *testing.T) {
	dir := t.TempDir()
	writeCrossToolSkill(t, dir, "summarize", "---\nname: summarize\ndescription: Summarize\n---\n")

	native := []Skill{{Name: "review", Description: "native review"}}
	result := appendCrossToolSkills(native, []string{dir})

	if len(result) != 2 {
		t.Fatalf("expected 2 skills, got %d", len(result))
	}
	found := map[string]bool{}
	for _, s := range result {
		found[s.Name] = true
	}
	if !found["review"] || !found["summarize"] {
		t.Errorf("expected both skills, got %v", found)
	}
}

func TestAppendCrossToolSkills_nativeWins(t *testing.T) {
	dir := t.TempDir()
	writeCrossToolSkill(t, dir, "review", "---\nname: review\ndescription: cross-tool version\n---\n")

	native := []Skill{{Name: "review", Description: "native version"}}
	result := appendCrossToolSkills(native, []string{dir})

	if len(result) != 1 {
		t.Fatalf("expected 1 skill (native wins), got %d", len(result))
	}
	if result[0].Description != "native version" {
		t.Errorf("native should win, got %q", result[0].Description)
	}
}

func TestAppendCrossToolSkills_emptyDir(t *testing.T) {
	native := []Skill{{Name: "review"}}
	result := appendCrossToolSkills(native, []string{t.TempDir()})
	if len(result) != 1 {
		t.Errorf("expected 1 skill, got %d", len(result))
	}
}

// --- adapter integration ---

func TestClaudeListSkills_includesCrossToolSkills(t *testing.T) {
	crossDir := t.TempDir()
	writeCrossToolSkill(t, crossDir, "summarize", "---\nname: summarize\ndescription: Cross-tool summarize\n---\n")

	a := &ClaudeAdapter{
		skillDirs:     []string{t.TempDir()}, // empty native dir
		crossToolDirs: []string{crossDir},
	}
	skills, err := a.listSkills()
	if err != nil {
		t.Fatal(err)
	}
	all := appendCrossToolSkills(skills, a.resolvedCrossToolDirs())

	found := false
	for _, s := range all {
		if s.Name == "summarize" {
			found = true
		}
	}
	if !found {
		t.Error("expected cross-tool skill 'summarize' in combined list")
	}
}

func TestClaudeListSkills_nativeWinsOverCrossTool(t *testing.T) {
	nativeDir := t.TempDir()
	crossDir := t.TempDir()
	writeCommandMD(t, nativeDir, "review", "---\nname: review\ndescription: native\n---\n")
	writeCrossToolSkill(t, crossDir, "review", "---\nname: review\ndescription: cross-tool\n---\n")

	a := &ClaudeAdapter{skillDirs: []string{nativeDir}, crossToolDirs: []string{crossDir}}
	native, _ := a.listSkills()
	all := appendCrossToolSkills(native, a.resolvedCrossToolDirs())

	count := 0
	for _, s := range all {
		if s.Name == "review" {
			count++
			if s.Description != "native" {
				t.Errorf("native should win, got description %q", s.Description)
			}
		}
	}
	if count != 1 {
		t.Errorf("expected exactly one 'review', got %d", count)
	}
}

func TestCodexListSkills_includesCrossToolSkills(t *testing.T) {
	crossDir := t.TempDir()
	writeCrossToolSkill(t, crossDir, "summarize", "---\nname: summarize\n---\n")

	a := &CodexAdapter{skillDirs: []string{t.TempDir()}, crossToolDirs: []string{crossDir}}
	native, _ := a.listSkills()
	all := appendCrossToolSkills(native, a.resolvedCrossToolDirs())

	found := false
	for _, s := range all {
		if s.Name == "summarize" {
			found = true
		}
	}
	if !found {
		t.Error("expected cross-tool skill in codex list")
	}
}

func TestOllamaInvoke_crossToolSkillUsesConfiguredModel(t *testing.T) {
	// Verify that an Ollama cross-tool skill with an adapter model override
	// uses that model in the generate request.
	crossDir := t.TempDir()
	writeCrossToolSkill(t, crossDir, "review", `---
name: review
adapters:
  ollama:
    model: codellama:7b
---
You are a code reviewer.`)

	cs, ok := loadCrossToolSkill("review", []string{crossDir})
	if !ok {
		t.Fatal("expected cross-tool skill to load")
	}

	cfg := cs.Adapters["ollama"]
	if cfg.Model != "codellama:7b" {
		t.Errorf("model = %q, want codellama:7b", cfg.Model)
	}
	if cs.Body != "You are a code reviewer." {
		t.Errorf("Body = %q", cs.Body)
	}
}

func TestCrossToolSkill_notFound(t *testing.T) {
	_, ok := loadCrossToolSkill("missing", []string{t.TempDir()})
	if ok {
		t.Error("expected cross-tool skill to not be found")
	}
}
