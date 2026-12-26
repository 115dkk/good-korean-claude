package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/115dkk/good-korean-claude/internal/installed"
	"github.com/115dkk/good-korean-claude/internal/judge"
)

type broken struct{}

func (broken) Read([]byte) (int, error) { panic("입력을 읽지 못했다.") }
func Test예외가_나도_편집을_막지_않는다(t *testing.T) {
	t.Setenv(judge.Guard, "")
	for _, name := range []string{"emdash", "report", "judge"} {
		var out bytes.Buffer
		if run([]string{name}, broken{}, &out) != 0 || (name == "judge") != strings.Contains(out.String(), "systemMessage") {
			t.Error(name, out.String())
		}
	}
}

func Test설치_판으로_넘겼을_때만_인자_오류로_끝낸다(t *testing.T) {
	t.Setenv(judge.Guard, "")
	for _, args := range [][]string{{"judge", "--future"}, {"judge", "--rules=x", "--scope"}, {"judge", "--scope=copy", "--rules"}} {
		for _, forward := range []string{"", "1"} {
			t.Setenv(installed.Forwarded, forward)
			var out bytes.Buffer
			got := run(args, strings.NewReader("{}"), &out)
			if forward == "" {
				if got != 0 || !strings.Contains(out.String(), args[len(args)-1]) {
					t.Error(args, got, out.String())
				}
			} else if got != 2 || out.Len() != 0 {
				t.Error(args, got, out.String())
			}
		}
	}
}
