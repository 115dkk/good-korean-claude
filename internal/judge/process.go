package judge

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

const maxChars = 20000

func prompt(path, added string) string {
	text := []rune(added)
	mark := ""
	if len(text) > maxChars {
		text = text[:maxChars]
		mark = " (truncated)"
	}
	return "=== Text to judge ===\nFile: " + path + "\nAdded lines with Hangul and the added lines near them" + mark + ":\n" + string(text)
}

func invoke(o options, path, added, system string, limit time.Duration) (hookio.Object, string) {
	var none hookio.Object
	cli, err := exec.LookPath("claude")
	if err != nil {
		return none, missingCLI
	}
	failed := func(err error) (hookio.Object, string) { return none, launchError + err.Error() }
	file, err := os.CreateTemp("", "korean-judge-*.txt")
	if err != nil {
		return failed(err)
	}
	defer func() { _ = os.Remove(file.Name()) }()
	_, err = file.WriteString(system)
	closeErr := file.Close()
	if err != nil {
		return failed(err)
	}
	if closeErr != nil {
		return failed(closeErr)
	}
	cmd := exec.Command(cli, "-p", "--model", o.model, "--effort", o.effort, "--tools", "", "--setting-sources", "local", "--strict-mcp-config", "--no-session-persistence", "--output-format", "json", "--json-schema", schema, "--system-prompt-file", file.Name())
	cmd.Dir = os.TempDir()
	cmd.Env = append(os.Environ(), Guard+"=1")
	cmd.Stdin = strings.NewReader(prompt(path, added))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	prepare(cmd)
	// 끝난 판정 모델의 자식 프로세스가 출력을 쥐고 있어도 끝없이 기다리지 않는다.
	cmd.WaitDelay = 10 * time.Second
	if err := cmd.Start(); err != nil {
		return failed(err)
	}
	timer := time.NewTimer(limit)
	defer timer.Stop()
	var ended error
	done := make(chan struct{})
	go func() {
		ended = cmd.Wait()
		close(done)
	}()
	select {
	case <-timer.C:
		killTree(cmd.Process)
		<-done
		return none, timedOut + strconv.FormatFloat(limit.Seconds(), 'f', -1, 64) + "초 안에 끝나지 않았습니다"
	case <-done:
		if _, exit := errors.AsType[*exec.ExitError](ended); ended != nil && !exit {
			return failed(ended)
		}
	}
	return result(stdout.Bytes(), stderr.Bytes(), exitCode(cmd.ProcessState))
}

func result(stdout, stderr []byte, code int) (hookio.Object, string) {
	var none hookio.Object
	v, ok := hookio.Parse(stdout)
	if !ok {
		tail := []rune(hookio.Decode(stderr))
		return none, decodeError + strconv.Itoa(code) + "): " + string(tail[max(0, len(tail)-300):])
	}
	reply := hookio.AsObject(v)
	verdict := hookio.AsObject(reply.Get("structured_output"))
	if hookio.Truth(reply.Get("is_error")) || !verdict.Valid() {
		detail := v
		if reply.Valid() {
			detail = reply.Get("result")
			if !hookio.Truth(detail) {
				detail = reply.Get("subtype")
			}
		}
		s := []rune(hookio.Str(detail))
		return none, modelError + string(s[:min(len(s), 300)])
	}
	return verdict, ""
}
