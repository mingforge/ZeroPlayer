package main

import (
	"io"
	"os"
	"path/filepath"
	"sync"
)

// exeDir is the directory holding the running executable.
func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Dir(exe)
}

// exeDataMode is whether data lives beside the exe (in data/): the
// default for both the installer (custom install path included) and
// the portable ZIP, no marker file needed. Only when the exe dir is
// not writable (e.g. Program Files) does the app fall back to the OS
// user dirs. Tests set configOverride, which disables it.
var exeDataOnce sync.Once
var exeDataOK bool

func exeDataMode() bool {
	if configOverride != "" {
		return false
	}
	exeDataOnce.Do(func() { exeDataOK = exeDirWritable(exeDir()) })
	return exeDataOK
}

// exeDirWritable reports whether dir accepts a data/ folder: it
// creates data/ and probes it with a temp file.
func exeDirWritable(dir string) bool {
	if dir == "" {
		return false
	}
	data := filepath.Join(dir, "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		return false
	}
	f, err := os.CreateTemp(data, ".write-probe-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// portableDataDir is where the app keeps everything beside the exe.
func portableDataDir() string { return filepath.Join(exeDir(), "data") }

// migrateLegacyDirs moves the old "smovie" user dirs to "ZeroPlayer"
// the first time the renamed app runs, so existing settings, history
// and caches survive the rename. It runs once at startup, before any
// path is read.
// If the new dir already exists, or the old one is gone, it does
// nothing; a failed rename just means the app starts fresh.
func migrateLegacyDirs() {
	if configOverride != "" {
		return
	}
	migrateLegacyDir(os.UserConfigDir)
	migrateLegacyDir(os.UserCacheDir)
	if exeDataMode() {
		migrateOSDataToExe()
	}
}

// migrateOSDataToExe copies pre-1.1.3 installed-layout data (OS user
// config/cache dirs) into exe/data the first time the exe-dir layout
// runs, so settings, history and caches survive. It copies, never
// moves: the OS dirs stay as a backup. A marker in exe/data makes it
// run once; existing exe/data content is never overwritten.
func migrateOSDataToExe() {
	data := portableDataDir()
	marker := filepath.Join(data, ".migrated-from-os")
	if _, err := os.Stat(marker); err == nil {
		return
	}
	if entries, err := os.ReadDir(data); err == nil {
		for _, e := range entries {
			if e.Name() != "cache" {
				_ = os.WriteFile(marker, nil, 0o644)
				return // exe/data already in use (portable layout)
			}
		}
	}
	if dir, err := os.UserConfigDir(); err == nil {
		copyTree(filepath.Join(dir, "ZeroPlayer"), data)
	}
	if dir, err := os.UserCacheDir(); err == nil {
		copyTree(filepath.Join(dir, "ZeroPlayer"), filepath.Join(data, "cache"))
	}
	_ = os.WriteFile(marker, nil, 0o644)
}

// copyTree copies src into dst, skipping files that already exist.
func copyTree(src, dst string) {
	entries, err := os.ReadDir(src)
	if err != nil {
		return
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return
	}
	for _, e := range entries {
		s, d := filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())
		if e.IsDir() {
			copyTree(s, d)
			continue
		}
		if _, err := os.Stat(d); err == nil {
			continue
		}
		in, err := os.Open(s)
		if err != nil {
			continue
		}
		out, err := os.OpenFile(d, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = io.Copy(out, in)
			_ = out.Close()
		}
		_ = in.Close()
	}
}

func migrateLegacyDir(getDir func() (string, error)) {
	dir, err := getDir()
	if err != nil {
		return
	}
	oldPath := filepath.Join(dir, "smovie")
	newPath := filepath.Join(dir, "ZeroPlayer")
	if _, err := os.Stat(newPath); err == nil {
		return
	}
	if _, err := os.Stat(oldPath); err != nil {
		return
	}
	_ = os.Rename(oldPath, newPath)
}

// configDir is where settings, history, seasons and device files live:
// beside the exe, or the OS user config dir when the exe dir is
// not writable.
func configDir() string {
	if configOverride != "" {
		return configOverride
	}
	if exeDataMode() {
		return portableDataDir()
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "ZeroPlayer")
}

// cacheDirOverride, when set, is the cache base the user chose in
// settings: an absolute path, any drive or folder. Set once at startup
// from the loaded settings.
var cacheDirOverride string

// setCacheDirOverride records the cache base from settings. Only an
// absolute path counts; anything else leaves the default in place.
func setCacheDirOverride(path string) {
	if path == "" {
		return
	}
	if clean := filepath.Clean(path); filepath.IsAbs(clean) {
		cacheDirOverride = clean
	}
}

// validCacheDir is the cache base a settings value gives: the absolute
// path as written, or "" for empty or relative input.
func validCacheDir(path string) string {
	if path == "" {
		return ""
	}
	if clean := filepath.Clean(path); filepath.IsAbs(clean) {
		return clean
	}
	return ""
}

// cacheBaseDir is where the caches live: the folder the user chose, or
// next to the exe, or the OS user cache dir as fallback.
func cacheBaseDir() string {
	if cacheDirOverride != "" {
		return cacheDirOverride
	}
	if exeDataMode() {
		return filepath.Join(portableDataDir(), "cache")
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "ZeroPlayer")
}

// defaultCacheDir is the cache base used when the user chose none: what
// cacheBaseDir gives without an override, for the settings page to show.
func defaultCacheDir() string {
	if exeDataMode() {
		return filepath.Join(portableDataDir(), "cache")
	}
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, "ZeroPlayer")
}
