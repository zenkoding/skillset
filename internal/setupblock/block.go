// Package setupblock defines the first-time setup block shared by setup and doctor.
package setupblock

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	SetupBlockStart = "<!-- skillset:setup:start -->"
	SetupBlockEnd   = "<!-- skillset:setup:end -->"
	Text            = SetupBlockStart + "\n## First-time repository setup\n" +
		"Run the `base-setup-repo` skill to create this repository's `CONTRIBUTING.md`, `docs/contributing/`, `AGENTS.md`, and `docs/agents/issue-tracker.md`, then remove this `" + SetupBlockStart + "` ... `" + SetupBlockEnd + "` block.\n" +
		SetupBlockEnd + "\n"
)

// ErrUnclosed means the block cannot be safely stripped. Its inline marker
// examples don't count as closing delimiters.
var ErrUnclosed = errors.New("unclosed setup start marker (missing matching end marker on its own line)")

// HasStart reports whether text contains a standalone setup start marker.
func HasStart(text string) bool { return startOffset(text) >= 0 }

func startOffset(text string) int {
	pos := 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		if strings.TrimSpace(line) == SetupBlockStart {
			return pos
		}
		pos += len(line)
	}
	return -1
}

// Strip removes one complete block without changing text around it. It
// returns the original text if there is no block or it cannot be removed safely.
func Strip(text string) (string, bool, error) {
	start := startOffset(text)
	if start == -1 {
		return text, false, nil
	}
	pos := start
	for line := range strings.SplitAfterSeq(text[start:], "\n") {
		switch strings.TrimSpace(line) {
		case SetupBlockStart:
			if pos != start {
				return text, true, ErrUnclosed
			}
		case SetupBlockEnd:
			return text[:start] + text[pos+len(line):], true, nil
		}
		pos += len(line)
	}
	return text, true, ErrUnclosed
}

// Document describes one setup document or a problem reading it.
type Document struct {
	Path string
	Text string
	Err  error
}

// Documents reads the repository's instruction documents once per file,
// including when one is an alias for the other. It never writes them.
func Documents(root string) []Document {
	var docs []Document
	var seen fs.FileInfo
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		path := filepath.Join(root, name)
		fi, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			docs = append(docs, Document{Path: path, Err: err})
			continue
		}
		if !fi.Mode().IsRegular() {
			docs = append(docs, Document{Path: path, Err: fmt.Errorf("%s is not a regular file", path)})
			continue
		}
		if seen != nil && os.SameFile(seen, fi) {
			continue
		}
		seen = fi
		data, err := os.ReadFile(path)
		docs = append(docs, Document{Path: path, Text: string(data), Err: err})
	}
	return docs
}
