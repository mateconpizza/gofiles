package files

import (
	"os"
	"path/filepath"
)

// DefaultManager is the default FileManager instance for package-level file
// operations.
var DefaultManager = NewFileManager()

// FileManager provides file system operations.
type FileManager struct{}

// NewFileManager returns a new FileManager instance.
func NewFileManager() *FileManager { return &FileManager{} }

// New creates a file at this given path.
func (fm *FileManager) New(path string, existsOK bool) (*os.File, error) { return New(path, existsOK) }

// NewTempFile creates a temporary file with the provided prefix.
func (fm *FileManager) NewTempFile(prefix, ext string) (*os.File, error) {
	return NewTempFile(prefix, ext)
}

// Read reads the entire contents of a file.
func (fm *FileManager) Read(path string) ([]byte, error) { return Read(path) }

// Exists checks if a file exists.
func (fm *FileManager) Exists(path string) bool { return Exists(path) }

// ExistsErr returns an error if a path does not exist or cannot be accessed.
func (fm *FileManager) ExistsErr(path string) error { return ExistsErr(path) }

// EnsureExt appends the specified suffix to the filename.
func (fm *FileManager) EnsureExt(s, suffix string) string { return EnsureExt(s, suffix) }

// StripExts removes all suffixes from the path.
func (fm *FileManager) StripExts(p string) string { return StripExts(p) }

// Find returns a list of files matching the provided pattern.
func (fm *FileManager) Find(root, pattern string) ([]string, error) { return Find(root, pattern) }

// FindWithExclude returns files matching an extension, excluding specified names.
func (fm *FileManager) FindWithExclude(path, fileExt string, exclude ...string) ([]string, error) {
	return ListWithExclude(path, fileExt, exclude...)
}

// Rm removes the specified file if it exists.
func (fm *FileManager) Rm(path string) error { return Remove(path) }

// RmAll removes the specified file if it exists.
func (fm *FileManager) RmAll(path string) error { return RemoveAll(path) }

// RmEmptyDirs removes empty directories.
func (fm *FileManager) RmEmptyDirs(root string) error { return RemoveEmptyDirs(root) }

// RmAllWithException removes all entries in dir except those whose names are
// in keep.
func (fm *FileManager) RmAllWithException(path string, keep map[string]struct{}) error { return RemoveWithException(path, keep) }

// Move moves/renames a file from src to dst.
func (fm *FileManager) Move(src, dst string) error { return os.Rename(src, dst) }

// Mkdir creates a new directory at the specified path.
func (fm *FileManager) Mkdir(path string) error { return mkdir(path) }

// MkdirAll creates all the given paths.
func (fm *FileManager) MkdirAll(s ...string) error { return MkdirAll(s...) }

// Size returns the size of a file in bytes.
func (fm *FileManager) Size(path string) int64 { return SizeBytes(path) }

// Abs returns the absolute path of a path.
func (fm *FileManager) Abs(path string) (string, error) { return filepath.Abs(path) }

// Base returns the last element of path.
func (fm *FileManager) Base(path string) string { return filepath.Base(path) }

// Dir returns the directory portion of a path.
func (fm *FileManager) Dir(path string) string { return filepath.Dir(path) }

// Ext returns the file extension of a path.
func (fm *FileManager) Ext(path string) string { return filepath.Ext(path) }

// Join joins path elements into a single path.
func (fm *FileManager) Join(elem ...string) string { return filepath.Join(elem...) }

// IsDir checks if the given path exists and refers to a directory.
func (fm *FileManager) IsDir(path string) bool { return IsDir(path) }

// IsFile checks if the given path exists and refers to a regular file.
func (fm *FileManager) IsFile(path string) bool { return IsFile(path) }

// IsEmpty reports whether the file at path f has no content.
func (fm *FileManager) IsEmpty(path string) bool { return IsEmpty(path) }

// IsEmptyPath reports whether the directory at path is empty.
func (fm *FileManager) IsEmptyPath(path string) (bool, error) { return IsEmptyPath(path) }
