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

type CodexAdapter struct {
	skillDirs     []string // nil = use defaults; set in tests
	crossToolDirs []string // nil = use defaults; set in tests
}

func NewCodexAdapter() *CodexAdapter { return &CodexAdapter{} }

func (c *CodexAdapter) Name() string { return "codex" }

func (c *CodexAdapter) resolvedSkillDirs() []string {
	if len(c.skillDirs) > 0 {
		return c.skillDirs
	}
	return codexSkillDirs()
}

func (c *CodexAdapter) resolvedCrossToolDirs() []string {
	if len(c.crossToolDirs) > 0 {
		return c.crossToolDirs
	}
	return crossToolSkillDirs()
}

func codexSkillDirs() []string {
	dirs := []string{filepath.Join(".agents", "skills")}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".agents", "skills"))
	}
	return dirs
}

func (c *CodexAdapter) ListSkills() ([]Skill, error) {
	if _, err := exec.LookPath("codex"); err != nil {
		return nil, fmt.Errorf("%w: codex", ErrToolUnavailable)
	}
	native, err := c.listSkills()
	if err != nil {
		return nil, err
	}
	return appendCrossToolSkills(native, c.resolvedCrossToolDirs()), nil
}

func (c *CodexAdapter) listSkills() ([]Skill, error) {
	seen := map[string]bool{}
	var skills []Skill

	for _, dir := range c.resolvedSkillDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || seen[e.Name()] {
				continue
			}
			skill, err := loadSkillMD(filepath.Join(dir, e.Name(), "SKILL.md"), e.Name())
			if err != nil {
				continue
			}
			seen[skill.Name] = true
			skills = append(skills, skill)
		}
	}

	return skills, nil
}

func (c *CodexAdapter) Invoke(ctx context.Context, skillName string, extra []string, _ string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	if _, err := exec.LookPath("codex"); err != nil {
		return 126, fmt.Errorf("%w: codex", ErrToolUnavailable)
	}

	// 1. Try native skill first.
	nativeSkills, err := c.listSkills()
	if err != nil {
		return 1, err
	}
	for _, s := range nativeSkills {
		if s.Name == skillName {
			cmd := exec.CommandContext(ctx, "codex", c.buildArgs(skillName, extra)...)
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
		return c.invokeCrossToolSkill(ctx, cs, extra, stdin, stdout, stderr)
	}

	return 127, fmt.Errorf("%w: %s", ErrSkillNotFound, skillName)
}

func (c *CodexAdapter) invokeCrossToolSkill(ctx context.Context, cs CrossToolSkill, extra []string, stdin io.Reader, stdout, stderr io.Writer) (int, error) {
	prompt := cs.Body
	if len(extra) > 0 {
		prompt += "\n" + strings.Join(extra, " ")
	}
	args := []string{"exec", "--full-auto", prompt}
	cmd := exec.CommandContext(ctx, "codex", args...)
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

// buildArgs constructs the codex CLI arguments for a native skill invocation.
func (c *CodexAdapter) buildArgs(skillName string, extra []string) []string {
	prompt := "$" + skillName
	if len(extra) > 0 {
		prompt += " " + strings.Join(extra, " ")
	}
	return []string{"exec", "--full-auto", prompt}
}
