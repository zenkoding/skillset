package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstructionRef(t *testing.T) {
	const line = "@/h/x.md"
	tests := []struct {
		name, in, wantPut, wantRemoved string
	}{
		{"missing file", "", line + "\n", ""},
		{"user text kept", "# mine\nhello", "# mine\nhello\n" + line + "\n", "# mine\nhello\n"},
		{"already there", "a\n" + line + "\nb\n", "a\n" + line + "\nb\n", "a\nb\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, "f.md")
			if tt.in != "" {
				mustWrite(t, path, tt.in)
			}
			e := EntrySpec{OwnedEntry: OwnedEntry{File: "f.md", Kind: KindInstructions, Value: line}}
			for i := 0; i < 2; i++ { // idempotent
				if err := putEntry(home, e); err != nil {
					t.Fatal(err)
				}
			}
			if got := mustRead(t, path); got != tt.wantPut {
				t.Fatalf("put = %q, want %q", got, tt.wantPut)
			}
			if err := removeEntry(home, e.OwnedEntry); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if tt.wantRemoved == "" {
				if err == nil {
					t.Fatalf("file should be gone, has %q", got)
				}
				return
			}
			if string(got) != tt.wantRemoved {
				t.Fatalf("removed = %q, want %q", got, tt.wantRemoved)
			}
		})
	}
}

func TestHookJSON(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "s.json")
	user := `{"model":"x","big":12345678901234567890,"hooks":{"Stop":[{"hooks":[{"type":"command","command":"mine"}]}],"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"theirs"}]}]}}`
	mustWrite(t, path, user)
	mine := OwnedEntry{File: "s.json", Kind: KindHook, Event: "PreToolUse", Matcher: "Bash", Command: "/h/dcg.sh"}
	bare := OwnedEntry{File: "s.json", Kind: KindHook, Event: "SessionStart", Command: "/h/pk.sh"}
	for _, e := range []OwnedEntry{mine, bare, mine} {
		if err := putEntry(home, EntrySpec{OwnedEntry: e}); err != nil {
			t.Fatal(err)
		}
	}
	got := mustRead(t, path)
	if strings.Count(got, "/h/dcg.sh") != 1 || !strings.Contains(got, "theirs") || !strings.Contains(got, "12345678901234567890") {
		t.Fatalf("after put:\n%s", got)
	}
	if strings.Contains(got[strings.Index(got, "SessionStart"):], `"matcher"`) {
		t.Fatalf("empty matcher written:\n%s", got)
	}
	for _, e := range []OwnedEntry{mine, bare} {
		if err := removeEntry(home, e); err != nil {
			t.Fatal(err)
		}
	}
	got = mustRead(t, path)
	if strings.Contains(got, "dcg.sh") || strings.Contains(got, "SessionStart") || !strings.Contains(got, "theirs") || !strings.Contains(got, `"mine"`) {
		t.Fatalf("after remove:\n%s", got)
	}
}

func TestHookRemoveCleansEmpty(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "h.json")
	mustWrite(t, path, `{"keep":1}`)
	e := OwnedEntry{File: "h.json", Kind: KindHook, Event: "Stop", Command: "/x"}
	if err := putEntry(home, EntrySpec{OwnedEntry: e}); err != nil {
		t.Fatal(err)
	}
	if err := removeEntry(home, e); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, path); strings.Contains(got, "hooks") || !strings.Contains(got, "keep") {
		t.Fatalf("got %s", got)
	}
}

func TestMCPJSON(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude.json")
	mustWrite(t, path, `{"projects":{"a":1},"mcpServers":{"user":{"command":"u"}}}`)
	e := EntrySpec{OwnedEntry: OwnedEntry{File: ".claude.json", Kind: KindMCP, Name: "base-x"}, MCPCommand: "npx", MCPArgs: []string{"-y", "x"}}
	if err := putEntry(home, e); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, path); !strings.Contains(got, `"base-x"`) || !strings.Contains(got, `"user"`) || !strings.Contains(got, `"projects"`) {
		t.Fatalf("got %s", got)
	}
	if err := removeEntry(home, e.OwnedEntry); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, path); strings.Contains(got, "base-x") || !strings.Contains(got, `"user"`) {
		t.Fatalf("got %s", got)
	}
}

func TestMCPTOML(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "c.toml")
	user := "# my config\nmodel = \"o3\"\n\n[mcp_servers.mine]\ncommand = \"m\"\n\n[tui]\nx = 1 # keep\n"
	mustWrite(t, path, user)
	e := EntrySpec{OwnedEntry: OwnedEntry{File: "c.toml", Kind: KindMCP, Name: "base-x"}, MCPCommand: "npx", MCPArgs: []string{"-y", `a"b`}}
	for i := 0; i < 2; i++ {
		if err := putEntry(home, e); err != nil {
			t.Fatal(err)
		}
	}
	got := mustRead(t, path)
	want := user + "\n[mcp_servers.base-x]\ncommand = \"npx\"\nargs = [\"-y\", \"a\\\"b\"]\n"
	if got != want {
		t.Fatalf("put:\n%s\nwant:\n%s", got, want)
	}
	e.MCPCommand = "uvx"
	if err := putEntry(home, e); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, path); !strings.Contains(got, `command = "uvx"`) || strings.Count(got, "base-x") != 1 {
		t.Fatalf("update:\n%s", got)
	}
	if err := removeEntry(home, e.OwnedEntry); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, path); got != user {
		t.Fatalf("remove:\n%q\nwant:\n%q", got, user)
	}
}

const dcgUser = `# my dcg
[packs]
custom_paths = [
    "~/mine/*.yaml",
]

enabled = [
    # core
    "core.git", # always
    "database.redis"
]

[other]
enabled = ["not.ours"]
`

func TestDCG(t *testing.T) {
	tests := []struct {
		name, in string
		entry    OwnedEntry
		wantHas  []string
		wantNot  []string
	}{
		{"new pack multi-line", dcgUser, OwnedEntry{Kind: KindDCGPack, Name: "platform.github"}, []string{`"platform.github",`, `"database.redis",`, "# always", "[other]"}, nil},
		{"pack present", dcgUser, OwnedEntry{Kind: KindDCGPack, Name: "core.git"}, []string{`"core.git", # always`}, nil},
		{"custom path", dcgUser, OwnedEntry{Kind: KindDCGCustomPath, Value: "/h/s/dcg/*.yaml"}, []string{`"/h/s/dcg/*.yaml",`, `"~/mine/*.yaml",`}, nil},
		{"no file", "", OwnedEntry{Kind: KindDCGPack, Name: "a.b"}, []string{"[packs]", `"a.b",`}, nil},
		{"no packs table", "x = 1\n", OwnedEntry{Kind: KindDCGPack, Name: "a.b"}, []string{"x = 1", "[packs]", `"a.b"`}, nil},
		{"one-line array", "[packs]\nenabled = [\"a.a\"] # c\n", OwnedEntry{Kind: KindDCGPack, Name: "a.b"}, []string{`enabled = ["a.a", "a.b"] # c`}, nil},
		{"empty one-line array", "[packs]\nenabled = []\n", OwnedEntry{Kind: KindDCGPack, Name: "a.b"}, []string{`enabled = ["a.b"]`}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, "d.toml")
			if tt.in != "" {
				mustWrite(t, path, tt.in)
			}
			tt.entry.File = "d.toml"
			e := EntrySpec{OwnedEntry: tt.entry}
			present, err := entryPresent(home, e.OwnedEntry)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if err := putEntry(home, e); err != nil {
					t.Fatal(err)
				}
			}
			got := mustRead(t, path)
			for _, w := range tt.wantHas {
				if !strings.Contains(got, w) {
					t.Fatalf("missing %q in:\n%s", w, got)
				}
			}
			if ok, _ := entryPresent(home, e.OwnedEntry); !ok {
				t.Fatalf("not present after put:\n%s", got)
			}
			if present {
				return // not ours to remove
			}
			if err := removeEntry(home, e.OwnedEntry); err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if ok, _ := entryPresent(home, e.OwnedEntry); ok {
				t.Fatalf("still present after remove:\n%s", after)
			}
			if tt.in != "" && tt.name != "no packs table" && !strings.Contains(tt.name, "array") {
				// The comma added after the user's last item stays: it is valid TOML.
				if strings.ReplaceAll(string(after), "\"database.redis\",\n", "\"database.redis\"\n") != tt.in {
					t.Fatalf("remove did not restore:\n%s\nwant:\n%s", after, tt.in)
				}
			}
		})
	}
}

func mustWrite(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
