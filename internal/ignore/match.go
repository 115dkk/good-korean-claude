package ignore

import (
	"slices"
	"strings"
	"unicode"
)

const (
	star = -1 - iota
	tree
	dirs
	one
	bracket
)

type (
	span  struct{ lo, hi rune }
	token struct {
		kind    rune
		exclude bool
		ranges  []span
	}
)

var classes = map[string]string{
	"alnum": "AZaz09", "alpha": "AZaz", "blank": "\t\t  ", "cntrl": "\x00\x1f\x7f\x7f", "digit": "09", "graph": "!~", "lower": "az", "print": " ~", "punct": "!/:@[`{~", "space": "\t\r  ", "upper": "AZ", "xdigit": "09AFaf",
}

func group(p []rune) (token, int) {
	t := token{kind: bracket}
	i := 0
	if i < len(p) && (p[i] == '!' || p[i] == '^') {
		t.exclude = true
		i++
	}
	first := i
	prev := rune(-1)
	for i < len(p) {
		ch := p[i]
		i++
		switch {
		case ch == ']' && i > first+1:
			return t, i
		case ch == '\\':
			if i == len(p) {
				return token{}, 0
			}
			ch = p[i]
			i++
		case ch == '-' && prev >= 0 && i < len(p) && p[i] != ']':
			if p[i] == '\\' {
				i++
				if i == len(p) {
					return token{}, 0
				}
			}
			if prev <= p[i] {
				t.ranges = append(t.ranges, span{prev, p[i]})
			}
			i++
			prev = -1
			continue
		case ch == '[' && i < len(p) && p[i] == ':':
			end := i + 1
			for end < len(p) && p[end] != ']' {
				end++
			}
			if end == len(p) {
				return token{}, 0
			}
			if end > i+1 && p[end-1] == ':' {
				pairs, ok := classes[string(p[i+1:end-1])]
				if !ok {
					return token{}, 0
				}
				for j := 0; j < len(pairs); j += 2 {
					t.ranges = append(t.ranges, span{rune(pairs[j]), rune(pairs[j+1])})
				}
				i = end + 1
				prev = -1
				continue
			}
		}
		t.ranges = append(t.ranges, span{ch, ch})
		prev = ch
	}
	return token{}, 0
}

func compile(s string, base bool) []token {
	p := []rune(s)
	var out []token
	// 경로 패턴은 첫 와일드카드부터 다시 시작하므로 b**/c도 bc에 맞는다.
	if !base {
		for len(p) > 0 && !strings.ContainsRune(`*?[\`, p[0]) {
			out = append(out, token{kind: p[0]})
			p = p[1:]
		}
	}
	for i := 0; i < len(p); {
		start := i
		t := token{kind: p[i]}
		i++
		switch t.kind {
		case '\\':
			if i == len(p) {
				return nil
			}
			t.kind = p[i]
			i++
		case '?':
			t.kind = one
		case '[':
			g, n := group(p[i:])
			if n == 0 {
				return nil
			}
			t = g
			i += n
		case '*':
			for i < len(p) && p[i] == '*' {
				i++
			}
			t.kind = star
			if i-start > 1 && (start == 0 || p[start-1] == '/') {
				if i == len(p) {
					t.kind = tree
				} else if p[i] == '/' {
					t.kind = dirs
					i++
				}
			}
		}
		out = append(out, t)
	}
	return out
}

func (t token) contains(r rune) bool {
	if t.kind != bracket {
		return t.kind == r
	}
	for _, s := range t.ranges {
		if s.lo <= r && r <= s.hi {
			return true
		}
	}
	return false
}

func (t token) accepts(r rune, fold bool) bool {
	if r == '/' {
		return t.kind == '/'
	}
	if t.kind == one {
		return true
	}
	hit := t.contains(r)
	if fold && !hit {
		for c := unicode.SimpleFold(r); c != r; c = unicode.SimpleFold(c) {
			if t.contains(c) {
				hit = true
				break
			}
		}
		if !hit && strings.ContainsRune("iIİı", r) {
			hit = strings.ContainsFunc("iIİı", t.contains)
		}
	}
	return hit != t.exclude
}

// 뒤에서부터 패턴을 한 조각씩 붙인다. ok[j]는 경로의 j번째 글자부터 끝까지 맞는다는 뜻이다.
func match(tokens []token, path string, fold bool) bool {
	if tokens == nil {
		return false
	}
	p := []rune(path)
	n := len(p)
	ok := make([]bool, n+1)
	ok[n] = true
	for _, t := range slices.Backward(tokens) {
		switch t.kind {
		case star, tree:
			for j := n - 1; j >= 0; j-- {
				ok[j] = ok[j] || ok[j+1] && (t.kind == tree || p[j] != '/')
			}
		case dirs:
			// **/는 비어 있거나, 다음 조각이 맞는 위치 바로 앞의 /까지다.
			found := false
			for j := n - 1; j >= 0; j-- {
				found = found || p[j] == '/' && ok[j+1]
				ok[j] = ok[j] || found
			}
		default:
			for j, r := range p {
				ok[j] = ok[j+1] && t.accepts(r, fold)
			}
			ok[n] = false
		}
	}
	return ok[0]
}
