package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func Test파이썬과_답과_횟수가_같다(t *testing.T) {
	for _, name := range []string{"emdash", "report"} {
		f, err := os.Open("../../testdata/" + name + ".jsonl")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		d := json.NewDecoder(f)
		for i := 1; ; i++ {
			var c struct {
				Input              string
				Files, Counts, Env map[string]string
				Answer             any
			}
			if err := d.Decode(&c); err == io.EOF {
				break
			} else if err != nil {
				t.Fatal(err)
			}
			t.Run(name+"/"+strconv.Itoa(i), func(t *testing.T) {
				root := t.TempDir()
				t.Chdir(root)
				t.Setenv("CLAUDE_PLUGIN_DATA", root)
				for key, v := range c.Env {
					t.Setenv(key, v)
				}
				for path, text := range c.Files {
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				var out bytes.Buffer
				if code := run([]string{name}, strings.NewReader(c.Input), &out); code != 0 {
					t.Fatal(code)
				}
				var got any
				if out.Len() > 0 {
					if err := json.Unmarshal(out.Bytes(), &got); err != nil || got == nil {
						t.Fatal(out.String())
					}
				}
				if !reflect.DeepEqual(got, c.Answer) {
					t.Errorf("%v != %v", got, c.Answer)
				}
				if name == "report" {
					counts := map[string]string{}
					paths, _ := filepath.Glob("report-guard/*.count")
					for _, p := range paths {
						b, err := os.ReadFile(p)
						if err != nil {
							t.Fatal(err)
						}
						counts[filepath.Base(p)] = string(b)
					}
					if !reflect.DeepEqual(counts, c.Counts) {
						t.Errorf("%v != %v", counts, c.Counts)
					}
				}
			})
		}
	}
}
