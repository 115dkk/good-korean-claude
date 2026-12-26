package hookio

import (
	"encoding/json"
	"errors"
	"io"
	"strconv"
	"strings"
	"unicode"
)

// 글로 바꿀 때는 입력에서 키가 나온 순서를 지킨다.
type Object struct {
	keys   []string
	fields map[string]any
}

func (o Object) Has(key string) bool    { _, ok := o.fields[key]; return ok }
func (o Object) Get(key string) any     { return o.fields[key] }
func (o Object) Text(key string) string { return Text(o.Get(key)) }
func AsObject(v any) Object             { o, _ := v.(Object); return o }
func List(v any) []any                  { a, _ := v.([]any); return a }

func Parse(raw []byte) (any, bool) {
	d := json.NewDecoder(strings.NewReader(Decode(raw)))
	d.UseNumber()
	v, err := value(d)
	if err != nil {
		return nil, false
	}
	_, err = d.Token()
	if !errors.Is(err, io.EOF) {
		return nil, false
	}
	return v, true
}

func value(d *json.Decoder) (any, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		o := Object{fields: make(map[string]any)}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			key := k.(string)
			v, err := value(d)
			if err != nil {
				return nil, err
			}
			if _, ok := o.fields[key]; !ok {
				o.keys = append(o.keys, key)
			}
			o.fields[key] = v
		}
		_, err = d.Token()
		return o, err
	case json.Delim('['):
		var a []any
		for d.More() {
			v, err := value(d)
			if err != nil {
				return nil, err
			}
			a = append(a, v)
		}
		_, err = d.Token()
		return a, err
	}
	return t, nil
}

func Truth(x any) bool {
	switch v := x.(type) {
	case bool:
		return v
	case string:
		return v != ""
	case json.Number:
		f, _ := v.Float64()
		return f != 0
	case Object:
		return len(v.keys) > 0
	case []any:
		return len(v) > 0
	}
	return x != nil
}

func Text(v any) string {
	if !Truth(v) {
		return ""
	}
	return Str(v)
}

func Str(x any) string {
	switch v := x.(type) {
	case string:
		return v
	case bool:
		if v {
			return "True"
		}
		return "False"
	case json.Number:
		if !strings.ContainsAny(string(v), ".Ee") {
			if v == "-0" {
				return "0"
			}
			return string(v)
		}
		f, err := v.Float64()
		if err != nil {
			if f < 0 {
				return "-inf"
			}
			return "inf"
		}
		a := f
		if a < 0 {
			a = -a
		}
		if a >= 1e16 || a != 0 && a < 1e-4 {
			return strconv.FormatFloat(f, 'e', -1, 64)
		}
		s := strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			s += ".0"
		}
		return s
	case Object:
		var pairs []string
		for _, k := range v.keys {
			pairs = append(pairs, repr(k)+": "+repr(v.Get(k)))
		}
		return "{" + strings.Join(pairs, ", ") + "}"
	case []any:
		var items []string
		for _, item := range v {
			items = append(items, repr(item))
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	return "None"
}

func repr(x any) string {
	s, ok := x.(string)
	if !ok {
		return Str(x)
	}
	q := '\''
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = '"'
	}
	var b strings.Builder
	b.WriteRune(q)
	for _, r := range s {
		switch r {
		case q, '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		default:
			if unicode.IsPrint(r) {
				b.WriteRune(r)
				continue
			}
			prefix, width := `\x`, 2
			if r > 65535 {
				prefix, width = `\U`, 8
			} else if r > 255 {
				prefix, width = `\u`, 4
			}
			hex := strconv.FormatInt(int64(r), 16)
			b.WriteString(prefix + strings.Repeat("0", width-len(hex)) + hex)
		}
	}
	b.WriteRune(q)
	return b.String()
}

type Answer map[string]any

func Deny(reason string) Answer {
	return Answer{"hookSpecificOutput": Answer{"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": reason}}
}
func Message(text string) Answer { return Answer{"systemMessage": text} }
func Emit(w io.Writer, answer Answer) {
	if answer != nil {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(answer)
	}
}

func Read(r io.Reader) []byte {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil
	}
	return raw
}
func (o Object) Valid() bool    { return o.fields != nil }
func Payload(raw []byte) Object { v, _ := Parse(raw); return AsObject(v) }
