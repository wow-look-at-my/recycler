// discard.go holds the patterns of paths whose recycled files are never kept.

package daemon

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// anyDepth is the pattern name that stands for any number of directories, none included.
const anyDepth = "**"

// foldCase says the filesystems of this system take a name in either case by default.
var foldCase = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// WithDiscard answers s with pattern among its discard patterns.
func (s Settings) WithDiscard(pattern string) Settings {
	s = s.WithoutDiscard(pattern)
	s.Discard = append(s.Discard, strings.TrimSpace(pattern))
	return s
}

// WithoutDiscard answers s with pattern taken out of its discard patterns.
func (s Settings) WithoutDiscard(pattern string) Settings {
	pattern = strings.TrimSpace(pattern)
	s.Discard = slices.DeleteFunc(slices.Clone(s.Discard), func(p string) bool { return p == pattern })
	return s
}

// ValidateDiscard checks one discard pattern. A pattern that matches the home
// directory, or a directory that holds it, would delete nearly every recycle,
// and is refused.
func ValidateDiscard(pattern string) error {
	names, err := patternNames(pattern)
	if err != nil {
		return err
	}
	for _, name := range names {
		if name == "." || name == ".." {
			return fmt.Errorf("recycler: discard pattern %q has a %q in it: write a full path, a path under ~, or a name to match at any depth",
				pattern, name)
		}
		if _, err := path.Match(name, ""); err != nil {
			return fmt.Errorf("recycler: discard pattern %q: %q is not a wildcard this reads", pattern, name)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	if matchUnder(names, pathNames(home)) {
		return fmt.Errorf("recycler: discard pattern %q matches your home directory %s or a directory that holds it; every recycle from there would delete instead",
			pattern, home)
	}
	return nil
}

// discarded answers the first pattern that matches abs or a directory above
// it. The directory abs sits in is also read with its symbolic links followed,
// so a pattern written either way matches.
func discarded(patterns []string, abs string) (string, bool) {
	if len(patterns) == 0 {
		return "", false
	}
	spellings := [][]string{pathNames(abs)}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil && dir != filepath.Dir(abs) {
		spellings = append(spellings, pathNames(filepath.Join(dir, filepath.Base(abs))))
	}
	for _, pattern := range patterns {
		names, err := patternNames(pattern)
		if err != nil {
			continue
		}
		for _, spelled := range spellings {
			if matchUnder(names, spelled) {
				return pattern, true
			}
		}
	}
	return "", false
}

// patternNames splits a pattern into the names it matches one directory level
// each with. A pattern that does not start at the root or at ~ matches at any
// depth.
func patternNames(pattern string) ([]string, error) {
	p := filepath.ToSlash(strings.TrimSpace(pattern))
	rooted := strings.HasPrefix(p, "/") || filepath.IsAbs(strings.TrimSpace(pattern))
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("recycler: discard pattern %q: %w", pattern, err)
		}
		p, rooted = filepath.ToSlash(home)+strings.TrimPrefix(p, "~"), true
	}
	names := splitNames(p)
	if len(names) == 0 {
		return nil, errors.New("recycler: a discard pattern cannot be empty")
	}
	if !rooted {
		names = append([]string{anyDepth}, names...)
	}
	return names, nil
}

// pathNames splits a path into its names, from the root down.
func pathNames(p string) []string {
	return splitNames(filepath.ToSlash(filepath.Clean(p)))
}

func splitNames(p string) []string {
	if foldCase {
		p = strings.ToLower(p)
	}
	return slices.DeleteFunc(strings.Split(p, "/"), func(name string) bool { return name == "" })
}

// matchUnder reports whether pattern matches names, or the first few of them:
// a path matches when the pattern matches it or a directory above it.
func matchUnder(pattern, names []string) bool {
	if len(pattern) == 0 {
		return true
	}
	if pattern[0] == anyDepth {
		for skip := 0; skip <= len(names); skip++ {
			if matchUnder(pattern[1:], names[skip:]) {
				return true
			}
		}
		return false
	}
	if len(names) == 0 {
		return false
	}
	if ok, err := path.Match(pattern[0], names[0]); err != nil || !ok {
		return false
	}
	return matchUnder(pattern[1:], names[1:])
}

// discardPatterns reads the discard patterns of the settings file. A file that
// cannot be read gives none, and the error says so.
func discardPatterns() ([]string, error) {
	dir, err := StateDir()
	if err != nil {
		// No state directory holds no settings file, so no pattern exists.
		return nil, nil
	}
	return readDiscard(filepath.Join(dir, settingsFile))
}

// readDiscard reads the discard patterns of the settings file at path.
func readDiscard(path string) ([]string, error) {
	s, err := readSettings(path)
	if err != nil {
		return nil, fmt.Errorf("%w; no discard pattern was applied", err)
	}
	return s.Discard, nil
}
