package adapters

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultOllamaHost  = "http://localhost:11434"
	defaultOllamaModel = "llama3.2"
)

type OllamaAdapter struct {
	skillDirs     []string // nil = use defaults; set in tests
	crossToolDirs []string // nil = use defaults; set in tests
	host          string   // "" = use OLLAMA_HOST env or defaultOllamaHost; set in tests
}

func NewOllamaAdapter() *OllamaAdapter { return &OllamaAdapter{} }

func (a *OllamaAdapter) Name() string { return "ollama" }

func (a *OllamaAdapter) resolvedHost() string {
	if a.host != "" {
		return a.host
	}
	if h := os.Getenv("OLLAMA_HOST"); h != "" {
		return h
	}
	return defaultOllamaHost
}

func (a *OllamaAdapter) resolvedSkillDirs() []string {
	if len(a.skillDirs) > 0 {
		return a.skillDirs
	}
	return ollamaSkillDirs()
}

func (a *OllamaAdapter) resolvedCrossToolDirs() []string {
	if len(a.crossToolDirs) > 0 {
		return a.crossToolDirs
	}
	return crossToolSkillDirs()
}

func ollamaSkillDirs() []string {
	dirs := []string{filepath.Join(".skillchain", "ollama")}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".skillchain", "ollama"))
	}
	return dirs
}

type ollamaSkillMeta struct {
	Skill
	model  string
	system string
}

func (a *OllamaAdapter) loadOllamaSkill(name string) (ollamaSkillMeta, error) {
	for _, dir := range a.resolvedSkillDirs() {
		path := filepath.Join(dir, name+".md")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		fm, err := parseFrontmatter(string(data))
		if err != nil {
			continue
		}
		skillName := fm.Fields["name"]
		if skillName == "" {
			skillName = name
		}
		model := fm.Fields["model"]
		if model == "" {
			model = defaultOllamaModel
		}
		return ollamaSkillMeta{
			Skill: Skill{
				Name:        skillName,
				Description: fm.Fields["description"],
				Source:      path,
			},
			model:  model,
			system: fm.Body,
		}, nil
	}
	return ollamaSkillMeta{}, fmt.Errorf("%w: %s", ErrSkillNotFound, name)
}

func (a *OllamaAdapter) ListSkills() ([]Skill, error) {
	native, _ := a.listNativeSkills() // ErrNoNativeSkills when empty; handled below
	all := appendCrossToolSkills(native, a.resolvedCrossToolDirs())
	if len(all) == 0 {
		return nil, ErrNoNativeSkills
	}
	return all, nil
}

func (a *OllamaAdapter) listNativeSkills() ([]Skill, error) {
	seen := map[string]bool{}
	var skills []Skill

	for _, dir := range a.resolvedSkillDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || seen[e.Name()] {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".md")
			skill, err := a.loadOllamaSkill(name)
			if err != nil {
				continue
			}
			seen[e.Name()] = true
			skills = append(skills, skill.Skill)
		}
	}

	if len(skills) == 0 {
		return nil, ErrNoNativeSkills
	}
	return skills, nil
}

func (a *OllamaAdapter) Invoke(ctx context.Context, skillName string, extra []string, _ string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	// 1. Try native skill first.
	if skill, err := a.loadOllamaSkill(skillName); err == nil {
		input, err := io.ReadAll(stdin)
		if err != nil {
			return 1, err
		}
		prompt := string(input)
		if len(extra) > 0 {
			prompt = strings.Join(extra, " ") + "\n" + prompt
		}
		return a.generate(ctx, skill, prompt, stdout, stderr)
	}

	// 2. Try cross-tool skill.
	if cs, ok := loadCrossToolSkill(skillName, a.resolvedCrossToolDirs()); ok {
		return a.invokeCrossToolSkill(ctx, cs, extra, stdin, stdout, stderr)
	}

	return 127, fmt.Errorf("%w: %s", ErrSkillNotFound, skillName)
}

func (a *OllamaAdapter) invokeCrossToolSkill(ctx context.Context, cs CrossToolSkill, extra []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	model := defaultOllamaModel
	if cfg, ok := cs.Adapters["ollama"]; ok && cfg.Model != "" {
		model = cfg.Model
	}

	input, err := io.ReadAll(stdin)
	if err != nil {
		return 1, err
	}
	prompt := string(input)
	if len(extra) > 0 {
		prompt = strings.Join(extra, " ") + "\n" + prompt
	}

	meta := ollamaSkillMeta{
		Skill:  Skill{Name: cs.Name, Description: cs.Description},
		model:  model,
		system: cs.Body,
	}
	return a.generate(ctx, meta, prompt, stdout, stderr)
}

type ollamaRequest struct {
	Model  string `json:"model"`
	System string `json:"system"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
}

type ollamaResponse struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
	Error    string `json:"error,omitempty"`
}

func (a *OllamaAdapter) generate(ctx context.Context, skill ollamaSkillMeta, prompt string, stdout, stderr io.Writer) (int, error) {
	body, err := json.Marshal(ollamaRequest{
		Model:  skill.model,
		System: skill.system,
		Prompt: prompt,
		Stream: true,
	})
	if err != nil {
		return 1, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		a.resolvedHost()+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return 1, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 126, fmt.Errorf("%w: ollama not reachable: %v", ErrToolUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(resp.Body)
		return 1, fmt.Errorf("ollama: %s: %s", resp.Status, bytes.TrimSpace(msg))
	}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		var r ollamaResponse
		if err := json.Unmarshal(scanner.Bytes(), &r); err != nil {
			continue
		}
		if r.Error != "" {
			fmt.Fprintln(stderr, "ollama error:", r.Error)
			return 1, nil
		}
		fmt.Fprint(stdout, r.Response)
		if r.Done {
			break
		}
	}

	return 0, scanner.Err()
}
