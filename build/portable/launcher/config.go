// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at http://mozilla.org/MPL/2.0/.

package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// Config holds portable launcher configuration loaded from portable.ini
// or ZenBrowserPortable.ini with sensible defaults for both standalone and
// PortableApps.com (PAF) directory layouts.
type Config struct {
	AppDir                 string
	ProfileDir             string
	SettingsDir            string
	TempDir                string
	CacheDir               string
	Executable             string
	AdditionalParameters   string
	LocalHomepage          string
	AllowMultipleInstances bool
}

func defaultConfig() Config {
	return Config{
		ProfileDir:             filepath.Join("Data", "profile"),
		TempDir:                filepath.Join("Data", "temp"),
		CacheDir:               filepath.Join("Data", "cache"),
		Executable:             "zen.exe",
		AllowMultipleInstances: true,
	}
}

func loadConfig(root string) Config {
	cfg := defaultConfig()

	var iniPath string
	for _, name := range []string{"portable.ini", "ZenBrowserPortable.ini"} {
		candidate := filepath.Join(root, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			iniPath = candidate
			break
		}
	}

	if iniPath != "" {
		parseINI(iniPath, &cfg)
	}

	if cfg.Executable == "" {
		cfg.Executable = "zen.exe"
	}

	// Auto-detect PAF (App/zen/<exe>) vs Standalone (App/<exe>) when AppDir is unset.
	if cfg.AppDir == "" {
		pafAppDir := filepath.Join("App", "zen")
		if _, err := os.Stat(filepath.Join(root, pafAppDir, cfg.Executable)); err == nil {
			cfg.AppDir = pafAppDir
		} else {
			cfg.AppDir = "App"
		}
	}

	return cfg
}

func parseINI(path string, cfg *Config) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		val := strings.TrimSpace(line[idx+1:])
		if val == "" {
			continue
		}

		switch key {
		case "appdirectory", "firefoxdirectory", "zendirectory":
			cfg.AppDir = val
		case "profiledirectory":
			cfg.ProfileDir = val
		case "settingsdirectory":
			cfg.SettingsDir = val
		case "tempdirectory":
			cfg.TempDir = val
		case "cachedirectory":
			cfg.CacheDir = val
		case "executable", "firefoxexecutable", "zenexecutable":
			cfg.Executable = val
		case "additionalparameters":
			cfg.AdditionalParameters = val
		case "localhomepage":
			cfg.LocalHomepage = val
		case "allowmultipleinstances":
			switch strings.ToLower(val) {
			case "false", "0", "no", "off":
				cfg.AllowMultipleInstances = false
			case "true", "1", "yes", "on":
				cfg.AllowMultipleInstances = true
			}
		}
	}
}

func resolvePath(root, p string) string {
	if p == "" {
		return ""
	}
	normalized := filepath.FromSlash(strings.ReplaceAll(p, "\\", "/"))
	if filepath.IsAbs(p) || filepath.IsAbs(normalized) {
		return filepath.Clean(normalized)
	}
	return filepath.Clean(filepath.Join(root, normalized))
}

func splitArgs(s string) []string {
	var args []string
	var cur strings.Builder
	var quote byte
	inArg := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
			inArg = true
		case ' ', '\t', '\r', '\n':
			if inArg {
				args = append(args, cur.String())
				cur.Reset()
				inArg = false
			}
		default:
			cur.WriteByte(c)
			inArg = true
		}
	}
	if inArg {
		args = append(args, cur.String())
	}
	return args
}

func buildLaunchArgs(cfg Config, root string, cliArgs []string) []string {
	args := []string{"--profile", resolvePath(root, cfg.ProfileDir)}
	if cfg.AllowMultipleInstances {
		args = append(args, "--no-remote")
	}
	if cfg.AdditionalParameters != "" {
		args = append(args, splitArgs(cfg.AdditionalParameters)...)
	}
	args = append(args, cliArgs...)
	if cfg.LocalHomepage != "" && len(cliArgs) == 0 {
		if strings.Contains(cfg.LocalHomepage, "://") {
			args = append(args, cfg.LocalHomepage)
		} else {
			args = append(args, resolvePath(root, cfg.LocalHomepage))
		}
	}
	return args
}
