package report

import (
	"strings"
	"testing"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

func Test경로_앞_글자를_남긴다(t *testing.T) {
	for _, before := range []string{"", "(", " ", "\t", "\v", "\n", "\x1f", "\u0085", "\u3000", "한", "!", ","} {
		for _, path := range []string{"/bin/a", "../dir/b", "a/b/", `C:\bin\a`, `..\dir\b`, `a\b\`} {
			want := before + path
			if before == "" || before == "(" || hookio.Strip(before) == "" {
				want = before + " "
			}
			if got := prose(before + path); got != want {
				t.Errorf("%q: %q != %q", before+path, got, want)
			}
		}
	}
	if got := prose("a/b (c/d\u3000e/f g\\h (i\\j"); got != "  ( \u3000    ( " {
		t.Errorf("%q", got)
	}
}

func Test단어_경계와_반올림을_가린다(t *testing.T) {
	if got := judge("한https://abc\u2014 한www.x ᄀ FİLE://a"); got != (counts{1, 0, 3}) {
		t.Error(got)
	}
	if !strings.Contains(counts{0, 33, 7}.problems()[0], "82%") {
		t.Fail()
	}
}
