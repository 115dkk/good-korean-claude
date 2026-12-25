package ignore

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

type pattern struct {
	tokens            []token
	negate, dir, base bool
}

func trim(s string) string {
	end := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			continue
		}
		if s[i] == '\\' && i+1 < len(s) {
			i++
		}
		end = i + 1
	}
	return s[:end]
}
func parse(text string) []pattern {
	var patterns []pattern
	for _, line := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		line = trim(strings.TrimSuffix(line, "\r"))
		line, neg := strings.CutPrefix(line, "!")
		line, dir := strings.CutSuffix(line, "/")
		if line == "" {
			continue
		}
		base := !strings.Contains(line, "/")
		patterns = append(patterns, pattern{compile(strings.TrimPrefix(line, "/"), base), neg, dir, base})
	}
	return patterns
}
func listed(path string, patterns []pattern, empty, fold bool) bool {
	if len(patterns) == 0 {
		return empty
	}
	// 상위 폴더가 걸리면 그 안의 파일은 !로 뺄 수 없다.
	start := 0
	for {
		name, _, dir := strings.Cut(path[start:], "/")
		end := start + len(name)
		for i := len(patterns) - 1; i >= 0; i-- {
			p := patterns[i]
			if !dir && p.dir {
				continue
			}
			part := path[:end]
			if p.base {
				part = name
			}
			if match(p.tokens, part, fold) {
				if !p.negate {
					return true
				}
				break
			}
		}
		if !dir {
			return false
		}
		start = end + 1
	}
}
func Listed(path, cwd, name string) bool {
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	root := filepath.Dir(abs)
	for {
		if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			return false
		}
		root = parent
	}
	relative, err := filepath.Rel(root, abs)
	if err != nil || !filepath.IsLocal(relative) {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return false
	}
	return listed(filepath.ToSlash(relative), parse(hookio.Decode(raw)), name == ".hookgame", runtime.GOOS == "darwin" || runtime.GOOS == "windows")
}
