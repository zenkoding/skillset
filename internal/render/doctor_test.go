package render

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/setupblock"
)

func doctorWrite(t *testing.T, path, value string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value), mode); err != nil {
		t.Fatal(err)
	}
}

func doctorConfig(t *testing.T, home string, source catalog.Source, sets ...string) {
	t.Helper()
	if err := catalog.WriteConfig(home, catalog.Config{Hosts: []string{"claude"}, Sets: sets, Sources: []catalog.Source{source}}); err != nil {
		t.Fatal(err)
	}
}

func doctorLock(t *testing.T, home string, lock Lock) {
	t.Helper()
	if err := WriteLock(home, lock); err != nil {
		t.Fatal(err)
	}
}

func requireFinding(t *testing.T, findings []Finding, check, path, message, fix string) {
	t.Helper()
	if len(findings) != 1 {
		t.Fatalf("got %d findings: %+v", len(findings), findings)
	}
	f := findings[0]
	if f.Check != check || f.Path != path || !strings.Contains(f.Message, message) || !strings.Contains(f.Fix, fix) {
		t.Fatalf("finding = %+v, want %q at %q with %q and %q", f, check, path, message, fix)
	}
}

func TestDoctorConfigAndLock(t *testing.T) {
	for _, tt := range []struct{ name, cfg, lock, check, message, fix string }{
		{"missing config", "", "", "config", "missing", "skillset init"},
		{"invalid config", "sets = {[", "", "config", "invalid", "config"},
		{"unknown key", "extra = true", "", "config", "unknown keys", "config"},
		{"new config", "schema = 321", "", "config", "newer", "upgrade skillset"},
		{"legacy config", `sets = ["base"]`, "", "config", "no source", "skillset init"},
		{"missing lock", "valid", "", "lockfile", "missing", "skillset install"},
		{"corrupt lock", "valid", "{", "lockfile", "invalid", "skillset install"},
		{"empty lock", "valid", "null", "lockfile", "invalid", "skillset install"},
		{"missing sets object", "valid", `{"schema":1}`, "lockfile", "missing sets object", "skillset install"},
		{"new lock", "valid", `{"schema":321}`, "lockfile", "newer", "upgrade skillset"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			cfgPath, lockPath := catalog.ConfigPath(home), abs(home, LockPath)
			if tt.cfg == "valid" {
				doctorConfig(t, home, catalog.Source{Name: "test", Path: t.TempDir()}, "base")
			} else if tt.cfg != "" {
				doctorWrite(t, cfgPath, tt.cfg, 0o644)
			}
			if tt.lock != "" {
				doctorWrite(t, lockPath, tt.lock, 0o644)
			}
			wantPath := cfgPath
			if tt.check == "lockfile" {
				wantPath = lockPath
			}
			requireFinding(t, Doctor(DoctorOptions{Scope: catalog.HomeScope(home)}), tt.check, wantPath, tt.message, tt.fix)
		})
	}
}

func TestDoctorInstalledState(t *testing.T) {
	for _, tt := range []struct{ name, check, rel, message, fix string }{
		{"clean", "", "", "", ""},
		{"changed file", "file", ".agents/skills/base-x/SKILL.md", "hash", "--force"},
		{"missing file", "file", ".agents/skills/base-x/SKILL.md", "missing", "skillset install"},
		{"non executable", "file", ShareDir + "/base/hooks/h.sh", "not executable", "chmod +x"},
		{"symlink file", "file", ".agents/skills/base-x/SKILL.md", "symlink", "skillset install"},
		{"deleted link", "link", ".claude/skills/base-x", "missing", "skillset install"},
		{"changed link", "link", ".claude/skills/base-x", "points to", "--force"},
		{"not a link", "link", ".claude/skills/base-x", "not a symlink", "move"},
		{"linked parent", "link", ".claude/skills/base-x", "symlink", "skillset install"},
		{"removed mcp", "entry", ".claude.json", "mcp base-server", "skillset install"},
		{"invalid mcp file", "entry", ".claude.json", "cannot check", "repair"},
		{"missing dcg", "dcg", "", "PATH", "install dcg"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			skill, hook, link := ".agents/skills/base-x/SKILL.md", ShareDir+"/base/hooks/h.sh", ".claude/skills/base-x"
			linkTarget := filepath.Dir(abs(home, skill))
			doctorWrite(t, abs(home, skill), "skill\n", 0o644)
			doctorWrite(t, abs(home, hook), "hook\n", 0o755)
			doctorWrite(t, abs(home, ".claude.json"), `{"mcpServers":{"base-server":{"command":"test"}}}`, 0o644)
			doctorWrite(t, abs(home, dcgConfig), "[packs]\nenabled = [\"core.git\"]\ncustom_paths = [\"example\"]\n", 0o644)
			if err := os.MkdirAll(filepath.Dir(abs(home, link)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(linkTarget, abs(home, link)); err != nil {
				t.Fatal(err)
			}
			doctorConfig(t, home, catalog.Source{Name: "test", URL: "https://example.invalid/repo", Ref: "main"}, "base")
			doctorLock(t, home, Lock{Sets: map[string]SetLock{"base": {
				Files: map[string]string{skill: hash([]byte("skill\n")), hook: hash([]byte("hook\n"))},
				Links: map[string]string{link: linkTarget},
				Entries: []OwnedEntry{
					{Kind: KindMCP, File: ".claude.json", Name: "base-server"},
					{Kind: KindDCGPack, File: dcgConfig, Name: "core.git"},
					{Kind: KindDCGCustomPath, File: dcgConfig, Value: "example"},
				},
			}}})
			p := abs(home, tt.rel)
			var err error
			switch tt.name {
			case "changed file":
				doctorWrite(t, p, "edited", 0o644)
			case "missing file", "deleted link":
				err = os.Remove(p)
			case "non executable":
				err = os.Chmod(p, 0o644)
			case "symlink file":
				other := filepath.Join(t.TempDir(), "other")
				doctorWrite(t, other, "skill\n", 0o644)
				if err = os.Remove(p); err == nil {
					err = os.Symlink(other, p)
				}
			case "changed link", "not a link":
				if err = os.Remove(p); err == nil {
					if tt.name == "changed link" {
						err = os.Symlink("elsewhere", p)
					} else {
						doctorWrite(t, p, "not a link", 0o644)
					}
				}
			case "linked parent":
				parent := filepath.Dir(p)
				elsewhere := filepath.Join(home, "elsewhere")
				if err = os.Rename(parent, elsewhere); err == nil {
					err = os.Symlink(elsewhere, parent)
				}
			case "removed mcp":
				doctorWrite(t, p, `{}`, 0o644)
			case "invalid mcp file":
				doctorWrite(t, p, `{`, 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
			findings := Doctor(DoctorOptions{Scope: catalog.HomeScope(home), LookPath: func(name string) (string, error) {
				if name != "dcg" {
					t.Errorf("unexpected binary %q", name)
				}
				if tt.name == "missing dcg" {
					return "", errors.New("not installed")
				}
				return "/bin/dcg", nil
			}})
			if tt.check == "" {
				if len(findings) != 0 {
					t.Fatalf("clean install: %+v", findings)
				}
				return
			}
			if tt.rel == "" {
				p = ""
			}
			requireFinding(t, findings, tt.check, p, tt.message, tt.fix)
		})
	}
}

func TestDoctorSetSelectionOffline(t *testing.T) {
	commit := strings.Repeat("a", 40)
	for _, tt := range []struct{ name, source, extra, missing, want string }{
		{"offline closure unknown", "remote", "base", "", ""},
		{"offline unapplied set", "remote", "base", "dev", "not installed"},
		{"local closure", "local", "base", "", ""},
		{"local stale set", "local", "old", "", "stale"},
		{"cached closure", "cached", "base", "", ""},
		{"cached stale set", "cached", "old", "", "stale"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PATH", "")
			home := t.TempDir()
			src := catalog.Source{Name: "test", URL: "https://example.invalid/repo", Ref: "main"}
			var root string
			switch tt.source {
			case "local":
				root = t.TempDir()
				src = catalog.Source{Name: "test", Path: root}
			case "cached":
				root = filepath.Join(home, ".cache/skillset", commit)
			}
			if root != "" {
				doctorWrite(t, filepath.Join(root, "config/sets/base/set.toml"), "name = \"base\"\nversion = \"1.0.0\"\n", 0o644)
				doctorWrite(t, filepath.Join(root, "config/sets/dev/set.toml"), "name = \"dev\"\nversion = \"1.0.0\"\nrequires = [\"base\"]\n", 0o644)
			}
			doctorConfig(t, home, src, "dev")
			locked := map[string]SetLock{tt.extra: {}}
			if tt.missing == "" {
				locked["dev"] = SetLock{}
			}
			doctorLock(t, home, Lock{Sets: locked, Sources: map[string]SourceLock{"test": {Commit: commit}}})
			findings := Doctor(DoctorOptions{Scope: catalog.HomeScope(home)})
			if tt.want == "" {
				if len(findings) != 0 {
					t.Fatalf("unexpected findings %+v", findings)
				}
			} else {
				requireFinding(t, findings, "sets", abs(home, LockPath), tt.want, "skillset install")
			}
		})
	}
}

func TestDoctorSetupBlockAndLegacyState(t *testing.T) {
	for _, tt := range []struct{ name, doc, text, message string }{
		{"aliased setup block", "AGENTS.md", setupblock.Text, "leftover"},
		{"unclosed", "CLAUDE.md", strings.TrimSuffix(setupblock.Text, setupblock.SetupBlockEnd+"\n"), "unclosed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home, repo := t.TempDir(), t.TempDir()
			doctorConfig(t, home, catalog.Source{Name: "test", Path: t.TempDir()})
			doctorLock(t, home, Lock{})
			path := filepath.Join(repo, tt.doc)
			doctorWrite(t, path, tt.text, 0o644)
			if tt.doc == "AGENTS.md" {
				if err := os.Symlink(tt.doc, filepath.Join(repo, "CLAUDE.md")); err != nil {
					t.Fatal(err)
				}
			}
			requireFinding(t, Doctor(DoctorOptions{Scope: catalog.HomeScope(home), RepoRoot: repo}), "setup", path, tt.message, "base-setup-repo")
		})
	}
	home := t.TempDir()
	doctorConfig(t, home, catalog.Source{Name: "test", Path: t.TempDir()})
	doctorLock(t, home, Lock{})
	local := ".config/skillset/local"
	doctorWrite(t, abs(home, local+"/instructions.md"), "personal instructions", 0o644)
	paths := []string{local, ".config/skillset/lock.toml", ".local/state/skillset/installed-links.json"}
	for _, path := range paths[1:] {
		doctorWrite(t, abs(home, path), "old", 0o644)
	}
	findings := Doctor(DoctorOptions{Scope: catalog.HomeScope(home)})
	if len(findings) != len(paths) {
		t.Fatalf("legacy findings = %+v", findings)
	}
	for i, path := range paths {
		requireFinding(t, findings[i:i+1], "legacy", abs(home, path), "legacy", "remove")
	}
}

func TestDoctorRejectsEscapingLockPaths(t *testing.T) {
	home := t.TempDir()
	doctorConfig(t, home, catalog.Source{Name: "test", Path: t.TempDir()}, "base")
	doctorLock(t, home, Lock{Sets: map[string]SetLock{"base": {Files: map[string]string{"../outside": "anything"}}}})
	requireFinding(t, Doctor(DoctorOptions{Scope: catalog.HomeScope(home)}), "lockfile", abs(home, LockPath), "invalid file path", "restore")
}
