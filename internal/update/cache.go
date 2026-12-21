package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const (
	// DefaultCacheTTL is how long a successful check is reused.
	DefaultCacheTTL = 4 * time.Hour
	// DefaultErrorTTL is how long no new request follows a failed check.
	DefaultErrorTTL = 30 * time.Minute
	maxCacheSize    = 16 * 1024
)

// cacheRecord stores the latest manifest rather than the comparison result,
// so a changed installed version is evaluated against it correctly.
type cacheRecord struct {
	CheckedAt time.Time `json:"checked_at"`
	URL       string    `json:"url"`
	Failed    bool      `json:"failed,omitempty"`
	Manifest  *Manifest `json:"manifest,omitempty"`
}

// Cached returns the result of a recent check for current without network
// access. ok is false when Check should contact the endpoint. During the
// ErrorTTL after a failed check, ok is true and the manifest is empty.
func (c Checker) Cached(current string) (manifest Manifest, ok bool) {
	if c.CacheFile == "" || !c.Enabled(current) {
		return Manifest{}, false
	}
	record, err := c.loadCache()
	if err != nil || record.URL != c.URL {
		return Manifest{}, false
	}
	age := c.now().Sub(record.CheckedAt)
	if age < 0 {
		return Manifest{}, false
	}
	if record.Failed {
		return Manifest{}, record.Manifest == nil && age < c.errorTTL()
	}
	if record.Manifest == nil || age >= c.ttl() || validateManifest(*record.Manifest) != nil {
		return Manifest{}, false
	}
	return newerManifest(*record.Manifest, current), true
}

func (c Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c Checker) ttl() time.Duration {
	if c.TTL > 0 {
		return c.TTL
	}
	return DefaultCacheTTL
}

func (c Checker) errorTTL() time.Duration {
	if c.ErrorTTL > 0 {
		return c.ErrorTTL
	}
	return DefaultErrorTTL
}

func (c Checker) loadCache() (cacheRecord, error) {
	if err := prepareCacheDir(filepath.Dir(c.CacheFile), false); err != nil {
		return cacheRecord{}, err
	}
	// O_NOFOLLOW rejects a symlinked cache file; O_NONBLOCK keeps a FIFO from
	// blocking until Stat rejects it.
	file, err := os.OpenFile(c.CacheFile, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return cacheRecord{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return cacheRecord{}, err
	}
	if !info.Mode().IsRegular() || !ownedByUser(info) {
		return cacheRecord{}, errors.New("update cache is not a regular file owned by the current user")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxCacheSize+1))
	if err != nil {
		return cacheRecord{}, err
	}
	if len(data) > maxCacheSize {
		return cacheRecord{}, errors.New("update cache exceeds size limit")
	}
	var record cacheRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return cacheRecord{}, err
	}
	return record, nil
}

// storeCache replaces the cache file atomically. Errors only disable caching,
// so callers may ignore them.
func (c Checker) storeCache(record cacheRecord) error {
	if c.CacheFile == "" {
		return nil
	}
	record.CheckedAt, record.URL = c.now().UTC(), c.URL
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	dir := filepath.Dir(c.CacheFile)
	if err := prepareCacheDir(dir, true); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".update-check-*.tmp")
	if err != nil {
		return err
	}
	_, writeErr := temp.Write(append(data, '\n'))
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		os.Remove(temp.Name())
		return err
	}
	if err := os.Rename(temp.Name(), c.CacheFile); err != nil {
		os.Remove(temp.Name())
		return err
	}
	return nil
}

// prepareCacheDir requires a private directory owned by the current user. With
// create set it creates the directory and removes group and other access.
func prepareCacheDir(dir string, create bool) error {
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || !ownedByUser(info) {
		return fmt.Errorf("update cache directory %s must be a directory owned by the current user, not a symlink", dir)
	}
	if create && info.Mode().Perm()&0077 != 0 {
		return os.Chmod(dir, 0700)
	}
	return nil
}

func ownedByUser(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Geteuid()
}
