package catalog

import (
	"fmt"
	"path/filepath"
)

// ScopeKind distinguishes a user installation from a portable repository installation.
type ScopeKind string

const (
	ScopeHome    ScopeKind = "home"
	ScopeRepo    ScopeKind = "repo"
	CacheDir               = ".cache/skillset"
	LockName               = "skillset.lock.json"
	RepoLockName           = ".skillset.lock.json"
)

// Scope separates the installation root from the shared source cache.
type Scope struct {
	Kind      ScopeKind
	Root      string
	CacheRoot string
}

func HomeScope(home string) Scope {
	return Scope{Kind: ScopeHome, Root: home, CacheRoot: filepath.Join(home, CacheDir)}
}

func (s Scope) ConfigPath() string {
	if s.Kind == ScopeRepo {
		return filepath.Join(s.Root, "skillset.toml")
	}
	return filepath.Join(s.Root, ConfigDir, "config.toml")
}

func (s Scope) LockPath() string {
	if s.Kind == ScopeRepo {
		return filepath.Join(s.Root, RepoLockName)
	}
	return filepath.Join(s.Root, ConfigDir, LockName)
}

// ValidateSource keeps machine-specific directory sources out of repo configs.
func (s Scope) ValidateSource(src Source) error {
	if s.Kind == ScopeRepo && src.Path != "" {
		return fmt.Errorf("repo scope does not support local directory sources: use a git URL or owner/repo@ref")
	}
	return nil
}
