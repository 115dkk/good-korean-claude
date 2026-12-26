package judge

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/115dkk/good-korean-claude/internal/hookio"
	"github.com/115dkk/good-korean-claude/internal/ignore"
	"github.com/115dkk/good-korean-claude/internal/installed"
)

const (
	Guard        = "KOREAN_JUDGE_ACTIVE"
	defaultLabel = "규칙 판정"
	timeout      = 150 * time.Second
)

type options struct{ rules, section, scope, label, gameRules, gameLabel, model, effort string }

func parse(args []string) (options, string) {
	o := options{label: defaultLabel, model: "claude-sonnet-5-6", effort: "medium"}
	fields := map[string]*string{"--rules": &o.rules, "--section": &o.section, "--scope": &o.scope, "--label": &o.label, "--game-rules": &o.gameRules, "--game-label": &o.gameLabel, "--model": &o.model, "--effort": &o.effort}
	hasRules := false
	for i := 0; i < len(args); i++ {
		name, v, equals := strings.Cut(args[i], "=")
		field, ok := fields[name]
		if !ok {
			return o, name
		}
		if !equals {
			i++
			if i >= len(args) || strings.HasPrefix(args[i], "--") {
				return o, name
			}
			v = args[i]
		}
		if name == "--rules" {
			hasRules = true
		}
		if name == "--scope" && v != "copy" && v != "korean" {
			return o, name
		}
		*field = v
	}
	if !hasRules {
		return o, "--rules"
	}
	if o.scope == "" {
		return o, "--scope"
	}
	return o, ""
}

func failure(label, why string) hookio.Answer {
	return hookio.Message(label + "을 하지 못해 이 편집은 판정 없이 통과했습니다. 사유: " + why)
}

func Panic(args []string, why string) hookio.Answer {
	o, _ := parse(args)
	return failure(o.label, why)
}

func Check(args []string, data hookio.Object) (hookio.Answer, int) { return check(args, data, timeout) }

func check(args []string, data hookio.Object, limit time.Duration) (hookio.Answer, int) {
	if os.Getenv(Guard) != "" {
		return nil, 0
	}
	o, bad := parse(args)
	if bad != "" {
		if os.Getenv(installed.Forwarded) != "" {
			return nil, 2
		}
		return failure(o.label, "인자를 확인하십시오: "+bad), 0
	}
	tool, _ := data.Get("tool_name").(string)
	if tool != "Write" && tool != "Edit" && tool != "MultiEdit" {
		return nil, 0
	}
	input := hookio.AsObject(data.Get("tool_input"))
	path := input.Text("file_path")
	cwd, _ := data.Get("cwd").(string)
	if path == "" || skipped(path, o.scope) || ignore.Listed(path, cwd, ".hookignore") {
		return nil, 0
	}
	lines := addedLines(tool, input, path)
	if len(lines) == 0 {
		return nil, 0
	}
	rules := loadRules(o.rules, o.section)
	if rules == "" {
		return hookio.Message(o.label + ": 규칙 원문(" + o.rules + ")을 읽지 못해 판정 없이 통과했습니다."), 0
	}
	scope := koreanScope
	if o.scope == "copy" {
		scope = copyScope
	}
	if o.gameRules != "" && ignore.Listed(path, cwd, ".hookgame") {
		if game := loadRules(o.gameRules, ""); game != "" {
			rules += "\n\n" + game
			scope += gameScope
			if o.gameLabel != "" {
				o.label = o.gameLabel
			}
		}
	}
	system := strings.ReplaceAll(instructions, "{scope}", scope)
	system = strings.ReplaceAll(system, "{context}", strconv.Itoa(contextLines))
	system = strings.ReplaceAll(system, "{label}", o.label)
	system = strings.ReplaceAll(system, "{rules}", rules)
	added := strings.Join(lines, "\n")
	verdict, why := invoke(o, path, added, system, limit)
	if why != "" {
		return failure(o.label, why), 0
	}
	return decision(o, path, added, verdict), 0
}

func decision(o options, path, added string, verdict hookio.Object) hookio.Answer {
	if verdict.Get("verdict") != "deny" {
		return nil
	}
	lines := []string{"Deny: 이 규칙에 걸리는 표현입니다. (" + o.label + ", " + o.model + ", effort " + o.effort + ")"}
	for _, v := range hookio.List(verdict.Get("findings")) {
		item := hookio.AsObject(v)
		quote := hookio.Strip(item.Text("quote"))
		if quote != "" && strings.Contains(added, quote) {
			lines = append(lines, "- '"+quote+"': "+hookio.Strip(item.Text("rule"))+" → "+hookio.Strip(item.Text("fix")))
		}
	}
	if len(lines) == 1 {
		return nil
	}
	lines = append(lines, "고쳐 쓴 뒤 다시 편집하십시오. 대상 파일: "+path)
	return hookio.Deny(strings.Join(lines, "\n"))
}
