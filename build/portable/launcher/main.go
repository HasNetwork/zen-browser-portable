// Zen Browser Portable Launcher
//
// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.
//
// Build (native):  go build -trimpath -ldflags="-H=windowsgui" -o zen-portable.exe .
// Build (cross):   GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H=windowsgui" -o zen-portable.exe .

package main

import (
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Embedded default user.js — written to the profile on first launch.
//
//go:embed defaults/user.js
var defaultUserJS []byte

func fatal(msg string) {
	showError(msg)
	os.Exit(1)
}

func main() {
	// 1. Resolve the launcher's own directory (handles shortcuts, symlinks, cloud sync stubs)
	exePath, err := os.Executable()
	if err != nil {
		fatal("Cannot determine launcher location:\n" + err.Error())
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil && resolved != "" {
		exePath = resolved
	}
	root := filepath.Dir(exePath)

	// 2. Load configuration (portable.ini / ZenBrowserPortable.ini) with layout auto-detect
	cfg := loadConfig(root)
	appDir := resolvePath(root, cfg.AppDir)
	zenExe := filepath.Join(appDir, cfg.Executable)
	profileDir := resolvePath(root, cfg.ProfileDir)
	tempDir := resolvePath(root, cfg.TempDir)
	cacheDir := resolvePath(root, cfg.CacheDir)
	settingsDir := resolvePath(root, cfg.SettingsDir)

	// 3. Verify browser executable exists
	if _, err := os.Stat(zenExe); os.IsNotExist(err) {
		fatal(fmt.Sprintf(
			"Zen Browser not found!\n\n"+
				"Expected:\n  %s\n\n"+
				"Make sure the 'App' folder contains the browser files.",
			zenExe,
		))
	}

	// 4. Create data directories
	dirs := []string{profileDir, tempDir, cacheDir}
	if settingsDir != "" {
		dirs = append(dirs, settingsDir)
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			fatal(fmt.Sprintf("Cannot create directory:\n  %s\n\n%s", d, err.Error()))
		}
	}

	// 5. Seed user.js on first run
	userJS := filepath.Join(profileDir, "user.js")
	if _, err := os.Stat(userJS); os.IsNotExist(err) {
		if err := os.WriteFile(userJS, defaultUserJS, 0o644); err != nil {
			fatal("Cannot write default user.js:\n" + err.Error())
		}
	}

	// 6. Environment - redirect temp and disable crash reporter
	os.Setenv("TEMP", tempDir)
	os.Setenv("TMP", tempDir)
	os.Setenv("MOZ_CRASHREPORTER_DISABLE", "1")

	// 7. Snapshot %APPDATA%\zen\Profiles to detect internal Backup Restore profiles
	appData := os.Getenv("APPDATA")
	localAppData := os.Getenv("LOCALAPPDATA")
	var profilesRoot string
	if appData != "" {
		profilesRoot = filepath.Join(appData, "zen", "Profiles")
	}
	beforeProfiles := snapshotProfileDirs(profilesRoot)
	startTime := time.Now()

	// 8. Launch browser with portable arguments
	args := buildLaunchArgs(cfg, root, os.Args[1:])

	cmd := exec.Command(zenExe, args...)
	cmd.Dir = appDir
	cmd.Env = os.Environ()

	if err := cmd.Start(); err != nil {
		fatal("Failed to start Zen Browser:\n" + err.Error())
	}
	_ = cmd.Wait()

	// 9. Sync back any profile created by Zen's internal Backup Restore flow
	if profilesRoot != "" {
		if restored := findRestoredProfile(profilesRoot, beforeProfiles, startTime); restored != "" {
			waitForExeExit(zenExe)
			if err := syncRestoredProfile(restored, profileDir, defaultUserJS); err != nil {
				showError("Failed to sync restored backup into portable profile:\n" + err.Error())
			}
		}
	}

	// 10. Remove leftover empty Zen AppData directories (non-empty dirs are untouched)
	var cleanup []string
	if appData != "" {
		cleanup = append(cleanup,
			filepath.Join(appData, "zen", "Profiles"),
			filepath.Join(appData, "zen"),
		)
	}
	if localAppData != "" {
		cleanup = append(cleanup, filepath.Join(localAppData, "zen"))
	}
	cleanupEmptyDirs(cleanup...)
}
