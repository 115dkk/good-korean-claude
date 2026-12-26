package hookio

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// 잘린 UTF-8 글자는 유효한 접두부까지 한 글자로 바꾼다.
func Decode(raw []byte) string {
	if utf8.Valid(raw) {
		return string(raw)
	}
	var out strings.Builder
	for len(raw) > 0 {
		r, n := utf8.DecodeRune(raw)
		if n == 1 && r == utf8.RuneError {
			for n < len(raw) && !utf8.FullRune(raw[:n+1]) {
				n++
			}
		}
		out.WriteRune(r)
		raw = raw[n:]
	}
	return out.String()
}
func Space(r rune) bool     { return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f }
func Strip(s string) string { return strings.TrimFunc(s, Space) }
func Newlines(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func Lines(s string) []string {
	var lines []string
	start := 0
	for i, r := range s {
		switch r {
		case '\n', '\r', '\v', '\f', '\x1c', '\x1d', '\x1e', '\x85', '\u2028', '\u2029':
			if i < start {
				continue
			}
			lines = append(lines, s[start:i])
			start = i + utf8.RuneLen(r)
			if r == '\r' && start < len(s) && s[start] == '\n' {
				start++
			}
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
func Hangul(r rune) bool      { return r >= '가' && r <= '힣' || r >= 'ㄱ' && r <= 'ㆎ' }
func HasHangul(s string) bool { return strings.IndexFunc(s, Hangul) >= 0 }
func Markdown(path string) bool {
	s := strings.ToLower(path)
	return strings.HasSuffix(s, ".md") || strings.HasSuffix(s, ".markdown") || strings.HasSuffix(s, ".mdx")
}
