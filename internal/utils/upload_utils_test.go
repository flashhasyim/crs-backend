package utils

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func createPNGBytes(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("failed to encode png: %v", err)
	}

	return buf.Bytes()
}

func createJPEGBytes(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 0, G: 255, B: 0, A: 255})

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("failed to encode jpeg: %v", err)
	}

	return buf.Bytes()
}

func createFileHeader(t *testing.T, filename string, content []byte) *multipart.FileHeader {
	t.Helper()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("failed to create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("failed to write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("failed to close multipart writer: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/api/v1/uploads", &buf)
	request.Header.Set("Content-Type", writer.FormDataContentType())

	if err := request.ParseMultipartForm(32 * 1024 * 1024); err != nil {
		t.Fatalf("failed to parse multipart form: %v", err)
	}
	t.Cleanup(func() {
		_ = request.MultipartForm.RemoveAll()
	})

	files := request.MultipartForm.File["file"]
	if len(files) == 0 {
		t.Fatal("multipart form does not contain file")
	}

	return files[0]
}

func TestValidateUploadFileAllowedTypes(t *testing.T) {
	testCases := []struct {
		name         string
		filename     string
		content      []byte
		expectedMIME string
	}{
		{
			name:         "png",
			filename:     "photo.png",
			content:      createPNGBytes(t),
			expectedMIME: "image/png",
		},
		{
			name:         "jpeg",
			filename:     "photo.jpeg",
			content:      createJPEGBytes(t),
			expectedMIME: "image/jpeg",
		},
		{
			name:         "pdf",
			filename:     "attachment.pdf",
			content:      []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF\n"),
			expectedMIME: "application/pdf",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			mimeType, err := ValidateUploadFile(createFileHeader(t, tc.filename, tc.content))
			if err != nil {
				t.Fatalf("expected valid file, got error: %v", err)
			}
			if mimeType != tc.expectedMIME {
				t.Fatalf("expected mime %q, got %q", tc.expectedMIME, mimeType)
			}
		})
	}
}

func TestValidateUploadFileRejectsDisallowedContent(t *testing.T) {
	pngBytes := createPNGBytes(t)

	testCases := []struct {
		name     string
		filename string
		content  []byte
	}{
		{
			name:     "html extension",
			filename: "evil.html",
			content:  []byte("<html><script>alert(1)</script></html>"),
		},
		{
			name:     "html disguised as png",
			filename: "evil.png",
			content:  []byte("<html><script>alert(1)</script></html>"),
		},
		{
			name:     "svg",
			filename: "evil.svg",
			content:  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		},
		{
			name:     "png content with jpeg extension",
			filename: "photo.jpg",
			content:  pngBytes,
		},
		{
			name:     "no extension",
			filename: "photo",
			content:  pngBytes,
		},
		{
			name:     "empty file",
			filename: "empty.png",
			content:  nil,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ValidateUploadFile(createFileHeader(t, tc.filename, tc.content))
			if !errors.Is(err, ErrInvalidFileType) {
				t.Fatalf("expected ErrInvalidFileType, got %v", err)
			}
		})
	}
}

func TestValidateUploadFileNameRejectsSuspiciousNames(t *testing.T) {
	suspiciousNames := []string{
		"",
		"../evil.png",
		"..\\evil.png",
		"evil..png",
		"evil\x00.png",
		"subdir/evil.png",
		"subdir\\evil.png",
	}

	for _, name := range suspiciousNames {
		if err := validateUploadFileName(name); !errors.Is(err, ErrInvalidFileName) {
			t.Fatalf("expected ErrInvalidFileName for %q, got %v", name, err)
		}
	}
}

func TestGenerateUploadFilename(t *testing.T) {
	pattern := regexp.MustCompile(`^assets-[0-9A-Z]{26}\.(jpg|png|pdf)$`)

	for _, mimeType := range []string{"image/jpeg", "image/png", "application/pdf"} {
		filename, err := GenerateUploadFilename(mimeType)
		if err != nil {
			t.Fatalf("failed to generate filename for %q: %v", mimeType, err)
		}
		if !pattern.MatchString(filename) {
			t.Fatalf("generated filename is not safe: %q", filename)
		}
	}

	if _, err := GenerateUploadFilename("text/html"); !errors.Is(err, ErrInvalidFileType) {
		t.Fatalf("expected ErrInvalidFileType, got %v", err)
	}
}

func TestUploadFileRejectsTraversalAndOverwrite(t *testing.T) {
	t.Chdir(t.TempDir())

	fileHeader := createFileHeader(t, "photo.png", createPNGBytes(t))

	if err := UploadFile(fileHeader, "../evil.png"); !errors.Is(err, ErrInvalidFileName) {
		t.Fatalf("expected ErrInvalidFileName for traversal path, got %v", err)
	}

	if err := UploadFile(fileHeader, "/absolute.png"); !errors.Is(err, ErrInvalidFileName) {
		t.Fatalf("expected ErrInvalidFileName for absolute path, got %v", err)
	}

	target := "uploads/assets-test-file.png"
	if err := UploadFile(fileHeader, target); err != nil {
		t.Fatalf("expected upload to succeed, got %v", err)
	}

	if _, err := os.Stat(filepath.Join("assets", filepath.FromSlash(target))); err != nil {
		t.Fatalf("expected uploaded file to exist: %v", err)
	}

	if err := UploadFile(fileHeader, target); !errors.Is(err, ErrFileAlreadyExists) {
		t.Fatalf("expected ErrFileAlreadyExists on overwrite, got %v", err)
	}
}

func TestResolveUploadedFile(t *testing.T) {
	t.Chdir(t.TempDir())

	validName := "assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.png"
	fullPath, mimeType, err := ResolveUploadedFile(validName)
	if err != nil {
		t.Fatalf("expected valid uploaded filename, got %v", err)
	}
	if mimeType != "image/png" {
		t.Fatalf("expected image/png, got %q", mimeType)
	}
	if filepath.Base(fullPath) != validName {
		t.Fatalf("unexpected resolved path: %q", fullPath)
	}

	invalidNames := []string{
		"../assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.png",
		"assets-../../evil.png",
		"assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.html",
		"assets-short.png",
		"other-01ARZ3NDEKTSV4RRFFQ69G5FAV.png",
	}

	for _, name := range invalidNames {
		if _, _, err := ResolveUploadedFile(name); err == nil {
			t.Fatalf("expected error for %q", name)
		}
	}
}
