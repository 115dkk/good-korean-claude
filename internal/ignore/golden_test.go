package ignore

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func Test파이썬과_같은_파일이_걸린다(t *testing.T) {
	f, err := os.Open("../../testdata/patterns.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	d := json.NewDecoder(f)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".git"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 1; ; i++ {
		var c struct {
			Name, Path, Rule string
			Answer           bool
		}
		if err := d.Decode(&c); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, c.Name), []byte(c.Rule), 0o600); err != nil {
			t.Fatal(err)
		}
		if Listed(c.Path, root, c.Name) != c.Answer {
			t.Errorf("%d: %q %q", i, c.Rule, c.Path)
		}
	}
}
