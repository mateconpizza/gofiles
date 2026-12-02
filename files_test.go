package files_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	files "github.com/mateconpizza/gofiles"
)

func createFiles(t *testing.T, dir string, n int) []string {
	t.Helper()

	fs := make([]string, 0, n)

	for i := range n {
		path := filepath.Join(dir, fmt.Sprintf("file_%d.txt", i))

		err := os.WriteFile(path, []byte("test content"), files.FilePerm)
		if err != nil {
			t.Fatalf("failed to create file %q: %v", path, err)
		}

		fs = append(fs, path)
	}

	return fs
}

func TestNew(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		setup     func(t *testing.T, dir string) string // returns file path
		existsOK  bool
		wantErr   bool
		checkErr  func(t *testing.T, err error)
		checkFile func(t *testing.T, path string, f *os.File)
	}{
		{
			name: "creates new file successfully",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "newfile.txt")
			},
			existsOK: false,
			wantErr:  false,
			checkFile: func(t *testing.T, path string, f *os.File) {
				t.Helper()

				if f == nil {
					t.Fatal("expected file handle, got nil")
				}
				if !files.Exists(path) {
					t.Errorf("file should exist at %q", path)
				}
			},
		},
		{
			name: "creates file in nested non-existent directory",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "nested", "deep", "file.txt")
			},
			existsOK: false,
			wantErr:  false,
			checkFile: func(t *testing.T, path string, f *os.File) {
				t.Helper()
				if f == nil {
					t.Fatal("expected file handle, got nil")
				}
				if !files.Exists(path) {
					t.Errorf("file should exist at %q", path)
				}
				if !files.Exists(filepath.Dir(path)) {
					t.Errorf("parent directory should exist")
				}
			},
		},
		{
			name: "fails when file exists and existsOK is false",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				path := filepath.Join(dir, "existing.txt")
				if _, err := os.Create(path); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return path
			},
			existsOK: false,
			wantErr:  true,
			checkErr: func(t *testing.T, err error) {
				t.Helper()
				if !errors.Is(err, os.ErrExist) {
					t.Errorf("expected os.ErrExist, got %v", err)
				}
				if !strings.Contains(err.Error(), "existing.txt") {
					t.Errorf("error should contain filename, got %q", err.Error())
				}
			},
		},
		{
			name: "succeeds when file exists and existsOK is true",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				path := filepath.Join(dir, "existing.txt")
				if _, err := os.Create(path); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				// Write some content to verify it gets truncated
				if err := os.WriteFile(path, []byte("old content"), files.FilePerm); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return path
			},
			existsOK: true,
			wantErr:  false,
			checkFile: func(t *testing.T, _ string, f *os.File) {
				t.Helper()
				if f == nil {
					t.Fatal("expected file handle, got nil")
				}
				// Verify file was truncated (os.Create truncates)
				info, err := f.Stat()
				if err != nil {
					t.Fatalf("failed to stat file: %v", err)
				}
				if info.Size() != 0 {
					t.Errorf("expected file to be truncated, got size %d", info.Size())
				}
			},
		},
		{
			name: "fails with unclean path dot segments",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				// Constructed manually (not via filepath.Join, which would
				// clean it automatically) so Clean(s) != s.
				return dir + "/sub/../file.txt"
			},
			existsOK: false,
			wantErr:  true,
			checkErr: func(t *testing.T, err error) {
				t.Helper()
				if !errors.Is(err, files.ErrInvalidFilepath) {
					t.Errorf("expected ErrInvalidFilepath, got %v", err)
				}
			},
		},
		{
			name: "fails with unclean path trailing slash",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return dir + "/file.txt/"
			},
			existsOK: false,
			wantErr:  true,
			checkErr: func(t *testing.T, err error) {
				t.Helper()
				if !errors.Is(err, files.ErrInvalidFilepath) {
					t.Errorf("expected ErrInvalidFilepath, got %v", err)
				}
			},
		},
		{
			name: "fails with invalid path characters",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "invalid\x00name.txt")
			},
			existsOK: false,
			wantErr:  true,
			checkErr: func(t *testing.T, err error) {
				t.Helper()
				if err == nil {
					t.Fatal("expected error with invalid path")
				}
			},
		},
		{
			name: "fails when parent is a file not a directory",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				parentFile := filepath.Join(dir, "parent")
				if _, err := os.Create(parentFile); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return filepath.Join(parentFile, "child.txt")
			},
			existsOK: false,
			wantErr:  true,
			checkErr: func(t *testing.T, err error) {
				t.Helper()
				if err == nil {
					t.Fatal("expected error when parent is a file")
				}
			},
		},
		{
			name: "creates file in existing directory",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				subdir := filepath.Join(dir, "existing-dir")
				if err := os.MkdirAll(subdir, files.DirPerm); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return filepath.Join(subdir, "newfile.txt")
			},
			existsOK: false,
			wantErr:  false,
			checkFile: func(t *testing.T, path string, f *os.File) {
				t.Helper()
				if f == nil {
					t.Fatal("expected file handle, got nil")
				}
				if !files.Exists(path) {
					t.Errorf("file should exist at %q", path)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			path := tt.setup(t, tmpDir)

			f, err := files.New(path, tt.existsOK)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.checkErr != nil {
					tt.checkErr(t, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Always close the file if returned
			if f != nil {
				defer func() {
					if err := f.Close(); err != nil {
						slog.Debug("closing source file", "file", f.Name(), "error", err)
					}
				}()
			}

			if tt.checkFile != nil {
				tt.checkFile(t, path, f)
			}
		})
	}
}

func TestExists(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	existingFile := filepath.Join(tmpDir, "file.txt")
	if err := os.WriteFile(existingFile, []byte("content"), files.FilePermPublic); err != nil {
		t.Fatalf("creating test file: %v", err)
	}

	existingDir := filepath.Join(tmpDir, "dir")
	if err := os.Mkdir(existingDir, files.DirPermPublic); err != nil {
		t.Fatalf("creating test directory: %v", err)
	}

	tests := []struct {
		name string
		path string
		want bool
	}{
		{"existing_file", existingFile, true},
		{"existing_directory", existingDir, true},
		{"missing_file", filepath.Join(tmpDir, "missing.txt"), false},
		{"missing_nested_path", filepath.Join(tmpDir, "missing", "file.txt"), false},
		{"empty_string", "", false},
		{"current_directory", ".", true},
		{"parent_directory", "..", true},
		{"path_with_trailing_separator", existingDir + string(os.PathSeparator), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := files.Exists(tt.path)
			if got != tt.want {
				t.Fatalf("Exists(%q) = %v; want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestExistsErr(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	existingFile := filepath.Join(tmpDir, "file.txt")
	if err := os.WriteFile(existingFile, []byte("content"), files.FilePermPublic); err != nil {
		t.Fatalf("creating test file: %v", err)
	}

	existingDir := filepath.Join(tmpDir, "dir")
	if err := os.Mkdir(existingDir, files.DirPermPublic); err != nil {
		t.Fatalf("creating test directory: %v", err)
	}

	tests := []struct {
		name    string
		path    string
		wantErr error
	}{
		{"existing_file", existingFile, nil},
		{"existing_directory", existingDir, nil},
		{"missing_file", filepath.Join(tmpDir, "missing.txt"), os.ErrNotExist},
		{"missing_nested_path", filepath.Join(tmpDir, "missing", "file.txt"), os.ErrNotExist},
		{"empty_string", "", os.ErrNotExist},
		{"current_directory", ".", nil},
		{"parent_directory", "..", nil},
		{"path_with_trailing_separator", existingDir + string(os.PathSeparator), nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := files.ExistsErr(tt.path)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("ExistsErr(%q) expected error %v, got nil", tt.path, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ExistsErr(%q) = %v; want %v", tt.path, err, tt.wantErr)
				}
				return
			}

			if err != nil {
				t.Fatalf("ExistsErr(%q) unexpected error: %v", tt.path, err)
			}
		})
	}
}

func TestStripExts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		p    string
		want string
	}{
		{"single_extension", "archive.zip", "archive"},
		{"multiple_extensions", "archive.tar.gz", "archive"},
		{"no_extension", "filename", "filename"},
		{"empty_string", "", ""},
		{"trailing_dot", "file.", "file"},
		{"path_with_multiple_extensions", "/tmp/archive.tar.gz", "/tmp/archive"},
		{"directory_path", "path/to/data.tar.bz2", "path/to/data"},
		{"directory_with_dot", "v1.0/app.config.json", "v1.0/app"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := files.StripExts(tt.p)
			if got != tt.want {
				t.Fatalf("StripExts(%q) = %q; want %q", tt.p, got, tt.want)
			}
		})
	}
}

func TestNormalizePath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		filename string
		def      string
		want     string
		wantErr  error
	}{
		{
			name:     "normal_absolute_path_with_extension",
			filename: "/tmp/file.txt",
			def:      "default.txt",
			want:     "/tmp/file.txt",
			wantErr:  nil,
		},
		{
			name:     "empty_filename_falls_back_to_default_in_current_dir",
			filename: "",
			def:      "default.txt",
			want:     "default.txt",
			wantErr:  nil,
		},
		{
			name:     "filename_without_extension_inherits_default_extension",
			filename: "/tmp/file",
			def:      "default.txt",
			want:     "/tmp/file.txt",
			wantErr:  nil,
		},
		{
			name:     "filepath_do_not_exists",
			filename: "/tmp/do-not-exists/file.txt",
			def:      "",
			want:     "",
			wantErr:  files.ErrPathNotFound,
		},
		{
			name:     "default_empty",
			filename: "",
			def:      "",
			want:     "",
			wantErr:  files.ErrInvalidFilename,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := files.NormalizePath(tt.filename, tt.def)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("NormalizePath(%q, %q) expected error, got nil", tt.filename, tt.def)
				}
				return
			}

			if err != nil {
				t.Fatalf("NormalizePath(%q, %q) unexpected error: %v", tt.filename, tt.def, err)
			}

			if got != tt.want {
				t.Fatalf("NormalizePath(%q, %q) = %q; want %q", tt.filename, tt.def, got, tt.want)
			}
		})
	}
}

func TestEnsureSuffix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		s      string
		suffix string
		want   string
	}{
		{"missing_suffix_without_dot", "filename", "txt", "filename.txt"},
		{"missing_suffix_with_dot", "filename", ".txt", "filename.txt"},
		{"already_has_suffix", "filename.txt", "txt", "filename.txt"},
		{"already_has_suffix_with_dot", "filename.txt", ".txt", "filename.txt"},
		{"empty_input_string", "", "txt", ""},
		{"different_existing_extension", "image.png", "jpg", "image.png.jpg"},
		{"path_with_directory", "dir/path/file", "go", "dir/path/file.go"},
		{"empty_suffix", "filename", "", "filename"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := files.EnsureExt(tt.s, tt.suffix)
			if got != tt.want {
				t.Fatalf("EnsureSuffix(%q, %q) = %q; want %q", tt.s, tt.suffix, got, tt.want)
			}
		})
	}
}

func TestSizeBytes(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	emptyFilePath := filepath.Join(tmpDir, "empty.txt")
	if err := os.WriteFile(emptyFilePath, []byte(""), files.FilePermPublic); err != nil {
		t.Fatalf("failed to setup test file: %v", err)
	}

	singleByteFilePath := filepath.Join(tmpDir, "single_byte.txt")
	if err := os.WriteFile(singleByteFilePath, []byte("a"), files.FilePermPublic); err != nil {
		t.Fatalf("failed to setup test file: %v", err)
	}

	normalFilePath := filepath.Join(tmpDir, "normal.txt")
	if err := os.WriteFile(normalFilePath, []byte("hello world"), files.FilePermPublic); err != nil {
		t.Fatalf("failed to setup test file: %v", err)
	}

	largeFilePath := filepath.Join(tmpDir, "large.bin")
	largeContent := make([]byte, 1024*1024) // 1 MB
	if err := os.WriteFile(largeFilePath, largeContent, files.FilePermPublic); err != nil {
		t.Fatalf("failed to setup test file: %v", err)
	}

	tests := []struct {
		name string
		path string
		want int64
	}{
		{"normal_file", normalFilePath, 11},
		{"empty_file", emptyFilePath, 0},
		{"single_byte_file", singleByteFilePath, 1},
		{"large_file_one_mb", largeFilePath, 1024 * 1024},
		{"empty_path_string", "", 0},
		{"non_existent_file", filepath.Join(tmpDir, "does_not_exist.txt"), 0},
		{"invalid_path_null_byte", "\x00invalid_path", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := files.SizeBytes(tt.path)
			if got != tt.want {
				t.Fatalf("SizeBytes(%q) = %d; want %d", tt.path, got, tt.want)
			}
		})
	}
}

func TestIsEmpty(t *testing.T) {
	t.Parallel()
	tmpDir := t.TempDir()

	want := 5
	fs := createFiles(t, tmpDir, want)

	if len(fs) != want {
		t.Fatalf("expected %d files, got %d", want, len(fs))
	}

	fs, err := files.List(tmpDir, "*")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(fs) != want {
		t.Fatalf("expected %d files, got %d", want, len(fs))
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, dir string) (root, pattern string, want []string)
		wantErr error
	}{
		{
			name: "matches_all_files_with_star_pattern",
			setup: func(t *testing.T, dir string) (string, string, []string) {
				t.Helper()
				created := createFiles(t, dir, 3)
				return dir, "*", created
			},
		},
		{
			name: "matches_specific_extension",
			setup: func(t *testing.T, dir string) (string, string, []string) {
				t.Helper()
				createFiles(t, dir, 2)
				extra := filepath.Join(dir, "note.md")
				if err := os.WriteFile(extra, []byte("md content"), files.FilePerm); err != nil {
					t.Fatalf("failed to create file %q: %v", extra, err)
				}
				want := []string{
					filepath.Join(dir, "file_0.txt"),
					filepath.Join(dir, "file_1.txt"),
				}
				return dir, "*.txt", want
			},
		},
		{
			name: "no_matches_returns_empty_slice",
			setup: func(t *testing.T, dir string) (string, string, []string) {
				t.Helper()
				createFiles(t, dir, 2)
				return dir, "*.nonexistent", nil
			},
		},
		{
			name: "empty_root_treated_as_relative_cwd",
			setup: func(t *testing.T, _ string) (string, string, []string) {
				t.Helper()
				// filepath.Join("", pattern) == pattern, so this globs relative
				// to the process's current working directory. Use a pattern
				// that's very unlikely to match anything there.
				return "", "gomarks_no_such_file_*.xyz", nil
			},
		},
		{
			name: "single_file_in_directory",
			setup: func(t *testing.T, dir string) (string, string, []string) {
				t.Helper()
				created := createFiles(t, dir, 1)
				return dir, "*", created
			},
		},
		{
			name: "nonexistent_root_directory",
			setup: func(t *testing.T, dir string) (string, string, []string) {
				t.Helper()
				return filepath.Join(dir, "does-not-exist"), "*", nil
			},
		},
		{
			name: "pattern_matches_exact_filename",
			setup: func(t *testing.T, dir string) (string, string, []string) {
				t.Helper()
				created := createFiles(t, dir, 3)
				return dir, "file_1.txt", []string{created[1]}
			},
		},
		{
			name: "malformed_pattern_returns_error",
			setup: func(t *testing.T, dir string) (string, string, []string) {
				t.Helper()
				// An unterminated character class ('[') makes filepath.Glob's
				// underlying Match call return ErrBadPattern.
				return dir, "[", nil
			},
			wantErr: filepath.ErrBadPattern,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			root, pattern, want := tt.setup(t, tmpDir)

			got, err := files.List(root, pattern)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("List(%q, %q) expected error %v, got nil", root, pattern, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("List(%q, %q) expected error %v, got %v", root, pattern, tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("List(%q, %q) unexpected error: %v", root, pattern, err)
			}

			sort.Strings(got)
			sort.Strings(want)

			if !reflect.DeepEqual(got, want) {
				t.Fatalf("List(%q, %q) = %v; want %v", root, pattern, got, want)
			}
		})
	}
}

func TestCloseAndRemove(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, dir string) *os.File // returns file to pass in
		check func(t *testing.T, path string)         // runs after CloseAndRemove
	}{
		{
			name: "normal_open_file_closed_and_removed",
			setup: func(t *testing.T, dir string) *os.File {
				t.Helper()
				path := filepath.Join(dir, "temp1.txt")
				f, err := os.Create(path)
				if err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return f
			},
			check: func(t *testing.T, path string) {
				t.Helper()
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("expected file to be removed, stat err = %v", err)
				}
			},
		},
		{
			name: "already_closed_file_still_removed",
			setup: func(t *testing.T, dir string) *os.File {
				t.Helper()
				path := filepath.Join(dir, "temp2.txt")
				f, err := os.Create(path)
				if err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := f.Close(); err != nil {
					t.Fatalf("setup close failed: %v", err)
				}
				return f
			},
			check: func(t *testing.T, path string) {
				t.Helper()
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("expected file to be removed even though already closed, stat err = %v", err)
				}
			},
		},
		{
			name: "already_removed_file_no_panic",
			setup: func(t *testing.T, dir string) *os.File {
				t.Helper()
				path := filepath.Join(dir, "temp3.txt")
				f, err := os.Create(path)
				if err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.Remove(path); err != nil {
					t.Fatalf("setup remove failed: %v", err)
				}
				return f
			},
			check: func(t *testing.T, path string) {
				t.Helper()
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("expected file to remain absent, stat err = %v", err)
				}
			},
		},
		{
			name: "empty_named_file_no_panic",
			setup: func(t *testing.T, dir string) *os.File {
				t.Helper()
				// os.CreateTemp with empty pattern still produces a valid path.
				f, err := os.CreateTemp(dir, "")
				if err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return f
			},
			check: func(t *testing.T, path string) {
				t.Helper()
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("expected file to be removed, stat err = %v", err)
				}
			},
		},
		{
			name: "single_byte_file_removed",
			setup: func(t *testing.T, dir string) *os.File {
				t.Helper()
				path := filepath.Join(dir, "temp5.txt")
				f, err := os.Create(path)
				if err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if _, err := f.WriteString("x"); err != nil {
					t.Fatalf("setup write failed: %v", err)
				}
				return f
			},
			check: func(t *testing.T, path string) {
				t.Helper()
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("expected file to be removed, stat err = %v", err)
				}
			},
		},
		{
			name: "nested_directory_file_removed",
			setup: func(t *testing.T, dir string) *os.File {
				t.Helper()
				sub := filepath.Join(dir, "nested")
				if err := os.MkdirAll(sub, files.DirPermPublic); err != nil {
					t.Fatalf("setup mkdir failed: %v", err)
				}
				path := filepath.Join(sub, "temp6.txt")
				f, err := os.Create(path)
				if err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return f
			},
			check: func(t *testing.T, path string) {
				t.Helper()
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("expected file to be removed, stat err = %v", err)
				}
				// Parent directory should remain (CloseAndRemove only removes the file).
				if _, err := os.Stat(filepath.Dir(path)); err != nil {
					t.Errorf("expected parent directory to remain, stat err = %v", err)
				}
			},
		},
		{
			name: "readonly_file_still_removed",
			setup: func(t *testing.T, dir string) *os.File {
				t.Helper()
				path := filepath.Join(dir, "temp7.txt")
				f, err := os.Create(path)
				if err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.Chmod(path, files.FilePerm); err != nil {
					t.Fatalf("setup chmod failed: %v", err)
				}
				return f
			},
			check: func(t *testing.T, path string) {
				t.Helper()
				// On most unix systems, file permissions don't prevent removal
				// (directory write permission governs that), so this should
				// still succeed and not panic.
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("expected file to be removed, stat err = %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			f := tt.setup(t, tmpDir)
			path := f.Name()

			// Should never panic regardless of file state.
			files.CloseAndRemove(f)

			tt.check(t, path)
		})
	}
}

func TestIsEmptyPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		fileCount int
		createSub bool
		nonExist  bool
		badPath   bool
		want      bool
		wantErr   error
	}{
		{
			name:      "empty_directory",
			fileCount: 0,
			want:      true,
			wantErr:   nil,
		},
		{
			name:      "single_file",
			fileCount: 1,
			want:      false,
			wantErr:   nil,
		},
		{
			name:      "multiple_files",
			fileCount: 5,
			want:      false,
			wantErr:   nil,
		},
		{
			name:      "directory_with_subdir",
			createSub: true,
			want:      false,
			wantErr:   nil,
		},
		{
			name:     "non_existent_directory",
			nonExist: true,
			want:     true,
			wantErr:  nil,
		},
		{
			name:    "invalid_glob_pattern_path",
			badPath: true,
			want:    false,
			wantErr: filepath.ErrBadPattern,
		},
		{
			name:      "large_number_of_files",
			fileCount: 100,
			want:      false,
			wantErr:   nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			var path string

			switch {
			case tt.badPath:
				path = filepath.Join(tmpDir, "[")
			case tt.nonExist:
				path = filepath.Join(tmpDir, "does_not_exist")
			default:
				path = filepath.Join(tmpDir, tt.name)
				if err := os.Mkdir(path, files.DirPermPublic); err != nil {
					t.Fatalf("failed to create directory: %v", err)
				}

				if tt.fileCount > 0 {
					createFiles(t, path, tt.fileCount)
				}

				if tt.createSub {
					if err := os.Mkdir(filepath.Join(path, "subdir"), files.DirPermPublic); err != nil {
						t.Fatalf("failed to create subdirectory: %v", err)
					}
				}
			}

			got, err := files.IsEmptyPath(path)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("IsEmptyPath(%q) expected error %v, got nil", path, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("IsEmptyPath(%q) expected error %v, got %v", path, tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("IsEmptyPath(%q) unexpected error: %v", path, err)
			}

			if got != tt.want {
				t.Fatalf("IsEmptyPath(%q) = %v; want %v", path, got, tt.want)
			}
		})
	}
}

func TestRemoveAll(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, base string) string
		wantErr error
	}{
		{
			name: "existing_single_file",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				p := filepath.Join(base, "file.txt")
				if err := os.WriteFile(p, []byte("test content"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			wantErr: nil,
		},
		{
			name: "existing_empty_directory",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				p := filepath.Join(base, "empty_dir")
				if err := os.Mkdir(p, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			wantErr: nil,
		},
		{
			name: "existing_directory_with_nested_contents",
			setup: func(t *testing.T, base string) string {
				t.Helper()

				p := filepath.Join(base, "nested_dir")
				subDir := filepath.Join(p, "sub")
				if err := os.MkdirAll(subDir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(filepath.Join(subDir, "data.txt"), []byte("nested data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			wantErr: nil,
		},
		{
			name: "file_with_spaces_and_special_characters",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				p := filepath.Join(base, "my test file #1.txt")
				if err := os.WriteFile(p, []byte("special path"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			wantErr: nil,
		},
		{
			name: "non_existent_file",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				return filepath.Join(base, "does_not_exist.txt")
			},
			wantErr: os.ErrNotExist,
		},
		{
			name: "empty_path_string",
			setup: func(t *testing.T, _ string) string {
				t.Helper()
				return ""
			},
			wantErr: os.ErrNotExist,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			path := tt.setup(t, tmpDir)

			err := files.RemoveAll(path)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("RemoveAll(%q) expected error %v, got nil", path, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("RemoveAll(%q) expected error %v, got %v", path, tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("RemoveAll(%q) unexpected error: %v", path, err)
			}

			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("RemoveAll(%q) path still exists on disk after removal", path)
			}
		})
	}
}

func TestCollapseHomeDir(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("failed to get user home dir for setup: %v", err)
	}

	sep := string(filepath.Separator)

	tests := []struct {
		name string
		path string
		want string
	}{
		{"exact_home_dir", home, "~"},
		{"subfolder_in_home_dir", filepath.Join(home, "documents"), "~" + sep + "documents"},
		{"deeply_nested_file_in_home_dir", filepath.Join(home, "projects", "go", "main.go"), "~" + sep + filepath.Join("projects", "go", "main.go")},
		{"home_dir_with_trailing_separator", home + sep, "~" + sep},
		{"path_outside_home_dir", filepath.Join(sep, "var", "log"), filepath.Join(sep, "var", "log")},
		{"empty_path_string", "", ""},
		{"relative_path", filepath.Join("relative", "folder", "file.txt"), filepath.Join("relative", "folder", "file.txt")},
		{"similar_prefix_sibling_dir", home + "_backup", "~_backup"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := files.CollapseHomeDir(tt.path)
			if got != tt.want {
				t.Fatalf("CollapseHomeDir(%q) = %q; want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestExpandHomeDir(t *testing.T) {
	t.Parallel()

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("failed to get user home dir for setup: %v", err)
	}

	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"tilde_slash_only", "~/", home},
		{"tilde_slash_with_subpath", "~/documents/file.txt", filepath.Join(home, "documents/file.txt")},
		{"tilde_slash_deeply_nested", "~/a/b/c/d.go", filepath.Join(home, "a/b/c/d.go")},
		{"tilde_without_slash", "~", "~"},
		{"tilde_with_user_prefix", "~alice/projects", "~alice/projects"},
		{"absolute_path", filepath.Join(string(filepath.Separator), "usr", "local", "bin"), filepath.Join(string(filepath.Separator), "usr", "local", "bin")},
		{"relative_path", filepath.Join("relative", "folder", "file.txt"), filepath.Join("relative", "folder", "file.txt")},
		{"empty_string", "", ""},
		{"tilde_in_middle_of_path", filepath.Join("some", "path", "~/", "file"), filepath.Join("some", "path", "~/", "file")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := files.ExpandHomeDir(tt.input)
			if got != tt.want {
				t.Fatalf("ExpandHomeDir(%q) = %q; want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestEmpty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(t *testing.T, base string) string
		want  bool
	}{
		{
			name: "empty_file",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				p := filepath.Join(base, "empty.txt")
				if err := os.WriteFile(p, []byte(""), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			want: true,
		},
		{
			name: "single_byte_file",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				p := filepath.Join(base, "one_byte.txt")
				if err := os.WriteFile(p, []byte("a"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			want: false,
		},
		{
			name: "multi_byte_file",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				p := filepath.Join(base, "data.txt")
				if err := os.WriteFile(p, []byte("hello world"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			want: false,
		},
		{
			name: "file_truncated_to_zero_bytes",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				p := filepath.Join(base, "truncated.txt")
				if err := os.WriteFile(p, []byte("initial data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.Truncate(p, 0); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			want: true,
		},
		{
			name: "non_existent_file",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				return filepath.Join(base, "does_not_exist.txt")
			},
			want: true,
		},
		{
			name: "empty_path_string",
			setup: func(t *testing.T, _ string) string {
				t.Helper()
				return ""
			},
			want: true,
		},
		{
			name: "large_file_1mb",
			setup: func(t *testing.T, base string) string {
				t.Helper()
				p := filepath.Join(base, "large.txt")
				data := bytes.Repeat([]byte("X"), 1024*1024)
				if err := os.WriteFile(p, data, files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return p
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			path := tt.setup(t, tmpDir)

			got := files.IsEmpty(path)
			if got != tt.want {
				t.Fatalf("Empty(%q) = %v; want %v", path, got, tt.want)
			}
		})
	}
}

func TestFindByExt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, base string) (root string, ext string, want []string)
		wantErr error
	}{
		{
			name: "normal_matching_extension",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "docs")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "a.txt")
				f2 := filepath.Join(dir, "b.txt")
				f3 := filepath.Join(dir, "c.json")
				for _, f := range []string{f1, f2, f3} {
					if err := os.WriteFile(f, []byte("data"), files.FilePermPublic); err != nil {
						t.Fatalf("setup failed: %v", err)
					}
				}
				return dir, ".txt", []string{f1, f2}
			},
			wantErr: nil,
		},
		{
			name: "no_matching_files",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "images")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(filepath.Join(dir, "photo.png"), []byte("img"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, ".txt", nil
			},
			wantErr: nil,
		},
		{
			name: "empty_directory",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "empty_dir")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, ".txt", nil
			},
			wantErr: nil,
		},
		{
			name: "empty_extension_string",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "all_files")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "file1.txt")
				f2 := filepath.Join(dir, "file2.json")
				for _, f := range []string{f1, f2} {
					if err := os.WriteFile(f, []byte("content"), files.FilePermPublic); err != nil {
						t.Fatalf("setup failed: %v", err)
					}
				}
				return dir, "", []string{f1, f2}
			},
			wantErr: nil,
		},
		{
			name: "extension_without_leading_dot",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "no_dot")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "doc.txt")
				f2 := filepath.Join(dir, "doctxt")
				if err := os.WriteFile(f1, []byte("data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(f2, []byte("data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, "txt", []string{f1, f2}
			},
			wantErr: nil,
		},
		{
			name: "non_existent_directory",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				return filepath.Join(base, "does_not_exist"), ".txt", nil
			},
			wantErr: files.ErrPathNotFound,
		},
		{
			name: "invalid_glob_pattern_in_ext",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "bad_pattern")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, "[.txt", nil
			},
			wantErr: filepath.ErrBadPattern,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			root, ext, want := tt.setup(t, tmpDir)

			got, err := files.FindByExtension(root, ext)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("findByExt(%q, %q) expected error %v, got nil", root, ext, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("findByExt(%q, %q) expected error %v, got %v", root, ext, tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("findByExt(%q, %q) unexpected error: %v", root, ext, err)
			}

			if len(got) != len(want) {
				t.Fatalf("findByExt(%q, %q) returned %d items %v; want %d items %v", root, ext, len(got), got, len(want), want)
			}

			sort.Strings(got)
			sort.Strings(want)

			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("findByExt(%q, %q)[%d] = %q; want %q", root, ext, i, got[i], want[i])
				}
			}
		})
	}
}

func TestListWithExclude(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, base string) (path string, fileExt string, exclude []string, want []string)
		wantErr error
	}{
		{
			name: "exclude_subset_of_files",
			setup: func(t *testing.T, base string) (string, string, []string, []string) {
				t.Helper()
				dir := filepath.Join(base, "db")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "a.db")
				f2 := filepath.Join(dir, "b.db")
				f3 := filepath.Join(dir, "c.db")
				for _, f := range []string{f1, f2, f3} {
					if err := os.WriteFile(f, []byte("data"), files.FilePermPublic); err != nil {
						t.Fatalf("setup failed: %v", err)
					}
				}
				return dir, ".db", []string{f2}, []string{f1, f3}
			},
			wantErr: nil,
		},
		{
			name: "exclude_all_files",
			setup: func(t *testing.T, base string) (string, string, []string, []string) {
				t.Helper()
				dir := filepath.Join(base, "exclude_all")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "a.db")
				f2 := filepath.Join(dir, "b.db")
				for _, f := range []string{f1, f2} {
					if err := os.WriteFile(f, []byte("data"), files.FilePermPublic); err != nil {
						t.Fatalf("setup failed: %v", err)
					}
				}
				return dir, ".db", []string{f1, f2}, nil
			},
			wantErr: nil,
		},
		{
			name: "empty_exclude_list",
			setup: func(t *testing.T, base string) (string, string, []string, []string) {
				t.Helper()
				dir := filepath.Join(base, "no_exclude")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "a.db")
				f2 := filepath.Join(dir, "b.db")
				for _, f := range []string{f1, f2} {
					if err := os.WriteFile(f, []byte("data"), files.FilePermPublic); err != nil {
						t.Fatalf("setup failed: %v", err)
					}
				}
				return dir, ".db", nil, []string{f1, f2}
			},
			wantErr: nil,
		},
		{
			name: "exclude_unmatched_file_paths",
			setup: func(t *testing.T, base string) (string, string, []string, []string) {
				t.Helper()
				dir := filepath.Join(base, "unmatched_exclude")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "a.db")
				if err := os.WriteFile(f1, []byte("data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				unmatchedPath := filepath.Join(dir, "non_existent.db")
				return dir, ".db", []string{unmatchedPath}, []string{f1}
			},
			wantErr: nil,
		},
		{
			name: "no_files_matching_extension",
			setup: func(t *testing.T, base string) (string, string, []string, []string) {
				t.Helper()
				dir := filepath.Join(base, "no_matches")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, ".db", []string{"file.db"}, nil
			},
			wantErr: nil,
		},
		{
			name: "empty_directory",
			setup: func(t *testing.T, base string) (string, string, []string, []string) {
				t.Helper()
				dir := filepath.Join(base, "empty_dir")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, ".db", nil, nil
			},
			wantErr: nil,
		},
		{
			name: "non_existent_directory",
			setup: func(t *testing.T, base string) (string, string, []string, []string) {
				t.Helper()
				return filepath.Join(base, "does_not_exist"), ".db", nil, nil
			},
			wantErr: files.ErrPathNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			path, fileExt, exclude, want := tt.setup(t, tmpDir)

			got, err := files.ListWithExclude(path, fileExt, exclude...)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("ListWithExclude(%q, %q, %v) expected error %v, got nil", path, fileExt, exclude, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ListWithExclude(%q, %q, %v) expected error %v, got %v", path, fileExt, exclude, tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("ListWithExclude(%q, %q, %v) unexpected error: %v", path, fileExt, exclude, err)
			}

			if len(got) != len(want) {
				t.Fatalf("ListWithExclude(%q, %q, %v) returned %d items %v; want %d items %v", path, fileExt, exclude, len(got), got, len(want), want)
			}

			sort.Strings(got)
			sort.Strings(want)

			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("ListWithExclude(%q, %q, %v)[%d] = %q; want %q", path, fileExt, exclude, i, got[i], want[i])
				}
			}
		})
	}
}

func TestFind(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, base string) (root string, pattern string, want []string)
		wantErr error
	}{
		{
			name: "single_matching_file",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "single")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f := filepath.Join(dir, "file.txt")
				if err := os.WriteFile(f, []byte("data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, "*.txt", []string{f}
			},
			wantErr: nil,
		},
		{
			name: "multiple_matching_files",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "multiple")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "a.go")
				f2 := filepath.Join(dir, "b.go")
				f3 := filepath.Join(dir, "c.txt")
				for _, f := range []string{f1, f2, f3} {
					if err := os.WriteFile(f, []byte("data"), files.FilePermPublic); err != nil {
						t.Fatalf("setup failed: %v", err)
					}
				}
				return dir, "*.go", []string{f1, f2}
			},
			wantErr: nil,
		},
		{
			name: "exact_filename_match",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "exact")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f := filepath.Join(dir, "config.yaml")
				if err := os.WriteFile(f, []byte("key: value"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, "config.yaml", []string{f}
			},
			wantErr: nil,
		},
		{
			name: "no_matching_files",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "no_match")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, "*.json", nil
			},
			wantErr: os.ErrNotExist,
		},
		{
			name: "non_existent_root_directory",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				return filepath.Join(base, "does_not_exist"), "*.txt", nil
			},
			wantErr: os.ErrNotExist,
		},
		{
			name: "invalid_glob_pattern",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "bad_pattern")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return dir, "[.txt", nil
			},
			wantErr: filepath.ErrBadPattern,
		},
		{
			name: "wildcard_matches_all_files",
			setup: func(t *testing.T, base string) (string, string, []string) {
				t.Helper()
				dir := filepath.Join(base, "all")
				if err := os.Mkdir(dir, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				f1 := filepath.Join(dir, "1.txt")
				f2 := filepath.Join(dir, "2.log")
				for _, f := range []string{f1, f2} {
					if err := os.WriteFile(f, []byte("data"), files.FilePermPublic); err != nil {
						t.Fatalf("setup failed: %v", err)
					}
				}
				return dir, "*", []string{f1, f2}
			},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			root, pattern, want := tt.setup(t, tmpDir)

			got, err := files.Find(root, pattern)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("Find(%q, %q) expected error %v, got nil", root, pattern, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Find(%q, %q) expected error %v, got %v", root, pattern, tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("Find(%q, %q) unexpected error: %v", root, pattern, err)
			}

			if len(got) != len(want) {
				t.Fatalf("Find(%q, %q) returned %d items %v; want %d items %v", root, pattern, len(got), got, len(want), want)
			}

			sort.Strings(got)
			sort.Strings(want)

			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("Find(%q, %q)[%d] = %q; want %q", root, pattern, i, got[i], want[i])
				}
			}
		})
	}
}

func TestListRootFolders(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, base string) (root string, ignore []string, want []string)
		wantErr error
	}{
		{
			name: "subfolders_and_files",
			setup: func(t *testing.T, base string) (string, []string, []string) {
				t.Helper()
				root := filepath.Join(base, "root1")
				if err := os.Mkdir(root, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.Mkdir(filepath.Join(root, "folder_a"), files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.Mkdir(filepath.Join(root, "folder_b"), files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("data"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return root, nil, []string{"folder_a", "folder_b"}
			},
			wantErr: nil,
		},
		{
			name: "with_ignored_folders",
			setup: func(t *testing.T, base string) (string, []string, []string) {
				t.Helper()
				root := filepath.Join(base, "root2")
				if err := os.Mkdir(root, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				for _, folder := range []string{"alpha", "beta", "gamma", "delta"} {
					if err := os.Mkdir(filepath.Join(root, folder), files.DirPermPublic); err != nil {
						t.Fatalf("setup failed: %v", err)
					}
				}
				return root, []string{"beta", "delta", "non_existent"}, []string{"alpha", "gamma"}
			},
			wantErr: nil,
		},
		{
			name: "ignore_all_folders",
			setup: func(t *testing.T, base string) (string, []string, []string) {
				t.Helper()
				root := filepath.Join(base, "root3")
				if err := os.Mkdir(root, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.Mkdir(filepath.Join(root, "dir1"), files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.Mkdir(filepath.Join(root, "dir2"), files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return root, []string{"dir1", "dir2"}, nil
			},
			wantErr: nil,
		},
		{
			name: "empty_directory",
			setup: func(t *testing.T, base string) (string, []string, []string) {
				t.Helper()
				root := filepath.Join(base, "empty_root")
				if err := os.Mkdir(root, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return root, nil, nil
			},
			wantErr: nil,
		},
		{
			name: "directory_with_only_files",
			setup: func(t *testing.T, base string) (string, []string, []string) {
				t.Helper()
				root := filepath.Join(base, "files_only")
				if err := os.Mkdir(root, files.DirPermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(filepath.Join(root, "doc.pdf"), []byte("pdf"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("txt"), files.FilePermPublic); err != nil {
					t.Fatalf("setup failed: %v", err)
				}
				return root, nil, nil
			},
			wantErr: nil,
		},
		{
			name: "non_existent_root_directory",
			setup: func(t *testing.T, base string) (string, []string, []string) {
				t.Helper()
				return filepath.Join(base, "does_not_exist"), nil, nil
			},
			wantErr: os.ErrNotExist,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			root, ignore, want := tt.setup(t, tmpDir)

			got, err := files.ListRootFolders(root, ignore...)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("ListRootFolders(%q, %v) expected error %v, got nil", root, ignore, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("ListRootFolders(%q, %v) expected error %v, got %v", root, ignore, tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("ListRootFolders(%q, %v) unexpected error: %v", root, ignore, err)
			}

			if len(got) != len(want) {
				t.Fatalf("ListRootFolders(%q, %v) returned %d items %v; want %d items %v", root, ignore, len(got), got, len(want), want)
			}

			sort.Strings(got)
			sort.Strings(want)

			for i := range got {
				if got[i] != want[i] {
					t.Fatalf("ListRootFolders(%q, %v)[%d] = %q; want %q", root, ignore, i, got[i], want[i])
				}
			}
		})
	}
}

func TestNewWithData(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()

	existingFile := filepath.Join(tmpDir, "existing.txt")
	if err := os.WriteFile(existingFile, []byte("old"), files.FilePerm); err != nil {
		t.Fatalf("creating existing file: %v", err)
	}

	tests := []struct {
		name     string
		path     string
		data     []byte
		existsOK bool
		wantData []byte
		wantErr  error
	}{
		{
			name:     "create_new_file",
			path:     filepath.Join(tmpDir, "new.txt"),
			data:     []byte("hello"),
			existsOK: false,
			wantData: []byte("hello"),
			wantErr:  nil,
		},
		{
			name:     "create_nested_directories",
			path:     filepath.Join(tmpDir, "a", "b", "c.txt"),
			data:     []byte("nested"),
			existsOK: false,
			wantData: []byte("nested"),
			wantErr:  nil,
		},
		{
			name:     "overwrite_existing_file_when_allowed",
			path:     existingFile,
			data:     []byte("updated"),
			existsOK: true,
			wantData: []byte("updated"),
			wantErr:  nil,
		},
		{
			name:     "existing_file_not_allowed",
			path:     existingFile,
			data:     []byte("ignored"),
			existsOK: false,
			wantData: nil,
			wantErr:  os.ErrExist,
		},
		{
			name:     "empty_data",
			path:     filepath.Join(tmpDir, "empty.txt"),
			data:     nil,
			existsOK: false,
			wantData: nil,
			wantErr:  nil,
		},
		{
			name:     "empty_path",
			path:     "",
			data:     []byte("data"),
			existsOK: false,
			wantData: nil,
			wantErr:  files.ErrInvalidFilepath,
		},
		{
			name:     "dot_path",
			path:     ".",
			data:     []byte("data"),
			existsOK: false,
			wantData: nil,
			wantErr:  os.ErrExist,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f, err := files.NewWithData(tt.path, tt.data, tt.existsOK)

			if tt.wantErr != nil {
				if err == nil {
					if f != nil {
						_ = f.Close()
					}

					t.Fatalf("NewWithData(%q, ..., %v) expected error %v, got nil", tt.path, tt.existsOK, tt.wantErr)
				}

				if !errors.Is(err, tt.wantErr) {
					if f != nil {
						_ = f.Close()
					}

					t.Fatalf("NewWithData(%q, ..., %v) error = %v; want %v", tt.path, tt.existsOK, err, tt.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("NewWithData(%q, ..., %v) unexpected error: %v", tt.path, tt.existsOK, err)
			}

			_ = f.Close()

			got, err := os.ReadFile(tt.path)
			if err != nil {
				t.Fatalf("reading %q: %v", tt.path, err)
			}

			if !bytes.Equal(got, tt.wantData) {
				t.Fatalf("file contents = %q; want %q", got, tt.wantData)
			}
		})
	}
}

func TestNewJSON(t *testing.T) {
	t.Parallel()

	type sample struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}

	tests := []struct {
		name        string
		setup       func(t *testing.T, dir string) string // returns path
		value       *sample
		wantErr     error
		wantErrBool bool
		wantErrMsg  string
		wantContent string // expected file content on disk; empty skips the check
	}{
		{
			name: "creates_new_file_with_json_content",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "new.json")
			},
			value:       &sample{Name: "gomarks", Age: 3},
			wantContent: "{\n  \"name\": \"gomarks\",\n  \"age\": 3\n}",
		},
		{
			name: "empty_struct_marshals_zero_values",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "empty.json")
			},
			value:       &sample{},
			wantContent: "{\n  \"name\": \"\",\n  \"age\": 0\n}",
		},
		{
			name: "nil_pointer_value_marshals_null",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "nil.json")
			},
			value:       nil,
			wantContent: "null",
		},
		{
			name: "creates_file_in_nested_nonexistent_directory",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "nested", "deep", "file.json")
			},
			value:       &sample{Name: "nested", Age: 1},
			wantContent: "{\n  \"name\": \"nested\",\n  \"age\": 1\n}",
		},
		{
			name: "fails_when_file_already_exists",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				path := filepath.Join(dir, "existing.json")
				if err := os.WriteFile(path, []byte("old"), files.FilePerm); err != nil {
					t.Fatalf("setup write failed: %v", err)
				}
				return path
			},
			value:   &sample{Name: "x", Age: 1},
			wantErr: os.ErrExist,
		},
		{
			name: "fails_with_unclean_path",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return dir + "/sub/../file.json"
			},
			value:   &sample{Name: "x", Age: 1},
			wantErr: files.ErrInvalidFilepath,
		},
		{
			name: "fails_when_parent_is_a_file_not_a_directory",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				parentFile := filepath.Join(dir, "parent")
				if err := os.WriteFile(parentFile, []byte("x"), files.FilePerm); err != nil {
					t.Fatalf("setup write failed: %v", err)
				}
				return filepath.Join(parentFile, "child.json")
			},
			value:       &sample{Name: "x", Age: 1},
			wantErrBool: true,
		},
		{
			name: "single_field_struct",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "single.json")
			},
			value:       &sample{Name: "solo"},
			wantContent: "{\n  \"name\": \"solo\",\n  \"age\": 0\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			path := tt.setup(t, tmpDir)

			err := files.NewJSON(path, tt.value)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("NewJSON(%q) expected error %v, got nil", path, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("NewJSON(%q) expected error %v, got %v", path, tt.wantErr, err)
				}
				return
			}

			if tt.wantErrBool {
				if err == nil {
					t.Fatalf("NewJSON(%q) expected error, got nil", path)
				}
				if tt.wantErrMsg != "" && !strings.Contains(err.Error(), tt.wantErrMsg) {
					t.Fatalf("NewJSON(%q) expected error containing %q, got %v", path, tt.wantErrMsg, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("NewJSON(%q) unexpected error: %v", path, err)
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading written file: %v", err)
			}
			if string(got) != tt.wantContent {
				t.Fatalf("file content = %q; want %q", string(got), tt.wantContent)
			}
		})
	}
}

func TestWriteJSONIfChanged(t *testing.T) {
	t.Parallel()

	type sample struct {
		Name string `json:"name"`
		Age  int    `json:"age"`
	}

	tests := []struct {
		name        string
		setup       func(t *testing.T, dir string) string // returns path
		value       *sample
		force       bool
		wantWrote   bool
		wantErr     error
		wantErrBool bool
		wantContent string // expected file content on disk after the call
	}{
		{
			name: "creates_new_file_when_absent",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "new.json")
			},
			value:       &sample{Name: "gomarks", Age: 3},
			force:       false,
			wantWrote:   true,
			wantContent: "{\n  \"name\": \"gomarks\",\n  \"age\": 3\n}",
		},
		{
			name: "no_write_when_content_unchanged",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				path := filepath.Join(dir, "same.json")
				content := "{\n  \"name\": \"same\",\n  \"age\": 5\n}"
				if err := os.WriteFile(path, []byte(content), files.FilePerm); err != nil {
					t.Fatalf("setup write failed: %v", err)
				}
				return path
			},
			value:       &sample{Name: "same", Age: 5},
			force:       false,
			wantWrote:   false,
			wantContent: "{\n  \"name\": \"same\",\n  \"age\": 5\n}",
		},
		{
			name: "writes_when_content_differs",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				path := filepath.Join(dir, "changed.json")
				content := "{\n  \"name\": \"old\",\n  \"age\": 1\n}"
				if err := os.WriteFile(path, []byte(content), files.FilePerm); err != nil {
					t.Fatalf("setup write failed: %v", err)
				}
				return path
			},
			value:       &sample{Name: "new", Age: 2},
			force:       false,
			wantWrote:   true,
			wantContent: "{\n  \"name\": \"new\",\n  \"age\": 2\n}",
		},
		{
			name: "force_true_overwrites_even_when_identical",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				path := filepath.Join(dir, "forced_same.json")
				content := "{\n  \"name\": \"same\",\n  \"age\": 5\n}"
				if err := os.WriteFile(path, []byte(content), files.FilePerm); err != nil {
					t.Fatalf("setup write failed: %v", err)
				}
				return path
			},
			value:       &sample{Name: "same", Age: 5},
			force:       true,
			wantWrote:   true,
			wantContent: "{\n  \"name\": \"same\",\n  \"age\": 5\n}",
		},
		{
			name: "force_true_overwrites_different_content",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				path := filepath.Join(dir, "forced_diff.json")
				content := "{\n  \"name\": \"old\",\n  \"age\": 1\n}"
				if err := os.WriteFile(path, []byte(content), files.FilePerm); err != nil {
					t.Fatalf("setup write failed: %v", err)
				}
				return path
			},
			value:       &sample{Name: "fresh", Age: 9},
			force:       true,
			wantWrote:   true,
			wantContent: "{\n  \"name\": \"fresh\",\n  \"age\": 9\n}",
		},
		{
			name: "nil_value_writes_null_when_absent",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "nil.json")
			},
			value:       nil,
			force:       false,
			wantWrote:   true,
			wantContent: "null",
		},
		{
			name: "creates_file_in_nested_nonexistent_directory",
			setup: func(t *testing.T, dir string) string {
				t.Helper()
				return filepath.Join(dir, "nested", "deep", "file.json")
			},
			value:       &sample{Name: "nested", Age: 1},
			force:       false,
			wantWrote:   true,
			wantContent: "{\n  \"name\": \"nested\",\n  \"age\": 1\n}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tmpDir := t.TempDir()
			path := tt.setup(t, tmpDir)

			wrote, err := files.WriteJSONIfChanged(path, tt.value, tt.force)

			if tt.wantErr != nil {
				if err == nil {
					t.Fatalf("WriteJSONIfChanged(%q) expected error %v, got nil", path, tt.wantErr)
				}
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("WriteJSONIfChanged(%q) expected error %v, got %v", path, tt.wantErr, err)
				}
				return
			}

			if tt.wantErrBool {
				if err == nil {
					t.Fatalf("WriteJSONIfChanged(%q) expected error, got nil", path)
				}
				return
			}

			if err != nil {
				t.Fatalf("WriteJSONIfChanged(%q) unexpected error: %v", path, err)
			}

			if wrote != tt.wantWrote {
				t.Errorf("WriteJSONIfChanged(%q) wrote = %v; want %v", path, wrote, tt.wantWrote)
			}

			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading file after call: %v", err)
			}
			if string(got) != tt.wantContent {
				t.Fatalf("file content = %q; want %q", string(got), tt.wantContent)
			}
		})
	}
}

func TestRemoveWithException(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		files     map[string]string
		keep      map[string]struct{}
		want      []string
		createDir bool
		emptyPath bool
		wantErr   error
	}{
		{
			name:      "removes_unkept_files",
			files:     map[string]string{"keep.txt": "keep", "remove.txt": "remove"},
			keep:      map[string]struct{}{"keep.txt": {}},
			want:      []string{"keep.txt"},
			createDir: true,
		},
		{
			name: "preserves_kept_directory",
			files: map[string]string{
				"keep/file.txt": "keep",
				"remove.txt":    "remove",
			},
			keep:      map[string]struct{}{"keep": {}},
			want:      []string{"keep"},
			createDir: true,
		},
		{
			name: "removes_nested_directory",
			files: map[string]string{
				"nested/file.txt":     "content",
				"nested/sub/file.txt": "content",
				"remove.txt":          "content",
			},
			keep:      map[string]struct{}{},
			want:      []string{},
			createDir: true,
		},
		{
			name:      "nil_keep_removes_all",
			files:     map[string]string{"a.txt": "a", "b.txt": "b"},
			keep:      nil,
			want:      []string{},
			createDir: true,
		},
		{
			name:      "empty_keep_removes_all",
			files:     map[string]string{"a.txt": "a", "b.txt": "b"},
			keep:      map[string]struct{}{},
			want:      []string{},
			createDir: true,
		},
		{
			name:      "empty_directory",
			files:     map[string]string{},
			keep:      nil,
			want:      []string{},
			createDir: true,
		},
		{
			name:    "directory_not_found",
			wantErr: fs.ErrNotExist,
		},
		{
			name:      "empty_path",
			emptyPath: true,
			wantErr:   fs.ErrNotExist,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := filepath.Join(t.TempDir(), "target")

			if tt.createDir {
				if err := os.MkdirAll(dir, files.DirPerm); err != nil {
					t.Fatalf("MkdirAll() error = %v", err)
				}

				for name, content := range tt.files {
					path := filepath.Join(dir, name)
					if err := os.MkdirAll(filepath.Dir(path), files.DirPerm); err != nil {
						t.Fatalf("MkdirAll() error = %v", err)
					}
					if err := os.WriteFile(path, []byte(content), files.FilePerm); err != nil {
						t.Fatalf("WriteFile() error = %v", err)
					}
				}
			}

			if tt.emptyPath {
				dir = ""
			}

			err := files.RemoveWithException(dir, tt.keep)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("RemoveWithException() error = %v; want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("RemoveWithException() unexpected error = %v", err)
			}

			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("ReadDir() error = %v", err)
			}

			got := make([]string, 0, len(entries))
			for _, entry := range entries {
				got = append(got, entry.Name())
			}

			if !slices.Equal(got, tt.want) {
				t.Fatalf("remaining entries = %v; want %v", got, tt.want)
			}
		})
	}
}
