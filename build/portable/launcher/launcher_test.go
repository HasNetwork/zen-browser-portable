// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestLoadConfigStandaloneAndPAFAutoDetect(t *testing.T) {
	t.Run("standalone default", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "App"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "App", "zen.exe"), []byte("bin"), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg := loadConfig(root)
		if cfg.AppDir != "App" {
			t.Fatalf("expected AppDir=App, got %q", cfg.AppDir)
		}
		if cfg.Executable != "zen.exe" {
			t.Fatalf("expected Executable=zen.exe, got %q", cfg.Executable)
		}
		if cfg.ProfileDir != filepath.Join("Data", "profile") {
			t.Fatalf("expected ProfileDir=Data/profile, got %q", cfg.ProfileDir)
		}
		if !cfg.AllowMultipleInstances {
			t.Fatal("expected AllowMultipleInstances=true by default")
		}
	})

	t.Run("PAF auto-detect", func(t *testing.T) {
		root := t.TempDir()
		if err := os.MkdirAll(filepath.Join(root, "App", "zen"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "App", "zen", "zen.exe"), []byte("bin"), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg := loadConfig(root)
		expected := filepath.Join("App", "zen")
		if cfg.AppDir != expected {
			t.Fatalf("expected AppDir=%q, got %q", expected, cfg.AppDir)
		}
	})
}

func TestLoadConfigINIAndAliases(t *testing.T) {
	t.Run("portable.ini aliases", func(t *testing.T) {
		root := t.TempDir()
		ini := `
; comment line
# another comment
[Portable]
FirefoxDirectory=App\custom
FirefoxExecutable=custom-zen.exe
ProfileDirectory=Data\profile\work
SettingsDirectory=Data\settings
TempDirectory=Data\tmp
CacheDirectory=Data\cch
AdditionalParameters=--class "Zen Work" -P 'dev'
LocalHomepage=Data\home.html
AllowMultipleInstances=false
`
		if err := os.WriteFile(filepath.Join(root, "portable.ini"), []byte(ini), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg := loadConfig(root)
		if cfg.AppDir != `App\custom` {
			t.Fatalf("unexpected AppDir: %q", cfg.AppDir)
		}
		if cfg.Executable != "custom-zen.exe" {
			t.Fatalf("unexpected Executable: %q", cfg.Executable)
		}
		if cfg.ProfileDir != `Data\profile\work` {
			t.Fatalf("unexpected ProfileDir: %q", cfg.ProfileDir)
		}
		if cfg.SettingsDir != `Data\settings` {
			t.Fatalf("unexpected SettingsDir: %q", cfg.SettingsDir)
		}
		if cfg.TempDir != `Data\tmp` {
			t.Fatalf("unexpected TempDir: %q", cfg.TempDir)
		}
		if cfg.CacheDir != `Data\cch` {
			t.Fatalf("unexpected CacheDir: %q", cfg.CacheDir)
		}
		if cfg.LocalHomepage != `Data\home.html` {
			t.Fatalf("unexpected LocalHomepage: %q", cfg.LocalHomepage)
		}
		if cfg.AllowMultipleInstances {
			t.Fatal("expected AllowMultipleInstances=false")
		}
	})

	t.Run("ZenBrowserPortable.ini fallback with Zen aliases", func(t *testing.T) {
		root := t.TempDir()
		ini := `
[ZenBrowserPortable]
ZenDirectory=App\alt
ZenExecutable=zen-alt.exe
AllowMultipleInstances=yes
`
		if err := os.WriteFile(filepath.Join(root, "ZenBrowserPortable.ini"), []byte(ini), 0o644); err != nil {
			t.Fatal(err)
		}

		cfg := loadConfig(root)
		if cfg.AppDir != `App\alt` {
			t.Fatalf("unexpected AppDir: %q", cfg.AppDir)
		}
		if cfg.Executable != "zen-alt.exe" {
			t.Fatalf("unexpected Executable: %q", cfg.Executable)
		}
		if !cfg.AllowMultipleInstances {
			t.Fatal("expected AllowMultipleInstances=true")
		}
	})
}

func TestSplitArgs(t *testing.T) {
	got := splitArgs(`--flag "hello world" 'single quoted' plain`)
	want := []string{"--flag", "hello world", "single quoted", "plain"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("splitArgs got %#v, want %#v", got, want)
	}
	if empty := splitArgs("   \t  "); len(empty) != 0 {
		t.Fatalf("expected empty slice, got %#v", empty)
	}
}

func TestBuildLaunchArgs(t *testing.T) {
	root := t.TempDir()
	cfg := Config{
		ProfileDir:             `Data\profile\main`,
		AdditionalParameters:   `--flag "a b"`,
		LocalHomepage:          `Data\start.html`,
		AllowMultipleInstances: true,
	}

	got := buildLaunchArgs(cfg, root, nil)
	want := []string{
		"--profile", filepath.Join(root, "Data", "profile", "main"),
		"--no-remote",
		"--flag", "a b",
		filepath.Join(root, "Data", "start.html"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildLaunchArgs (no cliArgs) got %#v, want %#v", got, want)
	}

	cfg.AllowMultipleInstances = false
	gotWithCLI := buildLaunchArgs(cfg, root, []string{"https://example.com"})
	wantWithCLI := []string{
		"--profile", filepath.Join(root, "Data", "profile", "main"),
		"--flag", "a b",
		"https://example.com",
	}
	if !reflect.DeepEqual(gotWithCLI, wantWithCLI) {
		t.Fatalf("buildLaunchArgs (with cliArgs) got %#v, want %#v", gotWithCLI, wantWithCLI)
	}
}

func TestBackupSnapshotFindAndSync(t *testing.T) {
	profilesRoot := filepath.Join(t.TempDir(), "Profiles")
	if err := os.MkdirAll(filepath.Join(profilesRoot, "existing.default"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Missing directory returns empty snapshot.
	if empty := snapshotProfileDirs(filepath.Join(profilesRoot, "nope")); len(empty) != 0 {
		t.Fatalf("expected empty snapshot for missing dir, got %v", empty)
	}

	before := snapshotProfileDirs(profilesRoot)
	if _, ok := before["existing.default"]; !ok {
		t.Fatal("expected existing.default in snapshot")
	}

	start := time.Now()
	if found := findRestoredProfile(profilesRoot, before, start); found != "" {
		t.Fatalf("expected no restored profile, got %q", found)
	}

	// Create an old unrelated dir that should be ignored.
	oldDir := filepath.Join(profilesRoot, "old.profile")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldTime := start.Add(-1 * time.Hour)
	if err := os.Chtimes(oldDir, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	// Create a newly restored profile.
	restoredDir := filepath.Join(profilesRoot, "restored.abc123")
	if err := os.MkdirAll(filepath.Join(restoredDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(restoredDir, "prefs.js"), []byte("restored"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(restoredDir, "sub", "data.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}

	found := findRestoredProfile(profilesRoot, before, start)
	if found != restoredDir {
		t.Fatalf("expected restored dir %q, got %q", restoredDir, found)
	}

	// Sync into an existing target profile dir.
	target := filepath.Join(t.TempDir(), "Data", "profile")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "old.txt"), []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}

	defaultJS := []byte(`user_pref("zen.portable.mode", true);`)
	if err := syncRestoredProfile(restoredDir, target, defaultJS); err != nil {
		t.Fatalf("syncRestoredProfile failed: %v", err)
	}

	// Previous profile preserved.
	prevData, err := os.ReadFile(filepath.Join(target+".pre-restore", "old.txt"))
	if err != nil || string(prevData) != "previous" {
		t.Fatalf("expected previous profile backup, err=%v data=%q", err, prevData)
	}
	// Restored files copied.
	nested, err := os.ReadFile(filepath.Join(target, "sub", "data.txt"))
	if err != nil || string(nested) != "nested" {
		t.Fatalf("expected nested restored file, err=%v data=%q", err, nested)
	}
	// Default user.js seeded.
	seeded, err := os.ReadFile(filepath.Join(target, "user.js"))
	if err != nil || string(seeded) != string(defaultJS) {
		t.Fatalf("expected default user.js seeded, err=%v data=%q", err, seeded)
	}
	// Original restored dir removed.
	if _, err := os.Stat(restoredDir); !os.IsNotExist(err) {
		t.Fatalf("expected restoredDir to be removed, err=%v", err)
	}
}

func TestCleanupEmptyDirs(t *testing.T) {
	base := t.TempDir()
	emptyDir := filepath.Join(base, "empty")
	nonEmptyDir := filepath.Join(base, "nonempty")
	missingDir := filepath.Join(base, "missing")

	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nonEmptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nonEmptyDir, "keep.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}

	cleanupEmptyDirs("", emptyDir, nonEmptyDir, missingDir)

	if _, err := os.Stat(emptyDir); !os.IsNotExist(err) {
		t.Fatalf("expected emptyDir to be removed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(nonEmptyDir, "keep.txt")); err != nil {
		t.Fatalf("expected nonEmptyDir contents to be preserved, err=%v", err)
	}
}
