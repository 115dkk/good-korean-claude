//go:build unix

package judge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func Test시간이_지나면_자식까지_끝낸다(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	// 자식이 살아 있으면 표준 출력이 닫히지 않아 Wait가 돌아오지 않는다.
	script := "#!/bin/sh\nsleep 5 &\nprintf '%s' $! > child\nwait\n"
	if err := os.WriteFile(filepath.Join(root, "claude"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, why := invoke(options{}, "a", "한글", "", 500*time.Millisecond)
	if !strings.HasPrefix(why, timedOut) || time.Since(start) > 3*time.Second {
		t.Fatal(why, time.Since(start))
	}
	if _, err := os.Stat(filepath.Join(root, "child")); err != nil {
		t.Fatal(err)
	}
}
