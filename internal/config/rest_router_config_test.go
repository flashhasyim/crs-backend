package config

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CRS-Project/crs-backend/internal/middleware"
	myjwt "github.com/CRS-Project/crs-backend/internal/pkg/jwt"
	"github.com/CRS-Project/crs-backend/internal/utils"
	"github.com/gin-gonic/gin"
)

const testJWTSecret = "test-secret-key-for-upload-unit-tests-123456"

type uploadResponse struct {
	Success bool `json:"success"`
	Data    struct {
		URL  string `json:"url"`
		Path string `json:"path"`
	} `json:"data"`
}

func createPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("failed to encode png: %v", err)
	}

	return buf.Bytes()
}

func createToken(t *testing.T, role string) string {
	t.Helper()

	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("JWT_AUDIENCE", "crs-backend-test")
	token, err := myjwt.GenerateToken(map[string]string{
		"user_id": "11111111-1111-1111-1111-111111111111",
		"email":   "user@example.com",
		"role":    role,
	}, time.Hour)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	return token
}

func newUploadTestRouter(t *testing.T) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", testJWTSecret)
	t.Setenv("JWT_AUDIENCE", "crs-backend-test")
	t.Setenv("APP_URL", "")
	t.Chdir(t.TempDir())

	return NewRouter(gin.New(), middleware.New(nil))
}

func newUploadRequest(t *testing.T, filename string, content []byte, token string) *http.Request {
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
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	return request
}

func TestUploadEndpointRequiresAuthentication(t *testing.T) {
	router := newUploadTestRouter(t)
	request := newUploadRequest(t, "photo.png", createPNG(t), "")
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestUploadEndpointRequiresAllowedRole(t *testing.T) {
	router := newUploadTestRouter(t)
	token := createToken(t, "GUEST")
	request := newUploadRequest(t, "photo.png", createPNG(t), token)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestUploadEndpointAcceptsAllowedImageAndServesSafely(t *testing.T) {
	router := newUploadTestRouter(t)
	token := createToken(t, "CONTRACTOR")
	content := createPNG(t)

	request := newUploadRequest(t, "photo.png", content, token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var result uploadResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if !result.Success {
		t.Fatalf("expected success response: %s", recorder.Body.String())
	}

	safeNamePattern := regexp.MustCompile(`^assets-[0-9A-Z]{26}\.png$`)
	if !safeNamePattern.MatchString(result.Data.Path) {
		t.Fatalf("unexpected stored filename: %q", result.Data.Path)
	}
	if result.Data.URL != "/api/static/"+result.Data.Path {
		t.Fatalf("unexpected url: %q", result.Data.URL)
	}

	storedPath := filepath.Join("assets", "uploads", result.Data.Path)
	if _, err := os.Stat(storedPath); err != nil {
		t.Fatalf("expected stored file to exist: %v", err)
	}

	staticRequest := httptest.NewRequest(http.MethodGet, result.Data.URL, nil)
	staticRecorder := httptest.NewRecorder()
	router.ServeHTTP(staticRecorder, staticRequest)

	if staticRecorder.Code != http.StatusOK {
		t.Fatalf("expected static file 200, got %d", staticRecorder.Code)
	}
	if got := staticRecorder.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("expected nosniff header, got %q", got)
	}
	if got := staticRecorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/png") {
		t.Fatalf("expected image/png content type, got %q", got)
	}
	if got := staticRecorder.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "inline;") {
		t.Fatalf("expected inline disposition, got %q", got)
	}
	if !bytes.Equal(staticRecorder.Body.Bytes(), content) {
		t.Fatal("served file content does not match uploaded content")
	}
}

func TestUploadEndpointRejectsDisallowedFiles(t *testing.T) {
	router := newUploadTestRouter(t)
	token := createToken(t, "REVIEWER")

	testCases := []struct {
		name     string
		filename string
		content  []byte
	}{
		{
			name:     "html file",
			filename: "evil.html",
			content:  []byte("<html><script>alert(1)</script></html>"),
		},
		{
			name:     "html disguised as png",
			filename: "evil.png",
			content:  []byte("<html><script>alert(1)</script></html>"),
		},
		{
			name:     "executable",
			filename: "evil.exe",
			content:  []byte("MZ\x90\x00"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			request := newUploadRequest(t, tc.filename, tc.content, token)
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusUnsupportedMediaType {
				t.Fatalf("expected 415, got %d: %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestUploadEndpointRejectsOversizedFile(t *testing.T) {
	router := newUploadTestRouter(t)
	token := createToken(t, "SUPER ADMIN")
	content := bytes.Repeat([]byte{0x00}, int(utils.MaxUploadFileSize)+1)

	request := newUploadRequest(t, "large.pdf", content, token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", recorder.Code, recorder.Body.String())
	}
}

func TestUploadEndpointHandlesSuspiciousFilename(t *testing.T) {
	router := newUploadTestRouter(t)
	token := createToken(t, "SUPER ADMIN")

	request := newUploadRequest(t, "evil..png", createPNG(t), token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for suspicious filename, got %d: %s", recorder.Code, recorder.Body.String())
	}

	traversalRequest := newUploadRequest(t, "../../evil.png", createPNG(t), token)
	traversalRecorder := httptest.NewRecorder()
	router.ServeHTTP(traversalRecorder, traversalRequest)

	if traversalRecorder.Code != http.StatusOK && traversalRecorder.Code != http.StatusBadRequest {
		t.Fatalf("unexpected status for traversal filename: %d: %s", traversalRecorder.Code, traversalRecorder.Body.String())
	}

	if traversalRecorder.Code == http.StatusOK {
		var result uploadResponse
		if err := json.Unmarshal(traversalRecorder.Body.Bytes(), &result); err != nil {
			t.Fatalf("failed to decode response: %v", err)
		}

		safeNamePattern := regexp.MustCompile(`^assets-[0-9A-Z]{26}\.png$`)
		if !safeNamePattern.MatchString(result.Data.Path) {
			t.Fatalf("stored filename is unsafe: %q", result.Data.Path)
		}
	}

	if _, err := os.Stat(filepath.Join("..", "evil.png")); err == nil {
		t.Fatal("traversal file was written outside upload directory")
	}
}

func TestBuildUploadFileURLUsesAppURLWhenConfigured(t *testing.T) {
	cases := []struct {
		name     string
		appURL   string
		filename string
		want     string
	}{
		{
			name:     "absolute url without trailing slash",
			appURL:   "https://api.crsapps.cloud",
			filename: "assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.png",
			want:     "https://api.crsapps.cloud/api/static/assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.png",
		},
		{
			name:     "absolute url with trailing slash is normalized",
			appURL:   "https://api.crsapps.cloud/",
			filename: "assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.pdf",
			want:     "https://api.crsapps.cloud/api/static/assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.pdf",
		},
		{
			name:     "whitespace-only app url falls back to relative path",
			appURL:   "   ",
			filename: "assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.jpg",
			want:     "/api/static/assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.jpg",
		},
		{
			name:     "empty app url falls back to relative path",
			appURL:   "",
			filename: "assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.jpg",
			want:     "/api/static/assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.jpg",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("APP_URL", tc.appURL)

			got := buildUploadFileURL(tc.filename)
			if got != tc.want {
				t.Fatalf("buildUploadFileURL(%q) with APP_URL=%q = %q, want %q", tc.filename, tc.appURL, got, tc.want)
			}
		})
	}
}

func TestUploadEndpointResponseURLReflectsAppURL(t *testing.T) {
	router := newUploadTestRouter(t)
	t.Setenv("APP_URL", "https://api.crsapps.cloud")
	token := createToken(t, "SUPER ADMIN")

	request := newUploadRequest(t, "photo.png", createPNG(t), token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
	}

	var result uploadResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	wantPrefix := "https://api.crsapps.cloud/api/static/"
	if !strings.HasPrefix(result.Data.URL, wantPrefix) {
		t.Fatalf("expected upload url to start with %q, got %q", wantPrefix, result.Data.URL)
	}
}
