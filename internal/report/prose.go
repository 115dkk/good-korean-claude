package report

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/115dkk/good-korean-claude/internal/hookio"
)

func fence(line string) string {
	s := strings.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || len(s) < 3 || s[0] != '`' && s[0] != '~' {
		return ""
	}
	i := 1
	for i < len(s) && s[i] == s[0] {
		i++
	}
	if i < 3 {
		return ""
	}
	return s[:i]
}

func dropFences(text string) string {
	lines := strings.Split(hookio.Newlines(text), "\n")
	out := lines[:0]
	open := ""
	for _, line := range lines {
		mark := fence(line)
		if open == "" {
			if mark == "" {
				out = append(out, line)
			} else {
				open = mark
			}
		} else if strings.HasPrefix(mark, open) && hookio.Strip(line) == mark {
			open = ""
		}
	}
	return strings.Join(out, "\n")
}

const (
	space    = `\s\v\x1c-\x1f\x{85}\p{Z}`
	boundary = `(^|[^\p{L}\p{N}_])`
	scheme   = `(?i:https?|ftp|f[iİı]le|computer)`
	prefix   = `(^|[` + space + `(])`
	segment  = `[A-Za-z0-9_.@-]`
)

type substitution struct {
	pattern     *regexp.Regexp
	replacement string
}

var filters = sync.OnceValue(func() []substitution {
	re := regexp.MustCompile
	// 경로 끝에는 공백이나 여는 괄호가 올 수 없다. 앞 글자를 함께 잡아 돌려놓아도 다음 경로와 겹치지 않는다.
	return []substitution{
		{re("``[^\\n]*?``|`[^`\\n]*`"), " "},
		{re(`!?\[[^\]\n]*\]\([^)\n]*\)`), " "},
		{re(`<` + scheme + `:[^>` + space + `]*>`), " "},
		{re(boundary + scheme + `://[^` + space + `]+`), "${1} "},
		{re(boundary + `(?i:www)\.[^` + space + `]+`), "${1} "},
		{re(`[A-Za-z0-9_.+-]+@[A-Za-z0-9_-]+\.[A-Za-z0-9_.-]+`), " "},
		{re(`</?[A-Za-z][^>\n]*>`), " "},
		{re(prefix + `(?:~|\.{1,2})?/?(?:` + segment + `+/)+` + segment + `*`), "${1} "},
		{re(prefix + `(?:[A-Za-z]:|~|\.{1,2})?\\?(?:` + segment + `+\\)+` + segment + `*`), "${1} "},
	}
})

func prose(text string) string {
	s := dropFences(text)
	for _, f := range filters() {
		s = f.pattern.ReplaceAllString(s, f.replacement)
	}
	return s
}

type counts struct{ Dashes, En, Ko int }

func quoted(line string) bool {
	n := 0
	for _, r := range line {
		if !hookio.Space(r) {
			return r == '>'
		}
		n++
		if n > 3 {
			return false
		}
	}
	return false
}

func judge(text string) counts {
	var c counts
	for line := range strings.SplitSeq(prose(text), "\n") {
		if quoted(line) {
			continue
		}
		for _, word := range strings.FieldsFunc(line, hookio.Space) {
			ko, en := false, false
			for _, r := range word {
				switch {
				case r == '\u2014' || r == '\u2015':
					c.Dashes++
				case hookio.Hangul(r) || r >= 0x1100 && r <= 0x11ff:
					ko = true
				case 'A' <= r && r <= 'Z' || 'a' <= r && r <= 'z':
					en = true
				}
			}
			if ko {
				c.Ko++
			} else if en {
				c.En++
			}
		}
	}
	return c
}

func (c counts) problems() []string {
	var lines []string
	num := strconv.Itoa
	if c.Dashes > 0 {
		lines = append(lines, "- em-dash(U+2014) 또는 줄표(U+2015)가 "+num(c.Dashes)+"개 있습니다. 쉼표, 마침표, 괄호, 콜론으로 바꾸거나 문장을 나누세요.")
	}
	if c.En > 0 {
		ratio := float64(c.En) / float64(c.En+c.Ko)
		if ratio >= 0.8 {
			lines = append(lines, "- 영어 비율이 "+num(int(math.RoundToEven(ratio*100)))+"%입니다(영어 단어 "+num(c.En)+"개, 한국어 단어 "+num(c.Ko)+"개, 기준 80%). 본문을 한국어로 쓰세요.")
		}
	}
	return lines
}
