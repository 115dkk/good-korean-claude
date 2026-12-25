package judge

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

const contextLines = 3

var testName = sync.OnceValue(func() *regexp.Regexp {
	return regexp.MustCompile(`(?i)(^tests?\.rs$|_tests?\.[a-zİı]+$|\.(test|spec)\.[a-zİı]+$|^test_.*\.py$)`)
})

func skipped(path, scope string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		return true
	}
	for _, dir := range []string{".claude", ".codex"} {
		prefix := filepath.Join(hookio.ExpandUser("~"), dir) + string(os.PathSeparator)
		if strings.HasPrefix(hookio.NormCase(abs), hookio.NormCase(prefix)) {
			return true
		}
	}
	name := strings.ToLower(filepath.Base(path))
	switch name {
	case "package-lock.json", "cargo.lock", "yarn.lock", "pnpm-lock.yaml", "poetry.lock":
		return true
	case "claude.md", "agents.md", "gemini.md", "skill.md":
		if scope == "copy" {
			return true
		}
	}
	for _, part := range strings.Split(strings.ReplaceAll(strings.ToLower(path), `\`, "/"), "/") {
		switch part {
		case ".git":
			return true
		case ".claude", "skills":
			if scope == "copy" && hookio.Markdown(name) {
				return true
			}
		case "test", "tests", "__tests__", "__snapshots__", "testdata", "fixtures", ".github", ".superloopy":
			if scope == "copy" {
				return true
			}
		}
	}
	return scope == "copy" && testName().MatchString(strings.TrimSuffix(name, "\n"))
}

func addedLines(tool string, input hookio.Object, path string) []string {
	var lines []string
	add := func(old, text string) {
		before := make(map[string]bool)
		for _, line := range hookio.Lines(old) {
			before[line] = true
		}
		// 빈 줄과 원래 있던 줄도 거리에는 넣는다.
		next := hookio.Lines(text)
		near := make([]bool, len(next))
		for i, line := range next {
			if before[line] || hookio.Strip(line) == "" {
				next[i] = ""
				continue
			}
			if hookio.HasHangul(line) {
				for j := max(0, i-contextLines); j <= min(len(next)-1, i+contextLines); j++ {
					near[j] = true
				}
			}
		}
		for i, line := range next {
			if near[i] && line != "" {
				lines = append(lines, line)
			}
		}
	}
	switch tool {
	case "Write":
		raw, _ := os.ReadFile(path)
		add(hookio.Decode(raw), input.Text("content"))
	case "Edit":
		add(input.Text("old_string"), input.Text("new_string"))
	case "MultiEdit":
		for _, item := range hookio.List(input.Get("edits")) {
			if edit, ok := item.(hookio.Object); ok {
				add(edit.Text("old_string"), edit.Text("new_string"))
			}
		}
	}
	return lines
}

func loadRules(path, section string) string {
	raw, err := os.ReadFile(hookio.ExpandUser(path))
	if err != nil || !utf8.Valid(raw) {
		return ""
	}
	text := hookio.Newlines(string(raw))
	if section == "" {
		return text
	}
	level := len(section) - len(strings.TrimLeft(section, "#"))
	lines := hookio.Lines(text)
	for start, line := range lines {
		if hookio.Strip(line) != hookio.Strip(section) {
			continue
		}
		for i := start + 1; i < len(lines); i++ {
			rest := strings.TrimLeft(lines[i], "#")
			depth := len(lines[i]) - len(rest)
			r, _ := utf8.DecodeRuneInString(rest)
			if depth > 0 && depth <= level && hookio.Space(r) {
				return strings.Join(lines[start:i], "\n")
			}
		}
		return strings.Join(lines[start:], "\n")
	}
	return ""
}
