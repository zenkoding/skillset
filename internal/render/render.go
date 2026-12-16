package render

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"

	"github.com/zenkoding/skillset/internal/catalog"
)

// ShareDir holds what sets install that no host reads directly (hook
// scripts, dcg packs, merged instructions), relative to home.
const ShareDir = ".local/share/skillset"

const skillsHome = ".agents/skills"

// Well-known files the renderers edit, relative to home.
const (
	claudeSettings = ".claude/settings.json"
	claudeJSON     = ".claude.json"
	claudeMD       = ".claude/CLAUDE.md"
	codexHooks     = ".codex/hooks.json"
	codexConfig    = ".codex/config.toml"
	codexMD        = ".codex/AGENTS.md"
	piMCP          = ".pi/agent/mcp.json"
	piMD           = ".pi/agent/AGENTS.md"
	dcgConfig      = ".config/dcg/config.toml"
)

// FileSpec is a file to place, at a home-relative slash path.
type FileSpec struct {
	Path string
	Data []byte
	Mode fs.FileMode
}

// LinkSpec is a symlink to place at a home-relative path.
type LinkSpec struct {
	Path   string
	Target string
}

// EntrySpec is an entry to add to a file the user also edits. Command and
// Args are the MCP server's; hooks and others use the OwnedEntry fields.
type EntrySpec struct {
	OwnedEntry
	MCPCommand string
	MCPArgs    []string
}

// SetSpec is what one set installs.
type SetSpec struct {
	Version string
	Files   []FileSpec
	Links   []LinkSpec
	Entries []EntrySpec
}

// Spec is everything an install wants on disk.
type Spec struct {
	Sources map[string]SourceLock
	Sets    map[string]*SetSpec
	Order   []string // set names, in dependency order
	Skipped []string
	Notes   []string
}

// Render computes what installing sel from src at commit places under home.
func Render(home string, src catalog.Source, commit string, sel catalog.Selection) (*Spec, error) {
	sp := &Spec{
		Sources: map[string]SourceLock{src.Name: {URL: src.URL, Ref: src.Ref, Commit: commit}},
		Sets:    map[string]*SetSpec{},
	}
	if len(sel.Sets) == 0 {
		return sp, nil
	}
	share := filepath.Join(home, ShareDir)
	owner := map[string]string{}
	for _, s := range sel.Sets {
		sp.Sets[s.Name] = &SetSpec{Version: s.Version}
		sp.Order = append(sp.Order, s.Name)
	}
	// carrier owns the files that belong to no one set.
	carrier := sp.Sets[sel.Sets[0].Name]
	if b, ok := sp.Sets["base"]; ok {
		carrier = b
	}
	addFile := func(ss *SetSpec, set, path string, data []byte, mode fs.FileMode) error {
		if prev, ok := owner[path]; ok {
			return fmt.Errorf("sets %s and %s both install %s", prev, set, path)
		}
		owner[path] = set
		ss.Files = append(ss.Files, FileSpec{Path: path, Data: data, Mode: mode})
		return nil
	}
	has := func(h string) bool {
		for _, x := range sel.Hosts {
			if x == h {
				return true
			}
		}
		return false
	}
	copyFiles := func(s *Set, dst string, files []string, mode fs.FileMode) error {
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			if err := addFile(sp.Sets[s.Name], s.Name, dst+"/"+filepath.Base(f), data, mode); err != nil {
				return err
			}
		}
		return nil
	}
	for _, s := range sel.Sets {
		ss := sp.Sets[s.Name]
		for _, skill := range s.Skills {
			root := filepath.Join(s.SkillsDir, skill)
			err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || d.Name() == ".DS_Store" {
					return err
				}
				info, err := d.Info()
				if err != nil {
					return err
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				rel, err := filepath.Rel(s.SkillsDir, p)
				if err != nil {
					return err
				}
				mode := fs.FileMode(0o644)
				if info.Mode()&0o111 != 0 {
					mode = 0o755
				}
				return addFile(ss, s.Name, skillsHome+"/"+filepath.ToSlash(rel), data, mode)
			})
			if err != nil {
				return nil, fmt.Errorf("set %s: %w", s.Name, err)
			}
		}
		if err := copyFiles(s, ShareDir+"/"+s.Name+"/hooks", s.HookFiles, 0o755); err != nil {
			return nil, err
		}
		if err := copyFiles(s, ShareDir+"/"+s.Name+"/dcg", s.Packs, 0o644); err != nil {
			return nil, err
		}
		for _, p := range s.DCG.Enabled {
			ss.Entries = append(ss.Entries, EntrySpec{OwnedEntry: OwnedEntry{File: dcgConfig, Kind: KindDCGPack, Name: p}})
		}
		if len(s.Packs) > 0 {
			ss.Entries = append(ss.Entries, EntrySpec{OwnedEntry: OwnedEntry{
				File: dcgConfig, Kind: KindDCGCustomPath,
				Value: filepath.Join(share, s.Name, "dcg", "*.yaml"),
			}})
		}
		if has("claude") {
			for _, skill := range s.Skills {
				ss.Links = append(ss.Links, LinkSpec{Path: ".claude/skills/" + skill, Target: filepath.Join(home, skillsHome, skill)})
			}
			if err := copyFiles(s, ".claude/output-styles", s.OutputStyles, 0o644); err != nil {
				return nil, err
			}
		}
		if has("pi") {
			if err := copyFiles(s, ".pi/agent/prompts", s.OutputStyles, 0o644); err != nil {
				return nil, err
			}
		}
		if has("codex") {
			for _, f := range s.OutputStyles {
				sp.Skipped = append(sp.Skipped, "codex: skipped output-style "+filepath.Base(f))
			}
		}
		for _, h := range s.Hooks {
			cmd := filepath.Join(share, s.Name, filepath.FromSlash(h.Command))
			e := EntrySpec{OwnedEntry: OwnedEntry{Kind: KindHook, Event: h.Event, Matcher: h.Matcher, Command: cmd}}
			if has("claude") {
				e.File = claudeSettings
				ss.Entries = append(ss.Entries, e)
			}
			if has("codex") {
				e.File = codexHooks
				ss.Entries = append(ss.Entries, e)
			}
			if has("pi") {
				sp.Skipped = append(sp.Skipped, "pi: skipped hook "+filepath.Base(h.Command))
			}
		}
		for _, name := range sortedMCP(s) {
			m := s.MCP[name]
			key := s.Name + "-" + name
			for _, f := range []struct{ host, file string }{{"claude", claudeJSON}, {"codex", codexConfig}, {"pi", piMCP}} {
				if has(f.host) {
					ss.Entries = append(ss.Entries, EntrySpec{
						OwnedEntry: OwnedEntry{File: f.file, Kind: KindMCP, Name: key},
						MCPCommand: m.Command, MCPArgs: m.Args,
					})
				}
			}
		}
	}
	if has("codex") {
		for _, s := range sel.Sets {
			if len(s.Hooks) > 0 {
				sp.Notes = append(sp.Notes, "codex: trust installed hooks in /hooks")
				break
			}
		}
	}
	instr := []struct{ host, md, ref string }{
		{"claude", claudeMD, "@" + filepath.Join(share, "instructions.claude.md")},
		{"codex", codexMD, "Read " + filepath.Join(share, "instructions.codex.md") + " at session start."},
		{"pi", piMD, "Read " + filepath.Join(share, "instructions.pi.md") + " at session start."},
	}
	for _, in := range instr {
		if !has(in.host) {
			continue
		}
		var merged []byte
		for _, s := range sel.Sets {
			for _, p := range []string{s.Instructions, s.HostInstructions[in.host]} {
				if p == "" {
					continue
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return nil, err
				}
				merged = append(merged, data...)
			}
		}
		if len(merged) == 0 {
			continue
		}
		path := ShareDir + "/instructions." + in.host + ".md"
		if err := addFile(carrier, "base", path, merged, 0o644); err != nil {
			return nil, err
		}
		carrier.Entries = append(carrier.Entries, EntrySpec{OwnedEntry: OwnedEntry{File: in.md, Kind: KindInstructions, Value: in.ref}})
	}
	sort.Strings(sp.Skipped)
	sp.Skipped = dedupe(sp.Skipped)
	return sp, nil
}

func sortedMCP(s *Set) []string {
	names := make([]string, 0, len(s.MCP))
	for n := range s.MCP {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func dedupe(s []string) []string {
	var out []string
	for i, v := range s {
		if i == 0 || v != s[i-1] {
			out = append(out, v)
		}
	}
	return out
}

// Set is the catalog set type, aliased for brevity.
type Set = catalog.Set
