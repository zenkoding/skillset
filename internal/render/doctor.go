package render

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zenkoding/skillset/internal/catalog"
	"github.com/zenkoding/skillset/internal/install"
	"github.com/zenkoding/skillset/internal/setupblock"
)

// Finding describes a failed check and how to address it. Path is empty for
// checks not tied to a file.
type Finding struct{ Check, Path, Message, Fix string }

// DoctorOptions names the installation scope and, in home scope, optionally
// a repository to check for setup instructions. LookPath defaults to exec.LookPath.
type DoctorOptions struct {
	Scope    catalog.Scope
	RepoRoot string
	LookPath func(string) (string, error)
}

type doctorReport []Finding

func (r *doctorReport) add(check, path, message, fix string) {
	*r = append(*r, Finding{Check: check, Path: path, Message: message, Fix: fix})
}

const runInstall = "run skillset install"

// Doctor checks recorded installation state without writing files or fetching
// sources. A missing cached catalog does not prevent checking the lock.
func Doctor(opts DoctorOptions) []Finding {
	var r doctorReport
	if opts.Scope.Root == "" {
		r.add("config", "", "no home directory", "set HOME or --home")
		return r
	}
	cfg, validConfig := r.checkConfig(opts.Scope)
	r.checkLock(opts, cfg, validConfig)
	if opts.Scope.Kind == catalog.ScopeRepo {
		r.checkRepository(opts.Scope.Root)
	} else {
		r.checkRepository(opts.RepoRoot)
		r.checkLegacy(opts.Scope.Root)
	}
	return r
}

func (r *doctorReport) checkConfig(scope catalog.Scope) (catalog.Config, bool) {
	cfgPath := scope.ConfigPath()
	cfg, hasConfig, cfgErr := scope.ReadConfig()
	init := "run skillset init"
	if scope.Kind == catalog.ScopeRepo {
		init += " --repo"
	}
	validConfig := hasConfig && cfgErr == nil && len(cfg.Sources) == 1
	switch {
	case cfgErr != nil:
		r.add("config", cfgPath, "invalid config: "+cfgErr.Error(), formatFix(cfgErr, "correct the config or restore it from a backup"))
	case !hasConfig:
		r.add("config", cfgPath, "config is missing", init)
	case !validConfig:
		r.add("config", cfgPath, "config has no source", init)
	}

	return cfg, validConfig
}

func (r *doctorReport) checkLock(opts DoctorOptions, cfg catalog.Config, validConfig bool) {
	lockPath := opts.Scope.LockPath()
	lock, hasLock, lockErr := ReadScopedLock(opts.Scope)
	switch {
	case lockErr != nil:
		r.add("lockfile", lockPath, "invalid lockfile: "+lockErr.Error(), formatFix(lockErr, "restore a valid lockfile, then "+runInstall))
	case hasLock && lock.Schema != LockSchema:
		r.add("lockfile", lockPath, fmt.Sprintf("invalid lockfile schema %d", lock.Schema), "restore a valid lockfile, then "+runInstall)
	case hasLock && lock.Sets == nil:
		r.add("lockfile", lockPath, "invalid lockfile: missing sets object", "restore a valid lockfile, then "+runInstall)
	case hasLock:
		if validConfig {
			r.checkSets(opts.Scope, cfg, lock)
		}
		r.checkInstalled(opts, lock)
	case validConfig:
		r.add("lockfile", lockPath, "lockfile is missing", runInstall)
	}
}

func (r *doctorReport) checkRepository(root string) {
	if root == "" {
		return
	}
	for _, doc := range setupblock.Documents(root) {
		if doc.Err != nil {
			r.add("setup", doc.Path, "cannot check setup instructions: "+doc.Err.Error(), "make the instruction document readable")
			continue
		}
		_, present, err := setupblock.Strip(doc.Text)
		if err != nil {
			r.add("setup", doc.Path, err.Error(), "repair the marker pair before running base-setup-repo; do not truncate the file")
		} else if present {
			r.add("setup", doc.Path, "leftover first-time setup block", "run base-setup-repo to finish setup and remove the block")
		}
	}
}

func (r *doctorReport) checkLegacy(home string) {
	for _, legacy := range []struct{ rel, fix string }{
		{catalog.ConfigDir + "/lock.toml", "remove the old pin once you no longer use plan or apply"},
		{install.ManifestPath, "review and remove legacy installed links, then remove this manifest"},
	} {
		p := abs(home, legacy.rel)
		if _, err := os.Lstat(p); err == nil {
			r.add("legacy", p, "legacy skillset state", legacy.fix)
		} else if !errors.Is(err, fs.ErrNotExist) {
			r.add("legacy", p, "cannot check legacy state: "+err.Error(), "check permissions on the path")
		}
	}
}

func formatFix(err error, defaultFix string) string {
	// Both format readers include this guidance for a future schema.
	if strings.HasSuffix(err.Error(), ": upgrade skillset") {
		return "upgrade skillset"
	}
	return defaultFix
}

func (r *doctorReport) checkSets(scope catalog.Scope, cfg catalog.Config, lock Lock) {
	lockPath := scope.LockPath()
	requested := make(map[string]bool, len(cfg.Sets))
	for _, name := range cfg.Sets {
		if _, ok := lock.Sets[name]; !ok && !requested[name] {
			r.add("sets", lockPath, fmt.Sprintf("requested set %q is not installed", name), runInstall)
		}
		requested[name] = true
	}

	// Only identify stale sets if the full selection (including required
	// sets) can be reconstructed without reaching out to the source.
	if expected := localSelection(scope, cfg, lock); expected != nil {
		for _, name := range sortedKeys(lock.Sets) {
			if !expected[name] {
				r.add("sets", lockPath, fmt.Sprintf("installed set %q is stale (no longer selected or required)", name), runInstall)
			}
		}
	}
}

var cachedCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func localSelection(scope catalog.Scope, cfg catalog.Config, lock Lock) map[string]bool {
	src := cfg.Sources[0]
	root := src.Path
	if root == "" {
		commit := lock.Sources[src.Name].Commit
		if scope.CacheRoot == "" || !cachedCommit.MatchString(commit) {
			return nil
		}
		root = filepath.Join(scope.CacheRoot, commit)
	}
	c, err := catalog.Load(filepath.Join(root, "config"))
	if err != nil {
		return nil
	}
	var local *catalog.Set
	if scope.Kind == catalog.ScopeHome {
		local, err = c.LoadLocal(scope.Root)
		if err != nil {
			return nil
		}
	}
	sel, err := c.Select(cfg.Sets, cfg.Hosts, local)
	if err != nil {
		return nil
	}
	expected := make(map[string]bool, len(sel.Sets))
	for _, s := range sel.Sets {
		expected[s.Name] = true
	}
	return expected
}

func (r *doctorReport) checkInstalled(opts DoctorOptions, lock Lock) {
	needsDCG := false
	for _, name := range sortedKeys(lock.Sets) {
		set := lock.Sets[name]
		for _, rel := range sortedKeys(set.Files) {
			r.checkFile(opts.Scope, name, rel, set.Files[rel])
		}
		for _, rel := range sortedKeys(set.Links) {
			r.checkLink(opts.Scope, rel, set.Links[rel])
		}
		for _, e := range set.Entries {
			needsDCG = needsDCG || e.Kind == KindDCGPack || e.Kind == KindDCGCustomPath
			r.checkEntry(opts.Scope, e)
		}
	}
	// Repo doctor verifies committed state even on a clone with no host
	// tools installed. Keep the binary check for the user's home setup.
	if needsDCG && opts.Scope.Kind == catalog.ScopeHome {
		look := opts.LookPath
		if look == nil {
			look = exec.LookPath
		}
		if _, err := look("dcg"); err != nil {
			r.add("dcg", "", "dcg is not available on PATH", "install dcg and make it available on PATH")
		}
	}
}

// checkOwnedPath rejects corrupt lock paths before using them on disk. A
// tracked symlink is allowed only at the leaf of a link record.
func (r *doctorReport) checkOwnedPath(scope catalog.Scope, rel, check string, link bool) bool {
	home := scope.Root
	if _, err := filepath.Localize(rel); err != nil || rel == "." {
		r.add("lockfile", scope.LockPath(), fmt.Sprintf("invalid %s path %q in lockfile", check, rel), "restore a valid lockfile")
		return false
	}
	checked := rel
	if link {
		checked = path.Dir(rel)
	}
	if err := checkNoSymlinkPath(home, checked); err != nil {
		r.add(check, abs(home, rel), "unsafe installed path: "+err.Error(), "correct the path, then "+runInstall)
		return false
	}
	return true
}

func (r *doctorReport) checkFile(scope catalog.Scope, set, rel, wantHash string) {
	home := scope.Root
	if !r.checkOwnedPath(scope, rel, "file", false) {
		return
	}
	p := abs(home, rel)
	fi, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.add("file", p, "installed file is missing", runInstall)
		return
	case err != nil:
		r.add("file", p, "cannot inspect installed file: "+err.Error(), "check permissions on the path")
		return
	case !fi.Mode().IsRegular():
		r.add("file", p, "installed file is not a regular file", "move it aside, then "+runInstall)
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		r.add("file", p, "cannot read installed file: "+err.Error(), "check permissions on the path")
	} else if hash(data) != wantHash {
		r.add("file", p, "installed file has changed (hash mismatch)", "review or back up your edits, then run skillset install --force to restore it")
	}
	if strings.HasPrefix(rel, shareDir(scope)+"/"+set+"/hooks/") && fi.Mode().Perm()&0o111 == 0 {
		r.add("file", p, "installed hook is not executable", "restore execute permission with chmod +x")
	}
}

func (r *doctorReport) checkLink(scope catalog.Scope, rel, wantTarget string) {
	home := scope.Root
	if !r.checkOwnedPath(scope, rel, "link", true) {
		return
	}
	p := abs(home, rel)
	fi, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		r.add("link", p, "installed link is missing", runInstall)
	case err != nil:
		r.add("link", p, "cannot inspect installed link: "+err.Error(), "check permissions on the path")
	case fi.Mode()&fs.ModeSymlink == 0:
		r.add("link", p, "installed link is not a symlink", "move it aside, then "+runInstall)
	default:
		actual, err := os.Readlink(p)
		if err != nil {
			r.add("link", p, "cannot read installed link: "+err.Error(), "check permissions on the path")
		} else if actual != wantTarget {
			r.add("link", p, fmt.Sprintf("installed link points to %q, want %q", actual, wantTarget), "review the target, then run skillset install --force to restore it")
		} else if scope.Kind == catalog.ScopeRepo {
			target, err := repoLinkTarget(rel, actual)
			if err == nil {
				err = checkNoSymlinkPath(home, target)
			}
			if err != nil {
				r.add("link", p, "unsafe link target: "+err.Error(), runInstall)
			} else if fi, err := os.Lstat(abs(home, target)); err != nil || !fi.IsDir() {
				r.add("link", p, "broken installed link: target is missing or not a directory", runInstall)
			}
		}
	}
}

func (r *doctorReport) checkEntry(scope catalog.Scope, e OwnedEntry) {
	home := scope.Root
	if !r.checkOwnedPath(scope, e.File, "entry", false) {
		return
	}
	p := abs(home, e.File)
	if fi, err := os.Lstat(p); err == nil && !fi.Mode().IsRegular() {
		r.add("entry", p, "owned entry is not in a regular file: "+describe(e), "repair the file, then "+runInstall)
		return
	}
	ok, err := entryPresent(home, e)
	if err != nil {
		r.add("entry", p, "cannot check owned entry "+describe(e)+": "+err.Error(), "repair the file, then "+runInstall)
	} else if !ok {
		r.add("entry", p, "missing owned entry: "+describe(e), runInstall)
	}
}
