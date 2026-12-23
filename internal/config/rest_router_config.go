package config

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"runtime/debug"
	"strings"

	"github.com/CRS-Project/crs-backend/internal/entity"
	"github.com/CRS-Project/crs-backend/internal/middleware"
	myerror "github.com/CRS-Project/crs-backend/internal/pkg/error"
	mylog "github.com/CRS-Project/crs-backend/internal/pkg/logger"
	"github.com/CRS-Project/crs-backend/internal/pkg/response"
	"github.com/CRS-Project/crs-backend/internal/utils"
	"github.com/gin-gonic/gin"
)

func NewRouter(server *gin.Engine, mw middleware.Middleware) *gin.Engine {
	server.NoRoute(func(ctx *gin.Context) {
		ctx.JSON(http.StatusNotFound, gin.H{
			"status":  http.StatusNotFound,
			"message": "Route Not Found",
		})
	})

	server.MaxMultipartMemory = 30 * 1024 * 1024
	server.Use(customRecovery())
	server.Use(middleware.CORSMiddleware())

	server.GET("/api/ping", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "pong 123",
		})
	})
	server.POST("/api/v1/uploads",
		mw.Authenticate(),
		mw.OnlyAllow(
			string(entity.RoleSuperAdmin),
			string(entity.RoleContractor),
			string(entity.RoleReviewer),
		),
		uploadFileHandler,
	)

	server.GET("/api/static/:filename", serveUploadedFile)
	return server
}

func uploadFileHandler(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, utils.MaxUploadRequestSize)

	file, err := ctx.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			response.NewFailed("failed upload image", myerror.New("file too large", http.StatusRequestEntityTooLarge)).SendWithAbort(ctx)
			return
		}

		response.NewFailed("failed to get file", myerror.New("failed to get file", http.StatusBadRequest)).SendWithAbort(ctx)
		return
	}
	if ctx.Request.MultipartForm != nil {
		defer ctx.Request.MultipartForm.RemoveAll()
	}

	if file.Size > utils.MaxUploadFileSize {
		response.NewFailed("failed upload image", myerror.New("file too large", http.StatusRequestEntityTooLarge)).SendWithAbort(ctx)
		return
	}

	mimeType, err := utils.ValidateUploadFile(file)
	if err != nil {
		statusCode := http.StatusInternalServerError
		message := "failed validate file"

		switch {
		case errors.Is(err, utils.ErrFileTooLarge):
			statusCode = http.StatusRequestEntityTooLarge
			message = "file too large"
		case errors.Is(err, utils.ErrInvalidFileType):
			statusCode = http.StatusUnsupportedMediaType
			message = "invalid file type"
		case errors.Is(err, utils.ErrInvalidFileName):
			statusCode = http.StatusBadRequest
			message = "invalid file name"
		}

		response.NewFailed("failed upload image", myerror.New(message, statusCode)).SendWithAbort(ctx)
		return
	}

	filename, err := utils.GenerateUploadFilename(mimeType)
	if err != nil {
		response.NewFailed("failed upload image", myerror.New("invalid file type", http.StatusUnsupportedMediaType)).SendWithAbort(ctx)
		return
	}

	if err := utils.SaveUploadedFile(file, filename); err != nil {
		statusCode := http.StatusInternalServerError
		message := "failed upload image"

		switch {
		case errors.Is(err, utils.ErrFileAlreadyExists):
			statusCode = http.StatusConflict
			message = "file already exists"
		case errors.Is(err, utils.ErrFileTooLarge):
			statusCode = http.StatusRequestEntityTooLarge
			message = "file too large"
		case errors.Is(err, utils.ErrInvalidFileName):
			statusCode = http.StatusBadRequest
			message = "invalid file name"
		}

		response.NewFailed("failed upload image", myerror.New(message, statusCode)).SendWithAbort(ctx)
		return
	}

	fileURL := buildUploadFileURL(filename)

	response.NewSuccess("success upload image", gin.H{
		"url":  fileURL,
		"path": filename,
	}).Send(ctx)
}

func serveUploadedFile(ctx *gin.Context) {
	filename := ctx.Param("filename")

	file, mimeType, err := utils.OpenUploadedFile(filename)
	if err != nil {
		ctx.JSON(http.StatusNotFound, gin.H{
			"status":  http.StatusNotFound,
			"message": "File Not Found",
		})
		return
	}
	defer file.Close()

	fileInfo, err := file.Stat()
	if err != nil || !fileInfo.Mode().IsRegular() {
		ctx.JSON(http.StatusNotFound, gin.H{
			"status":  http.StatusNotFound,
			"message": "File Not Found",
		})
		return
	}

	ctx.Header("Content-Type", mimeType)
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.Header("Content-Security-Policy", "default-src 'none'; sandbox")

	if mimeType == "application/pdf" {
		ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	} else {
		ctx.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	}

	http.ServeContent(ctx.Writer, ctx.Request, filename, fileInfo.ModTime(), file)
}

func buildUploadFileURL(filename string) string {
	baseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("APP_URL")), "/")
	if baseURL != "" {
		return fmt.Sprintf("%s/api/static/%s", baseURL, filename)
	}

	return fmt.Sprintf("/api/static/%s", filename)
}

func customRecovery() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		defer func() {
			if err := recover(); err != nil {
				var wrappedErr error
				if e, ok := err.(error); ok {
					wrappedErr = e
				} else {
					wrappedErr = fmt.Errorf("%v", err)
				}

				fmt.Println(mylog.ColorizePanic(fmt.Sprintf("\n[Recovery] Panic occurred: %v\n", err)))
				stack := debug.Stack()
				coloredStack := mylog.ColorizePanic(string(stack))

				fmt.Fprintln(os.Stderr, coloredStack)
				response.NewFailed("server panic occured", wrappedErr).
					SendWithAbort(ctx)
			}
		}()

		ctx.Next()
	}
}
