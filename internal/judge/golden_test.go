package judge

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

type call struct {
	Args               []string
	System, Stdin, Cwd string
	Env                map[string]string
}
type response struct {
	Stdout, Stderr string
	Code           int
	Timeout        bool
}

// 테스트 실행 파일을 claude라는 이름으로 불렀을 때만 대신 답한다.
func TestMain(m *testing.M) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") != "claude" {
		os.Exit(m.Run())
	}
	args := os.Args[1:]
	path := args[len(args)-1]
	cwd, _ := os.Getwd()
	if cwd != os.TempDir() || filepath.Dir(path) != cwd {
		os.Exit(90)
	}
	if ok, _ := filepath.Match("korean-judge-*.txt", filepath.Base(path)); !ok {
		os.Exit(91)
	}
	system, err := os.ReadFile(path)
	if err != nil {
		os.Exit(92)
	}
	args[len(args)-1] = "$RULES"
	b, _ := json.Marshal(call{args, string(system), string(hookio.Read(os.Stdin)), "$TMPDIR", map[string]string{Guard: os.Getenv(Guard), "MARK": os.Getenv("MARK")}})
	if os.WriteFile("call", b, 0o600) != nil {
		os.Exit(93)
	}
	var reply response
	b, err = os.ReadFile("stub")
	if err != nil || json.Unmarshal(b, &reply) != nil {
		os.Exit(94)
	}
	if reply.Timeout {
		time.Sleep(5 * time.Second)
	}
	_, _ = os.Stdout.WriteString(reply.Stdout)
	_, _ = os.Stderr.WriteString(reply.Stderr)
	os.Exit(reply.Code)
}

func Test파이썬과_판정_요청과_답이_같다(t *testing.T) {
	f, err := os.Open("../../testdata/judge.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; ; i++ {
		var c struct {
			Input      string
			Files, Env map[string]string
			Args       []string
			Answer     any
			Call       *call
			Stub       response
			Missing    bool
		}
		if err := d.Decode(&c); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			root := t.TempDir()
			t.Chdir(root)
			for _, k := range []string{"PATH", "HOME", "TMPDIR", "USERPROFILE", "TEMP", "TMP"} {
				t.Setenv(k, root)
			}
			t.Setenv("GORACE", "atexit_sleep_ms=0")
			t.Setenv(Guard, "")
			t.Setenv("MARK", "keep")
			for k, v := range c.Env {
				t.Setenv(k, v)
			}
			stub, _ := json.Marshal(c.Stub)
			c.Files["stub"] = string(stub)
			for path, text := range c.Files {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if !c.Missing {
				name := "claude"
				if runtime.GOOS == "windows" {
					name += ".exe"
				}
				if err := os.Link(exe, name); err != nil {
					if err := os.Symlink(exe, name); err != nil {
						t.Fatal(err)
					}
				}
			}
			limit := timeout
			if c.Stub.Timeout {
				limit = 500 * time.Millisecond
			}
			answer, code := check(c.Args, hookio.Payload([]byte(c.Input)), limit)
			var got any
			b, _ := json.Marshal(answer)
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatal(err)
			}
			if code != 0 || !reflect.DeepEqual(got, c.Answer) {
				t.Errorf("%d: %v != %v", code, got, c.Answer)
			}
			var actual *call
			if raw, err := os.ReadFile("call"); err == nil {
				if err := json.Unmarshal(raw, &actual); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(actual, c.Call) {
				t.Errorf("%+v != %+v", actual, c.Call)
			}
			if files, _ := filepath.Glob("korean-judge-*.txt"); len(files) > 0 {
				t.Error(files)
			}
		})
	}
}
