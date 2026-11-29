// Copyright (c) 2026 Palantir Technologies. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegenfiles

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Write is a file that Apply will create or overwrite.
type Write struct {
	// Path is relative to the project directory.
	Path    string
	Content []byte
	// Created reports that no file exists at Path yet.
	Created bool
}

func (w Write) action() action {
	if w.Created {
		return creating
	}
	return updating
}

// action is a kind of change, in the words Apply logs it with as it is made and String describes it with
// beforehand. Each set of words shares one width so that the paths after them line up.
type action struct{ doing, wouldDo string }

var (
	creating = action{"Creating", "Would create"}
	updating = action{"Updating", "Would update"}
	removing = action{"Removing", "Would remove"}
)

// Changes is the difference between a project's generated output and what is on disk, as computed by
// Project.Plan. A Changes value describes the filesystem but has not modified it: use Err to report the
// difference (verification) or Apply to make it (generation).
type Changes struct {
	dir string
	// shownDir is joined to the paths String and Apply report; see displayDir.
	shownDir string
	writes   []Write  // sorted by Path
	removals []string // sorted
}

// displayDir returns the directory that reported paths are shown relative to, so that a user reads them
// as paths from where the tool runs: dir as given when relative, dir relative to the working directory
// when absolute and below it, and otherwise "", which shows paths relative to dir itself.
func displayDir(dir string) string {
	if !filepath.IsAbs(dir) {
		return dir
	}
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	rel, err := filepath.Rel(wd, dir)
	if err != nil || escapes(rel) {
		return ""
	}
	return rel
}

// show renders relPath, which is relative to the project directory, as a path to report.
func (c *Changes) show(relPath string) string {
	return filepath.Join(c.shownDir, relPath)
}

// Empty reports whether the project directory already matches the generated output.
func (c *Changes) Empty() bool {
	return len(c.writes) == 0 && len(c.removals) == 0
}

// Writes returns the files that Apply would create or overwrite, sorted by path.
func (c *Changes) Writes() []Write {
	return slices.Clone(c.writes)
}

// Removals returns the paths, relative to the project directory, that Apply would delete, sorted.
func (c *Changes) Removals() []string {
	return slices.Clone(c.removals)
}

// String describes every change on its own line, sorted by path, as what Apply would do: "Would create",
// "Would update" or "Would remove", followed by the path. Paths are shown from the working directory
// where Dir lies within it, and otherwise relative to Dir.
func (c *Changes) String() string {
	type change struct {
		path   string
		action action
	}
	changes := make([]change, 0, len(c.writes)+len(c.removals))
	for _, w := range c.writes {
		changes = append(changes, change{w.Path, w.action()})
	}
	for _, relPath := range c.removals {
		changes = append(changes, change{relPath, removing})
	}
	slices.SortFunc(changes, func(a, b change) int { return strings.Compare(a.path, b.path) })

	lines := make([]string, len(changes))
	for i, ch := range changes {
		lines[i] = ch.action.wouldDo + " " + c.show(ch.path)
	}
	return strings.Join(lines, "\n")
}

// Err returns nil if there are no changes, and otherwise an error describing them. It is the
// verification counterpart of Apply.
func (c *Changes) Err() error {
	if c.Empty() {
		return nil
	}
	return fmt.Errorf("generated output is out of date:\n%s", c)
}

// Apply makes the changes on disk. If log is non-nil, Apply reports to it, one line each and with paths
// shown as String shows them, every file it removes or writes and every directory it removes because it
// became empty: "Creating", "Updating" or "Removing", followed by the path, with a removed directory's
// path ending in a separator.
//
// Removals are performed before writes so that a directory standing where a generated file must now be
// written, which Plan has checked holds only stale generated files, is gone by the time the file is
// written.
func (c *Changes) Apply(log io.Writer) error {
	if log == nil {
		log = io.Discard
	}
	// directories a write puts a file in, which removing stale files must not remove only for the write to
	// create them again
	writeDirs := make(map[string]bool)
	for _, w := range c.writes {
		for dir := filepath.Dir(w.Path); dir != "." && !writeDirs[dir]; dir = filepath.Dir(dir) {
			writeDirs[dir] = true
		}
	}
	for _, relPath := range c.removals {
		_, _ = fmt.Fprintf(log, "%s %s\n", removing.doing, c.show(relPath))
		if err := os.Remove(filepath.Join(c.dir, relPath)); err != nil {
			return fmt.Errorf("failed to remove %s: %w", relPath, err)
		}
		if err := c.removeEmptyParentDirectories(relPath, writeDirs, log); err != nil {
			return fmt.Errorf("failed to remove empty parent directories for %s: %w", relPath, err)
		}
	}

	for _, w := range c.writes {
		_, _ = fmt.Fprintf(log, "%s %s\n", w.action().doing, c.show(w.Path))
		fullPath := filepath.Join(c.dir, w.Path)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			return fmt.Errorf("failed to create parent directory for %s: %w", w.Path, err)
		}
		if err := writeFileAtomic(fullPath, w.Content); err != nil {
			return fmt.Errorf("failed to write %s: %w", w.Path, err)
		}
	}
	return nil
}

// newFileMode is the permission given to a generated file that does not exist yet.
const newFileMode os.FileMode = 0644

// writeFileAtomic writes content to path by way of a temporary file in the same directory, which is
// then renamed into place. A reader therefore never observes a half-written file, and a run interrupted
// partway through leaves the previous contents intact rather than truncated.
//
// The permissions of an existing file are preserved. os.WriteFile applies its mode argument only when
// creating a file, so replacing a file through a fresh temporary would otherwise quietly reset the mode
// of every file it wrote.
func writeFileAtomic(path string, content []byte) error {
	mode := newFileMode
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
		mode = info.Mode().Perm()
	}

	// the temporary lives in the destination directory so that the rename stays within one filesystem,
	// and is named with a leading dot so a concurrent reader is unlikely to pick it up
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	// removes the temporary only if the rename below did not happen
	defer func() {
		_ = os.Remove(tmpPath)
	}()

	if _, err := f.Write(content); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// os.CreateTemp creates with 0600, so the mode must be set explicitly either way
	if err := os.Chmod(tmpPath, mode); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// removeEmptyParentDirectories removes the parent directories of deletedFile (a path relative to the
// project directory) that have become empty, walking upward until it reaches a non-empty directory, a
// directory in keep, or the project directory.
//
// The climb intentionally ignores FileMatcher, so it can remove a directory that FileMatcher does not
// itself match. Only directories that this removal emptied are ever removed, and a directory left
// holding nothing existed solely for the generated files that were just deleted. Consulting the matcher
// instead would disable cleanup altogether for the common case, since a matcher that selects files
// (matcher.Name(`.+\.go`)) matches no directory at all.
func (c *Changes) removeEmptyParentDirectories(deletedFile string, keep map[string]bool, log io.Writer) error {
	relParent := filepath.Dir(deletedFile)
	if relParent == "" || relParent == "." || keep[relParent] {
		// reached the project root or a directory a write needs: stop
		return nil
	}
	parentDir := filepath.Join(c.dir, relParent)
	f, err := os.Open(parentDir)
	if err != nil {
		return err
	}
	// read at most one entry to test emptiness rather than listing the whole directory
	_, readErr := f.Readdirnames(1)
	_ = f.Close()
	if readErr == io.EOF {
		// the trailing separator tells a removed directory from a removed file
		_, _ = fmt.Fprintf(log, "%s %s%c\n", removing.doing, c.show(relParent), filepath.Separator)
		if err := os.Remove(parentDir); err != nil {
			return fmt.Errorf("failed to remove empty directory %s: %w", relParent, err)
		}
		return c.removeEmptyParentDirectories(relParent, keep, log)
	}
	if readErr != nil {
		return readErr
	}
	return nil
}
