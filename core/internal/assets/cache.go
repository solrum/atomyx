package assets

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const cacheAppName = "atomyx"

// CacheDir returns the writable directory that holds the files derived
// from a release's assets, keyed by version so two releases never share
// a directory. cacheRoot is the per-user cache directory, such as the
// value of os.UserCacheDir.
func CacheDir(cacheRoot, version string) string {
	key := strings.NewReplacer("/", "_", string(filepath.Separator), "_").Replace(version)
	if key == "" || key == "." || key == ".." {
		key = "unversioned"
	}
	return filepath.Join(cacheRoot, cacheAppName, key)
}

// CopyOnce copies the directory tree src to dst unless dst already
// exists, so a release's assets are copied once and never into the
// install prefix. The copy is made in a sibling directory and renamed
// into place, so a concurrent caller or an interrupted copy never
// leaves a partial dst. It reports whether this call made the copy.
// Regular files keep their permission bits, and anything that is
// neither a directory nor a regular file is skipped.
func CopyOnce(src, dst string) (bool, error) {
	if _, err := os.Stat(dst); err == nil {
		return false, nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("assets: inspect %s: %w", dst, err)
	}
	parent := filepath.Dir(dst)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return false, fmt.Errorf("assets: create %s: %w", parent, err)
	}
	staging, err := os.MkdirTemp(parent, filepath.Base(dst)+".partial-")
	if err != nil {
		return false, fmt.Errorf("assets: create a staging directory: %w", err)
	}
	if err := copyTree(src, staging); err != nil {
		_ = os.RemoveAll(staging)
		return false, err
	}
	if err := os.Rename(staging, dst); err != nil {
		_ = os.RemoveAll(staging)
		// A concurrent caller that finished first leaves dst behind,
		// and its copy is the one to use.
		if _, statErr := os.Stat(dst); statErr == nil {
			return false, nil
		}
		return false, fmt.Errorf("assets: move the copy into %s: %w", dst, err)
	}
	return true, nil
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		switch {
		case entry.IsDir():
			return os.MkdirAll(target, 0o755)
		case entry.Type().IsRegular():
			return copyFile(path, target)
		default:
			return nil
		}
	})
}

func copyFile(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
