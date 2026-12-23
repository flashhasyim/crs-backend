package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CRS-Project/crs-backend/internal/dto"
	"github.com/CRS-Project/crs-backend/internal/middleware"
	myerror "github.com/CRS-Project/crs-backend/internal/pkg/error"
	myjwt "github.com/CRS-Project/crs-backend/internal/pkg/jwt"
	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"
)

const authControllerTestSecret = "auth-controller-test-secret-key-123456"

func setAuthControllerJWTConfig(t *testing.T) {
	t.Helper()
	t.Setenv("JWT_SECRET", authControllerTestSecret)
	t.Setenv("JWT_AUDIENCE", "crs-backend-test")
}

type fakeAuthService struct {
	changePasswordCalls        []dto.ChangePasswordRequest
	changeCurrentPasswordCalls int
	changeCurrentUserID        string
	changeCurrentRequest       dto.ChangeCurrentPasswordRequest
	changeCurrentErr           error
}

func (f *fakeAuthService) Login(ctx context.Context, req dto.LoginRequest) (dto.LoginResponse, error) {
	return dto.LoginResponse{}, nil
}

func (f *fakeAuthService) ForgetPassword(ctx context.Context, req dto.ForgetPasswordRequest) error {
	return nil
}

func (f *fakeAuthService) ChangePassword(ctx context.Context, req dto.ChangePasswordRequest) error {
	f.changePasswordCalls = append(f.changePasswordCalls, req)
	return nil
}

func (f *fakeAuthService) ChangeCurrentPassword(ctx context.Context, userId string, req dto.ChangeCurrentPasswordRequest) error {
	f.changeCurrentPasswordCalls++
	f.changeCurrentUserID = userId
	f.changeCurrentRequest = req
	return f.changeCurrentErr
}

func (f *fakeAuthService) GetMe(ctx context.Context, userId string) (dto.GetMe, error) {
	return dto.GetMe{}, nil
}

func newAuthControllerTestRouter(fake *fakeAuthService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	mw := middleware.New(nil)
	controller := NewAuth(fake)
	router.POST("/api/v1/auth/change", controller.ChangePassword)
	router.POST("/api/v1/auth/change-password", mw.Authenticate(), controller.ChangeCurrentPassword)
	return router
}

func authJSONRequest(method, path, body string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func resetToken(t *testing.T, ttl time.Duration) string {
	t.Helper()

	token, err := myjwt.GeneratePasswordResetToken("22222222-2222-2222-2222-222222222222", "user@example.com", ttl)
	if err != nil {
		t.Fatalf("failed to generate reset token: %v", err)
	}
	return token
}

func accessToken(t *testing.T, ttl time.Duration) string {
	t.Helper()

	token, err := myjwt.GenerateAccessToken(map[string]string{
		"user_id": "11111111-1111-1111-1111-111111111111",
		"email":   "user@example.com",
		"role":    "REVIEWER",
	}, ttl)
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}
	return token
}

func TestResetPasswordEndpointAcceptsOnlyResetToken(t *testing.T) {
	setAuthControllerJWTConfig(t)

	t.Run("valid reset token", func(t *testing.T) {
		fake := &fakeAuthService{}
		router := newAuthControllerTestRouter(fake)
		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change?token="+resetToken(t, myjwt.PasswordResetTokenTTL), `{"new_password":"NewPass123!"}`)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
		}
		if len(fake.changePasswordCalls) != 1 {
			t.Fatalf("expected ChangePassword call, got %d", len(fake.changePasswordCalls))
		}
		call := fake.changePasswordCalls[0]
		if call.Email != "user@example.com" || call.NewPassword != "NewPass123!" ||
			call.UserID != "22222222-2222-2222-2222-222222222222" {
			t.Fatalf("unexpected service request: %+v", call)
		}
	})

	t.Run("access token rejected as reset token", func(t *testing.T) {
		fake := &fakeAuthService{}
		router := newAuthControllerTestRouter(fake)
		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change?token="+accessToken(t, time.Hour), `{"new_password":"NewPass123!"}`)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", recorder.Code, recorder.Body.String())
		}
		if len(fake.changePasswordCalls) != 0 {
			t.Fatal("expected service not to be called with access token")
		}
	})

	t.Run("expired reset token rejected", func(t *testing.T) {
		fake := &fakeAuthService{}
		router := newAuthControllerTestRouter(fake)
		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change?token="+resetToken(t, -time.Minute), `{"new_password":"NewPass123!"}`)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", recorder.Code, recorder.Body.String())
		}
		if len(fake.changePasswordCalls) != 0 {
			t.Fatal("expected service not to be called with expired reset token")
		}
	})

	t.Run("invalid signature reset token rejected", func(t *testing.T) {
		fake := &fakeAuthService{}
		router := newAuthControllerTestRouter(fake)

		claims := jwt.MapClaims{
			"purpose": myjwt.TokenPurposePasswordReset,
			"iss":     myjwt.ExpectedIssuer,
			"aud":     "crs-backend-test",
			"exp":     time.Now().Add(time.Hour).Unix(),
			"user_id": "22222222-2222-2222-2222-222222222222",
			"email":   "user@example.com",
		}
		invalidToken := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
		signed, err := invalidToken.SignedString([]byte("wrong-secret"))
		if err != nil {
			t.Fatalf("failed to sign invalid token: %v", err)
		}

		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change?token="+signed, `{"new_password":"NewPass123!"}`)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", recorder.Code, recorder.Body.String())
		}
		if len(fake.changePasswordCalls) != 0 {
			t.Fatal("expected service not to be called with invalid signature token")
		}
	})
}

func TestChangeCurrentPasswordEndpointRequiresAccessTokenAndOldPassword(t *testing.T) {
	setAuthControllerJWTConfig(t)

	t.Run("valid access token and old password", func(t *testing.T) {
		fake := &fakeAuthService{}
		router := newAuthControllerTestRouter(fake)
		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change-password", `{"old_password":"OldPass123!","new_password":"NewPass123!"}`)
		request.Header.Set("Authorization", "Bearer "+accessToken(t, time.Hour))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", recorder.Code, recorder.Body.String())
		}
		if fake.changeCurrentPasswordCalls != 1 {
			t.Fatalf("expected one service call, got %d", fake.changeCurrentPasswordCalls)
		}
		if fake.changeCurrentUserID != "11111111-1111-1111-1111-111111111111" {
			t.Fatalf("unexpected user id: %q", fake.changeCurrentUserID)
		}
		if fake.changeCurrentRequest.OldPassword != "OldPass123!" || fake.changeCurrentRequest.NewPassword != "NewPass123!" {
			t.Fatalf("unexpected service request: %+v", fake.changeCurrentRequest)
		}
	})

	t.Run("missing old password rejected", func(t *testing.T) {
		fake := &fakeAuthService{}
		router := newAuthControllerTestRouter(fake)
		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change-password", `{"new_password":"NewPass123!"}`)
		request.Header.Set("Authorization", "Bearer "+accessToken(t, time.Hour))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", recorder.Code, recorder.Body.String())
		}
		if fake.changeCurrentPasswordCalls != 0 {
			t.Fatal("expected service not to be called when old_password missing")
		}
	})

	t.Run("wrong old password error returned", func(t *testing.T) {
		fake := &fakeAuthService{changeCurrentErr: myerror.New("old password invalid", http.StatusBadRequest)}
		router := newAuthControllerTestRouter(fake)
		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change-password", `{"old_password":"WrongPass123!","new_password":"NewPass123!"}`)
		request.Header.Set("Authorization", "Bearer "+accessToken(t, time.Hour))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d: %s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("reset token rejected as bearer token", func(t *testing.T) {
		fake := &fakeAuthService{}
		router := newAuthControllerTestRouter(fake)
		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change-password", `{"old_password":"OldPass123!","new_password":"NewPass123!"}`)
		request.Header.Set("Authorization", "Bearer "+resetToken(t, myjwt.PasswordResetTokenTTL))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", recorder.Code, recorder.Body.String())
		}
		if fake.changeCurrentPasswordCalls != 0 {
			t.Fatal("expected service not to be called with reset token")
		}
	})

	t.Run("no authorization header rejected", func(t *testing.T) {
		fake := &fakeAuthService{}
		router := newAuthControllerTestRouter(fake)
		request := authJSONRequest(http.MethodPost, "/api/v1/auth/change-password", `{"old_password":"OldPass123!","new_password":"NewPass123!"}`)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401, got %d: %s", recorder.Code, recorder.Body.String())
		}
		if fake.changeCurrentPasswordCalls != 0 {
			t.Fatal("expected service not to be called without auth")
		}
	})
}
