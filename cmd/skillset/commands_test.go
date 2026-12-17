package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
)

func TestLegacyCommandsAndFlagsAreGone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	// If a command is accidentally reintroduced, an extra argument keeps
	// the test from executing it (and potentially reaching the network).
	for _, name := range []string{"plan", "apply", "update"} {
		t.Run(name, func(t *testing.T) {
			if _, err := run(t, name, "unexpected-argument"); err == nil || !strings.Contains(err.Error(), "unknown command") {
				t.Fatalf("%s: %v, want unknown command", name, err)
			}
		})
	}
	for _, flag := range []string{"--catalog", "--url"} {
		for _, cmd := range []string{"init", "install", "upgrade", "doctor", "setup", "uninstall"} {
			t.Run(cmd+"/"+flag, func(t *testing.T) {
				if _, err := run(t, cmd, flag+"=unused"); err == nil || !strings.Contains(err.Error(), "unknown flag: "+flag) {
					t.Fatalf("%s %s: %v, want unknown flag", cmd, flag, err)
				}
			})
		}
	}
}

func TestCommandsOnEmptyHome(t *testing.T) {
	src := t.TempDir()
	writeFile(t, filepath.Join(src, CatalogDir, "sets/base/set.toml"), "name = \"base\"\nversion = \"1.0.0\"\n")
	t.Chdir(t.TempDir())
	for _, tt := range []struct {
		cmd          string
		args         []string
		wantOut      string
		wantErr      string
		wantInitHint bool
	}{
		{cmd: "init", args: []string{src, "--set=base"}, wantOut: "next: skillset install"},
		{cmd: "install", wantErr: "run skillset init first"},
		{cmd: "upgrade", wantErr: "run skillset init first"},
		{cmd: "setup", wantErr: "run skillset init first"},
		{cmd: "doctor", wantOut: "config is missing", wantErr: "doctor reported", wantInitHint: true},
		{cmd: "uninstall", wantOut: "nothing installed", wantInitHint: true},
	} {
		t.Run(tt.cmd, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			out, err := run(t, append([]string{tt.cmd}, tt.args...)...)
			if (tt.wantErr == "" && err != nil) || (tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr))) {
				t.Fatalf("error = %v, want %q; output:\n%s", err, tt.wantErr, out)
			}
			if !strings.Contains(out, tt.wantOut) || (tt.wantInitHint && !strings.Contains(out, "skillset init")) {
				t.Fatalf("unexpected output:\n%s", out)
			}
			if tt.cmd == "init" {
				if !exists(catalog.ConfigPath(home)) || exists(filepath.Join(home, render.LockPath)) {
					t.Fatal("init should write only the config")
				}
				return
			}
			entries, err := os.ReadDir(home)
			if err != nil || len(entries) != 0 {
				t.Fatalf("HOME changed: %v, %v", entries, err)
			}
		})
	}
}

func TestUninstallRejectsInvalidLock(t *testing.T) {
	home := t.TempDir()
	lock := filepath.Join(home, render.LockPath)
	for _, tt := range []struct{ name, body string }{
		{"malformed JSON", "{"},
		{"missing sets", `{"schema":1}`},
		{"invalid schema", `{"sets":{}}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			writeFile(t, lock, tt.body)
			if out, err := run(t, "uninstall", "--home", home); err == nil || !strings.Contains(err.Error(), lock) {
				t.Fatalf("uninstall should report the invalid lock: %v\n%s", err, out)
			}
			if got := readFile(t, lock); got != tt.body {
				t.Fatalf("uninstall changed an invalid lock to %q", got)
			}
		})
	}
}
