package installed

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func Test설치_판으로_경로를_옮긴다(t *testing.T) {
	// 윈도우의 프로그램은 programs에, 나머지는 programs 아래 시스템 폴더에 있다.
	for _, bin := range []string{"programs/korean-hooks.exe", "programs/linux-amd64/korean-hooks"} {
		t.Run(filepath.Base(filepath.Dir(bin)), func(t *testing.T) { forwards(t, filepath.FromSlash(bin)) })
	}
}

func forwards(t *testing.T, bin string) {
	t.Helper()
	t.Setenv(Forwarded, "")
	t.Setenv("CLAUDE_PLUGIN_ROOT", "")
	plugins := filepath.Join(t.TempDir(), "plugins")
	base := filepath.Join(plugins, "cache", "market", "plug")
	old, newRoot := filepath.Join(base, "1"), filepath.Join(base, "2")
	exe := filepath.Join(old, bin)
	dest := filepath.Join(newRoot, bin)
	for _, dir := range []string{old, filepath.Dir(dest)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, s string) {
		if err := os.WriteFile(path, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(dest, "")
	write(filepath.Join(newRoot, "rules"), "")
	manifest := func(entries any) {
		b, _ := json.Marshal(map[string]any{"plugins": map[string]any{"plug@market": entries}})
		write(filepath.Join(plugins, "installed_plugins.json"), "\ufeff"+string(b))
	}
	user := map[string]string{"scope": "user", "installPath": newRoot}
	other := map[string]string{"installPath": base}
	manifest([]any{other, user})
	args := []string{"judge", "--rules=" + filepath.Join(old, "rules"), filepath.Join(old, "rules"), old + "x"}
	cmd := command(exe, args)
	if cmd == nil || !reflect.DeepEqual(cmd.Args, []string{dest, "judge", "--rules=" + filepath.Join(newRoot, "rules"), filepath.Join(newRoot, "rules"), old + "x"}) {
		t.Fatal(cmd)
	}
	if command(exe, []string{filepath.Join(old, "missing")}) != nil {
		t.Fail()
	}
	manifest([]any{user, map[string]string{"installPath": old}})
	if command(exe, args) != nil {
		t.Fail()
	}
	manifest(user)
	if command(exe, args) == nil {
		t.Fail()
	}
	link := filepath.Join(t.TempDir(), "plugins")
	if os.Symlink(plugins, link) == nil {
		named := filepath.Join(link, "cache", "market", "plug", "1")
		t.Setenv("CLAUDE_PLUGIN_ROOT", named)
		cmd := command(exe, []string{"judge", "--rules", filepath.Join(named, "rules")})
		if cmd == nil || cmd.Args[3] != filepath.Join(newRoot, "rules") {
			t.Error("링크로 적은 경로를 옮기지 않았다:", cmd)
		}
	}
	t.Setenv(Forwarded, "1")
	if command(exe, args) != nil {
		t.Fail()
	}
}

func Test설치_판이_인자를_모르면_돌아온다(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("셸로 종료 코드를 돌려준다.")
	}
	for _, code := range []string{"0", "2", "7"} {
		got, ok := run(exec.Command("sh", "-c", `read x; test "$x" = 한 || exit 9; exit `+code), []byte("한\n"))
		if got != int(code[0]-'0') || ok == (code == "2") {
			t.Error(code, got, ok)
		}
	}
}
