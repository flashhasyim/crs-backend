package utils

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func symlinkOrSkip(t *testing.T, oldname, newname string) {
	t.Helper()

	if err := os.Symlink(oldname, newname); err != nil {
		t.Skipf("symlink is not supported in this test environment: %v", err)
	}
}

func TestOpenUploadedFileHandlesNormalMissingAndTraversal(t *testing.T) {
	t.Chdir(t.TempDir())

	normalName := "assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.png"
	content := createPNGBytes(t)

	if err := SaveUploadedFile(createFileHeader(t, "photo.png", content), normalName); err != nil {
		t.Fatalf("expected normal upload to succeed: %v", err)
	}

	file, mimeType, err := OpenUploadedFile(normalName)
	if err != nil {
		t.Fatalf("expected normal file to open: %v", err)
	}
	readContent, readErr := io.ReadAll(file)
	closeErr := file.Close()
	if readErr != nil {
		t.Fatalf("failed to read uploaded file: %v", readErr)
	}
	if closeErr != nil {
		t.Fatalf("failed to close uploaded file: %v", closeErr)
	}
	if mimeType != "image/png" {
		t.Fatalf("expected image/png, got %q", mimeType)
	}
	if !bytes.Equal(readContent, content) {
		t.Fatal("opened file content does not match uploaded content")
	}

	if err := SaveUploadedFile(createFileHeader(t, "photo.png", content), normalName); !errors.Is(err, ErrFileAlreadyExists) {
		t.Fatalf("expected ErrFileAlreadyExists on overwrite, got %v", err)
	}

	if _, _, err := OpenUploadedFile("../" + normalName); !errors.Is(err, ErrInvalidFileName) {
		t.Fatalf("expected ErrInvalidFileName for traversal, got %v", err)
	}
	if _, _, err := ResolveUploadedFile("../" + normalName); !errors.Is(err, ErrInvalidFileName) {
		t.Fatalf("expected ErrInvalidFileName for traversal resolution, got %v", err)
	}

	missingName := "assets-01ARZ3NDEKTSV4RRFFQ69G5FAW.png"
	if _, _, err := OpenUploadedFile(missingName); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected not-exist error for missing file, got %v", err)
	}
}

func TestOpenAssetsRootCreatesAndOpensDirectory(t *testing.T) {
	t.Chdir(t.TempDir())

	root, err := openAssetsRoot()
	if err != nil {
		t.Fatalf("expected assets root to open: %v", err)
	}
	if err := root.Close(); err != nil {
		t.Fatalf("failed to close assets root: %v", err)
	}

	info, err := os.Lstat(PATH)
	if err != nil {
		t.Fatalf("expected assets directory to exist: %v", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		t.Fatalf("expected assets to be a real directory, got mode %v", info.Mode())
	}
}

func TestOpenAssetsRootRejectsSymlinkAssetsDirectory(t *testing.T) {
	t.Chdir(t.TempDir())

	outsideDir := filepath.Join(t.TempDir(), "outside-assets")
	if err := os.MkdirAll(outsideDir, 0755); err != nil {
		t.Fatalf("failed to create outside directory: %v", err)
	}
	outsideAbs, err := filepath.Abs(outsideDir)
	if err != nil {
		t.Fatalf("failed to resolve outside directory: %v", err)
	}

	symlinkOrSkip(t, outsideAbs, PATH)

	if root, err := openAssetsRoot(); err == nil {
		root.Close()
		t.Fatal("expected symlinked assets directory to be rejected")
	}
}

func TestOpenUploadedFileRejectsSymlinkToOutsideFile(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := os.MkdirAll(filepath.Join("assets", "uploads"), 0755); err != nil {
		t.Fatalf("failed to create upload directory: %v", err)
	}

	outsidePath := filepath.Join("outside", "secret.png")
	if err := os.MkdirAll(filepath.Dir(outsidePath), 0755); err != nil {
		t.Fatalf("failed to create outside directory: %v", err)
	}
	if err := os.WriteFile(outsidePath, []byte("OUTSIDE_SECRET"), 0644); err != nil {
		t.Fatalf("failed to create outside file: %v", err)
	}
	outsideAbs, err := filepath.Abs(outsidePath)
	if err != nil {
		t.Fatalf("failed to resolve outside path: %v", err)
	}

	symlinkName := "assets-01ARZ3NDEKTSV4RRFFQ69G5FAX.png"
	symlinkPath := filepath.Join("assets", "uploads", symlinkName)
	symlinkOrSkip(t, outsideAbs, symlinkPath)

	if _, _, err := OpenUploadedFile(symlinkName); err == nil {
		t.Fatal("expected symlink to an outside file to be rejected")
	}
	if _, _, err := ResolveUploadedFile(symlinkName); err == nil {
		t.Fatal("expected resolver to reject symlink to an outside file")
	}
}

func TestOpenUploadRootRejectsSymlinkUploadDirectory(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := os.MkdirAll("assets", 0755); err != nil {
		t.Fatalf("failed to create assets directory: %v", err)
	}

	outsideDir := filepath.Join(t.TempDir(), "outside-uploads")
	if err := os.MkdirAll(outsideDir, 0755); err != nil {
		t.Fatalf("failed to create outside directory: %v", err)
	}
	outsideAbs, err := filepath.Abs(outsideDir)
	if err != nil {
		t.Fatalf("failed to resolve outside directory: %v", err)
	}

	symlinkOrSkip(t, outsideAbs, filepath.Join("assets", "uploads"))

	filename := "assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.png"
	if err := SaveUploadedFile(createFileHeader(t, "photo.png", createPNGBytes(t)), filename); err == nil {
		t.Fatal("expected upload through symlinked upload directory to be rejected")
	}

	if _, err := os.Stat(filepath.Join(outsideAbs, filename)); err == nil {
		t.Fatal("uploaded file was written outside the upload directory")
	}

	if _, _, err := OpenUploadedFile(filename); err == nil {
		t.Fatal("expected file open through symlinked upload directory to be rejected")
	}

	if _, _, err := ResolveUploadedFile(filename); err == nil {
		t.Fatal("expected resolution through symlinked upload directory to be rejected")
	}
}
