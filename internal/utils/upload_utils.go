package utils

import (
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/oklog/ulid/v2"
)

const (
	UploadDirectory      = "assets/uploads"
	MaxUploadFileSize    = int64(10 * 1024 * 1024)
	MaxUploadRequestSize = MaxUploadFileSize + 1024*1024
	maxUploadImagePixels = int64(50_000_000)
)

var (
	allowedUploadExtensions = map[string]string{
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".pdf":  "application/pdf",
	}
	uploadExtensionByMIME = map[string]string{
		"image/jpeg":      ".jpg",
		"image/png":       ".png",
		"application/pdf": ".pdf",
	}
	servedUploadMIMETypes = map[string]string{
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".png":  "image/png",
		".pdf":  "application/pdf",
	}
)

func ValidateUploadFile(file *multipart.FileHeader) (string, error) {
	if file == nil {
		return "", ErrInvalidFileType
	}

	if err := validateUploadFileName(file.Filename); err != nil {
		return "", err
	}

	if file.Size <= 0 {
		return "", ErrInvalidFileType
	}
	if file.Size > MaxUploadFileSize {
		return "", ErrFileTooLarge
	}

	ext := strings.ToLower(filepath.Ext(file.Filename))
	expectedMIME, ok := allowedUploadExtensions[ext]
	if !ok {
		return "", ErrInvalidFileType
	}

	uploadedFile, err := file.Open()
	if err != nil {
		return "", err
	}
	defer uploadedFile.Close()

	header := make([]byte, 512)
	n, err := io.ReadFull(uploadedFile, header)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "", err
	}

	detectedMIME := http.DetectContentType(header[:n])
	if detectedMIME != expectedMIME {
		return "", ErrInvalidFileType
	}

	if strings.HasPrefix(expectedMIME, "image/") {
		if _, err := uploadedFile.Seek(0, io.SeekStart); err != nil {
			return "", err
		}

		config, _, err := image.DecodeConfig(uploadedFile)
		if err != nil {
			return "", ErrInvalidFileType
		}

		if config.Width <= 0 || config.Height <= 0 ||
			int64(config.Width) > maxUploadImagePixels ||
			int64(config.Height) > maxUploadImagePixels ||
			int64(config.Width)*int64(config.Height) > maxUploadImagePixels {
			return "", ErrInvalidFileType
		}
	}

	return expectedMIME, nil
}

func GenerateUploadFilename(mimeType string) (string, error) {
	ext, ok := uploadExtensionByMIME[mimeType]
	if !ok {
		return "", ErrInvalidFileType
	}

	return fmt.Sprintf("assets-%s%s", ulid.Make(), ext), nil
}

func OpenUploadedFile(filename string) (*os.File, string, error) {
	mimeType, err := validateUploadedFilename(filename)
	if err != nil {
		return nil, "", err
	}

	uploadRoot, err := openUploadRoot()
	if err != nil {
		return nil, "", err
	}
	defer uploadRoot.Close()

	info, err := uploadRoot.Lstat(filename)
	if err != nil {
		return nil, "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, "", ErrInvalidFileName
	}

	file, err := uploadRoot.Open(filename)
	if err != nil {
		return nil, "", err
	}

	openedInfo, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, "", err
	}
	if !openedInfo.Mode().IsRegular() || !os.SameFile(info, openedInfo) {
		file.Close()
		return nil, "", ErrInvalidFileName
	}

	return file, mimeType, nil
}

func ResolveUploadedFile(filename string) (string, string, error) {
	mimeType, err := validateUploadedFilename(filename)
	if err != nil {
		return "", "", err
	}

	uploadRoot, err := openUploadRoot()
	if err != nil {
		return "", "", err
	}
	defer uploadRoot.Close()

	if info, err := uploadRoot.Lstat(filename); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "", "", ErrInvalidFileName
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}

	fullPath, err := resolveAssetPath(filepath.Join("uploads", filename))
	if err != nil {
		return "", "", err
	}

	return fullPath, mimeType, nil
}

func validateUploadedFilename(filename string) (string, error) {
	if filename == "" || filename != filepath.Base(filename) ||
		strings.ContainsAny(filename, `/\`) || strings.Contains(filename, "..") ||
		strings.ContainsRune(filename, 0) {
		return "", ErrInvalidFileName
	}

	if !strings.HasPrefix(filename, "assets-") {
		return "", ErrInvalidFileName
	}

	ext := strings.ToLower(filepath.Ext(filename))
	mimeType, ok := servedUploadMIMETypes[ext]
	if !ok {
		return "", ErrInvalidFileType
	}

	stem := strings.TrimSuffix(filename, filepath.Ext(filename))
	idPart := strings.TrimPrefix(stem, "assets-")
	if len(idPart) != 26 {
		return "", ErrInvalidFileName
	}

	for _, c := range idPart {
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z')) {
			return "", ErrInvalidFileName
		}
	}

	return mimeType, nil
}

func validateUploadFileName(name string) error {
	if name == "" || len(name) > 255 {
		return ErrInvalidFileName
	}

	if strings.ContainsAny(name, `/\`) || strings.Contains(name, "..") ||
		filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return ErrInvalidFileName
	}

	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return ErrInvalidFileName
		}
	}

	base := filepath.Base(name)
	if base == "." || base == ".." {
		return ErrInvalidFileName
	}

	return nil
}
