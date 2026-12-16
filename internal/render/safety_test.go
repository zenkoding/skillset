package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/catalog"
)

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestSymlinkedSkillDirNotWrittenThrough(t *testing.T) {
	c := fixture(t)
	for _, force := range []bool{false, true} {
		home, ext := t.TempDir(), t.TempDir()
		symlink(t, ext, filepath.Join(home, ".agents/skills/base-x"))
		_, err := doInstall(t, home, c, []string{"base"}, []string{"claude"}, force)
		if err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("force=%v: err %v", force, err)
		}
		if entries, _ := os.ReadDir(ext); len(entries) != 0 {
			t.Fatalf("wrote into external dir: %v", entries)
		}
		if exists(home, LockPath) || exists(home, ".claude") {
			t.Fatal("touched home before refusing")
		}
	}
}

func TestUninstallSkipsSymlinks(t *testing.T) {
	c := fixture(t)
	home, ext := t.TempDir(), t.TempDir()
	if _, err := doInstall(t, home, c, []string{"base"}, []string{"claude"}, false); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(home, ".agents/skills/base-x")
	mustWrite(t, filepath.Join(ext, "SKILL.md"), "---\nname: base-x\n---\n")
	mustWrite(t, filepath.Join(ext, "references/r.md"), "ref\n")
	if err := os.RemoveAll(skill); err != nil {
		t.Fatal(err)
	}
	symlink(t, ext, skill)
	_, kept, err := Uninstall(home, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(kept, " "), ".agents/skills/base-x/SKILL.md") {
		t.Fatalf("kept %v", kept)
	}
	if !exists(ext, "SKILL.md") || !exists(ext, "references/r.md") {
		t.Fatal("deleted from external dir")
	}
}

func TestPartialApplyPersistsLock(t *testing.T) {
	c := fixture(t)
	home := t.TempDir()
	sel, err := c.Select([]string{"base"}, []string{"claude"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	spec, err := Render(home, catalog.Source{Name: "src", URL: "https://example.com/sets", Ref: "main"}, "abc123", sel)
	if err != nil {
		t.Fatal(err)
	}
	p, err := PlanInstall(home, spec, false)
	if err != nil {
		t.Fatal(err)
	}
	// The user's file turns unreadable after planning: Apply fails mid-way.
	mustWrite(t, filepath.Join(home, ".claude/settings.json"), "{not json")
	if err := p.Apply(); err == nil {
		t.Fatal("want error")
	}
	l, ok, err := ReadLock(home)
	if err != nil || !ok {
		t.Fatalf("no partial lock: %v %v", ok, err)
	}
	if _, ok := l.Sets["base"].Files[".agents/skills/base-x/SKILL.md"]; !ok {
		t.Fatalf("lock lacks written file: %+v", l)
	}
	if !exists(home, ".agents/skills/base-x/SKILL.md") {
		t.Fatal("file missing")
	}
	// Uninstall now tracks what was written.
	if _, _, err := Uninstall(home, false); err != nil {
		t.Fatal(err)
	}
	if exists(home, ".agents/skills/base-x/SKILL.md") {
		t.Fatal("orphaned file")
	}
}

func TestSymlinkedInstructionFileRejected(t *testing.T) {
	c := fixture(t)
	home, ext := t.TempDir(), t.TempDir()
	target := filepath.Join(ext, "AGENTS.md")
	mustWrite(t, target, "mine\n")
	symlink(t, target, filepath.Join(home, ".pi/agent/AGENTS.md"))
	_, err := doInstall(t, home, c, []string{"base"}, []string{"pi"}, true)
	if err == nil || !strings.Contains(err.Error(), ".pi/agent/AGENTS.md is a symlink") {
		t.Fatalf("err %v", err)
	}
	if mustRead(t, target) != "mine\n" {
		t.Fatal("edited through symlink")
	}
	// A symlinked parent directory is refused too.
	home2 := t.TempDir()
	symlink(t, ext, filepath.Join(home2, ".pi"))
	if _, err := doInstall(t, home2, c, []string{"base"}, []string{"pi"}, true); err == nil {
		t.Fatal("symlinked parent accepted")
	}
	if exists(ext, "agent") {
		t.Fatal("wrote into symlinked parent")
	}
}

func TestParseTOMLTableHeader(t *testing.T) {
	for in, want := range map[string]string{
		"[ packs ] # mine":       "packs",
		"[packs]":                "packs",
		`[mcp_servers."base-x"]`: "mcp_servers.base-x",
		"[mcp_servers.base-x]":   "mcp_servers.base-x",
		"[ a . 'b c' ]":          "a.b c",
		`[a."x#y"] # c`:          "a.x#y",
	} {
		if got, ok := parseTOMLTableHeader(in); !ok || got != want {
			t.Errorf("%q: got %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"[[packs]]", "packs = [1]", "[packs", "[a] b", "# [a]"} {
		if got, ok := parseTOMLTableHeader(in); ok {
			t.Errorf("%q parsed as %q", in, got)
		}
	}
}

func TestNoDuplicateTablesOnVariantHeaders(t *testing.T) {
	home := t.TempDir()
	dcg := filepath.Join(home, "d.toml")
	mustWrite(t, dcg, "[ packs ] # mine\nenabled = [\"x\"]\n")
	if err := putEntry(home, EntrySpec{OwnedEntry: OwnedEntry{File: "d.toml", Kind: KindDCGPack, Name: "core.git"}}); err != nil {
		t.Fatal(err)
	}
	got := mustRead(t, dcg)
	if strings.Count(got, "packs") != 1 || !strings.Contains(got, `"core.git"`) {
		t.Fatalf("dcg:\n%s", got)
	}
	cfg := filepath.Join(home, "c.toml")
	mustWrite(t, cfg, "[mcp_servers.\"base-x\"]\ncommand = \"old\"\n")
	e := EntrySpec{OwnedEntry: OwnedEntry{File: "c.toml", Kind: KindMCP, Name: "base-x"}, MCPCommand: "new"}
	if err := putEntry(home, e); err != nil {
		t.Fatal(err)
	}
	got = mustRead(t, cfg)
	if strings.Count(got, "base-x") != 1 || !strings.Contains(got, `"new"`) {
		t.Fatalf("mcp:\n%s", got)
	}
	if err := removeEntry(home, e.OwnedEntry); err != nil {
		t.Fatal(err)
	}
	if exists(home, "c.toml") {
		t.Fatalf("not removed:\n%s", mustRead(t, cfg))
	}
}

func TestHasChangesFalseOnNoop(t *testing.T) {
	c := fixture(t)
	home := t.TempDir()
	// The user already enables a pack the set wants.
	mustWrite(t, filepath.Join(home, ".config/dcg/config.toml"), "[packs]\nenabled = [\"core.git\"]\n")
	for _, sets := range [][]string{{"base"}, {"dev"}} {
		for i := 0; i < 2; i++ {
			if _, err := doInstall(t, home, c, sets, []string{"claude"}, false); err != nil {
				t.Fatal(err)
			}
		}
		sel, err := c.Select(sets, []string{"claude"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		spec, err := Render(home, catalog.Source{Name: "src", URL: "https://example.com/sets", Ref: "main"}, "abc123", sel)
		if err != nil {
			t.Fatal(err)
		}
		p, err := PlanInstall(home, spec, false)
		if err != nil {
			t.Fatal(err)
		}
		if p.HasChanges() {
			t.Fatalf("%v: no-op reports changes: %s", sets, p)
		}
	}
	if !strings.Contains(mustRead(t, filepath.Join(home, ".config/dcg/config.toml")), "core.git") {
		t.Fatal("user pack lost")
	}
}

func TestMCPRemoveKeepsNextTableComment(t *testing.T) {
	data := "[mcp_servers.a]\ncommand = \"x\"\n\n# other server\n[mcp_servers.o]\ncommand = \"y\"\n"
	got := string(tomlRemoveMCP([]byte(data), "a"))
	want := "# other server\n[mcp_servers.o]\ncommand = \"y\"\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	e := EntrySpec{OwnedEntry: OwnedEntry{Name: "a"}, MCPCommand: "z"}
	got = string(tomlPutMCP([]byte(data), e))
	if !strings.Contains(got, "\n# other server\n[mcp_servers.o]") || !strings.Contains(got, `"z"`) {
		t.Fatalf("put:\n%s", got)
	}
}
