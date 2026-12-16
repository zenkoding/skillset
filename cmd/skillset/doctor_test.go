package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/render"
)

func TestDoctorExitContract(t *testing.T) {
	t.Chdir(t.TempDir())
	home := t.TempDir()
	out, err := run(t, "doctor", "--home", home)
	status, ok := errors.AsType[silentError](err)
	if !ok || !strings.Contains(status.Error(), "finding") || !strings.Contains(out, "skillset init") {
		t.Fatalf("doctor = %q, %T %v", out, err, err)
	}
	home = setupHome(t, false)
	if err := render.WriteLock(home, render.Lock{Sets: map[string]render.SetLock{"dev": {}}}); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "doctor", "--home", home)
	if err != nil || !strings.Contains(out, "no issues") {
		t.Fatalf("doctor = %q, %v", out, err)
	}
}

func TestDoctorOnlyChecksGitRootForSetup(t *testing.T) {
	isolateGit(t)
	home, dir := setupHome(t, false), t.TempDir()
	if err := render.WriteLock(home, render.Lock{Sets: map[string]render.SetLock{"dev": {}}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "AGENTS.md")
	writeFile(t, path, wantSetupBlock)
	t.Chdir(dir)
	args := []string{"doctor", "--home", home}
	if out, err := run(t, args...); err != nil || !strings.Contains(out, "no issues") {
		t.Fatalf("doctor outside git = %q, %v", out, err)
	}

	gitRun(t, dir, "init")
	sub := filepath.Join(dir, "sub")
	writeFile(t, filepath.Join(sub, "AGENTS.md"), wantSetupBlock)
	t.Chdir(sub)
	if out, err := run(t, args...); err == nil || !strings.Contains(out, "leftover first-time setup block") || !strings.Contains(out, path) || strings.Contains(out, sub) {
		t.Fatalf("doctor in git subdir = %q, %v; want finding at git root", out, err)
	}

	writeFile(t, path, inlineSetupMarker+"\n")
	if out, err := run(t, args...); err != nil || !strings.Contains(out, "no issues") {
		t.Fatalf("doctor with only an inline root marker = %q, %v", out, err)
	}
}
