// Package files provides utilities for common file and directory operations.
package files

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

var (
	// ErrPathNotFound indicates that the specified path does not exist.
	ErrPathNotFound = errors.New("path not found")

	// ErrPathEmpty indicates that the path is empty.
	ErrPathEmpty = errors.New("path is empty")

	// ErrInvalidFilename indicates that the filename is invalid.
	ErrInvalidFilename = errors.New("invalid filename")

	// ErrInvalidFilepath indicates that the filepath is invalid.
	ErrInvalidFilepath = errors.New("invalid filepath")
)

const (
	// DirPerm defines default private directory permissions.
	DirPerm = 0o700

	// FilePerm defines default private file permissions.
	FilePerm = 0o600

	// DirPermPublic defines default public directory permissions.
	DirPermPublic = 0o755

	// FilePermPublic defines default public file permissions.
	FilePermPublic = 0o644
)

// New creates a file at this given path.
// If the file already exists, the function succeeds when existsOK is true.
func New(path string, existsOK bool) (*os.File, error) {
	clean := filepath.Clean(path)
	if clean != path {
		return nil, fmt.Errorf("%w: %q", ErrInvalidFilepath, path)
	}

	if Exists(clean) && !existsOK {
		return nil, fmt.Errorf("%w: %q", os.ErrExist, path)
	}

	if !Exists(filepath.Dir(clean)) {
		if err := MkdirAll(filepath.Dir(clean)); err != nil {
			return nil, err
		}
	}

	f, err := os.Create(clean)
	if err != nil {
		return nil, fmt.Errorf("error creating file: %w", err)
	}

	return f, nil
}

// NewWithData creates a file and writes the provided data to it.
func NewWithData(path string, data []byte, existsOK bool) (*os.File, error) {
	f, err := New(path, existsOK)
	if err != nil {
		return nil, err
	}

	return f, saveBytestToFile(f, data)
}

// NewTempFile creates a temporary file with the provided prefix.
func NewTempFile(prefix, ext string) (*os.File, error) {
	tempFile, err := os.CreateTemp("", fmt.Sprintf("%s-*.%s", prefix, ext))
	if err != nil {
		return nil, fmt.Errorf("error creating temp file: %w", err)
	}

	slog.Debug("created temp file", "name", tempFile.Name())

	return tempFile, nil
}

// NewTempFileWithData creates a temporary file and writes the provided data
// to it.
func NewTempFileWithData(prefix, extension string, d []byte) (*os.File, error) {
	tf, err := NewTempFile(prefix, extension)
	if err != nil {
		return nil, fmt.Errorf("error creating temp file: %w", err)
	}

	return tf, saveBytestToFile(tf, d)
}

// Read reads the entire contents of a file.
func Read(path string) ([]byte, error) {
	clean := filepath.Clean(path)
	if clean != path {
		return nil, fmt.Errorf("%w: %q", ErrInvalidFilepath, path)
	}
	return os.ReadFile(clean)
}

// Copy copies a file from src to dst, overwriting if dst exists.
func Copy(src, dst string) error {
	cleanSrc := filepath.Clean(src)
	if cleanSrc != src {
		return fmt.Errorf("%w: %q", ErrInvalidFilepath, src)
	}

	srcFile, err := os.Open(cleanSrc)
	if err != nil {
		return err
	}
	defer func() {
		if err := srcFile.Close(); err != nil {
			slog.Debug("err closing file", "name", srcFile.Name())
		}
	}()

	dstClean := filepath.Clean(dst)
	if dstClean != dst {
		return fmt.Errorf("%w: %q", ErrInvalidFilepath, dst)
	}
	dstFile, err := os.Create(dstClean)
	if err != nil {
		return err
	}
	defer func() {
		if err := dstFile.Close(); err != nil {
			slog.Debug("err closing file", "name", dstFile.Name())
		}
	}()

	_, err = io.Copy(dstFile, srcFile)
	if err != nil {
		return err
	}

	return dstFile.Sync()
}

// Exists checks if a file exists.
func Exists(s string) bool {
	_, err := os.Stat(s)
	return !os.IsNotExist(err)
}

// ExistsErr returns an error if a path does not exist or cannot be accessed.
func ExistsErr(p string) error {
	_, err := os.Stat(p)
	if err != nil {
		if os.IsNotExist(err) {
			return os.ErrNotExist
		}

		return err
	}

	return nil
}

// IsFile checks if the given path exists and refers to a regular file.
func IsFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return info.Mode().IsRegular()
}

// IsDir checks if the given path exists and refers to a directory.
func IsDir(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	return info.Mode().IsDir()
}

// IsEmpty reports whether the file at path f has no content.
func IsEmpty(f string) bool {
	return SizeBytes(f) == 0
}

// IsEmptyPath reports whether the directory at path is empty.
func IsEmptyPath(path string) (bool, error) {
	f, err := List(path, "*")
	if err != nil {
		return false, err
	}

	return len(f) == 0, nil
}

// SizeBytes returns the SizeBytes of a file.
func SizeBytes(s string) int64 {
	fi, err := os.Stat(s)
	if err != nil {
		return 0
	}

	return fi.Size()
}

// SizeToHuman converts bytes to KB, MB, or GB.
func SizeToHuman(b int64) string {
	const (
		kb = 1024
		mb = kb * 1024
		gb = mb * 1024
	)

	switch {
	case b >= gb:
		return fmt.Sprintf("%.1f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.0f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// SizeFormatted returns the file size in a human-readable format (KB, MB, GB).
func SizeFormatted(f string) string {
	b := SizeBytes(f)
	return SizeToHuman(b)
}

// MkdirAll creates all the given paths.
func MkdirAll(s ...string) error {
	for _, p := range s {
		if p == "" {
			return ErrPathEmpty
		}

		if err := mkdir(p); err != nil {
			return err
		}
	}

	return nil
}

// Remove removes the specified file if it exists.
func Remove(s string) error {
	if !Exists(s) {
		return fmt.Errorf("%w: %q", os.ErrNotExist, s)
	}

	slog.Debug("removing path", "path", s)

	if err := os.Remove(s); err != nil {
		return fmt.Errorf("removing file: %w", err)
	}

	return nil
}

// RemoveAll removes the specified file if it exists.
func RemoveAll(s string) error {
	if !Exists(s) {
		return fmt.Errorf("%w: %q", os.ErrNotExist, s)
	}

	slog.Debug("removing path", "path", s)

	if err := os.RemoveAll(s); err != nil {
		return fmt.Errorf("removing file: %w", err)
	}

	return nil
}

// RemovePruneEmpty removes the file and prunes the parent directory if left
// empty.
func RemovePruneEmpty(fname string) error {
	if !Exists(fname) {
		slog.Debug("file not found", "path", fname)
		return fmt.Errorf("%w: %q", os.ErrNotExist, fname)
	}

	if err := Remove(fname); err != nil {
		return fmt.Errorf("%w", err)
	}

	// check if the directory is empty
	fdir := filepath.Dir(fname)

	dirs, err := List(fdir, "*")
	if err != nil {
		return fmt.Errorf("listing directory: %w", err)
	}

	if len(dirs) == 0 {
		// remove empty path
		if err := Remove(fdir); err != nil {
			return fmt.Errorf("removing directory: %w", err)
		}
	}

	return nil
}

// RemoveEmptyDirs removes empty directories.
func RemoveEmptyDirs(root string) error {
	var dirs []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && path != root {
			dirs = append(dirs, path)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// In reverse order (from children to parents)
	for i := len(dirs) - 1; i >= 0; i-- {
		path := dirs[i]
		entries, err := os.ReadDir(path)
		if err != nil {
			return err
		}

		if len(entries) == 0 {
			if err := os.Remove(path); err != nil {
				slog.Debug("could not remove dir", "path", path, "err", err)
				continue
			}

			slog.Debug("removed empty directory", "path", path)
		}
	}

	return nil
}

// RemoveWithException removes all entries in dir except those whose names are
// in keep.
func RemoveWithException(dir string, keep map[string]struct{}) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if _, ok := keep[entry.Name()]; ok {
			continue
		}

		if err := os.RemoveAll(filepath.Join(dir, entry.Name())); err != nil {
			return err
		}
	}

	return nil
}

// CloseAndRemove closes the provided file and deletes the associated temporary
// file.
func CloseAndRemove(f *os.File) {
	if f == nil {
		slog.Debug("closing file: *os.File is nil")
		return
	}

	if err := f.Close(); err != nil {
		slog.Debug("closing file", "file", f.Name(), "error", err)
	}

	if err := Remove(f.Name()); err != nil {
		slog.Debug("removing file", "file", f.Name(), "error", err)
	}
}

// List returns all files found in a given path.
func List(root, pattern string) ([]string, error) {
	query := filepath.Join(root, pattern)

	files, err := filepath.Glob(query)
	if err != nil {
		return nil, fmt.Errorf("%w: getting files query: %q", err, query)
	}

	slog.Debug("found files", "count", len(files), "path", root)

	return files, nil
}

// ListWithExclude returns files matching an extension, excluding specified
// names.
func ListWithExclude(path, fileExt string, exclude ...string) ([]string, error) {
	dbFiles, err := FindByExtension(path, fileExt)
	if err != nil {
		return nil, err
	}

	dbs := make([]string, 0, len(dbFiles))
	for _, file := range dbFiles {
		if slices.Contains(exclude, file) {
			continue
		}
		dbs = append(dbs, file)
	}

	return dbs, nil
}

// ListRootFolders returns a list of root folders.
func ListRootFolders(root string, ignore ...string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("listing root folders: %w", err)
	}

	var folders []string
	for _, entry := range entries {
		if entry.IsDir() && !slices.Contains(ignore, entry.Name()) {
			folders = append(folders, entry.Name())
		}
	}

	return folders, nil
}

// Find returns a list of files matching the provided pattern.
func Find(root, pattern string) ([]string, error) {
	f, err := filepath.Glob(filepath.Join(root, pattern))
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}

	if len(f) == 0 {
		return nil, fmt.Errorf("%w: %q", os.ErrNotExist, pattern)
	}

	return f, nil
}

// FindByExtension finds files matching the given extensions under a root path.
func FindByExtension(root string, ext ...string) ([]string, error) {
	var fs []string
	for _, e := range ext {
		f, err := findByExt(root, e)
		if err != nil {
			return nil, err
		}

		fs = append(fs, f...)
	}

	return fs, nil
}

// FindRecursively recursively finds all files in root matching the specified extension.
func FindRecursively(ctx context.Context, root, ext string) ([]string, error) {
	var matches []string

	// Ensure extension starts with a dot (e.g., "enc" -> ".enc")
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		// Check for context cancellation at each step
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}

		if err != nil {
			return err
		}

		// Skip directories
		if d.IsDir() {
			return nil
		}

		// Check extension
		if filepath.Ext(path) == ext {
			matches = append(matches, path)
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	return matches, nil
}

// EnsureExt appends the specified suffix to the filename.
func EnsureExt(s, suffix string) string {
	if s == "" || suffix == "" || suffix == "." {
		return s
	}

	if !strings.HasPrefix(suffix, ".") {
		suffix = "." + suffix
	}

	if filepath.Ext(s) == suffix {
		return s
	}

	return s + suffix
}

// StripExts removes all suffixes from the path.
func StripExts(p string) string {
	for ext := filepath.Ext(p); ext != ""; ext = filepath.Ext(p) {
		p = p[:len(p)-len(ext)]
	}

	return p
}

// ExpandHomeDir expands a leading "~/" to the user's home directory.
func ExpandHomeDir(s string) string {
	if strings.HasPrefix(s, "~/") {
		dirname, _ := os.UserHomeDir()
		s = filepath.Join(dirname, s[2:])
	}

	return s
}

// CollapseHomeDir replaces the home directory with a tilde (~).
func CollapseHomeDir(p string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}

	if !strings.HasPrefix(p, home) {
		return p
	}

	return "~" + p[len(home):]
}

// NewJSON writes v to path as JSON, failing if the file already exists.
func NewJSON[T any](path string, v *T) error { return writeJSON(path, v, false) }

// WriteJSON writes v to path as JSON, overwriting the file if it exists.
func WriteJSON[T any](path string, v *T) error { return writeJSON(path, v, true) }

// WriteJSONIfChanged writes v to path as JSON only if the content differs
// from what's already there (or force is true / the file doesn't exist).
//
// Returns whether a write occurred.
func WriteJSONIfChanged[T any](path string, v *T, force bool) (bool, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return false, fmt.Errorf("error marshalling JSON: %w", err)
	}

	if Exists(path) && !force {
		clean := filepath.Clean(path)
		if clean != path {
			return false, fmt.Errorf("%w: %q", ErrInvalidFilepath, path)
		}

		existing, err := os.ReadFile(clean)
		if err != nil {
			return false, fmt.Errorf("error reading existing file: %w", err)
		}

		if bytes.Equal(existing, data) {
			return false, nil
		}
	}

	if err := writeBytes(path, data); err != nil {
		return false, err
	}

	slog.Debug("JsonWrite success", "path", path)

	return true, nil
}

// writeJSON marshals v and writes it to path, failing if the file exists and
// force is false.
func writeJSON[T any](path string, v *T, force bool) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("error marshalling JSON: %w", err)
	}

	if Exists(path) && !force {
		return fmt.Errorf("%w: %q", os.ErrExist, path)
	}

	return writeBytes(path, data)
}

// ReadJSON unmarshals the JSON data from the specified file.
func ReadJSON[T any](s string, v *T) error {
	clean := filepath.Clean(s)
	if clean != s {
		return fmt.Errorf("%w: %q", ErrInvalidFilepath, s)
	}

	if !Exists(clean) {
		return fmt.Errorf("%w: %q", os.ErrNotExist, clean)
	}

	content, err := os.ReadFile(clean)
	if err != nil {
		return err
	}

	err = json.Unmarshal(content, v)
	if err != nil {
		return fmt.Errorf("error unmarshalling JSON: %w", err)
	}

	return nil
}

// PrioritizeFile moves a file to the front of the list.
func PrioritizeFile(files []string, name string) {
	if len(files) == 0 {
		return
	}
	for i, f := range files {
		if filepath.Base(f) == name {
			if i != 0 {
				files[0], files[i] = files[i], files[0]
			}
			break
		}
	}
}

// NormalizePath returns a valid path using def for missing or invalid
// components.
func NormalizePath(filename, def string) (string, error) {
	if def == "" {
		return "", fmt.Errorf("normalize path: %w: default cannot be empty", ErrInvalidFilename)
	}

	filename = filepath.Clean(filename)

	// treat empty or "." as "use default"
	if filename == "" || filename == "." {
		filename = def
	}

	dir := filepath.Dir(filename)

	if err := ExistsErr(dir); err != nil {
		return "", fmt.Errorf("%w: %q", err, dir)
	}

	base := filepath.Base(filename)

	// treat directory-like or invalid base as default
	if base == "." || base == string(filepath.Separator) || base == "" {
		base = filepath.Base(def)
	}

	// if stripping suffixes yields nothing → fallback to default base
	if StripExts(base) == "" {
		base = filepath.Base(def)
	}

	// ensure extension
	if filepath.Ext(base) == "" {
		if defExt := filepath.Ext(def); defExt != "" {
			base += defExt
		}
	}

	return filepath.Join(dir, base), nil
}

// saveBytestToFile Writes the provided data to a temporary file.
func saveBytestToFile(f *os.File, data []byte) error {
	err := os.WriteFile(f.Name(), data, FilePerm)
	if err != nil {
		return fmt.Errorf("error writing to temp file: %w", err)
	}

	return nil
}

// writeBytes writes pre-marshalled data to path, creating or overwriting the file.
func writeBytes(path string, data []byte) error {
	f, err := New(path, true)
	if err != nil {
		return err
	}
	defer func() {
		if err := f.Close(); err != nil {
			slog.Debug("closing file", "file", path, "error", err)
		}
	}()

	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("error writing to file: %w", err)
	}

	return nil
}

// mkdir creates a new directory at the specified path.
func mkdir(s string) error {
	if Exists(s) {
		return nil
	}

	slog.Debug("creating path", "path", s)

	if err := os.MkdirAll(s, DirPerm); err != nil {
		return fmt.Errorf("creating %s: %w", s, err)
	}

	return nil
}

// findByExt returns a list of files with the specified extension in the
// given directory.
func findByExt(root, ext string) ([]string, error) {
	if !Exists(root) {
		slog.Debug("path not found", "path", root)
		return nil, ErrPathNotFound
	}

	files, err := filepath.Glob(root + "/*" + ext)
	if err != nil {
		return nil, fmt.Errorf("getting files: %w with suffix: %q", err, ext)
	}

	return files, nil
}
