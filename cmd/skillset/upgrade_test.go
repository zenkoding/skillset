package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
)

func TestUpgradeAfterInit(t *testing.T) {
	isolateGit(t)
	repo, home := t.TempDir(), t.TempDir()
	_, _, head := sourceRepo(t, repo)
	if out, err := run(t, "init", "file://"+repo+"@main", "--home", home, "--host", "claude", "--set", "dcg"); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	out, err := run(t, "upgrade", "--home", home, "--auto-apply")
	if err != nil || !strings.Contains(out, "base: (new) → 1.0.0") || !strings.Contains(out, "dcg: (new) → 1.0.0") {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	lock, ok, err := render.ReadLock(home)
	if err != nil || !ok || lock.Sources[filepath.Base(repo)].Commit != head {
		t.Fatalf("lock = %+v, %v, %v", lock, ok, err)
	}
	cfg, _, err := catalog.ReadConfig(home)
	if err != nil || cfg.Sources[0].Ref != "main" {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
}

func TestUpgradeGit(t *testing.T) {
	for _, tt := range []struct {
		name     string
		from     string
		to       string
		tags     []string // tags to add at the new commit
		wantMove bool
		wantNote bool
	}{
		{name: "branch advances", from: "main", to: "main", wantMove: true},
		{name: "stable tag advances", from: "v1.0.0", to: "v1.1.0", tags: []string{"v1.1.0", "v1.2.0-rc.1"}, wantMove: true},
		{name: "already latest", from: "v1.0.0", to: "v1.0.0", tags: []string{"v0.9.9", "v2.0.0-rc.1"}},
		{name: "nightly stays pinned", from: "nightly", to: "nightly", tags: []string{"v1.1.0"}, wantNote: true},
		{name: "pre-release stays pinned", from: "v2.0.0-rc.1", to: "v2.0.0-rc.1", tags: []string{"v1.1.0"}, wantNote: true},
		{name: "reapply force-moved stable tag", from: "v1.0.0", to: "v1.0.0", tags: []string{"v1.0.0"}, wantMove: true},
		{name: "reapply force-moved nightly", from: "nightly", to: "nightly", tags: []string{"nightly", "v1.1.0"}, wantMove: true, wantNote: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo, home, before := installedGitSource(t, tt.from)
			writeFile(t, filepath.Join(repo, "config/sets/base/set.toml"), "name = \"base\"\nversion = \"1.1.0\"\n")
			writeFile(t, filepath.Join(repo, "config/sets/base/instructions.md"), "new base instructions\n")
			gitRun(t, repo, "commit", "-qam", "bump base version")
			head := revParse(t, repo, "HEAD")
			for _, tag := range tt.tags {
				gitRun(t, repo, "tag", "-fam", tag, tag)
			}
			lockBefore := readFile(t, filepath.Join(home, render.LockPath))
			configBefore := readFile(t, catalog.ConfigPath(home))
			out, err := run(t, "upgrade", "--home", home, "--auto-apply")
			if err != nil {
				t.Fatalf("upgrade: %v\n%s", err, out)
			}
			if strings.Contains(out, "non-semver/pre-release tags are not auto-bumped") != tt.wantNote {
				t.Fatalf("unexpected tag notice:\n%s", out)
			}
			if tt.wantMove {
				for _, want := range []string{"base: 1.0.0 → 1.1.0", "commit: " + short(before) + " → " + short(head)} {
					if !strings.Contains(out, want) {
						t.Fatalf("missing %q:\n%s", want, out)
					}
				}
				assertUpgradeState(t, home, tt.to, head, "1.1.0")
				if got := readFile(t, filepath.Join(home, ".local/share/skillset/instructions.claude.md")); !strings.Contains(got, "new base instructions") {
					t.Fatalf("instructions = %q", got)
				}
				if tt.from == tt.to && readFile(t, catalog.ConfigPath(home)) != configBefore {
					t.Fatal("upgrade rewrote config without advancing ref")
				}
				return
			}
			if !strings.Contains(out, "already up to date") {
				t.Fatalf("upgrade not reported as no-op:\n%s", out)
			}
			if readFile(t, catalog.ConfigPath(home)) != configBefore || readFile(t, filepath.Join(home, render.LockPath)) != lockBefore {
				t.Fatal("no-op upgrade changed config or lock")
			}
		})
	}
}

func installedGitSource(t *testing.T, ref string) (repo, home, commit string) {
	t.Helper()
	isolateGit(t)
	repo, home = t.TempDir(), t.TempDir()
	first, _, head := sourceRepo(t, repo)
	commit = first
	switch ref {
	case "main":
		commit = head
	case "v1.0.0":
		// Provided by sourceRepo.
	default:
		gitRun(t, repo, "tag", ref, first)
	}
	if out, err := run(t, "init", "file://"+repo+"@"+ref, "--home", home, "--host=claude", "--set=base"); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if out, err := run(t, "install", "--home", home, "--auto-apply"); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	return repo, home, commit
}

func assertUpgradeState(t *testing.T, home, ref, commit, version string) {
	t.Helper()
	cfg, ok, err := catalog.ReadConfig(home)
	if err != nil || !ok || cfg.Sources[0].Ref != ref {
		t.Fatalf("config = %+v, %v, %v; want ref %q", cfg, ok, err, ref)
	}
	lock, ok, err := render.ReadLock(home)
	src := cfg.Sources[0]
	want := render.SourceLock{URL: src.URL, Ref: ref, Commit: commit}
	if err != nil || !ok || lock.Sources[src.Name] != want || lock.Sets["base"].Version != version {
		t.Fatalf("lock = %+v, %v, %v; want source %+v, base %s", lock, ok, err, want, version)
	}
}

func TestUpgradePinnedCommit(t *testing.T) {
	home := t.TempDir()
	sha := strings.Repeat("a", 40)
	// No checkout and no reachable remote: a full hash needs neither.
	if err := catalog.WriteConfig(home, catalog.Config{Sources: []catalog.Source{{Name: "catalog", URL: "file:///does-not-exist", Ref: sha}}}); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, "upgrade", "--home", home)
	if err != nil || !strings.Contains(out, "source catalog is pinned to commit "+sha+"; nothing to upgrade") {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	if exists(filepath.Join(home, render.LockPath)) || exists(filepath.Join(home, CacheDir)) {
		t.Fatal("pinned upgrade fetched or applied")
	}
}

func TestUpgradeLocal(t *testing.T) {
	home, src := installFixture(t)
	if _, err := run(t, "install", "--home", home, "--auto-apply"); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(src, "config/sets/base/set.toml")
	writeFile(t, manifest, strings.Replace(readFile(t, manifest), "1.0.0", "1.1.0", 1))
	writeFile(t, filepath.Join(src, "config/sets/base/instructions.md"), "changed local instructions\n")
	opts := ttyOptions()
	opts.confirm = func(prompt string, _ io.Reader, _ io.Writer) (bool, error) {
		if prompt != "Upgrade?" {
			t.Fatalf("prompt = %q", prompt)
		}
		return true, nil
	}
	out, err := runWithOptions(opts, "upgrade", "--home", home)
	if err != nil || !strings.Contains(out, "base: 1.0.0 → 1.1.0") || !strings.Contains(out, "dev: 1.0.0 → 1.0.0") {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	assertUpgradeState(t, home, "", "", "1.1.0")
	if !strings.Contains(readFile(t, filepath.Join(home, ".local/share/skillset/instructions.claude.md")), "changed local instructions") {
		t.Fatal("local source was not re-rendered")
	}
}

func TestUpgradeNewTagAtSameCommit(t *testing.T) {
	repo, home, commit := installedGitSource(t, "v1.0.0")
	gitRun(t, repo, "tag", "v1.1.0", commit)
	before := readFile(t, catalog.ConfigPath(home))
	lockPath := filepath.Join(home, render.LockPath)
	lockBefore := readFile(t, lockPath)
	for _, tt := range []struct {
		flag string
		want string
	}{
		{want: "--auto-apply or --dry-run"},
		{flag: "--dry-run"},
	} {
		args := []string{"upgrade", "--home", home}
		if tt.flag != "" {
			args = append(args, tt.flag)
		}
		out, err := run(t, args...)
		if (tt.want == "" && err != nil) || (tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want))) || !strings.Contains(out, "ref: v1.0.0 → v1.1.0") {
			t.Fatalf("upgrade %s: %v\n%s", tt.flag, err, out)
		}
		if readFile(t, catalog.ConfigPath(home)) != before || readFile(t, lockPath) != lockBefore {
			t.Fatalf("upgrade %s changed config or lock without applying", tt.flag)
		}
	}
	if _, err := run(t, "upgrade", "--home", home, "--auto-apply"); err != nil {
		t.Fatal(err)
	}
	assertUpgradeState(t, home, "v1.1.0", commit, "1.0.0")
}

func TestUpgradeRetriesPartialTagApply(t *testing.T) {
	repo, home, _ := installedGitSource(t, "v1.0.0")
	writeFile(t, filepath.Join(repo, "config/sets/base/set.toml"), "name = \"base\"\nversion = \"1.1.0\"\n")
	gitRun(t, repo, "commit", "-qam", "bump base")
	gitRun(t, repo, "tag", "v1.1.0")
	commit := revParse(t, repo, "HEAD")
	// This path is read near the end of Apply, after managed files/entries.
	ignore := filepath.Join(home, ".config/git/ignore")
	if err := os.Remove(ignore); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(ignore, 0o755); err != nil {
		t.Fatal(err)
	}
	before := readFile(t, catalog.ConfigPath(home))
	out, err := run(t, "upgrade", "--home", home, "--auto-apply")
	if err == nil || !strings.Contains(err.Error(), "run skillset upgrade --auto-apply to finish moving to v1.1.0") {
		t.Fatalf("upgrade: %v\n%s", err, out)
	}
	if readFile(t, catalog.ConfigPath(home)) != before {
		t.Fatal("partial apply advanced config")
	}
	lock, ok, lockErr := render.ReadLock(home)
	want := render.SourceLock{URL: "file://" + repo, Ref: "v1.1.0", Commit: commit}
	if lockErr != nil || !ok || lock.Sources[filepath.Base(repo)] != want || lock.Sets["base"].Version != "1.0.0" {
		t.Fatalf("partial lock = %+v, %v, %v; want target source %+v with old set version", lock, ok, lockErr, want)
	}
	if err := os.Remove(ignore); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "upgrade", "--home", home, "--auto-apply"); err != nil {
		t.Fatalf("retry: %v\n%s", err, out)
	}
	assertUpgradeState(t, home, "v1.1.0", commit, "1.1.0")
}

func TestUpgradeRequiresConfiguredSource(t *testing.T) {
	home := t.TempDir()
	for _, tt := range []struct {
		arg  string
		want string
	}{
		{arg: "--auto-apply", want: "skillset init first"},
		{arg: "--catalog=.", want: "upgrade reads its source from the config"},
		{arg: "--url=file:///nowhere", want: "upgrade reads its source from the config"},
	} {
		if out, err := run(t, "upgrade", "--home", home, tt.arg); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("upgrade %s: %v\n%s", tt.arg, err, out)
		}
	}
}
