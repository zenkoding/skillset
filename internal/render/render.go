package render

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zenkoding/skillset/internal/catalog"
)

// ShareDir holds what sets install that no host reads directly (hook
// scripts, dcg packs, merged instructions), relative to home.
const ShareDir = ".local/share/skillset"

const (
	skillsHome   = ".agents/skills"
	repoShare    = ".agents/skillset"
	claudeSkills = ".claude/skills/"
	repoClaudeMD = "CLAUDE.md"
	repoAgentsMD = "AGENTS.md"
	agentsImport = "@AGENTS.md"
)

func shareDir(scope catalog.Scope) string {
	if scope.Kind == catalog.ScopeRepo {
		return repoShare
	}
	return ShareDir
}

// Well-known files the renderers edit, relative to home.
const (
	claudeSettings = ".claude/settings.json"
	claudeJSON     = ".claude.json"
	claudeMD       = ".claude/CLAUDE.md"
	codexHooks     = ".codex/hooks.json"
	codexConfig    = ".codex/config.toml"
	codexMD        = ".codex/AGENTS.md"
	piMCP          = ".pi/agent/mcp.json"
	repoPiMCP      = ".pi/mcp.json"
	repoClaudeMCP  = ".mcp.json"
	piMD           = ".pi/agent/AGENTS.md"
	dcgConfig      = ".config/dcg/config.toml"
	repoDCGConfig  = ".dcg.toml"
)

// FileSpec is a file to place, at a scope-relative slash path.
type FileSpec struct {
	Path string
	Data []byte
	Mode fs.FileMode
}

// LinkSpec is a symlink to place at a scope-relative path.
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
	return RenderScoped(catalog.HomeScope(home), src, commit, sel, nil)
}

// RenderScoped computes the per-host output for scope. confirmImport, when
// provided, asks permission to prepend an import to an existing CLAUDE.md.
func RenderScoped(scope catalog.Scope, src catalog.Source, commit string, sel catalog.Selection, confirmImport func() (bool, error)) (*Spec, error) {
	repo := scope.Kind == catalog.ScopeRepo
	shareRel := shareDir(scope)
	sp := &Spec{
		Sources: map[string]SourceLock{src.Name: {URL: src.URL, Ref: src.Ref, Commit: commit}},
		Sets:    map[string]*SetSpec{},
	}
	if len(sel.Sets) == 0 {
		return sp, nil
	}
	share := filepath.Join(scope.Root, shareRel)
	if repo {
		share = shareRel
	}
	var repoTrust bool
	mcpTargets := []struct{ host, file string }{{"claude", claudeJSON}, {"codex", codexConfig}, {"pi", piMCP}}
	if repo {
		mcpTargets[0].file = repoClaudeMCP
		mcpTargets[2].file = repoPiMCP
	}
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
		if !repo || has("claude") || has("codex") {
			if err := copyFiles(s, shareRel+"/"+s.Name+"/hooks", s.HookFiles, 0o755); err != nil {
				return nil, err
			}
		}
		if err := copyFiles(s, shareRel+"/"+s.Name+"/dcg", s.Packs, 0o644); err != nil {
			return nil, err
		}
		ss.Entries = append(ss.Entries, dcgEntries(repo, share, s)...)
		if has("claude") {
			for _, skill := range s.Skills {
				target := filepath.Join(scope.Root, skillsHome, skill)
				if repo {
					target = "../../" + skillsHome + "/" + skill
				}
				ss.Links = append(ss.Links, LinkSpec{Path: claudeSkills + skill, Target: target})
			}
			if err := copyFiles(s, ".claude/output-styles", s.OutputStyles, 0o644); err != nil {
				return nil, err
			}
		}
		if has("pi") {
			prompts := ".pi/agent/prompts"
			if repo {
				prompts = ".pi/prompts"
			}
			if err := copyFiles(s, prompts, s.OutputStyles, 0o644); err != nil {
				return nil, err
			}
		}
		if has("codex") {
			for _, f := range s.OutputStyles {
				sp.skip(repo, "codex: skipped output-style "+filepath.Base(f))
			}
		}
		for _, h := range s.Hooks {
			cmd := filepath.Join(share, s.Name, filepath.FromSlash(h.Command))
			e := EntrySpec{OwnedEntry: OwnedEntry{Kind: KindHook, Event: h.Event, Matcher: h.Matcher, Command: cmd}}
			if has("claude") {
				e.File = claudeSettings
				if repo {
					e.Command = repoHookCommand("claude", path.Join(share, s.Name, h.Command))
					repoTrust = true
				}
				ss.Entries = append(ss.Entries, e)
			}
			if has("codex") {
				e.File = codexHooks
				if repo {
					e.Command = repoHookCommand("codex", path.Join(share, s.Name, h.Command))
					repoTrust = true
				}
				ss.Entries = append(ss.Entries, e)
			}
			if has("pi") {
				sp.skip(repo, "pi: skipped hook "+filepath.Base(h.Command))
			}
		}
		for _, name := range sortedMCP(s) {
			m := s.MCP[name]
			key := s.Name + "-" + name
			for _, f := range mcpTargets {
				if has(f.host) {
					repoTrust = repoTrust || repo
					ss.Entries = append(ss.Entries, EntrySpec{
						OwnedEntry: OwnedEntry{File: f.file, Kind: KindMCP, Name: key},
						MCPCommand: m.Command, MCPArgs: m.Args,
					})
				}
			}
		}
	}
	if repoTrust {
		sp.Notes = append(sp.Notes, "hosts may prompt teammates to trust repo hooks and MCP servers on first open")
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
		path := shareRel + "/instructions." + in.host + ".md"
		if repo {
			in.md = repoAgentsMD
			switch in.host {
			case "codex":
				in.ref = "Codex: read " + path + " at session start."
			case "pi":
				in.ref = "Pi: read " + path + " at session start."
			case "claude":
				in.ref = "@" + path
				add, note, err := repoClaudeImport(scope, confirmImport)
				if err != nil {
					return nil, err
				}
				if add {
					carrier.Entries = append(carrier.Entries, EntrySpec{OwnedEntry: OwnedEntry{File: repoClaudeMD, Kind: kindClaudeImport, Value: agentsImport}})
				} else if note {
					sp.Notes = append(sp.Notes, "claude: add @AGENTS.md to CLAUDE.md to load the repo instructions")
				}
			}
		}
		if err := addFile(carrier, "base", path, merged, 0o644); err != nil {
			return nil, err
		}
		carrier.Entries = append(carrier.Entries, EntrySpec{OwnedEntry: OwnedEntry{File: in.md, Kind: KindInstructions, Value: in.ref}})
	}
	sort.Strings(sp.Skipped)
	sp.Skipped = dedupe(sp.Skipped)
	return sp, nil
}

func dcgEntries(repo bool, share string, s *Set) []EntrySpec {
	file := dcgConfig
	if repo {
		file = repoDCGConfig
	}
	var entries []EntrySpec
	for _, name := range s.DCG.Enabled {
		entries = append(entries, EntrySpec{OwnedEntry: OwnedEntry{File: file, Kind: KindDCGPack, Name: name}})
	}
	if repo {
		for _, pack := range s.Packs {
			entries = append(entries, EntrySpec{OwnedEntry: OwnedEntry{
				File: file, Kind: KindDCGCustomPath, Value: path.Join(share, s.Name, "dcg", filepath.Base(pack)),
			}})
		}
	} else if len(s.Packs) > 0 {
		entries = append(entries, EntrySpec{OwnedEntry: OwnedEntry{
			File: file, Kind: KindDCGCustomPath, Value: filepath.Join(share, s.Name, "dcg", "*.yaml"),
		}})
	}
	return entries
}

// repoClaudeImport reports whether to manage the import or give manual advice.
func repoClaudeImport(scope catalog.Scope, confirm func() (bool, error)) (add, note bool, err error) {
	claude := abs(scope.Root, repoClaudeMD)
	fi, err := os.Lstat(claude)
	if errors.Is(err, fs.ErrNotExist) {
		return true, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(claude)
		if err != nil {
			return false, false, err
		}
		if target == repoAgentsMD || target == "./"+repoAgentsMD {
			return false, false, nil
		}
		// Also recognize an existing direct alias with an absolute target.
		agents := abs(scope.Root, repoAgentsMD)
		if target == agents {
			if info, err := os.Lstat(agents); err == nil && info.Mode().IsRegular() {
				if actual, err := os.Stat(claude); err == nil && os.SameFile(info, actual) {
					return false, false, nil
				}
			}
		}
		return false, true, nil // never edit a symlink
	}
	if !fi.Mode().IsRegular() {
		return false, true, nil
	}
	data, err := os.ReadFile(claude)
	if err != nil {
		return false, false, err
	}
	if hasLine(data, agentsImport) {
		return true, false, nil // preserve existing ownership (if any)
	}
	lock, _, err := ReadScopedLock(scope)
	if err != nil {
		return false, false, err
	}
	for _, s := range lock.Sets {
		for _, e := range s.Entries {
			if e == (OwnedEntry{File: repoClaudeMD, Kind: kindClaudeImport, Value: agentsImport}) {
				return true, false, nil // restore a previously managed import
			}
		}
	}
	if confirm != nil {
		ok, err := confirm()
		return ok, !ok, err
	}
	return false, true, nil
}

func (sp *Spec) skip(repo bool, message string) {
	if repo {
		sp.Notes = append(sp.Notes, message)
	} else {
		sp.Skipped = append(sp.Skipped, message)
	}
}

func repoHookCommand(host, script string) string {
	if host == "claude" {
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`").Replace(script)
		return `"$CLAUDE_PROJECT_DIR/` + escaped + `"`
	}
	// Codex runs hooks in the session cwd, which may be a subdirectory.
	return `root=$(git rev-parse --show-toplevel) && cd "$root" && './` + strings.ReplaceAll(script, "'", `'"'"'`) + "'"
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
