package config

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticEndpointRejectsSymlinkOutsideUploadDirectory(t *testing.T) {
	router := newUploadTestRouter(t)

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

	filename := "assets-01ARZ3NDEKTSV4RRFFQ69G5FAV.png"
	symlinkPath := filepath.Join("assets", "uploads", filename)
	if err := os.Symlink(outsideAbs, symlinkPath); err != nil {
		t.Skipf("symlink is not supported in this test environment: %v", err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/static/"+filename, nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for symlink outside upload directory, got %d", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "OUTSIDE_SECRET") {
		t.Fatal("static endpoint leaked content outside upload directory")
	}

	missingRequest := httptest.NewRequest(http.MethodGet, "/api/static/assets-01ARZ3NDEKTSV4RRFFQ69G5FAW.png", nil)
	missingRecorder := httptest.NewRecorder()
	router.ServeHTTP(missingRecorder, missingRequest)
	if missingRecorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing file, got %d", missingRecorder.Code)
	}

	traversalRequest := httptest.NewRequest(http.MethodGet, "/api/static/../outside/secret.png", nil)
	traversalRecorder := httptest.NewRecorder()
	router.ServeHTTP(traversalRecorder, traversalRequest)
	if traversalRecorder.Code == http.StatusOK {
		t.Fatal("expected traversal request to be rejected")
	}
	if strings.Contains(traversalRecorder.Body.String(), "OUTSIDE_SECRET") {
		t.Fatal("static endpoint leaked file via traversal")
	}
}

func TestStaticEndpointServesNormalUploadedFile(t *testing.T) {
	router := newUploadTestRouter(t)
	token := createToken(t, "REVIEWER")
	content := createPNG(t)

	uploadRequest := newUploadRequest(t, "photo.png", content, token)
	uploadRecorder := httptest.NewRecorder()
	router.ServeHTTP(uploadRecorder, uploadRequest)

	if uploadRecorder.Code != http.StatusOK {
		t.Fatalf("expected upload 200, got %d: %s", uploadRecorder.Code, uploadRecorder.Body.String())
	}

	var result uploadResponse
	if err := json.Unmarshal(uploadRecorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("failed to decode upload response: %v", err)
	}

	staticRequest := httptest.NewRequest(http.MethodGet, result.Data.URL, nil)
	staticRecorder := httptest.NewRecorder()
	router.ServeHTTP(staticRecorder, staticRequest)

	if staticRecorder.Code != http.StatusOK {
		t.Fatalf("expected 200 for normal file, got %d", staticRecorder.Code)
	}
}
