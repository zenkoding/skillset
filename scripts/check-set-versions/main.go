// Command check-set-versions fails when a set under config/sets changed
// since its merge base with origin/main and its version did not go up.
// Uncommitted and untracked files count. Run it from the repository root,
// as `make check-versions` does; -base overrides the commit to compare with.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/zenkoding/skillset/internal/catalog"
)

func main() {
	base := flag.String("base", "", "commit to compare with (default: merge base of HEAD and origin/main)")
	flag.Parse()
	if *base == "" {
		out, err := exec.Command("git", "merge-base", "HEAD", "origin/main").Output()
		if err != nil {
			fmt.Fprintln(os.Stderr, "check-set-versions: cannot find the merge base of HEAD and origin/main; run `git fetch origin main` or pass -base")
			os.Exit(1)
		}
		*base = strings.TrimSpace(string(out))
	}
	problems, err := catalog.CheckVersions(".", "config", *base)
	if err != nil {
		fmt.Fprintln(os.Stderr, "check-set-versions:", err)
		os.Exit(1)
	}
	if len(problems) > 0 {
		fmt.Fprintln(os.Stderr, "Sets changed without a version bump (patch for wording, minor for a new skill, hook or MCP server, major for a removed or renamed one):")
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, "  "+p)
		}
		os.Exit(1)
	}
}
