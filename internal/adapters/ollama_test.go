package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeOllamaSkill(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestOllamaName(t *testing.T) {
	if NewOllamaAdapter().Name() != "ollama" {
		t.Error("expected name ollama")
	}
}

func TestOllamaLoadSkill_complete(t *testing.T) {
	dir := t.TempDir()
	writeOllamaSkill(t, dir, "summarize",
		"---\nname: summarize\ndescription: Summarize text\nmodel: llama3.2\n---\nYou summarize things.")

	a := &OllamaAdapter{skillDirs: []string{dir}}
	skill, err := a.loadOllamaSkill("summarize")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if skill.Name != "summarize" {
		t.Errorf("Name = %q, want %q", skill.Name, "summarize")
	}
	if skill.model != "llama3.2" {
		t.Errorf("model = %q, want %q", skill.model, "llama3.2")
	}
	if skill.system != "You summarize things." {
		t.Errorf("system = %q, want %q", skill.system, "You summarize things.")
	}
}

func TestOllamaLoadSkill_defaultModel(t *testing.T) {
	dir := t.TempDir()
	writeOllamaSkill(t, dir, "review", "---\nname: review\n---\nReview things.")

	a := &OllamaAdapter{skillDirs: []string{dir}}
	skill, err := a.loadOllamaSkill("review")
	if err != nil {
		t.Fatal(err)
	}
	if skill.model != defaultOllamaModel {
		t.Errorf("model = %q, want default %q", skill.model, defaultOllamaModel)
	}
}

func TestOllamaLoadSkill_colonInModelName(t *testing.T) {
	dir := t.TempDir()
	writeOllamaSkill(t, dir, "code", "---\nmodel: codellama:7b\n---\nYou write code.")

	a := &OllamaAdapter{skillDirs: []string{dir}}
	skill, err := a.loadOllamaSkill("code")
	if err != nil {
		t.Fatal(err)
	}
	if skill.model != "codellama:7b" {
		t.Errorf("model = %q, want %q", skill.model, "codellama:7b")
	}
}

func TestOllamaLoadSkill_notFound(t *testing.T) {
	a := &OllamaAdapter{skillDirs: []string{t.TempDir()}}
	_, err := a.loadOllamaSkill("missing")
	if !errors.Is(err, ErrSkillNotFound) {
		t.Errorf("expected ErrSkillNotFound, got %v", err)
	}
}

func TestOllamaLoadSkill_projectOverridesGlobal(t *testing.T) {
	project := t.TempDir()
	global := t.TempDir()
	writeOllamaSkill(t, project, "review", "---\nname: review\ndescription: project\n---\n")
	writeOllamaSkill(t, global, "review", "---\nname: review\ndescription: global\n---\n")

	a := &OllamaAdapter{skillDirs: []string{project, global}}
	skill, err := a.loadOllamaSkill("review")
	if err != nil {
		t.Fatal(err)
	}
	if skill.Description != "project" {
		t.Errorf("expected project version to win, got %q", skill.Description)
	}
}

func TestOllamaListSkills(t *testing.T) {
	dir := t.TempDir()
	writeOllamaSkill(t, dir, "summarize", "---\nname: summarize\n---\n")
	writeOllamaSkill(t, dir, "review", "---\nname: review\n---\n")

	a := &OllamaAdapter{skillDirs: []string{dir}}
	skills, err := a.ListSkills()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(skills) != 2 {
		t.Errorf("expected 2 skills, got %d", len(skills))
	}
}

func TestOllamaListSkills_emptyReturnsNoNativeSkills(t *testing.T) {
	a := &OllamaAdapter{skillDirs: []string{t.TempDir()}, crossToolDirs: []string{t.TempDir()}}
	_, err := a.ListSkills()
	if !errors.Is(err, ErrNoNativeSkills) {
		t.Errorf("expected ErrNoNativeSkills, got %v", err)
	}
}

func TestOllamaListSkills_ignoresNonMDFiles(t *testing.T) {
	dir := t.TempDir()
	writeOllamaSkill(t, dir, "review", "---\nname: review\n---\n")
	os.WriteFile(filepath.Join(dir, "README"), []byte("ignored"), 0644)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("ignored"), 0644)

	a := &OllamaAdapter{skillDirs: []string{dir}}
	skills, err := a.ListSkills()
	if err != nil {
		t.Fatal(err)
	}
	if len(skills) != 1 {
		t.Errorf("expected 1 skill, got %d", len(skills))
	}
}

func TestOllamaGenerate_streamsResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/generate" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}

		var req ollamaRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "llama3.2" {
			t.Errorf("model = %q, want %q", req.Model, "llama3.2")
		}
		if req.System != "be helpful" {
			t.Errorf("system = %q, want %q", req.System, "be helpful")
		}

		w.Header().Set("Content-Type", "application/json")
		for _, chunk := range []string{"hello", " ", "world"} {
			fmt.Fprintf(w, "%s\n", mustJSON(ollamaResponse{Response: chunk, Done: false}))
		}
		fmt.Fprintf(w, "%s\n", mustJSON(ollamaResponse{Response: "", Done: true}))
	}))
	defer srv.Close()

	dir := t.TempDir()
	writeOllamaSkill(t, dir, "greet", "---\nmodel: llama3.2\n---\nbe helpful")

	a := &OllamaAdapter{skillDirs: []string{dir}, host: srv.URL}
	skill, _ := a.loadOllamaSkill("greet")

	var out bytes.Buffer
	code, err := a.generate(context.Background(), skill, "hi", &out, io.Discard)
	if err != nil || code != 0 {
		t.Fatalf("generate() code=%d err=%v", code, err)
	}
	if out.String() != "hello world" {
		t.Errorf("output = %q, want %q", out.String(), "hello world")
	}
}

func TestOllamaGenerate_serverError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "model not found", http.StatusNotFound)
	}))
	defer srv.Close()

	dir := t.TempDir()
	writeOllamaSkill(t, dir, "x", "---\n---\nbody")
	a := &OllamaAdapter{skillDirs: []string{dir}, host: srv.URL}
	skill, _ := a.loadOllamaSkill("x")

	code, err := a.generate(context.Background(), skill, "prompt", io.Discard, io.Discard)
	if err == nil || code == 0 {
		t.Errorf("expected error and non-zero exit, got code=%d err=%v", code, err)
	}
}

func TestOllamaGenerate_ollamaErrorInStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s\n", mustJSON(ollamaResponse{Error: "model load failed"}))
	}))
	defer srv.Close()

	dir := t.TempDir()
	writeOllamaSkill(t, dir, "x", "---\n---\nbody")
	a := &OllamaAdapter{skillDirs: []string{dir}, host: srv.URL}
	skill, _ := a.loadOllamaSkill("x")

	var stderr bytes.Buffer
	code, _ := a.generate(context.Background(), skill, "prompt", io.Discard, &stderr)
	if code == 0 {
		t.Error("expected non-zero exit on stream error")
	}
	if !strings.Contains(stderr.String(), "model load failed") {
		t.Errorf("expected error message in stderr, got: %q", stderr.String())
	}
}

func TestOllamaInvoke_skillNotFound(t *testing.T) {
	a := &OllamaAdapter{skillDirs: []string{t.TempDir()}}
	code, err := a.Invoke(context.Background(), "missing", nil, "",
		strings.NewReader(""), io.Discard, io.Discard)
	if code != 127 {
		t.Errorf("expected exit 127, got %d", code)
	}
	if !errors.Is(err, ErrSkillNotFound) {
		t.Errorf("expected ErrSkillNotFound, got %v", err)
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}
