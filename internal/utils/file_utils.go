package utils

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const PATH = "assets"

var (
	ErrInvalidFileName   = errors.New("invalid file name")
	ErrFileAlreadyExists = errors.New("file already exists")
	ErrFileTooLarge      = errors.New("file too large")
	ErrInvalidFileType   = errors.New("invalid file type")
)

func cleanAssetRelativePath(relativePath string) (string, error) {
	cleanPath := filepath.Clean(filepath.FromSlash(relativePath))
	if filepath.IsAbs(cleanPath) || filepath.VolumeName(cleanPath) != "" ||
		strings.HasPrefix(cleanPath, string(os.PathSeparator)) ||
		cleanPath == "." || cleanPath == ".." ||
		strings.HasPrefix(cleanPath, ".."+string(os.PathSeparator)) ||
		strings.ContainsRune(cleanPath, 0) {
		return "", ErrInvalidFileName
	}

	return cleanPath, nil
}

func resolveAssetPath(relativePath string) (string, error) {
	cleanPath, err := cleanAssetRelativePath(relativePath)
	if err != nil {
		return "", err
	}

	baseAbs, err := filepath.Abs(PATH)
	if err != nil {
		return "", err
	}

	fullAbs, err := filepath.Abs(filepath.Join(baseAbs, cleanPath))
	if err != nil {
		return "", err
	}

	rel, err := filepath.Rel(baseAbs, fullAbs)
	if err != nil || filepath.IsAbs(rel) || rel == "." || rel == ".." ||
		strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", ErrInvalidFileName
	}

	return fullAbs, nil
}

func openAssetsRoot() (*os.Root, error) {
	parentRoot, err := os.OpenRoot(".")
	if err != nil {
		return nil, err
	}
	defer parentRoot.Close()

	if err := ensureRootDir(parentRoot, PATH); err != nil {
		return nil, err
	}

	info, err := parentRoot.Lstat(PATH)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, ErrInvalidFileName
	}

	assetsRoot, err := parentRoot.OpenRoot(PATH)
	if err != nil {
		return nil, err
	}

	openedInfo, err := assetsRoot.Stat(".")
	if err != nil {
		assetsRoot.Close()
		return nil, err
	}
	if !openedInfo.IsDir() || !os.SameFile(info, openedInfo) {
		assetsRoot.Close()
		return nil, ErrInvalidFileName
	}

	return assetsRoot, nil
}

func openUploadRoot() (*os.Root, error) {
	assetsRoot, err := openAssetsRoot()
	if err != nil {
		return nil, err
	}
	defer assetsRoot.Close()

	if _, err := assetsRoot.Lstat("uploads"); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err := assetsRoot.Mkdir("uploads", 0755); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}

	info, err := assetsRoot.Lstat("uploads")
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, ErrInvalidFileName
	}

	uploadRoot, err := assetsRoot.OpenRoot("uploads")
	if err != nil {
		return nil, err
	}

	openedInfo, err := uploadRoot.Stat(".")
	if err != nil {
		uploadRoot.Close()
		return nil, err
	}
	if !openedInfo.IsDir() || !os.SameFile(info, openedInfo) {
		uploadRoot.Close()
		return nil, ErrInvalidFileName
	}

	return uploadRoot, nil
}

func ensureRootDir(root *os.Root, dir string) error {
	if dir == "" || dir == "." {
		return nil
	}

	current := ""
	for _, part := range strings.Split(dir, string(os.PathSeparator)) {
		if part == "" || part == "." {
			continue
		}
		if current == "" {
			current = part
		} else {
			current = filepath.Join(current, part)
		}

		info, err := root.Lstat(current)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return err
			}
			if err := root.Mkdir(current, 0755); err != nil && !errors.Is(err, os.ErrExist) {
				return err
			}
			info, err = root.Lstat(current)
			if err != nil {
				return err
			}
		}

		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return ErrInvalidFileName
		}
	}

	return nil
}

func SaveUploadedFile(file *multipart.FileHeader, filename string) error {
	if file == nil {
		return ErrInvalidFileName
	}
	if err := validateUploadFileName(filename); err != nil {
		return err
	}

	uploadRoot, err := openUploadRoot()
	if err != nil {
		return err
	}
	defer uploadRoot.Close()

	uploadedFile, err := file.Open()
	if err != nil {
		return err
	}
	defer uploadedFile.Close()

	targetFile, err := uploadRoot.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		if os.IsExist(err) {
			return ErrFileAlreadyExists
		}
		return err
	}

	cleanup := true
	defer func() {
		if cleanup {
			targetFile.Close()
			uploadRoot.Remove(filename)
		}
	}()

	written, err := io.Copy(targetFile, io.LimitReader(uploadedFile, MaxUploadFileSize+1))
	if err != nil {
		return err
	}
	if written > MaxUploadFileSize {
		return ErrFileTooLarge
	}

	if err := targetFile.Close(); err != nil {
		return err
	}

	cleanup = false
	return nil
}

func UploadFile(file *multipart.FileHeader, path string) error {
	if file == nil {
		return ErrInvalidFileName
	}

	cleanPath, err := cleanAssetRelativePath(path)
	if err != nil {
		return err
	}
	if _, err := resolveAssetPath(path); err != nil {
		return err
	}

	assetsRoot, err := openAssetsRoot()
	if err != nil {
		return err
	}
	defer assetsRoot.Close()

	if err := ensureRootDir(assetsRoot, filepath.Dir(cleanPath)); err != nil {
		return err
	}

	uploadedFile, err := file.Open()
	if err != nil {
		return err
	}
	defer uploadedFile.Close()

	targetFile, err := assetsRoot.OpenFile(cleanPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		if os.IsExist(err) {
			return ErrFileAlreadyExists
		}
		return err
	}

	cleanup := true
	defer func() {
		if cleanup {
			targetFile.Close()
			assetsRoot.Remove(cleanPath)
		}
	}()

	written, err := io.Copy(targetFile, io.LimitReader(uploadedFile, MaxUploadFileSize+1))
	if err != nil {
		return err
	}
	if written > MaxUploadFileSize {
		return ErrFileTooLarge
	}

	if err := targetFile.Close(); err != nil {
		return err
	}

	cleanup = false
	return nil
}

func DeleteFile(path string) error {
	cleanPath, err := cleanAssetRelativePath(path)
	if err != nil {
		return err
	}

	assetsRoot, err := openAssetsRoot()
	if err != nil {
		return err
	}
	defer assetsRoot.Close()

	if err := ensureRootDir(assetsRoot, filepath.Dir(cleanPath)); err != nil {
		return err
	}

	return assetsRoot.Remove(cleanPath)
}

func GetExtensions(filename string) string {
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
}

func GetMimetype(f multipart.File) (string, error) {
	buffer := make([]byte, 512)
	_, err := f.Read(buffer)
	if err != nil && err != io.EOF {
		return "", err
	}

	mimeType := http.DetectContentType(buffer)

	_, err = f.Seek(0, io.SeekStart)
	if err != nil {
		return "", err
	}

	return mimeType, nil
}
