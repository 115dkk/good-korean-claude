package judge

import (
	"strings"
	"testing"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

func Test앞뒤_세_줄에서_새_줄만_고른다(t *testing.T) {
	data := hookio.Payload([]byte(`{"old_string":"old","new_string":"a\nb\nold\n\n한\nc\nd\ne\nf"}`))
	if got := strings.Join(addedLines("Edit", data, ""), "/"); got != "b/한/c/d/e" {
		t.Error(got)
	}
}

func Test글자_수로_자른다(t *testing.T) {
	text := strings.Repeat("한", 20000)
	if strings.Contains(prompt("x", text), "truncated") || !strings.HasSuffix(prompt("x", text+"끝"), " (truncated):\n"+text) {
		t.Fail()
	}
}
