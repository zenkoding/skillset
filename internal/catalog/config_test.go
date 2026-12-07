package catalog

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zenkoding/skillset/internal/install"
)

func TestConfigRoundTrip(t *testing.T) {
	home := t.TempDir()
	if _, ok, err := ReadConfig(home); ok || err != nil {
		t.Fatalf("ReadConfig on empty home = %v, %v", ok, err)
	}
	src := Source{Name: "skillset", URL: "https://github.com/zenkoding/skillset", Ref: "feature/x"}
	want := Config{Schema: 1, Hosts: []string{"claude", "codex"}, Sets: []string{"base", "dcg"}, Sources: []Source{src}}
	if err := WriteConfig(home, Config{Hosts: []string{"codex", "claude"}, Sets: []string{"dcg", "base"}, Sources: []Source{src}}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := ReadConfig(home)
	if err != nil || !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadConfig = %+v, %v, %v; want %+v", got, ok, err, want)
	}
}

// The config is merge-friendly: a fixed key order, sorted lists and no
// timestamps, so the same choices always give the same bytes.
func TestWriteConfigFormat(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want string
	}{
		{
			name: "git source",
			cfg: Config{
				Hosts:   []string{"codex", "claude"},
				Sets:    []string{"product", "base", "development"},
				Sources: []Source{{Name: "skillset", URL: "https://github.com/zenkoding/skillset", Ref: "main"}},
			},
			want: "# Managed by skillset. Change it with `skillset install`.\n" +
				"schema = 1\n" +
				"hosts = [\"claude\", \"codex\"]\n" +
				"sets = [\"base\", \"development\", \"product\"]\n" +
				"\n" +
				"[[sources]]\n" +
				"name = \"skillset\"\n" +
				"url = \"https://github.com/zenkoding/skillset\"\n" +
				"ref = \"main\"\n",
		},
		{
			name: "local source",
			cfg: Config{
				Hosts:   []string{"claude"},
				Sets:    []string{"base"},
				Sources: []Source{{Name: "mine", Path: "/src/mine"}},
			},
			want: "# Managed by skillset. Change it with `skillset install`.\n" +
				"schema = 1\n" +
				"hosts = [\"claude\"]\n" +
				"sets = [\"base\"]\n" +
				"\n" +
				"[[sources]]\n" +
				"name = \"mine\"\n" +
				"path = \"/src/mine\"\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			for range 2 {
				if err := WriteConfig(home, tt.cfg); err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(ConfigPath(home))
				if err != nil {
					t.Fatal(err)
				}
				if string(got) != tt.want {
					t.Fatalf("config =\n%s\nwant\n%s", got, tt.want)
				}
			}
		})
	}
}

func TestReadConfig(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		want  Config
		error string
	}{
		{name: "old format", body: "hosts = [\"claude\"]\nsets = [\"base\"]\n", want: Config{Hosts: []string{"claude"}, Sets: []string{"base"}}},
		{name: "unknown key", body: "sets = [\"a\"]\ncolour = 1\n", error: "unknown keys"},
		{name: "newer schema", body: "schema = 2\n", error: "schema 2"},
		{
			name:  "two sources",
			body:  "schema = 1\n[[sources]]\nname = \"a\"\npath = \"/a\"\n[[sources]]\nname = \"b\"\npath = \"/b\"\n",
			error: "one source",
		},
		{name: "url and path", body: "schema = 1\n[[sources]]\nname = \"a\"\npath = \"/a\"\nurl = \"https://x/y\"\nref = \"main\"\n", error: "url or a path"},
		{name: "neither url nor path", body: "schema = 1\n[[sources]]\nname = \"a\"\n", error: "url or a path"},
		{name: "url without ref", body: "schema = 1\n[[sources]]\nname = \"a\"\nurl = \"https://x/y\"\n", error: "no ref"},
		{name: "path with ref", body: "schema = 1\n[[sources]]\nname = \"a\"\npath = \"/a\"\nref = \"main\"\n", error: "no ref"},
		{name: "no name", body: "schema = 1\n[[sources]]\npath = \"/a\"\n", error: "no name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			write(t, ConfigPath(home), tt.body)
			got, ok, err := ReadConfig(home)
			if tt.error != "" {
				if err == nil || !strings.Contains(err.Error(), tt.error) {
					t.Fatalf("error = %v, want %q", err, tt.error)
				}
				return
			}
			if err != nil || !ok || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ReadConfig = %+v, %v, %v; want %+v", got, ok, err, tt.want)
			}
		})
	}
}

func TestLoadLocal(t *testing.T) {
	c := &Catalog{Sets: map[string]*Set{"base": {Name: "base"}}}
	tests := []struct {
		name         string
		files        map[string]string // under HOME
		instructions string            // the set's instructions content; "-" when no set is expected
		error        string
	}{
		{"no dir", nil, "-", ""},
		{"no manifest", map[string]string{LocalDir + "/instructions.md": "mine\n"}, "mine\n", ""},
		{"manifest", map[string]string{LocalDir + "/set.toml": "name = \"local\"\nversion = \"0.1.0\"\nrequires = [\"base\"]", LocalDir + "/instructions.md": "mine\n"}, "mine\n", ""},
		{"wrong name", map[string]string{LocalDir + "/set.toml": "name = \"mine\"\nversion = \"0.1.0\""}, "", `name must be "local"`},
		{"manifest without version", map[string]string{LocalDir + "/set.toml": `name = "local"`}, "", "missing version"},
		{"unknown requirement", map[string]string{LocalDir + "/set.toml": "name = \"local\"\nversion = \"0.1.0\"\nrequires = [\"x\"]"}, "", `unknown set "x"`},
		{"old layout", map[string]string{LocalDir + "/shared.md": "mine\n"}, "", "shared.md is not part of a set"},
		{"unprefixed skill", map[string]string{LocalDir + "/skills/mine/SKILL.md": "---\nname: mine\n---\n"}, "", `skill mine must be named "local-<name>"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := catalogOf(t, tt.files)
			s, err := c.LoadLocal(home)
			if tt.error != "" {
				if err == nil || !strings.Contains(err.Error(), tt.error) {
					t.Fatalf("error = %v, want %q", err, tt.error)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.instructions == "-" {
				if s != nil {
					t.Fatalf("got set %+v, want none", s)
				}
				return
			}
			data, err := os.ReadFile(s.Instructions)
			if err != nil || string(data) != tt.instructions {
				t.Fatalf("instructions = %q, %v; want %q", data, err, tt.instructions)
			}
		})
	}
}

func TestSelect(t *testing.T) {
	c := &Catalog{Sets: map[string]*Set{
		"base": {Name: "base"},
		"dcg":  {Name: "dcg", Requires: []string{"base"}},
		"misc": {Name: "misc"},
	}}
	local := &Set{Name: LocalName, Requires: []string{"misc"}}
	tests := []struct {
		name  string
		names []string
		hosts []string
		local *Set
		sets  string
		host  string
	}{
		{"defaults to everything", nil, nil, nil, "base,dcg,misc", "claude,codex,pi"},
		{"requires added", []string{"dcg"}, []string{"codex"}, nil, "base,dcg", "codex"},
		{"local last with its requires", []string{"dcg"}, nil, local, "base,dcg,misc,local", "claude,codex,pi"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sel, err := c.Select(tt.names, tt.hosts, tt.local)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, s := range sel.Sets {
				names = append(names, s.Name)
			}
			if got := strings.Join(names, ","); got != tt.sets {
				t.Fatalf("sets = %s, want %s", got, tt.sets)
			}
			if got := strings.Join(sel.Hosts, ","); got != tt.host {
				t.Fatalf("hosts = %s, want %s", got, tt.host)
			}
		})
	}
}

// TestHostsAndLocal installs for Codex only, with a local set, and checks
// that nothing Claude-only lands and the local part comes last.
func TestHostsAndLocal(t *testing.T) {
	root := catalogOf(t, map[string]string{
		"sets/base/set.toml":               manifest("base"),
		"sets/base/instructions.md":        "base\n",
		"sets/base/hooks/line.sh":          "",
		"sets/base/dcg/pack.yaml":          "",
		"sets/base/output-styles/dry.md":   "",
		"sets/base/skills/base-x/SKILL.md": skill("base-x"),
	})
	home := catalogOf(t, map[string]string{
		LocalDir + "/instructions.md":         "mine\n",
		LocalDir + "/skills/local-y/SKILL.md": skill("local-y"),
	})
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	local, err := c.LoadLocal(home)
	if err != nil {
		t.Fatal(err)
	}
	sel, err := c.Select(nil, []string{"codex"}, local)
	if err != nil {
		t.Fatal(err)
	}
	src, err := c.Source(sel.Sets, sel.Hosts)
	if err != nil {
		t.Fatal(err)
	}
	p, err := install.MakeSourcePlan(src, home)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Apply(); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		path string
		want string // "" means must not exist
	}{
		{".codex/AGENTS.md", "base\nmine\n"},
		{".codex/skills/base-x/SKILL.md", skill("base-x")},
		{".agents/skills/local-y/SKILL.md", skill("local-y")},
		{".config/dcg/packs/pack.yaml", "\x00"},
		{".claude/CLAUDE.md", ""},
		{".claude/skills/base-x", ""},
		{".claude/hooks/line.sh", ""},
		{".claude/output-styles/dry.md", ""},
		{".claude/settings.json", ""},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(home, tt.path))
			switch {
			case tt.want == "":
				if err == nil {
					t.Fatalf("%s should not be installed", tt.path)
				}
			case err != nil:
				t.Fatal(err)
			case tt.want != "\x00" && string(data) != tt.want:
				t.Fatalf("%s = %q, want %q", tt.path, data, tt.want)
			}
		})
	}
	// A second plan sees the local links as ours: nothing to do.
	p, err = install.MakeSourcePlan(src, home)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.String(), "0 to link") || len(p.Remove)+len(p.Kept)+len(p.Clashes) > 0 {
		t.Fatalf("second plan not clean:\n%s", p)
	}
}
