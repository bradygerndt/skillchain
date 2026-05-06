package adapters

import (
	"fmt"
	"strings"
)

type frontmatter struct {
	Fields map[string]string
	Body   string
}

// parseFrontmatter extracts YAML-ish key: value pairs between leading --- delimiters.
// Values containing colons are safe because strings.Cut splits on the first colon only.
// Nested YAML, lists, and multi-line values are not supported.
func parseFrontmatter(content string) (frontmatter, error) {
	fm := frontmatter{Fields: make(map[string]string)}
	lines := strings.Split(content, "\n")

	if len(lines) == 0 || strings.TrimRight(lines[0], "\r") != "---" {
		fm.Body = content
		return fm, nil
	}

	end := -1
	for i := 1; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if line == "---" {
			end = i
			break
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		v = strings.Trim(v, `"'`)
		fm.Fields[k] = v
	}

	if end < 0 {
		return fm, fmt.Errorf("frontmatter: unclosed delimiter")
	}
	body := strings.Join(lines[end+1:], "\n")
	fm.Body = strings.TrimPrefix(body, "\n")
	return fm, nil
}
