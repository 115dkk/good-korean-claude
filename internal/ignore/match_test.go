package ignore

import "testing"

func Test폴더와_글자_범위를_가린다(t *testing.T) {
	for _, c := range []struct {
		rule, path string
		fold, want bool
	}{
		{"b**/c", "bc", false, true},
		{"a/**/c", "a/x/y/c", false, true},
		{"a/*/c", "a/c", false, false},
		{"a/\n!a/c", "a/c", false, true},
		{"a/*\n!a/c", "a/c", false, false},
		{"[[:alpha:]]?", "İ한", true, true},
		{"[!i]", "ı", true, false},
		{"[!i]", "ı", false, true},
		{"[a-z]", "K", true, true},
		{"[!/]", "/", false, false},
		{"[[:bogus:]]", "b", false, false},
	} {
		if listed(c.path, parse(c.rule), false, c.fold) != c.want {
			t.Errorf("%q: %q", c.rule, c.path)
		}
	}
}
