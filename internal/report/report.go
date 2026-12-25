package report

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

const maxBlocks = 3

func counterPath(id string) string {
	root := os.Getenv("CLAUDE_PLUGIN_DATA")
	if root == "" {
		// 옛 훅의 임시 폴더 이름은 모듈 경로의 마지막 부분이다.
		module, _, _ := strings.Cut(reflect.TypeFor[counts]().PkgPath(), "/internal/")
		root = filepath.Join(os.TempDir(), filepath.Base(module))
	}
	if id == "" {
		id = "default"
	}
	safe := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r == '-' || r == '_' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, id)
	return filepath.Join(root, "report-guard", safe+".count")
}
func save(path string, n int) bool {
	return os.MkdirAll(filepath.Dir(path), 0777) == nil && os.WriteFile(path, []byte(strconv.Itoa(n)), 0666) == nil
}
func limit(path string, answer hookio.Answer, pass string) hookio.Answer {
	if answer == nil {
		save(path, 0)
		return nil
	}
	raw, _ := os.ReadFile(path)
	n, err := strconv.Atoi(hookio.Strip(string(raw)))
	if err != nil {
		n = 0
	}
	if n >= maxBlocks {
		if save(path, 0) {
			return hookio.Message(pass)
		}
		return nil
	}
	if !save(path, n+1) {
		return nil
	}
	return answer
}

// 문자열과 객체를 순회하면 문자열만 나오므로 그 안에는 검사할 항목이 없다.
func iterable(v any) bool {
	switch v.(type) {
	case string, hookio.Object, []any:
		return true
	}
	return !hookio.Truth(v)
}

func transcript(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	rows := strings.Split(hookio.Newlines(hookio.Decode(raw)), "\n")
	for i := len(rows) - 1; i >= 0; i-- {
		v, ok := hookio.Parse([]byte(rows[i]))
		if !ok {
			continue
		}
		row := hookio.AsObject(v)
		if !row.Valid() {
			return ""
		}
		msg := hookio.AsObject(row.Get("message"))
		content := msg.Get("content")
		user := row.Get("type") == "user" && !hookio.Truth(row.Get("isMeta"))
		if user {
			if _, ok := content.(string); ok {
				return ""
			}
		} else if row.Get("type") != "assistant" {
			continue
		}
		if !msg.Valid() && hookio.Truth(row.Get("message")) || !iterable(content) {
			return ""
		}
		var parts []string
		for _, block := range hookio.List(content) {
			b := hookio.AsObject(block)
			if b.Get("type") == "text" {
				if user {
					return ""
				}
				text, ok := b.Get("text").(string)
				if !ok && b.Has("text") {
					return ""
				}
				parts = append(parts, text)
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n")
		}
	}
	return ""
}
func questions(data hookio.Object) (hookio.Answer, bool) {
	if !iterable(data.Get("questions")) {
		return nil, false
	}
	var bad []string
	for i, v := range hookio.List(data.Get("questions")) {
		q, ok := v.(hookio.Object)
		if !ok {
			continue
		}
		if !iterable(q.Get("options")) {
			return nil, false
		}
		header := q.Text("header")
		var parts []string
		add := func(s string) {
			if s != "" {
				parts = append(parts, s)
			}
		}
		add(header)
		add(q.Text("question"))
		for _, v := range hookio.List(q.Get("options")) {
			opt := hookio.AsObject(v)
			add(opt.Text("label"))
			add(opt.Text("description"))
		}
		problems := judge(strings.Join(parts, "\n")).problems()
		if len(problems) > 0 {
			if header != "" {
				header = "(" + header + ")"
			}
			bad = append(bad, "질문 "+strconv.Itoa(i+1)+header+":")
			bad = append(bad, problems...)
		}
	}
	if len(bad) == 0 {
		return nil, true
	}
	return hookio.Deny("[질문 검사] 방금 만든 질문이 사용자에게 보이는 본문 검사에 걸려 질문을 보내지 않았습니다.\n" +
		strings.Join(bad, "\n") + "\n질문마다 제목, 본문, 선택지 이름과 설명을 모아 검사합니다. 인라인 코드, URL, 경로는 검사에서 빠집니다.\n" +
		"질문을 고쳐 쓴 뒤 다시 물으세요. 사과나 이 검사에 대한 언급은 넣지 마세요."), true
}
func Check(data hookio.Object) hookio.Answer {
	if !data.Valid() {
		return nil
	}
	id := data.Text("session_id")
	path, ask := counterPath(id), counterPath(id+"-ask")
	if data.Get("hook_event_name") == "PreToolUse" {
		if data.Get("tool_name") != "AskUserQuestion" {
			return nil
		}
		input := hookio.AsObject(data.Get("tool_input"))
		if !input.Valid() && hookio.Truth(data.Get("tool_input")) {
			return nil
		}
		answer, ok := questions(input)
		if !ok {
			return nil
		}
		return limit(ask, answer, "질문 검사: "+strconv.Itoa(maxBlocks)+"번 다시 써도 기준을 넘지 못해 이번 질문은 보냈습니다.")
	}
	if !hookio.Truth(data.Get("stop_hook_active")) && (!save(path, 0) || !save(ask, 0)) {
		return nil
	}
	text := data.Text("last_assistant_message")
	if data.Get("last_assistant_message") == nil {
		text = transcript(data.Text("transcript_path"))
	}
	if hookio.Strip(text) == "" {
		return nil
	}
	problems := judge(text).problems()
	if len(problems) == 0 {
		save(path, 0)
		return nil
	}
	reason := "[보고 검사] 방금 최종 답변이 사용자에게 보이는 본문 검사에 걸렸습니다.\n" + strings.Join(problems, "\n") +
		"\n코드블록, 인라인 코드, URL, 경로, 마크다운 링크, 인용(>) 줄은 검사에서 빠집니다. 영어 원문을 꼭 보여야 하면 인용이나 코드블록에 넣으세요.\n" +
		"고친 답변 전체를 다시 쓰세요. 사과나 이 검사에 대한 언급 없이 본문만 쓰세요."
	return limit(path, hookio.Answer{"decision": "block", "reason": reason}, "보고 검사: "+strconv.Itoa(maxBlocks)+"번 다시 써도 기준을 넘지 못해 이번 답변은 통과시켰습니다.")
}
