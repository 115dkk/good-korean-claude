package installed

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

const Forwarded = "KOREAN_JUDGE_FORWARDED"

func real(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err == nil {
		abs = resolved
	}
	return hookio.NormCase(abs)
}

func target(root, plugins, key string) string {
	raw, err := os.ReadFile(filepath.Join(plugins, "installed_plugins.json"))
	if err != nil {
		return ""
	}
	data := hookio.Payload(bytes.TrimPrefix(raw, []byte("\ufeff")))
	entries := hookio.AsObject(data.Get("plugins")).Get(key)
	list := hookio.List(entries)
	if _, ok := entries.(hookio.Object); ok {
		list = []any{entries}
	}
	var chosen string
	user := false
	for _, item := range list {
		e := hookio.AsObject(item)
		path, _ := e.Get("installPath").(string)
		if path == "" {
			continue
		}
		if strings.IndexByte(path, 0) >= 0 || real(path) == real(root) {
			return ""
		}
		if chosen == "" || !user && e.Get("scope") == "user" {
			chosen = path
			user = e.Get("scope") == "user"
		}
	}
	return chosen
}

// path가 roots 가운데 한 폴더의 안에 있으면 그 폴더에서 본 경로를, 아니면 빈 문자열을 돌려준다.
func within(roots []string, path string) string {
	for _, root := range roots {
		if rel, err := filepath.Rel(root, path); err == nil && rel != "." && filepath.IsLocal(rel) {
			return rel
		}
	}
	return ""
}

func command(exe string, args []string) *exec.Cmd {
	if os.Getenv(Forwarded) != "" {
		return nil
	}
	for root := filepath.Dir(exe); root != filepath.Dir(root); root = filepath.Dir(root) {
		plugin := filepath.Dir(root)
		market := filepath.Dir(plugin)
		cache := filepath.Dir(market)
		plugins := filepath.Dir(cache)
		if filepath.Base(cache) != "cache" || filepath.Base(plugins) != "plugins" {
			continue
		}
		dest := target(root, plugins, filepath.Base(plugin)+"@"+filepath.Base(market))
		if dest == "" {
			return nil
		}
		// ~/.claude가 다른 폴더를 가리키는 링크면 실행 파일의 경로는 링크를 따라간 것이고, 인자의 경로는 따라가기 전의 것이다.
		roots := []string{root}
		if named := os.Getenv("CLAUDE_PLUGIN_ROOT"); named != "" && real(named) == real(root) {
			roots = append(roots, filepath.Clean(named))
		}
		argv := append([]string{exe}, args...)
		for i, arg := range argv {
			prefix, value := "", arg
			if strings.HasPrefix(arg, "--") {
				if key, v, ok := strings.Cut(arg, "="); ok {
					prefix, value = key+"=", v
				}
			}
			rel := within(roots, filepath.Clean(value))
			if rel == "" {
				continue
			}
			path := filepath.Join(dest, rel)
			if _, err := os.Stat(path); err != nil {
				return nil
			}
			argv[i] = prefix + path
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+dest, Forwarded+"=1")
		return cmd
	}
	return nil
}

// 설치 판이 인자를 모르면 읽어 둔 입력으로 이 판에서 다시 검사한다.
func Forward(args []string, raw []byte) (int, bool) {
	exe, err := os.Executable()
	if err != nil {
		return 0, false
	}
	return run(command(exe, args), raw)
}

func run(cmd *exec.Cmd, raw []byte) (int, bool) {
	if cmd == nil {
		return 0, false
	}
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		return 0, false
	}
	code := cmd.ProcessState.ExitCode()
	if code < 0 {
		code = 1
	}
	return code, code != 2
}
