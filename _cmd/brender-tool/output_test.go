package main

import (
	"path/filepath"
	"testing"
)

func TestResolveOutput(t *testing.T) {
	cwd := t.TempDir()
	t.Chdir(cwd)
	sep := string(filepath.Separator)
	abs := filepath.Join(cwd, "abs")

	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"blend relative", "//out/", "//out/"},
		{"absolute", abs, abs},
		{"absolute dir", abs + "/", abs + "/"},
		{"relative", "out", filepath.Join(cwd, "out")},
		{"relative dir", "out/", filepath.Join(cwd, "out") + sep},
		{"nested dir", "./a/b/", filepath.Join(cwd, "a", "b") + sep},
		{"parent dir", "../out/", filepath.Join(filepath.Dir(cwd), "out") + sep},
		{"current", ".", cwd + sep},
		{"parent", "..", filepath.Dir(cwd) + sep},
	}
	for _, tt := range tests {
		got, err := resolveOutput(tt.in)
		if err != nil {
			t.Errorf("%s: resolveOutput(%q) error: %v", tt.name, tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("%s: resolveOutput(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}
