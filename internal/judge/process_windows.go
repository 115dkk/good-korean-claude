package judge

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func prepare(cmd *exec.Cmd) {
	ext := strings.ToLower(filepath.Ext(cmd.Path))
	if ext != ".cmd" && ext != ".bat" {
		return
	}
	// PATHEXT로 찾은 배치 파일은 명령 해석기로 실행한다.
	args := make([]string, len(cmd.Args))
	for i, s := range cmd.Args {
		if strings.ContainsAny(s, "%\r\n") || strings.Contains(s, `"`) && s != schema {
			return
		}
		args[i] = syscall.EscapeArg(s)
		if strings.ContainsAny(s, "&|<>()^") && !strings.HasPrefix(args[i], `"`) {
			args[i] = `"` + args[i] + `"`
		}
	}
	cmd.Path = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /v:off /s /c "` + strings.Join(args, " ") + `"`}
}

func killTree(p *os.Process) {
	tool := filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe")
	if exec.Command(tool, "/F", "/T", "/PID", strconv.Itoa(p.Pid)).Run() != nil {
		_ = p.Kill()
	}
}
func exitCode(p *os.ProcessState) int { return p.ExitCode() }
