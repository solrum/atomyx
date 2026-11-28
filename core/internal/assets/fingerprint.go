package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// fingerprintLength is the number of hex digits kept from the digest.
// Sixty-four bits keep two different contents from sharing a directory
// in practice, and the name stays short enough to read in a path.
const fingerprintLength = 16

// FingerprintFiles returns a short digest of the named files. Each
// file contributes its base name, its size and its bytes, in the order
// given, so changing any of them changes the digest. It is used for a
// bundle whose identity is a few known files, such as a runner archive
// and its manifest.
func FingerprintFiles(paths ...string) (string, error) {
	h := sha256.New()
	for _, path := range paths {
		if err := hashFile(h, filepath.Base(path), path); err != nil {
			return "", err
		}
	}
	return shorten(h.Sum(nil)), nil
}

// FingerprintTree returns a short digest of the directory tree dir,
// covering exactly what CopyOnce copies. Each regular file contributes
// its slash-separated relative path, its permission bits, its size and
// its bytes, in lexical path order. Contents are hashed rather than
// modification times, because an install rewrites every mtime without
// changing a byte, and a reinstall of the same release must reuse its
// cache. The trees it is used on hold source files only, so reading
// them costs little.
func FingerprintTree(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return hashFile(h, filepath.ToSlash(rel)+"\x00"+strconv.FormatUint(uint64(info.Mode().Perm()), 8), path)
	})
	if err != nil {
		return "", fmt.Errorf("assets: fingerprint %s: %w", dir, err)
	}
	return shorten(h.Sum(nil)), nil
}

// hashFile feeds label, the size and the bytes of the file at path into
// h. The label and the size are length-prefixed so two different file
// sets cannot produce the same byte stream.
func hashFile(h io.Writer, label, path string) error {
	in, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("assets: fingerprint %s: %w", path, err)
	}
	defer func() { _ = in.Close() }()
	info, err := in.Stat()
	if err != nil {
		return fmt.Errorf("assets: fingerprint %s: %w", path, err)
	}
	_, _ = fmt.Fprintf(h, "%d:%s:%d:", len(label), label, info.Size())
	if _, err := io.Copy(h, in); err != nil {
		return fmt.Errorf("assets: fingerprint %s: %w", path, err)
	}
	return nil
}

func shorten(sum []byte) string {
	return hex.EncodeToString(sum)[:fingerprintLength]
}
