package render

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"syscall"
)

// prepareRepoSpec validates repo destinations and keeps prior copy fallbacks
// as ordinary files, so they participate in normal drift and stale checks.
func prepareRepoSpec(spec *Spec, old Lock) (*Spec, error) {
	next := *spec
	next.Sets = make(map[string]*SetSpec, len(spec.Sets))
	oldFiles := map[string]bool{}
	for _, s := range old.Sets {
		for f := range s.Files {
			oldFiles[f] = true
		}
	}
	for _, name := range spec.Order {
		s := spec.Sets[name]
		ss := *s
		ss.Files = append([]FileSpec(nil), s.Files...)
		ss.Links = nil
		for _, e := range s.Entries {
			if err := checkRepoEntry(e.OwnedEntry); err != nil {
				return nil, err
			}
		}
		for _, f := range s.Files {
			if err := checkRepoFile(f.Path); err != nil {
				return nil, err
			}
		}
		for _, l := range s.Links {
			if _, err := repoLinkTarget(l.Path, l.Target); err != nil {
				return nil, err
			}
			hasCopies := false
			for f := range oldFiles {
				if strings.HasPrefix(f, l.Path+"/") {
					hasCopies = true
					break
				}
			}
			if !hasCopies {
				ss.Links = append(ss.Links, l)
				continue
			}
			files, err := skillCopies(s.Files, l)
			if err != nil {
				return nil, err
			}
			ss.Files = append(ss.Files, files...)
		}
		next.Sets[name] = &ss
	}
	return &next, nil
}

func skillCopies(files []FileSpec, l LinkSpec) ([]FileSpec, error) {
	target, err := repoLinkTarget(l.Path, l.Target)
	if err != nil {
		return nil, err
	}
	var copies []FileSpec
	for _, f := range files {
		if suffix, ok := strings.CutPrefix(f.Path, target+"/"); ok {
			f.Path = l.Path + "/" + suffix
			copies = append(copies, f)
		}
	}
	if len(copies) == 0 {
		return nil, fmt.Errorf("no rendered skill files to copy for %s", l.Path)
	}
	return copies, nil
}

func symlinkUnavailable(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.ENOTSUP) || errors.Is(err, syscall.ENOSYS) ||
		errors.Is(err, syscall.Errno(1314)) // Windows ERROR_PRIVILEGE_NOT_HELD
}

func (p *Plan) copySkill(d installDisk, written *Lock, mutated *bool, name string, l LinkSpec) error {
	ss := p.spec.Sets[name]
	copies, err := skillCopies(ss.Files, l)
	if err != nil {
		return err
	}
	// Do not adopt or overwrite an existing Claude skill directory.
	if err := d.mkdir(l.Path); err != nil {
		return err
	}
	s := setLock(written, name, ss.Version)
	for _, f := range copies {
		if err := checkNoSymlinkPath(p.home, f.Path); err != nil {
			return err
		}
		if err := d.write(f.Path, f.Data, f.Mode); err != nil {
			return err
		}
		*mutated = true
		s.Files[f.Path] = hash(f.Data)
		delete(s.Links, l.Path)
		written.Sets[name] = s
	}
	p.copied[l.Path] = copies
	p.Notes = append(p.Notes, "symlinks unavailable; copied skill into "+l.Path)
	return nil
}
