package hookio

import (
	"bytes"
	"reflect"
	"testing"
)

func Test파이썬처럼_글로_바꾼다(t *testing.T) {
	for input, want := range map[string]string{
		`{"z":0,"a":null,"x":[false,true,"한'글","\u001c"]}`: `{'z': 0, 'a': None, 'x': [False, True, "한'글", '\x1c']}`,
		`[0.0,1e-6,1e15,-0,1000000000000000001]`:           `[0.0, 1e-06, 1000000000000000.0, 0, 1000000000000000001]`,
		`[]`:                                               "", `false`: "", `null`: "", `{}`: "", `0`: "", `"abc"`: "abc",
	} {
		v, ok := Parse([]byte(input))
		if !ok || Text(v) != want {
			t.Errorf("%s: %q", input, Text(v))
		}
	}
	for _, s := range []string{"", "{", `{"a":1} 0`, `[]`, `null`, `{"a":2,}`} {
		if Payload([]byte(s)).fields != nil {
			t.Error(s)
		}
	}
	var b bytes.Buffer
	Emit(&b, Message("<>&"))
	if b.String() != "{\"systemMessage\":\"<>&\"}\n" {
		t.Error(b.String())
	}
}

func Test잘린_글자와_줄바꿈을_가린다(t *testing.T) {
	if got := Decode([]byte("한\xe1\x80\xff\xff\xf1\x80")); got != "한����" {
		t.Error(got)
	}
	if got := Lines("a\r\nb\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029z\n"); !reflect.DeepEqual(got, []string{"a", "b", "", "", "", "", "", "", "", "", "z"}) {
		t.Errorf("%q", got)
	}
	if Strip("\x1f\u3000글\u0085") != "글" {
		t.Fail()
	}
}
