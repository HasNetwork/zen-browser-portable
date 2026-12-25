// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// snapshotProfileDirs records existing profile subdirectory names so we can
// detect a newly created profile after Firefox's internal Backup Restore flow.
func snapshotProfileDirs(profilesRoot string) map[string]struct{} {
	snapshot := make(map[string]struct{})
	entries, err := os.ReadDir(profilesRoot)
	if err != nil {
		return snapshot
	}
	for _, entry := range entries {
		if entry.IsDir() {
			snapshot[entry.Name()] = struct{}{}
		}
	}
	return snapshot
}

// findRestoredProfile returns the newest subdirectory in profilesRoot that was
// not present in before and was modified at or after since (with a 2s margin for
// filesystem timestamp granularity).
func findRestoredProfile(profilesRoot string, before map[string]struct{}, since time.Time) string {
	entries, err := os.ReadDir(profilesRoot)
	if err != nil {
		return ""
	}

	cutoff := since.Add(-2 * time.Second)
	var newestPath string
	var newestTime time.Time

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, existed := before[entry.Name()]; existed {
			continue
		}
		fullPath := filepath.Join(profilesRoot, entry.Name())
		modTime := latestRelevantModTime(fullPath)
		if modTime.IsZero() || modTime.Before(cutoff) {
			continue
		}
		if newestPath == "" || modTime.After(newestTime) {
			newestPath = fullPath
			newestTime = modTime
		}
	}
	return newestPath
}

func latestRelevantModTime(dir string) time.Time {
	var latest time.Time
	if info, err := os.Stat(dir); err == nil {
		latest = info.ModTime()
	}
	for _, marker := range []string{"prefs.js", "times.json"} {
		if info, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			if info.ModTime().After(latest) {
				latest = info.ModTime()
			}
		}
	}
	return latest
}

// syncRestoredProfile moves a profile restored into %APPDATA%\zen\Profiles back
// into the portable targetProfileDir, preserving the previous profile as
// <targetProfileDir>.pre-restore.
func syncRestoredProfile(restoredDir, targetProfileDir string, defaultUserJS []byte) error {
	backupDir := targetProfileDir + ".pre-restore"
	if _, err := os.Stat(targetProfileDir); err == nil {
		_ = os.RemoveAll(backupDir)
		if err := os.Rename(targetProfileDir, backupDir); err != nil {
			return fmt.Errorf("backup existing profile %s: %w", targetProfileDir, err)
		}
	}

	if err := os.MkdirAll(targetProfileDir, 0o755); err != nil {
		return fmt.Errorf("create target profile %s: %w", targetProfileDir, err)
	}

	if err := copyDirRecursive(restoredDir, targetProfileDir); err != nil {
		return fmt.Errorf("copy restored profile: %w", err)
	}

	userJS := filepath.Join(targetProfileDir, "user.js")
	if _, err := os.Stat(userJS); os.IsNotExist(err) && len(defaultUserJS) > 0 {
		if err := os.WriteFile(userJS, defaultUserJS, 0o644); err != nil {
			return fmt.Errorf("write default user.js: %w", err)
		}
	}

	_ = os.RemoveAll(restoredDir)
	return nil
}

func copyDirRecursive(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())

		info, err := os.Lstat(srcPath)
		if err != nil {
			return err
		}

		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(srcPath)
			if err != nil {
				return err
			}
			if err := os.Symlink(target, dstPath); err != nil {
				return err
			}
			continue
		}

		if info.IsDir() {
			if err := os.MkdirAll(dstPath, info.Mode().Perm()); err != nil {
				return err
			}
			if err := copyDirRecursive(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}

		if err := copyFile(srcPath, dstPath, info.Mode().Perm()); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// cleanupEmptyDirs removes each directory only if it is completely empty.
// os.Remove safely fails on non-empty or missing directories.
func cleanupEmptyDirs(dirs ...string) {
	for _, d := range dirs {
		if d == "" {
			continue
		}
		_ = os.Remove(d)
	}
}
