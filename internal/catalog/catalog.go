// Package catalog reads sets from a catalog directory and turns a selection
// of them into an install.Source.
//
// A set is one self-contained directory, sets/<name>/, and holds nothing
// outside this layout (docs/rfcs/2026-11-10-config-and-set-formats.md):
//
//	sets/<name>/
//	  set.toml                  name, version, description, requires, hooks, mcp, dcg
//	  instructions.md           instructions for every host
//	  instructions.<host>.md    optional, one host only
//	  skills/<name>-<skill>/    one directory per skill, prefixed with the set name
//	  hooks/                    scripts the manifest's hooks run
//	  dcg/*.yaml                destructive_command_guard packs
//	  output-styles/*.md        Claude output styles
//
// Reference files several skills share live once in shared/ at the catalog
// root; SyncShared copies them into the skills that link them.
package catalog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/zenkoding/skillset/internal/install"
)

// SetsDir holds the sets, relative to the catalog root.
const SetsDir = "sets"

// SharedDir holds reference files several skills link, relative to the
// catalog root. SyncShared copies each into the skills that link it.
const SharedDir = "shared"

// Manifest is a set's set.toml file name.
const Manifest = "set.toml"

// Hosts are the hosts sets install for.
var Hosts = []string{"claude", "codex", "pi"}

// HookEvents are the hook events a set may use: Claude's names, which Codex
// accepts unchanged.
var HookEvents = []string{
	"Notification", "PermissionRequest", "PostToolUse", "PreCompact", "PreToolUse",
	"SessionEnd", "SessionStart", "Stop", "SubagentStop", "UserPromptSubmit",
}

// Set is one set: its manifest plus the parts found in its directory, with
// paths made absolute.
type Set struct {
	Name        string         `toml:"name"`
	Version     string         `toml:"version"`
	Description string         `toml:"description"`
	Requires    []string       `toml:"requires"`
	Hooks       []Hook         `toml:"hooks"`
	MCP         map[string]MCP `toml:"mcp"`
	DCG         DCG            `toml:"dcg"`

	Dir              string            `toml:"-"`
	Instructions     string            `toml:"-"` // instructions.md, or ""
	HostInstructions map[string]string `toml:"-"` // host -> instructions.<host>.md
	SkillsDir        string            `toml:"-"` // skills/, or ""
	Skills           []string          `toml:"-"` // skill names, sorted
	HookFiles        []string          `toml:"-"` // files in hooks/
	Packs            []string          `toml:"-"` // files in dcg/
	OutputStyles     []string          `toml:"-"` // files in output-styles/
}

// Hook runs a script from the set's hooks/ directory on a host event.
type Hook struct {
	Event   string `toml:"event"`
	Matcher string `toml:"matcher"`
	Command string `toml:"command"` // relative to the set, under hooks/
}

// MCP is an MCP server the set installs, under <set>-<name>.
type MCP struct {
	Command string   `toml:"command"`
	Args    []string `toml:"args"`
}

// DCG lists the built-in dcg packs a set enables.
type DCG struct {
	Enabled []string `toml:"enabled"`
}

// Catalog is a directory of sets.
type Catalog struct {
	Root string
	Sets map[string]*Set
}

// Names lists the catalog's set names, sorted.
func (c *Catalog) Names() []string {
	names := make([]string, 0, len(c.Sets))
	for n := range c.Sets {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Load reads and validates every root/sets/*/.
func Load(root string) (*Catalog, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(root, SetsDir))
	if err != nil {
		return nil, err
	}
	c := &Catalog{Root: root, Sets: map[string]*Set{}}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		s, err := LoadSet(filepath.Join(root, SetsDir, e.Name()))
		if err != nil {
			return nil, err
		}
		if s.Name != e.Name() {
			return nil, fmt.Errorf("set %s: name %q differs from directory", e.Name(), s.Name)
		}
		c.Sets[s.Name] = s
	}
	for _, s := range c.Sets {
		for _, r := range s.Requires {
			if c.Sets[r] == nil {
				return nil, fmt.Errorf("set %s requires unknown set %q", s.Name, r)
			}
		}
	}
	return c, nil
}

// LoadSet reads dir/set.toml and validates the set directory.
func LoadSet(dir string) (*Set, error) {
	s := &Set{Dir: dir}
	md, err := toml.DecodeFile(filepath.Join(dir, Manifest), s)
	if err != nil {
		return nil, err
	}
	if keys := md.Undecoded(); len(keys) > 0 {
		return nil, fmt.Errorf("%s: unknown keys %v", filepath.Join(dir, Manifest), keys)
	}
	if s.Name == "" {
		return nil, fmt.Errorf("%s: missing name", filepath.Join(dir, Manifest))
	}
	if s.Version == "" {
		return nil, fmt.Errorf("set %s: missing version", s.Name)
	}
	if _, ok := ParseVersion(s.Version); !ok {
		return nil, fmt.Errorf("set %s: version %q is not MAJOR.MINOR.PATCH", s.Name, s.Version)
	}
	return s, s.scan()
}

// ignored are file names a set may hold that are never installed.
var ignored = map[string]bool{".DS_Store": true}

// scan checks the set directory against the layout and records its parts.
func (s *Set) scan() error {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("set %s: "+format, append([]any{s.Name}, args...)...)
	}
	if err := noSymlinks(s.Dir); err != nil {
		return fail("%v", err)
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return err
	}
	s.HostInstructions = map[string]string{}
	for _, e := range entries {
		name, path := e.Name(), filepath.Join(s.Dir, e.Name())
		switch {
		case ignored[name]:
		case name == Manifest && !e.IsDir():
		case name == "instructions.md" && !e.IsDir():
			s.Instructions = path
		case !e.IsDir() && hostInstructions(name) != "":
			s.HostInstructions[hostInstructions(name)] = path
		case name == "skills" && e.IsDir():
			s.SkillsDir = path
			if s.Skills, err = s.scanSkills(path); err != nil {
				return err
			}
		case name == "hooks" && e.IsDir():
			if s.HookFiles, err = files(path, ""); err != nil {
				return fail("%v", err)
			}
		case name == "dcg" && e.IsDir():
			if s.Packs, err = files(path, ".yaml"); err != nil {
				return fail("%v", err)
			}
		case name == "output-styles" && e.IsDir():
			if s.OutputStyles, err = files(path, ".md"); err != nil {
				return fail("%v", err)
			}
		default:
			return fail("%s is not part of a set: a set holds set.toml, instructions, skills/, hooks/, dcg/ and output-styles/", name)
		}
	}
	for i, h := range s.Hooks {
		if !contains(HookEvents, h.Event) {
			return fail("hook %d: unknown event %q; use one of %s", i+1, h.Event, strings.Join(HookEvents, ", "))
		}
		if !contains(s.HookFiles, filepath.Join(s.Dir, filepath.FromSlash(h.Command))) || !strings.HasPrefix(h.Command, "hooks/") {
			return fail("hook %d: command must name a file in hooks/, got %q", i+1, h.Command)
		}
	}
	for _, name := range sortedKeys(s.MCP) {
		if !mcpName.MatchString(name) {
			return fail("mcp server %q: use lowercase letters, digits and dashes", name)
		}
		if s.MCP[name].Command == "" {
			return fail("mcp server %s: missing command", name)
		}
	}
	for _, p := range s.DCG.Enabled {
		if strings.TrimSpace(p) == "" {
			return fail("dcg: empty pack name")
		}
	}
	return nil
}

// scanSkills checks that every entry in dir is a skill directory named
// <set>-<name> whose SKILL.md frontmatter carries the same name.
func (s *Set) scanSkills(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		switch {
		case ignored[name]:
			continue
		case !e.IsDir():
			return nil, fmt.Errorf("set %s: skills/%s: a skill must be a directory", s.Name, name)
		case !strings.HasPrefix(name, s.Name+"-") || name == s.Name+"-":
			return nil, fmt.Errorf("set %s: skill %s must be named %q", s.Name, name, s.Name+"-<name>")
		}
		md := filepath.Join(dir, name, "SKILL.md")
		if _, err := os.Stat(md); errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("set %s: skills/%s has no SKILL.md", s.Name, name)
		}
		fm, err := install.FrontmatterName(md)
		if err != nil {
			return nil, err
		}
		if fm != name {
			return nil, fmt.Errorf("set %s: skills/%s/SKILL.md: frontmatter name %q differs from directory %s", s.Name, name, fm, name)
		}
		names = append(names, name)
	}
	return names, nil
}

var mcpName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// hostInstructions returns host for instructions.<host>.md, or "".
func hostInstructions(name string) string {
	h, ok := strings.CutPrefix(name, "instructions.")
	if !ok {
		return ""
	}
	h, ok = strings.CutSuffix(h, ".md")
	if !ok || !contains(Hosts, h) {
		return ""
	}
	return h
}

// files lists the regular files directly in dir, each ending in ext unless
// ext is empty. A subdirectory is an error.
func files(dir, ext string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	base := filepath.Base(dir)
	var out []string
	for _, e := range entries {
		switch {
		case ignored[e.Name()]:
			continue
		case e.IsDir():
			return nil, fmt.Errorf("%s/%s: only files belong here", base, e.Name())
		case ext != "" && filepath.Ext(e.Name()) != ext:
			return nil, fmt.Errorf("%s/%s: expected a %s file", base, e.Name(), ext)
		}
		out = append(out, filepath.Join(dir, e.Name()))
	}
	return out, nil
}

// noSymlinks fails on the first symlink under dir: a set must not reach
// outside itself.
func noSymlinks(dir string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			rel, _ := filepath.Rel(dir, path)
			return fmt.Errorf("%s is a symlink; a set holds only its own files", rel)
		}
		return nil
	})
}

// Version is a parsed MAJOR.MINOR.PATCH version.
type Version [3]int

var versionRE = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// ParseVersion parses a MAJOR.MINOR.PATCH version without leading zeros.
func ParseVersion(s string) (Version, bool) {
	m := versionRE.FindStringSubmatch(s)
	if m == nil {
		return Version{}, false
	}
	var v Version
	for i := range v {
		if _, err := fmt.Sscan(m[i+1], &v[i]); err != nil {
			return Version{}, false
		}
	}
	return v, true
}

// Less reports whether v is lower than w.
func (v Version) Less(w Version) bool {
	for i := range v {
		if v[i] != w[i] {
			return v[i] < w[i]
		}
	}
	return false
}

// Resolve returns the named sets plus everything they require, each after
// the sets it requires; ties keep name order.
func (c *Catalog) Resolve(names []string) ([]*Set, error) {
	var out []*Set
	const (
		visiting = 1
		done     = 2
	)
	state := map[string]int{}
	var visit func(name string, path []string) error
	visit = func(name string, path []string) error {
		s := c.Sets[name]
		if s == nil {
			return fmt.Errorf("unknown set %q", name)
		}
		switch state[name] {
		case done:
			return nil
		case visiting:
			return fmt.Errorf("requires cycle: %s", strings.Join(append(path, name), " -> "))
		}
		state[name] = visiting
		reqs := append([]string(nil), s.Requires...)
		sort.Strings(reqs)
		for _, r := range reqs {
			if err := visit(r, append(path, name)); err != nil {
				return err
			}
		}
		state[name] = done
		out = append(out, s)
		return nil
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	for _, n := range sorted {
		if err := visit(n, nil); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// HostSkillDirs are the HOME-relative skill directories each host reads.
var HostSkillDirs = map[string][]string{
	"claude": {".claude/skills"},
	"codex":  {".codex/skills", ".agents/skills"},
}

// Home directories the current installer links set files into, until the
// per-host renderers replace it.
const (
	hookHome        = ".claude/hooks"
	packHome        = ".config/dcg/packs"
	outputStyleHome = ".claude/output-styles"
)

// Source turns resolved sets into what the installer installs for hosts:
// per host, each set's instructions then its host instructions; every
// set's skills; on Claude its hook scripts and output styles; and its dcg
// packs. Sets outside the catalog (the local set) are owned roots too.
func (c *Catalog) Source(sets []*Set, hosts []string) (install.Source, error) {
	src := install.Source{Root: c.Root, Instructions: map[string][]string{}, SkillDirs: []string{}}
	want := map[string]bool{}
	for _, h := range hosts {
		if !contains(Hosts, h) {
			return src, fmt.Errorf("unknown host %q", h)
		}
		want[h] = true
	}
	for _, h := range Hosts {
		if want[h] {
			src.SkillDirs = append(src.SkillDirs, HostSkillDirs[h]...)
		}
	}
	owner := map[string]string{} // HOME-relative path -> set
	link := func(s *Set, home, path string) error {
		home = filepath.Join(home, filepath.Base(path))
		if prev, ok := owner[home]; ok {
			return fmt.Errorf("sets %s and %s both install %s", prev, s.Name, home)
		}
		owner[home] = s.Name
		src.Configs = append(src.Configs, install.Config{Home: home, Repo: path})
		return nil
	}
	for _, s := range sets {
		if !strings.HasPrefix(s.Dir, c.Root+string(filepath.Separator)) {
			src.Roots = append(src.Roots, s.Dir)
		}
		for _, h := range Hosts {
			if !want[h] {
				continue
			}
			if s.Instructions != "" {
				src.Instructions[h] = append(src.Instructions[h], s.Instructions)
			}
			if p := s.HostInstructions[h]; p != "" {
				src.Instructions[h] = append(src.Instructions[h], p)
			}
		}
		if s.SkillsDir != "" {
			src.SkillRoots = append(src.SkillRoots, s.SkillsDir)
		}
		type part struct {
			home  string
			files []string
		}
		parts := []part{{packHome, s.Packs}}
		if want["claude"] {
			parts = append(parts, part{hookHome, s.HookFiles}, part{outputStyleHome, s.OutputStyles})
		}
		for _, part := range parts {
			for _, f := range part.files {
				if err := link(s, part.home, f); err != nil {
					return src, err
				}
			}
		}
	}
	return src, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
