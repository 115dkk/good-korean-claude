package emdash

import (
	"os"
	"strings"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

func Check(data hookio.Object) hookio.Answer {
	var field string
	switch data.Get("tool_name") {
	case "Write":
		field = "content"
	case "Edit":
		field = "new_string"
	default:
		return nil
	}
	input := hookio.AsObject(data.Get("tool_input"))
	path := input.Text("file_path")
	if !hookio.Markdown(path) {
		return nil
	}
	text := input.Text(field)
	if !strings.Contains(text, "\u2014") {
		return nil
	}
	if !hookio.HasHangul(text) {
		old, err := os.ReadFile(path)
		if err != nil || !hookio.HasHangul(hookio.Decode(old)) {
			return nil
		}
	}
	return hookio.Deny("한국어 마크다운에 em-dash(U+2014)가 들어 있습니다. 한국어에는 " +
		"em-dash 용법이 없습니다. 삽입절은 괄호로 처리하거나 " +
		"문장을 나눈 뒤 다시 쓰십시오. 대상 파일: " + path)
}
