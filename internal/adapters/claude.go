package adapters

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// claudeBuiltins are skills shipped with the Claude Code CLI itself.
// NOTE: this list will drift as Claude Code ships new built-in skills.
// Future: read from `claude --list-skills` or a CLI manifest if that becomes available.
var claudeBuiltins = []Skill{
	{Name: "init", Description: "Initialize a new CLAUDE.md file with codebase documentation", Source: "builtin"},
	{Name: "review", Description: "Review a pull request", Source: "builtin"},
	{Name: "security-review", Description: "Complete a security review of pending changes", Source: "builtin"},
}

type ClaudeAdapter struct {
	skillDirs     []string // nil = use defaults; set in tests
	crossToolDirs []string // nil = use defaults; set in tests
}

func NewClaudeAdapter() *ClaudeAdapter { return &ClaudeAdapter{} }

func (c *ClaudeAdapter) Name() string { return "claude" }

func (c *ClaudeAdapter) resolvedSkillDirs() []string {
	if len(c.skillDirs) > 0 {
		return c.skillDirs
	}
	return claudeSkillDirs()
}

func (c *ClaudeAdapter) resolvedCrossToolDirs() []string {
	if len(c.crossToolDirs) > 0 {
		return c.crossToolDirs
	}
	return crossToolSkillDirs()
}

func (c *ClaudeAdapter) ListSkills() ([]Skill, error) {
	if _, err := exec.LookPath("claude"); err != nil {
		return nil, fmt.Errorf("%w: claude", ErrToolUnavailable)
	}
	native, err := c.listSkills()
	if err != nil {
		return nil, err
	}
	return appendCrossToolSkills(native, c.resolvedCrossToolDirs()), nil
}

// listSkills enumerates native skills without checking for the claude binary.
func (c *ClaudeAdapter) listSkills() ([]Skill, error) {
	seen := map[string]bool{}
	var skills []Skill

	for _, dir := range c.resolvedSkillDirs() {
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
			skill, err := loadCommandMD(filepath.Join(dir, e.Name()), name)
			if err != nil {
				continue
			}
			seen[name] = true
			skills = append(skills, skill)
		}
	}

	for _, b := range claudeBuiltins {
		if !seen[b.Name] {
			skills = append(skills, b)
		}
	}

	return skills, nil
}

func (c *ClaudeAdapter) Invoke(ctx context.Context, skillName string, extra []string, session string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if _, err := exec.LookPath("claude"); err != nil {
		return 126, fmt.Errorf("%w: claude", ErrToolUnavailable)
	}

	// 1. Try native skill first.
	nativeSkills, err := c.listSkills()
	if err != nil {
		return 1, err
	}
	for _, s := range nativeSkills {
		if s.Name == skillName {
			cmd := exec.CommandContext(ctx, "claude", c.buildArgs(skillName, extra, session)...)
			cmd.Stdin = stdin
			cmd.Stdout = stdout
			cmd.Stderr = stderr
			if err := cmd.Run(); err != nil {
				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) {
					return exitErr.ExitCode(), nil
				}
				return 1, err
			}
			return 0, nil
		}
	}

	// 2. Try cross-tool skill.
	if cs, ok := loadCrossToolSkill(skillName, c.resolvedCrossToolDirs()); ok {
		return c.invokeCrossToolSkill(ctx, cs, extra, session, stdin, stdout, stderr)
	}

	return 127, fmt.Errorf("%w: %s", ErrSkillNotFound, skillName)
}

func (c *ClaudeAdapter) invokeCrossToolSkill(ctx context.Context, cs CrossToolSkill, extra []string, session string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	prompt := cs.Body
	if len(extra) > 0 {
		prompt += "\n" + strings.Join(extra, " ")
	}
	args := []string{"-p", prompt}
	if session != "" {
		args = append(args, "--resume", session)
	}
	cmd := exec.CommandContext(ctx, "claude", args...)
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}

// buildArgs constructs the claude CLI arguments for a native skill invocation.
func (c *ClaudeAdapter) buildArgs(skillName string, extra []string, session string) []string {
	prompt := "/" + skillName
	if len(extra) > 0 {
		prompt += " " + strings.Join(extra, " ")
	}
	args := []string{"-p", prompt}
	if session != "" {
		args = append(args, "--resume", session)
	}
	return args
}

// claudeSkillDirs returns command search paths in project-first order.
// Claude Code stores user-defined slash commands as flat .md files in
// .claude/commands/ (project) and ~/.claude/commands/ (user-global).
func claudeSkillDirs() []string {
	dirs := []string{filepath.Join(".claude", "commands")}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".claude", "commands"))
	}
	return dirs
}

// loadCommandMD loads a Claude command from a flat .md file. The name and
// description fields are optional frontmatter; if description is absent the
// first non-empty line of the body is used instead.
func loadCommandMD(path, fallbackName string) (Skill, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, err
	}
	fm, err := parseFrontmatter(string(data))
	if err != nil {
		return Skill{}, err
	}
	name := fm.Fields["name"]
	if name == "" {
		name = fallbackName
	}
	description := fm.Fields["description"]
	if description == "" {
		for _, line := range strings.Split(fm.Body, "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				if len(line) > 80 {
					line = line[:77] + "..."
				}
				description = line
				break
			}
		}
	}
	return Skill{
		Name:        name,
		Description: description,
		Source:      path,
	}, nil
}

func loadSkillMD(path, fallbackName string) (Skill, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, err
	}
	fm, err := parseFrontmatter(string(data))
	if err != nil {
		return Skill{}, err
	}
	name := fm.Fields["name"]
	if name == "" {
		name = fallbackName
	}
	return Skill{
		Name:        name,
		Description: fm.Fields["description"],
		Source:      path,
	}, nil
}
