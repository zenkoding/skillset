package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/render"
)

func runScope(t *testing.T, want string, args ...string) string {
	t.Helper()
	out, err := run(t, args...)
	if err != nil || !strings.Contains(out, want) {
		t.Fatalf("skillset %v: %v\n%s\nwant output containing %q", args, err, out, want)
	}
	return out
}

func repoFixture(t *testing.T) (src, repo, home string) {
	t.Helper()
	isolateGit(t)
	github := t.TempDir()
	insteadOf(t, github)
	src, repo, home = filepath.Join(github, "test", "catalog"), t.TempDir(), t.TempDir()
	sourceRepo(t, src)
	for rel, body := range map[string]string{
		"set.toml":                 "name = \"base\"\nversion = \"1.1.0\"\n[[hooks]]\nevent = \"PreToolUse\"\ncommand = \"hooks/check.sh\"\n[dcg]\nenabled = [\"core.git\"]\n[mcp.docs]\ncommand = \"docs\"\n",
		"hooks/check.sh":           "#!/bin/sh\n",
		"dcg/custom.yaml":          "name: custom\n",
		"skills/base-one/SKILL.md": "---\nname: base-one\n---\n",
	} {
		writeFile(t, filepath.Join(src, "config/sets/base", rel), body)
	}
	gitRun(t, src, "add", "-A")
	gitRun(t, src, "commit", "-qm", "add skill and hook")
	gitRun(t, repo, "init", "-q")
	sub := filepath.Join(repo, "nested", "dir")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	t.Setenv("HOME", home)
	root, inGit, err := repoLocation(t.Context(), "")
	if err != nil || !inGit {
		t.Fatalf("repo root: %q, %t, %v", root, inGit, err)
	}
	return src, root, home
}

func TestRepoScopeLifecycle(t *testing.T) {
	src, repo, home := repoFixture(t)
	label := "scope: repo (" + repo + ")"
	scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: repo, CacheRoot: filepath.Join(home, CacheDir)}
	const skill = ".agents/skills/base-one/SKILL.md"
	const link = ".claude/skills/base-one"
	const pack = ".agents/skillset/base/dcg/custom.yaml"
	writeFile(t, filepath.Join(repo, "AGENTS.md"), "user notes\n")
	writeFile(t, filepath.Join(repo, ".claude/settings.json"), `{"user":true}`)
	if err := os.Symlink("AGENTS.md", filepath.Join(repo, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}

	runScope(t, label, "init", "--repo", "test/catalog@main", "--host=claude,codex,pi", "--set=base")
	if !exists(scope.ConfigPath()) || exists(catalog.ConfigPath(home)) {
		t.Fatal("init wrote the wrong config")
	}
	out := runScope(t, label, "install", "--dry-run")
	if exists(scope.LockPath()) || exists(filepath.Join(repo, skill)) || exists(filepath.Join(repo, ".dcg.toml")) {
		t.Fatalf("dry-run wrote files or missed scope:\n%s", out)
	}
	runScope(t, label, "install", "--auto-apply")
	if got := mustReadlink(t, filepath.Join(repo, link)); got != "../../.agents/skills/base-one" {
		t.Fatalf("Claude skill link = %q", got)
	}
	lock, ok, err := render.ReadScopedLock(scope)
	if err != nil || !ok || lock.Sets["base"].Files[skill] == "" || lock.Sets["base"].Links[link] != "../../.agents/skills/base-one" {
		t.Fatalf("repo lock = %+v, %t, %v", lock, ok, err)
	}
	lockBody := readFile(t, filepath.Join(repo, ".skillset.lock.json"))
	if lock.Sets["base"].Files[pack] == "" {
		t.Fatalf("lock did not track custom pack: %s", lockBody)
	}
	if dcg := readFile(t, filepath.Join(repo, ".dcg.toml")); !strings.Contains(dcg, `"`+pack+`"`) || !strings.Contains(dcg, `"core.git"`) || strings.Contains(dcg, repo) {
		t.Fatalf("nonportable or missing dcg config:\n%s", dcg)
	}
	agents := readFile(t, filepath.Join(repo, "AGENTS.md"))
	for _, ref := range []string{"@.agents/skillset/instructions.claude.md", "Codex: read .agents/skillset/instructions.codex.md at session start.", "Pi: read .agents/skillset/instructions.pi.md at session start."} {
		if strings.Count(agents, ref) != 1 {
			t.Errorf("AGENTS.md should include %q exactly once:\n%s", ref, agents)
		}
	}
	if strings.Contains(lockBody, repo) || strings.Contains(lockBody, home) {
		t.Fatalf("nonportable lock:\n%s", lockBody)
	}
	for _, forbidden := range []string{".config", ".local", ".cache", ".claude.json", ".pi/agent", catalog.LockName} {
		if exists(filepath.Join(repo, forbidden)) {
			t.Errorf("unexpected repo path %s", forbidden)
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 1 || entries[0].Name() != ".cache" || !exists(scope.CacheRoot) {
		t.Fatalf("HOME contains more than the shared cache: %v, %v", entries, err)
	}
	before := lock.Sources["catalog"].Commit
	writeFile(t, filepath.Join(src, "config/sets/base/instructions.md"), "updated instructions\n")
	gitRun(t, src, "commit", "-qam", "change instructions")
	out = runScope(t, label, "upgrade", "--auto-apply")
	if !strings.Contains(out, "commit: "+short(before)+" → "+short(revParse(t, src, "HEAD"))) {
		t.Fatalf("upgrade did not advance repo source:\n%s", out)
	}
	runScope(t, "no issues found", "doctor")

	// The lock and installed files must work on a fresh checkout, even
	// without a home config, a cache, or access to the configured URL.
	gitRun(t, repo, "add", "-A")
	gitRun(t, repo, "commit", "-qm", "record repo installation")
	clone := filepath.Join(t.TempDir(), "fresh clone")
	gitRun(t, repo, "clone", "--quiet", "file://"+repo, clone)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_ALLOW_PROTOCOL", "")
	t.Chdir(clone)
	runScope(t, "no issues found", "doctor")
	writeFile(t, filepath.Join(clone, skill), "edited skill\n")
	if err := os.Remove(filepath.Join(clone, link)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../.agents/skills/missing", filepath.Join(clone, link)); err != nil {
		t.Fatal(err)
	}
	out, err = run(t, "doctor")
	if err == nil || !strings.Contains(out, skill) || !strings.Contains(out, "hash mismatch") || !strings.Contains(out, link) || !strings.Contains(out, "points to") {
		t.Fatalf("doctor should report both kinds of drift: %v\n%s", err, out)
	}

	t.Chdir(filepath.Join(repo, "nested", "dir"))
	runScope(t, "would remove "+link, "uninstall", "--dry-run")
	if !exists(scope.LockPath()) || !exists(filepath.Join(repo, link)) {
		t.Fatal("uninstall dry-run removed files")
	}
	runScope(t, label, "uninstall")
	for _, rel := range []string{catalog.RepoLockName, skill, link, pack, ".dcg.toml", ".mcp.json", ".codex/hooks.json", ".codex/config.toml"} {
		if exists(filepath.Join(repo, rel)) {
			t.Errorf("uninstall left %s", rel)
		}
	}
	if got := readFile(t, filepath.Join(repo, "AGENTS.md")); got != "user notes\n" {
		t.Fatalf("lost user instructions: %q", got)
	}
	if got := readFile(t, filepath.Join(repo, ".claude/settings.json")); !strings.Contains(got, `"user": true`) || strings.Contains(got, "hooks") {
		t.Fatalf("wrong user settings after uninstall: %q", got)
	}
	if !exists(scope.ConfigPath()) || mustReadlink(t, filepath.Join(repo, "CLAUDE.md")) != "AGENTS.md" {
		t.Fatal("uninstall removed repo config or user alias")
	}
	runScope(t, "nothing installed", "uninstall", "--repo")
}

func TestRepoScopeOverrides(t *testing.T) {
	src, repo, home := repoFixture(t)
	runScope(t, "scope: repo ("+repo+")", "init", "--repo", "test/catalog@main", "--host=claude", "--set=base")
	if out, err := run(t, "init", "--repo", src, "--set=base"); err == nil || !strings.Contains(err.Error(), "local directory sources") {
		t.Fatalf("repo init with a directory: %v\n%s", err, out)
	}
	before := readFile(t, filepath.Join(repo, "skillset.toml"))
	// init defaults to HOME even in an already configured repo.
	runScope(t, "scope: home ("+home+")", "init", src, "--host=codex", "--set=other")
	for _, args := range [][]string{{"install", "--auto-apply"}, {"upgrade", "--auto-apply"}, {"doctor"}, {"uninstall"}} {
		// Use the very same HOME path, so only the flag's explicit presence matters.
		args = append(args, "--home", home)
		runScope(t, "scope: home ("+home+")", args...)
	}
	if readFile(t, filepath.Join(repo, "skillset.toml")) != before || exists(filepath.Join(repo, catalog.RepoLockName)) || exists(filepath.Join(repo, ".agents")) {
		t.Fatal("--home changed the repo install")
	}
	runScope(t, "scope: repo ("+repo+")", "install", "--auto-apply")
	runScope(t, "scope: home ("+home+")", "uninstall", "--catalog", filepath.Join(src, CatalogDir))
	if !exists(filepath.Join(repo, catalog.RepoLockName)) {
		t.Fatal("legacy uninstall removed the repo installation")
	}
	if err := os.Remove(filepath.Join(repo, "skillset.toml")); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "uninstall"); err == nil || !strings.Contains(err.Error(), "repo lockfile exists without skillset.toml") {
		t.Fatalf("ambiguous uninstall: %v\n%s", err, out)
	}
	runScope(t, "scope: repo ("+repo+")", "uninstall", "--repo")
	for _, cmd := range []string{"init", "install", "upgrade", "doctor", "uninstall"} {
		if out, err := run(t, "--home", home, cmd, "--repo"); err == nil || !strings.Contains(err.Error(), "cannot be used together") {
			t.Fatalf("%s with conflicting flags: %v\n%s", cmd, err, out)
		}
	}
	t.Chdir(t.TempDir())
	if out, err := run(t, "install", "--repo", "--dry-run"); err == nil || !strings.Contains(err.Error(), "requires a Git working tree") {
		t.Fatalf("--repo outside git: %v\n%s", err, out)
	}
}

func TestRepoScopeSymlinkConfigDoesNotFallBack(t *testing.T) {
	_, repo, home := repoFixture(t)
	external := filepath.Join(home, "unrelated.toml")
	config := filepath.Join(repo, "skillset.toml")
	if err := os.Symlink(external, config); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"install", "--auto-apply"}, {"init", "--repo", "test/catalog@main", "--set=base"}} {
		if out, err := run(t, args...); err == nil || !strings.Contains(err.Error(), "symlinks are not allowed") || !strings.Contains(out, "scope: repo") {
			t.Fatalf("unsafe config with %v: %v\n%s", args, err, out)
		}
	}
	if exists(external) || exists(catalog.ConfigPath(home)) {
		t.Fatal("unsafe repo config resulted in a write to home")
	}
}

func TestRepoUpgradeOffersClaudeImportOnlyWhenChanging(t *testing.T) {
	src, repo, _ := repoFixture(t)
	runScope(t, "scope: repo", "init", "--repo", "test/catalog@main", "--host=claude", "--set=base")
	claude := filepath.Join(repo, "CLAUDE.md")
	const original = "existing instructions\n"
	writeFile(t, claude, original)
	runScope(t, "add @AGENTS.md", "install", "--auto-apply")

	opts := ttyOptions()
	var prompts []string
	opts.confirm = func(prompt string, _ io.Reader, _ io.Writer) (bool, error) {
		prompts = append(prompts, prompt)
		return true, nil
	}
	out, err := runWithOptions(opts, "upgrade")
	if err != nil || len(prompts) != 0 || !strings.Contains(out, "already up to date") || readFile(t, claude) != original {
		t.Fatalf("no-op upgrade: prompts %v, err %v\n%s", prompts, err, out)
	}

	writeFile(t, filepath.Join(src, "config/sets/base/instructions.md"), "updated instructions\n")
	gitRun(t, src, "commit", "-qam", "change instructions")
	out, err = runWithOptions(opts, "upgrade")
	if err != nil || !slices.Equal(prompts, []string{"Prepend @AGENTS.md to CLAUDE.md?", "Upgrade?"}) || readFile(t, claude) != "@AGENTS.md\n"+original {
		t.Fatalf("changing upgrade: prompts %v, err %v\n%s", prompts, err, out)
	}
}

func TestRepoInstallOffersClaudeImport(t *testing.T) {
	_, repo, _ := repoFixture(t)
	runScope(t, "scope: repo", "init", "--repo", "test/catalog@main", "--host=claude", "--set=base")
	claude := filepath.Join(repo, "CLAUDE.md")
	writeFile(t, claude, "my existing instructions")
	runScope(t, "add @AGENTS.md to CLAUDE.md", "install", "--auto-apply")
	if got := readFile(t, claude); got != "my existing instructions" {
		t.Fatalf("non-interactive installation edited CLAUDE.md: %q", got)
	}
	opts := ttyOptions()
	var prompts []string
	opts.confirm = func(prompt string, _ io.Reader, _ io.Writer) (bool, error) {
		prompts = append(prompts, prompt)
		return true, nil
	}
	if out, err := runWithOptions(opts, "install", "--set=base"); err != nil {
		t.Fatalf("interactive install: %v\n%s", err, out)
	}
	if !slices.Equal(prompts, []string{"Prepend @AGENTS.md to CLAUDE.md?", "Install?"}) || readFile(t, claude) != "@AGENTS.md\nmy existing instructions" {
		t.Fatalf("prompts = %v, CLAUDE.md = %q", prompts, readFile(t, claude))
	}
	writeFile(t, claude, "my existing instructions")
	runScope(t, "scope: repo", "install", "--auto-apply")
	if got := readFile(t, claude); got != "@AGENTS.md\nmy existing instructions" {
		t.Fatalf("reinstall did not restore previously managed import: %q", got)
	}
	runScope(t, "removed CLAUDE.md", "uninstall")
	if got := readFile(t, claude); got != "my existing instructions" {
		t.Fatalf("uninstall did not preserve CLAUDE.md: %q", got)
	}
}
