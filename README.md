# skillchain

Unix-style pipelines for AI CLI tools. Invoke skills across Claude, Codex, and Ollama with a single command, compose them with `|`, and route each step to the right tool for the job.

---

## Installation

**Homebrew (macOS/Linux)**
```sh
brew install skillchain/tap/skillchain
```

**One-line installer**
```sh
curl -fsSL https://github.com/skillchain/skillchain/releases/latest/download/install.sh | sh
```

**Go install**
```sh
go install github.com/skillchain/skillchain/cmd/skillchain@latest
```

**From source**
```sh
git clone https://github.com/skillchain/skillchain
cd skillchain
make install        # installs binary + sc symlink into $GOBIN
```

---

## Shell integration

Add per-skill shell functions and the `sc` alias:

```sh
# Add to ~/.bashrc or ~/.zshrc
eval "$(skillchain shell-init)"
```

This generates an `sc` alias and a function for every discovered skill:

```sh
sc-claude-review      # → skillchain claude:review
sc-ollama-summarize   # → skillchain ollama:summarize
```

The `--prefix` flag changes the function prefix (default: `sc`):

```sh
eval "$(skillchain shell-init --prefix=ai)"
# generates: ai-claude-review, ai-ollama-summarize, ...
```

---

## Basic usage

```
skillchain <tool>:<skill> [args] [flags]
```

**Invoke a skill**
```sh
echo "fix the null check" | skillchain claude:review
cat main.go           | skillchain claude:security-review
git diff HEAD~1       | skillchain ollama:summarize
```

**Pass extra arguments**
```sh
echo "explain this" | skillchain claude:review --focus performance
```

**List available tools**
```sh
skillchain tools
```

**List skills for a tool**
```sh
skillchain list claude
skillchain list ollama
skillchain list codex
```

---

## Pipelines

Skills compose with the shell pipe operator. Each step receives the previous step's stdout as its stdin.

```sh
cat architecture.md \
  | skillchain claude:review \
  | skillchain ollama:summarize \
  | skillchain claude:action-items
```

**Add context to a specific step**

`--context` prepends text to that step's stdin, letting you guide a middle step without changing the pipeline structure:

```sh
cat report.md \
  | skillchain claude:review --context "focus on security implications" \
  | skillchain ollama:summarize
```

**Audit a pipeline**

`--trace` appends each step's input and output to a file:

```sh
cat code.py \
  | skillchain claude:review --trace pipeline.log \
  | skillchain ollama:summarize --trace pipeline.log
```

`pipeline.log` will contain labeled sections for each step's stdin and stdout, in order.

---

## Flags

| Flag | Description |
|------|-------------|
| `--timeout <duration>` | Maximum time for a single step (e.g. `30s`, `2m`) |
| `--trace <file>` | Append step stdin/stdout to a trace file |
| `--context <text>` | Prepend text to this step's stdin |
| `--session <id>` | Pass a session ID to the underlying tool (Claude: `--resume`) |

---

## Skill files

### Native skills (per-tool)

Each tool has its own skill directory. Skills are discovered project-first, then user-global:

| Tool | Project | User global |
|------|---------|-------------|
| Claude | `.claude/skills/<name>/SKILL.md` | `~/.claude/skills/<name>/SKILL.md` |
| Codex | `.agents/skills/<name>/SKILL.md` | `~/.agents/skills/<name>/SKILL.md` |
| Ollama | `.skillchain/ollama/<name>.md` | `~/.skillchain/ollama/<name>.md` |

**Claude / Codex SKILL.md format**
```markdown
---
name: review
description: Review code for correctness and style
---
```

**Ollama skill format** (flat `.md` file, body is the system prompt)
```markdown
---
name: summarize
description: Summarize text concisely
model: llama3.2
---
You are a precise summarizer. Condense the provided text into the key points only.
```

`model` defaults to `llama3.2`. Ollama respects the `OLLAMA_HOST` environment variable.

### Cross-tool skills

A cross-tool skill works with any adapter. Store it at `.skillchain/skills/<name>.md` or `~/.skillchain/skills/<name>.md`:

```markdown
---
name: review
description: Review code for correctness
adapters:
  claude:
    mode: native
  ollama:
    model: codellama:7b
---
You are an expert code reviewer. Identify bugs, style issues, and security problems.
```

The body is used as the system prompt. Per-adapter overrides in the `adapters:` block are optional.

**Resolution order for any invocation:**
1. Native skill in the tool's own skill directory
2. Cross-tool skill with an adapter-specific section
3. Cross-tool skill using the generic body
4. Exit 127 (`ErrSkillNotFound`)

Project-level files always take precedence over user-global files at each level.

---

## Exit codes

| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | General error |
| `126` | Tool binary not found or not reachable |
| `127` | Skill not found |
| `N` | Exit code from the underlying tool |

---

## Adapter contract

Adapters are thin wrappers around an AI CLI tool. Implement this interface:

```go
type Adapter interface {
    Name() string
    ListSkills() ([]Skill, error)
    Invoke(
        ctx     context.Context,
        skill   string,
        extra   []string,
        session string,
        stdin   io.Reader,
        stdout  io.Writer,
        stderr  io.Writer,
    ) (int, error)
}
```

**`Name() string`**
Returns the adapter's identifier as it appears on the CLI (e.g. `"claude"`, `"ollama"`). Must be lowercase, no spaces.

**`ListSkills() ([]Skill, error)`**
Returns all skills available for this tool, combining native and cross-tool skills. Return `ErrToolUnavailable` if the tool binary is not installed. Return `ErrNoNativeSkills` if the tool has no native skill concept and no cross-tool skills were found.

**`Invoke(...) (int, error)`**
Runs a skill and streams output. Rules:
- Stream stdout/stderr directly — do not buffer.
- Return the child process's exit code unchanged.
- Return `(127, ErrSkillNotFound)` if the skill does not exist.
- Return `(126, ErrToolUnavailable)` if the tool binary is missing or unreachable.
- `session` may be empty; ignore it if the tool has no session concept.
- `extra` are additional arguments from the CLI invocation.

**Error sentinels**

```go
var (
    ErrSkillNotFound   = errors.New("skill not found")
    ErrToolUnavailable = errors.New("tool unavailable")
    ErrNoNativeSkills  = errors.New("tool has no native skill concept")
)
```

Always wrap with `fmt.Errorf("%w: ...", ErrXxx)` so callers can use `errors.Is`.

**Registration**

Add the adapter to the registry in `cmd/skillchain/main.go`:

```go
adapters := []adapter.Adapter{
    adapters.NewClaudeAdapter(),
    adapters.NewCodexAdapter(),
    adapters.NewOllamaAdapter(),
    adapters.NewYourAdapter(),   // ← add here
}
```

**Testability conventions**

Adapters use unexported fields for dependency injection in tests, avoiding real filesystem and binary dependencies:

```go
type YourAdapter struct {
    skillDirs     []string // nil = use defaults
    crossToolDirs []string // nil = use defaults
    // any other injectable deps (e.g. http host, binary path)
}
```

When these fields are nil, the adapter falls back to real defaults. Tests set them explicitly. This pattern keeps the production code clean and tests hermetic — no mocking frameworks needed.

---

## Future adapters

The current adapter set (Claude, Codex, Ollama) covers the primary open and local AI CLI tools. The architecture is designed to accommodate additional adapters without changes to the core pipeline. Candidates for future support include Gemini CLI, GitHub Copilot (`gh copilot`), Amazon Q Developer, and Aider. Contributions welcome — the interface is small and the testability pattern is established.
