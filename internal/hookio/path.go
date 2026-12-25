package hookio

import (
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
)

func NormCase(path string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(filepath.FromSlash(path))
	}
	return path
}

func ExpandUser(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	i := 1
	for i < len(path) && !os.IsPathSeparator(path[i]) {
		i++
	}
	name := path[1:i]
	home, _ := os.UserHomeDir()
	if runtime.GOOS == "windows" {
		if home == "" {
			home = os.Getenv("HOMEDRIVE") + os.Getenv("HOMEPATH")
		}
		if name != "" && name != os.Getenv("USERNAME") {
			if filepath.Base(home) != os.Getenv("USERNAME") {
				return path
			}
			home = filepath.Join(filepath.Dir(home), name)
		}
	} else if name != "" {
		u, err := user.Lookup(name)
		if err != nil {
			return path
		}
		home = u.HomeDir
	} else if home == "" {
		if u, err := user.Current(); err == nil {
			home = u.HomeDir
		}
	}
	if home == "" {
		return path
	}
	if i == len(path) {
		return home
	}
	return strings.TrimRight(home, string(os.PathSeparator)) + path[i:]
}
