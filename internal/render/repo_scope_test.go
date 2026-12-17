package render

import (
	"os"
	"strings"
	"syscall"
	"testing"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/setupblock"
)

var repoSource = catalog.Source{Name: "test", URL: "https://example.invalid/repo", Ref: "main"}

func repoSpec(t *testing.T, scope catalog.Scope, hosts []string) *Spec {
	t.Helper()
	sel, err := fixture(t).Select([]string{"dev"}, hosts, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := scope.WriteConfig(catalog.Config{Hosts: hosts, Sets: []string{"dev"}, Sources: []catalog.Source{repoSource}}); err != nil {
		t.Fatal(err)
	}
	sp, err := RenderScoped(scope, repoSource, strings.Repeat("a", 40), sel, nil)
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func repoPlan(t *testing.T, scope catalog.Scope, sp *Spec) *Plan {
	t.Helper()
	p, err := PlanScopedInstall(scope, sp, false)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRepoScopeHostTargets(t *testing.T) {
	for _, tt := range []struct {
		host                 string
		files, absent, notes []string
	}{
		{"claude", []string{".claude/skills/base-x", ".claude/output-styles/dry.md", ".claude/settings.json", ".mcp.json", "CLAUDE.md", repoShare + "/base/hooks/dcg.sh"}, []string{".codex", ".pi"}, []string{"trust repo hooks and MCP servers"}},
		{"codex", []string{".codex/hooks.json", ".codex/config.toml", repoShare + "/base/hooks/dcg.sh"}, []string{".claude", ".mcp.json", ".pi", "CLAUDE.md"}, []string{"/hooks"}},
		{"pi", []string{".pi/prompts/dry.md", ".pi/mcp.json"}, []string{".claude", ".mcp.json", ".codex", "CLAUDE.md", repoShare + "/base/hooks/dcg.sh"}, []string{"pi: skipped hook"}},
	} {
		t.Run(tt.host, func(t *testing.T) {
			scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: t.TempDir(), CacheRoot: t.TempDir()}
			sp := repoSpec(t, scope, []string{tt.host})
			p := repoPlan(t, scope, sp)
			for _, note := range tt.notes {
				if !strings.Contains(strings.Join(sp.Notes, "\n"), note) {
					t.Errorf("missing note %q in %v", note, sp.Notes)
				}
			}
			if err := p.Apply(); err != nil {
				t.Fatal(err)
			}
			for _, rel := range append(tt.files, ".agents/skills/base-x/SKILL.md", "AGENTS.md", repoShare+"/instructions."+tt.host+".md", repoDCGConfig, repoShare+"/base/dcg/p.yaml", catalog.RepoLockName) {
				if !exists(scope.Root, rel) {
					t.Errorf("missing %s", rel)
				}
			}
			for _, rel := range append(tt.absent, ".config", ".local", ".claude.json", ".pi/agent", catalog.LockName) {
				if exists(scope.Root, rel) {
					t.Errorf("unexpected path %s", rel)
				}
			}
			if findings := Doctor(DoctorOptions{Scope: scope, LookPath: func(name string) (string, error) {
				t.Fatalf("repo doctor looked for %s on PATH", name)
				return "", os.ErrNotExist
			}}); len(findings) != 0 {
				t.Fatalf("doctor reported findings: %+v", findings)
			}
			switch tt.host {
			case "claude":
				if got := mustRead(t, abs(scope.Root, claudeSettings)); !strings.Contains(got, `\"$CLAUDE_PROJECT_DIR/.agents/skillset/base/hooks/dcg.sh\"`) || strings.Contains(got, scope.Root) {
					t.Fatalf("Claude hook is not repo rooted: %s", got)
				}
			case "codex":
				if got := mustRead(t, abs(scope.Root, codexHooks)); !strings.Contains(got, `root=$(git rev-parse --show-toplevel) && cd \"$root\" && './.agents/skillset/base/hooks/dcg.sh'`) || strings.Contains(got, scope.Root) {
					t.Fatalf("Codex hook is not repo relative: %s", got)
				}
			}
		})
	}
}

func TestRepoDCGOwnedEntries(t *testing.T) {
	scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: t.TempDir()}
	const pack = ".agents/skillset/base/dcg/p.yaml"
	const user = "# keep this comment\n[packs]\nenabled = [\"core.git\"]\ncustom_paths = [\"my-packs/own.yaml\"]\n"
	mustWrite(t, abs(scope.Root, repoDCGConfig), user)
	sp := repoSpec(t, scope, []string{"codex"})
	if err := repoPlan(t, scope, sp).Apply(); err != nil {
		t.Fatal(err)
	}
	l, ok, err := ReadScopedLock(scope)
	if err != nil || !ok {
		t.Fatalf("read repo lock: %t, %v", ok, err)
	}
	var ownedDCG []OwnedEntry
	for _, e := range l.Sets["base"].Entries {
		if e.File == repoDCGConfig {
			ownedDCG = append(ownedDCG, e)
		}
	}
	if len(ownedDCG) != 2 || ownedDCG[0] != (OwnedEntry{File: repoDCGConfig, Kind: KindDCGCustomPath, Value: pack}) ||
		ownedDCG[1] != (OwnedEntry{File: repoDCGConfig, Kind: KindDCGPack, Name: "platform.github"}) {
		t.Fatalf("locked DCG entries = %+v", ownedDCG)
	}
	file := abs(scope.Root, repoDCGConfig)
	installed := mustRead(t, file)
	if !strings.Contains(installed, `"`+pack+`"`) || strings.Contains(installed, scope.Root) {
		t.Fatalf("dcg custom_paths are not relative: %s", installed)
	}
	mustWrite(t, file, strings.Replace(installed, `, "`+pack+`"`, "", 1))
	requireFinding(t, Doctor(DoctorOptions{Scope: scope}), "entry", file, pack, "skillset install")
	mustWrite(t, file, installed)
	if _, _, err := UninstallScoped(scope, false); err != nil {
		t.Fatal(err)
	}
	if exists(scope.Root, pack) {
		t.Fatal("uninstall left the installed pack")
	}
	if got := mustRead(t, file); !strings.Contains(got, `"core.git"`) || !strings.Contains(got, `"my-packs/own.yaml"`) ||
		!strings.Contains(got, "# keep this comment") || strings.Contains(got, pack) || strings.Contains(got, "platform.github") {
		t.Fatalf("uninstall did not preserve user-owned DCG content: %s", got)
	}
}

func TestRepoScopeCopyFallback(t *testing.T) {
	scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: t.TempDir()}
	sp := repoSpec(t, scope, []string{"claude"})
	p := repoPlan(t, scope, sp)
	p.symlink = func(_, _ string) error { return syscall.EPERM }
	if err := p.Apply(); err != nil {
		t.Fatal(err)
	}
	lock, ok, err := ReadScopedLock(scope)
	const copied = ".claude/skills/base-x/SKILL.md"
	if err != nil || !ok || lock.Sets["base"].Files[copied] == "" || len(lock.Sets["base"].Links) != 0 {
		t.Fatalf("fallback lock = %+v, %t, %v", lock, ok, err)
	}
	if got := mustRead(t, abs(scope.Root, ".claude/skills/base-x/references/r.md")); got != "ref\n" {
		t.Fatalf("copied reference = %q", got)
	}
	if findings := Doctor(DoctorOptions{Scope: scope}); len(findings) != 0 {
		t.Fatalf("doctor on fallback copies: %+v", findings)
	}
	p = repoPlan(t, scope, sp)
	if p.HasChanges() {
		t.Fatalf("reinstall would change fallback copies: %s", p)
	}
	if err := p.Apply(); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, abs(scope.Root, copied), "edited copy\n")
	if p := repoPlan(t, scope, sp); p.Err() == nil || !strings.Contains(p.Err().Error(), copied) {
		t.Fatalf("edit to fallback wasn't reported: %s", p)
	}
	_, kept, err := UninstallScoped(scope, false)
	if err != nil || strings.Join(kept, ",") != copied || exists(scope.Root, ".claude/skills/base-x/references/r.md") || !exists(scope.Root, copied) {
		t.Fatalf("uninstall fallback: kept %v: %v", kept, err)
	}
}

func TestRepoScopeUnsafePaths(t *testing.T) {
	for _, tt := range []struct {
		name string
		lock Lock
	}{
		{"file traversal", Lock{Sets: map[string]SetLock{"base": {Files: map[string]string{"../outside": hash([]byte("outside"))}}}}},
		{"link traversal", Lock{Sets: map[string]SetLock{"base": {Links: map[string]string{"../outside-link": "target"}}}}},
		{"entry traversal", Lock{Sets: map[string]SetLock{"base": {Entries: []OwnedEntry{{File: "../outside", Kind: KindInstructions, Value: "outside"}}}}}},
		{"link target traversal", Lock{Sets: map[string]SetLock{"base": {Links: map[string]string{".claude/skills/base-x": "../../../outside"}}}}},
		{"absolute link target", Lock{Sets: map[string]SetLock{"base": {Links: map[string]string{".claude/skills/base-x": "/outside"}}}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			parent := t.TempDir()
			scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: abs(parent, "repo")}
			if err := os.Mkdir(scope.Root, 0o755); err != nil {
				t.Fatal(err)
			}
			mustWrite(t, abs(parent, "outside"), "outside")
			symlink(t, "target", abs(parent, "outside-link"))
			if err := writeScopedLock(scope, tt.lock); err != nil {
				t.Fatal(err)
			}
			if _, _, err := UninstallScoped(scope, false); err == nil || !strings.Contains(err.Error(), "invalid repo") {
				t.Fatalf("uninstall accepted invalid lock: %v", err)
			}
			if _, err := PlanScopedInstall(scope, &Spec{}, true); err == nil {
				t.Fatal("forced install accepted invalid lock")
			}
			if got := mustRead(t, abs(parent, "outside")); got != "outside" || !exists(parent, "outside-link") {
				t.Fatal("mutated paths outside the repo")
			}
		})
	}
}

func TestRepoScopeRefusesSymlinkWrites(t *testing.T) {
	for _, rel := range []string{".agents", ".claude", "AGENTS.md", repoDCGConfig, catalog.RepoLockName} {
		t.Run(rel, func(t *testing.T) {
			scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: t.TempDir()}
			external := t.TempDir()
			sp := repoSpec(t, scope, []string{"claude"})
			symlink(t, external, abs(scope.Root, rel))
			p, err := PlanScopedInstall(scope, sp, true)
			if err == nil {
				err = p.Apply()
			}
			if err == nil || !strings.Contains(err.Error(), "symlink") {
				t.Fatalf("expected symlink protection, got %v", err)
			}
			if entries, err := os.ReadDir(external); err != nil || len(entries) != 0 {
				t.Fatalf("wrote through symlink: %v, %v", entries, err)
			}
		})
	}
}

func TestRepoDiskRejectsSwappedParent(t *testing.T) {
	scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: t.TempDir()}
	external := t.TempDir()
	const rel = ".agents/skills/file"
	mustWrite(t, abs(scope.Root, rel), "installed")
	if err := checkNoSymlinkPath(scope.Root, rel); err != nil {
		t.Fatal(err)
	}
	d, err := openInstallDisk(scope)
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	if err := os.Rename(abs(scope.Root, ".agents/skills"), abs(scope.Root, ".agents/moved")); err != nil {
		t.Fatal(err)
	}
	symlink(t, external, abs(scope.Root, ".agents/skills"))
	mustWrite(t, abs(external, "file"), "user-owned")
	if err := d.write(rel, []byte("escaped"), 0o644); err == nil {
		t.Fatal("rooted write followed a swapped parent outside the repo")
	}
	if err := d.remove(rel); err == nil {
		t.Fatal("rooted remove followed a swapped parent outside the repo")
	}
	if got := mustRead(t, abs(external, "file")); got != "user-owned" {
		t.Fatalf("external file was changed: %q", got)
	}
}

func TestRepoCaseCollision(t *testing.T) {
	scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: t.TempDir()}
	sp := &Spec{Order: []string{"test"}, Sets: map[string]*SetSpec{"test": {Files: []FileSpec{
		{Path: ".claude/output-styles/Style.md"}, {Path: ".claude/output-styles/style.md"},
	}}}}
	if _, err := PlanScopedInstall(scope, sp, true); err == nil || !strings.Contains(err.Error(), "differ only in case") {
		t.Fatalf("expected repo destination collision, got %v", err)
	}
}

func TestRepoDoctorDrift(t *testing.T) {
	for _, tt := range []struct {
		name, check, message string
		change               func(string) error
	}{
		{"hook mode", "file", "not executable", func(root string) error { return os.Chmod(abs(root, repoShare+"/base/hooks/dcg.sh"), 0o644) }},
		{"missing entry", "entry", "missing owned entry", func(root string) error { return os.Remove(abs(root, ".mcp.json")) }},
		{"broken link", "link", "broken installed link", func(root string) error { return os.RemoveAll(abs(root, ".agents/skills/base-x")) }},
		{"setup block", "setup", "leftover first-time setup block", func(root string) error {
			return os.WriteFile(abs(root, "AGENTS.md"), []byte(setupblock.Text), 0o644)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			scope := catalog.Scope{Kind: catalog.ScopeRepo, Root: t.TempDir()}
			if err := repoPlan(t, scope, repoSpec(t, scope, []string{"claude"})).Apply(); err != nil {
				t.Fatal(err)
			}
			if err := tt.change(scope.Root); err != nil {
				t.Fatal(err)
			}
			findings := Doctor(DoctorOptions{Scope: scope})
			for _, finding := range findings {
				if finding.Check == tt.check && strings.Contains(finding.Message, tt.message) {
					return
				}
			}
			t.Fatalf("missing %q finding with %q: %+v", tt.check, tt.message, findings)
		})
	}
}
