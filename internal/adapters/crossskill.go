package adapters

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CrossToolSkill is a portable skill file stored outside any single tool's
// install location. The Body is a plain system prompt that any adapter can
// use; the Adapters map holds optional per-adapter overrides.
type CrossToolSkill struct {
	Name        string
	Description string
	Body        string                   // system prompt fallback for all adapters
	Adapters    map[string]AdapterConfig // optional per-adapter overrides
	Source      string                   // file path
}

// AdapterConfig holds per-adapter overrides from the "adapters:" frontmatter block.
type AdapterConfig struct {
	Mode  string            // "native": prefer tool-native skill, fall back to Body if absent
	Model string            // Ollama: model override
	Extra map[string]string // all other key-value pairs
}

func crossToolSkillDirs() []string {
	dirs := []string{filepath.Join(".skillchain", "skills")}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".skillchain", "skills"))
	}
	return dirs
}

// loadCrossToolSkill searches dirs in project-first order, returning the first match.
func loadCrossToolSkill(name string, dirs []string) (CrossToolSkill, bool) {
	for _, dir := range dirs {
		path := filepath.Join(dir, name+".md")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		cs, err := parseCrossToolFrontmatter(string(data))
		if err != nil {
			continue
		}
		if cs.Name == "" {
			cs.Name = name
		}
		cs.Source = path
		return cs, true
	}
	return CrossToolSkill{}, false
}

// listCrossToolSkillsFromDirs enumerates all cross-tool skills across dirs
// with project-first deduplication.
func listCrossToolSkillsFromDirs(dirs []string) []CrossToolSkill {
	seen := map[string]bool{}
	var skills []CrossToolSkill
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".md")
			if seen[name] {
				continue
			}
			cs, ok := loadCrossToolSkill(name, []string{dir})
			if !ok {
				continue
			}
			seen[name] = true
			skills = append(skills, cs)
		}
	}
	return skills
}

// appendCrossToolSkills merges cross-tool skills into a native skill list.
// Native skills always win on name collisions.
func appendCrossToolSkills(native []Skill, dirs []string) []Skill {
	seen := map[string]bool{}
	for _, s := range native {
		seen[s.Name] = true
	}
	result := append([]Skill(nil), native...)
	for _, cs := range listCrossToolSkillsFromDirs(dirs) {
		if !seen[cs.Name] {
			result = append(result, Skill{
				Name:        cs.Name,
				Description: cs.Description,
				Source:      cs.Source,
			})
			seen[cs.Name] = true
		}
	}
	return result
}

// parseCrossToolFrontmatter parses a cross-tool skill file. It handles the
// nested "adapters:" block that the simple parseFrontmatter cannot.
//
// Expected format:
//
//	---
//	name: review
//	description: "..."
//	adapters:
//	  claude:
//	    mode: native
//	  ollama:
//	    model: codellama:7b
//	---
//	Body text used as system prompt.
func parseCrossToolFrontmatter(content string) (CrossToolSkill, error) {
	var cs CrossToolSkill
	cs.Adapters = make(map[string]AdapterConfig)

	lines := strings.Split(content, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r") != "---" {
		cs.Body = content
		return cs, nil
	}

	const (
		stateNormal   = iota
		stateAdapters // inside "adapters:" block
		stateTool     // inside a specific tool sub-block
	)

	state := stateNormal
	currentTool := ""
	end := -1

	for i := 1; i < len(lines); i++ {
		raw := strings.TrimRight(lines[i], "\r")
		if raw == "---" {
			end = i
			break
		}

		trimmed := strings.TrimLeft(raw, " ")
		indent := len(raw) - len(trimmed)

		switch {
		case indent == 0:
			state = stateNormal
			currentTool = ""
			if trimmed == "adapters:" {
				state = stateAdapters
				continue
			}
			k, v, ok := strings.Cut(trimmed, ":")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(strings.Trim(v, `"'`))
			switch k {
			case "name":
				cs.Name = v
			case "description":
				cs.Description = v
			}

		case indent == 2 && (state == stateAdapters || state == stateTool):
			currentTool = strings.TrimSuffix(strings.TrimSpace(trimmed), ":")
			state = stateTool
			if _, exists := cs.Adapters[currentTool]; !exists {
				cs.Adapters[currentTool] = AdapterConfig{Extra: make(map[string]string)}
			}

		case indent >= 4 && state == stateTool && currentTool != "":
			k, v, ok := strings.Cut(trimmed, ":")
			if !ok {
				continue
			}
			k = strings.TrimSpace(k)
			v = strings.TrimSpace(strings.Trim(v, `"'`))
			cfg := cs.Adapters[currentTool]
			if cfg.Extra == nil {
				cfg.Extra = make(map[string]string)
			}
			switch k {
			case "mode":
				cfg.Mode = v
			case "model":
				cfg.Model = v
			default:
				cfg.Extra[k] = v
			}
			cs.Adapters[currentTool] = cfg
		}
	}

	if end < 0 {
		return cs, fmt.Errorf("frontmatter: unclosed delimiter")
	}

	body := strings.Join(lines[end+1:], "\n")
	cs.Body = strings.TrimPrefix(body, "\n")
	return cs, nil
}
