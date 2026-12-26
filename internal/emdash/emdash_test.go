package emdash

import (
	"testing"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

func Test편집할_때는_새_글만_본다(t *testing.T) {
	for _, tool := range []string{"Edit", "Write", "MultiEdit"} {
		data := hookio.Payload([]byte(`{"tool_name":"` + tool + `","tool_input":{"file_path":"x.MDX","content":"글\u2014","old_string":"글\u2014","new_string":"글"}}`))
		if (Check(data) != nil) != (tool == "Write") {
			t.Error(tool)
		}
	}
}
