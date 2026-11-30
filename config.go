package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// configured application files (XDG Base Directory Specification)
const (
	configAppDir   = "mymquery"
	configFileName = "env"
	localEnvFile   = ".env"
)

// secretConfigKeys are variables which must not be readable by other users
var secretConfigKeys = []string{"API_TOKEN", "GEMINI_API_KEY", "MISTRAL_API_KEY", "OPENAI_API_KEY"}

// sharedGroupKey declares (in a file with secrets) that the file is
// intentionally shared with members of a group, e.g. a system-wide file with
// institution's API keys. It applies to the file it is written in only.
const sharedGroupKey = "SHARED_WITH_GROUP"

// configLocations describes where configuration files are looked for
type configLocations struct {
	// systemDirs are XDG_CONFIG_DIRS (the first one is the most important)
	systemDirs []string
	// userDir is XDG_CONFIG_HOME
	userDir string
	// explicit is a file set via -env-file ("" = none)
	explicit string
	// useLocal enables ./.env (in a development setup only, see localEnvApplies)
	useLocal bool
}

// defaultConfigLocations returns the locations according to the environment
func defaultConfigLocations(explicit string) configLocations {
	loc := configLocations{explicit: explicit}
	dirs := os.Getenv("XDG_CONFIG_DIRS")
	if dirs == "" {
		dirs = "/etc/xdg"
	}
	for _, d := range filepath.SplitList(dirs) {
		if filepath.IsAbs(d) {
			loc.systemDirs = append(loc.systemDirs, d)
		}
	}
	loc.userDir = os.Getenv("XDG_CONFIG_HOME")
	if loc.userDir == "" || !filepath.IsAbs(loc.userDir) {
		if home, err := os.UserHomeDir(); err == nil {
			loc.userDir = filepath.Join(home, ".config")
		}
	}
	loc.useLocal = explicit == "" && localEnvApplies()
	return loc
}

// localEnvApplies tells whether ./.env is used: only when the binary is run
// from the current directory (e.g. `./mymquery` in the source tree). An
// installed binary (e.g. in /usr/local/bin) ignores .env files in whatever
// directory the user is in.
func localEnvApplies() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	if real, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = real
	}
	return filepath.Dir(exe) == cwd
}

// userConfigPath returns the user's configuration file ("" if unknown)
func (loc configLocations) userConfigPath() string {
	if loc.userDir == "" {
		return ""
	}
	return filepath.Join(loc.userDir, configAppDir, configFileName)
}

// files returns configuration files in the order of increasing precedence
// (a value from a later file overrides the earlier ones)
func (loc configLocations) files() []string {
	var ans []string
	for _, d := range slices.Backward(loc.systemDirs) {
		ans = append(ans, filepath.Join(d, configAppDir, configFileName))
	}
	if p := loc.userConfigPath(); p != "" {
		ans = append(ans, p)
	}
	if loc.explicit != "" {
		ans = append(ans, loc.explicit)
	} else if loc.useLocal {
		ans = append(ans, localEnvFile)
	}
	return ans
}

// isSystemFile tells whether path is in one of the system config dirs
func (loc configLocations) isSystemFile(path string) bool {
	for _, d := range loc.systemDirs {
		if path == filepath.Join(d, configAppDir, configFileName) {
			return true
		}
	}
	return false
}

// loadConfig reads and merges the configuration files (missing ones are
// skipped, except for an explicit one). It returns warnings about files
// with unsafe permissions.
func loadConfig(loc configLocations) (values map[string]string, warnings []string, err error) {
	values = make(map[string]string)
	for _, path := range loc.files() {
		if path == loc.explicit {
			if _, err := os.Stat(path); err != nil {
				return nil, nil, fmt.Errorf("env file %s: %w", path, err)
			}
		}
		file, err := loadDotEnv(path)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to read %s: %w", path, err)
		}
		if st, err := os.Stat(path); err == nil {
			warnings = append(warnings, checkConfigPerms(path, st, file, loc.isSystemFile(path))...)
		}
		for k, v := range file {
			if k != sharedGroupKey { // a declaration about the file only
				values[k] = v
			}
		}
	}
	return values, warnings, nil
}

// checkConfigPerms returns warnings about a configuration file which other
// users can modify (they could e.g. redirect API_URL and collect tokens) or
// which contains secrets readable by unintended users
func checkConfigPerms(path string, st os.FileInfo, values map[string]string, system bool) []string {
	var warnings []string
	perm := st.Mode().Perm()
	if perm&0o022 != 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%s can be modified by other users (fix: chmod go-w %s)", path, path))
	}
	if uid, ok := fileOwner(st); ok && uid != 0 && uid != os.Getuid() {
		warnings = append(warnings, fmt.Sprintf(
			"%s is owned by another user (uid %d), who can change its settings", path, uid))
	}
	var secrets []string
	for _, k := range secretConfigKeys {
		if values[k] != "" {
			secrets = append(secrets, k)
		}
	}
	if len(secrets) == 0 {
		return warnings
	}
	what := fmt.Sprintf("%s contains %s", path, strings.Join(secrets, ", "))
	group := values[sharedGroupKey]
	if group == "" {
		if perm&0o077 == 0 {
			return warnings
		}
		if system {
			return append(warnings, fmt.Sprintf(
				"%s but other users can read it (fix: add %s=<group> to the file, then "+
					"chgrp <group> %s; chmod 640 %s)", what, sharedGroupKey, path, path))
		}
		return append(warnings, fmt.Sprintf(
			"%s but other users can read it (fix: chmod 600 %s)", what, path))
	}
	// the file is intentionally shared with a group
	if perm&0o004 != 0 {
		warnings = append(warnings, fmt.Sprintf(
			"%s and is meant for group %s but all users can read it (fix: chmod o-r %s)",
			what, group, path))
	}
	gid, status := lookupGroupGid(group)
	switch status {
	case groupFound:
		if fileGid, ok := fileGroup(st); ok && strconv.Itoa(fileGid) != gid {
			warnings = append(warnings, fmt.Sprintf(
				"%s and is meant for group %s but belongs to another group (fix: chgrp %s %s)",
				what, group, group, path))
		}
	case groupNotFound:
		warnings = append(warnings, fmt.Sprintf(
			"%s and is meant for group %s but no such group exists (%s)",
			what, group, sharedGroupKey))
	}
	return warnings
}

type groupLookupStatus int

const (
	groupFound groupLookupStatus = iota
	groupNotFound
	// groupUnknown means the group cannot be resolved (no NSS tool available etc.)
	groupUnknown
)

// getentTimeout limits a group lookup (an LDAP server may be slow or down)
const getentTimeout = 3 * time.Second

// lookupGroupGid returns the gid of a group given by its name or a numeric
// gid. Go's own lookup (without cgo) reads /etc/group only, so for groups
// from LDAP (sssd etc.) it falls back to getent, which uses NSS.
func lookupGroupGid(group string) (string, groupLookupStatus) {
	if _, err := strconv.Atoi(group); err == nil {
		return group, groupFound
	}
	if g, err := user.LookupGroup(group); err == nil {
		return g.Gid, groupFound
	}
	if strings.HasPrefix(group, "-") {
		return "", groupNotFound
	}
	getent, err := exec.LookPath("getent")
	if err != nil {
		return "", groupUnknown
	}
	ctx, cancel := context.WithTimeout(context.Background(), getentTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, getent, "group", group).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 2 { // key not found
			return "", groupNotFound
		}
		return "", groupUnknown
	}
	return parseGetentGroup(string(out))
}

// parseGetentGroup extracts the gid from `getent group` output
// (name:password:gid:members)
func parseGetentGroup(out string) (string, groupLookupStatus) {
	line, _, _ := strings.Cut(out, "\n")
	fields := strings.Split(line, ":")
	if len(fields) < 3 {
		return "", groupUnknown
	}
	if _, err := strconv.Atoi(fields[2]); err != nil {
		return "", groupUnknown
	}
	return fields[2], groupFound
}

// updateConfigFile sets variables in a configuration file (other lines,
// incl. comments, are kept). The file is readable only by its owner.
func updateConfigFile(path string, values map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var lines []string
	if data, err := os.ReadFile(path); err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			lines = append(lines, sc.Text())
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	done := make(map[string]bool)
	for i, line := range lines {
		k, _, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		k = strings.TrimSpace(k)
		if v, set := values[k]; ok && set && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			lines[i] = k + "=" + quoteConfigValue(v)
			done[k] = true
		}
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		if !done[k] {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		lines = append(lines, k+"="+quoteConfigValue(values[k]))
	}
	// write a new file and rename it, so a failure does not destroy the old one
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+configFileName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(strings.Join(lines, "\n") + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func quoteConfigValue(v string) string {
	switch {
	case !strings.ContainsAny(v, " #\"'"):
		return v
	case strings.Contains(v, "'"):
		return `"` + v + `"`
	}
	return "'" + v + "'"
}
