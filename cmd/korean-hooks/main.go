package main

import (
	"fmt"
	"io"
	"os"

	"github.com/115dkk/good-korean-claude/internal/emdash"
	"github.com/115dkk/good-korean-claude/internal/hookio"
	"github.com/115dkk/good-korean-claude/internal/installed"
	"github.com/115dkk/good-korean-claude/internal/judge"
	"github.com/115dkk/good-korean-claude/internal/report"
)

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout)) }

func run(args []string, in io.Reader, out io.Writer) (code int) {
	if len(args) == 0 {
		return 0
	}
	defer func() {
		if problem := recover(); problem != nil {
			code = 0
			if args[0] == "judge" {
				hookio.Emit(out, judge.Panic(args[1:], fmt.Sprint(problem)))
			}
		}
	}()
	if args[0] == "judge" && os.Getenv(judge.Guard) != "" {
		return 0
	}
	raw := hookio.Read(in)
	if status, ok := installed.Forward(args, raw); ok {
		return status
	}
	payload := hookio.Payload(raw)
	var answer hookio.Answer
	switch args[0] {
	case "emdash":
		answer = emdash.Check(payload)
	case "report":
		answer = report.Check(payload)
	case "judge":
		answer, code = judge.Check(args[1:], payload)
	}
	hookio.Emit(out, answer)
	return code
}
