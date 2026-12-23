package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	myjwt "github.com/CRS-Project/crs-backend/internal/pkg/jwt"
	"github.com/gin-gonic/gin"
	jwt "github.com/golang-jwt/jwt/v5"
)

const middlewareTestSecret = "middleware-test-secret-key-1234567890"
const middlewareTestAudience = "crs-backend-test"

func performRequestWithoutPanic(t *testing.T, router *gin.Engine, request *http.Request) int {
	t.Helper()

	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("middleware panicked: %v", recovered)
		}
	}()

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder.Code
}

func onlyAllowTestRouter(role any, setRole bool) *gin.Engine {
	gin.SetMode(gin.TestMode)

	router := gin.New()
	router.Use(func(ctx *gin.Context) {
		if setRole {
			ctx.Set("role", role)
		}
		ctx.Next()
	})

	mw := Middleware{}
	router.GET("/protected", mw.OnlyAllow("REVIEWER"), func(ctx *gin.Context) {
		ctx.String(http.StatusOK, "ok")
	})

	return router
}

func signedToken(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()

	claims["exp"] = time.Now().Add(time.Hour).Unix()
	claims["iat"] = time.Now().Unix()
	claims["iss"] = "CRS Backend 2025"
	claims["aud"] = middlewareTestAudience
	claims["purpose"] = "access"

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(middlewareTestSecret))
	if err != nil {
		t.Fatalf("failed to sign token: %v", err)
	}
	return signed
}

func TestOnlyAllowHandlesRoleClaimSafely(t *testing.T) {
	testCases := []struct {
		name       string
		role       any
		setRole    bool
		wantStatus int
	}{
		{name: "valid allowed role", role: "REVIEWER", setRole: true, wantStatus: http.StatusOK},
		{name: "missing role", setRole: false, wantStatus: http.StatusUnauthorized},
		{name: "nil role", role: nil, setRole: true, wantStatus: http.StatusUnauthorized},
		{name: "non-string role number", role: 123, setRole: true, wantStatus: http.StatusUnauthorized},
		{name: "non-string role slice", role: []string{"REVIEWER"}, setRole: true, wantStatus: http.StatusUnauthorized},
		{name: "empty role", role: "", setRole: true, wantStatus: http.StatusUnauthorized},
		{name: "whitespace role", role: "   ", setRole: true, wantStatus: http.StatusUnauthorized},
		{name: "role not in allowlist", role: "CONTRACTOR", setRole: true, wantStatus: http.StatusForbidden},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			router := onlyAllowTestRouter(tc.role, tc.setRole)
			request := httptest.NewRequest(http.MethodGet, "/protected", nil)

			status := performRequestWithoutPanic(t, router, request)
			if status != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, status)
			}
		})
	}
}

func TestAuthenticateRejectsResetExpiredAndInvalidTokens(t *testing.T) {
	t.Setenv("JWT_SECRET", middlewareTestSecret)
	t.Setenv("JWT_AUDIENCE", middlewareTestAudience)

	gin.SetMode(gin.TestMode)
	router := gin.New()
	mw := Middleware{}
	router.GET("/protected", mw.Authenticate(), func(ctx *gin.Context) {
		ctx.String(http.StatusOK, "ok")
	})

	resetToken, err := myjwt.GeneratePasswordResetToken(
		"11111111-1111-1111-1111-111111111111",
		"reviewer@example.com",
		myjwt.PasswordResetTokenTTL,
	)
	if err != nil {
		t.Fatalf("failed to generate reset token: %v", err)
	}

	expiredAccessToken, err := myjwt.GenerateAccessToken(map[string]string{
		"user_id": "11111111-1111-1111-1111-111111111111",
		"email":   "reviewer@example.com",
		"role":    "REVIEWER",
	}, -time.Minute)
	if err != nil {
		t.Fatalf("failed to generate expired access token: %v", err)
	}

	invalidClaims := jwt.MapClaims{
		"purpose": myjwt.TokenPurposeAccess,
		"exp":     time.Now().Add(time.Hour).Unix(),
		"iss":     "CRS Backend 2025",
		"aud":     middlewareTestAudience,
		"role":    "REVIEWER",
		"user_id": "11111111-1111-1111-1111-111111111111",
		"email":   "reviewer@example.com",
	}
	invalidTokenObj := jwt.NewWithClaims(jwt.SigningMethodHS256, invalidClaims)
	invalidToken, err := invalidTokenObj.SignedString([]byte("wrong-secret"))
	if err != nil {
		t.Fatalf("failed to sign invalid token: %v", err)
	}

	validAccessToken, err := myjwt.GenerateAccessToken(map[string]string{
		"user_id": "11111111-1111-1111-1111-111111111111",
		"email":   "reviewer@example.com",
		"role":    "REVIEWER",
	}, time.Hour)
	if err != nil {
		t.Fatalf("failed to generate access token: %v", err)
	}

	testCases := []struct {
		name       string
		token      string
		wantStatus int
	}{
		{name: "reset token rejected as bearer", token: resetToken, wantStatus: http.StatusUnauthorized},
		{name: "expired access token rejected", token: expiredAccessToken, wantStatus: http.StatusUnauthorized},
		{name: "invalid signature rejected", token: invalidToken, wantStatus: http.StatusUnauthorized},
		{name: "valid access token accepted", token: validAccessToken, wantStatus: http.StatusOK},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			request.Header.Set("Authorization", "Bearer "+tc.token)

			status := performRequestWithoutPanic(t, router, request)
			if status != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, status)
			}
		})
	}
}

func TestAuthenticateAndOnlyAllowWithTokenClaims(t *testing.T) {
	t.Setenv("JWT_SECRET", middlewareTestSecret)
	t.Setenv("JWT_AUDIENCE", middlewareTestAudience)

	testCases := []struct {
		name       string
		claims     jwt.MapClaims
		withAuth   bool
		wantStatus int
	}{
		{
			name: "valid allowed role",
			claims: jwt.MapClaims{
				"user_id": "11111111-1111-1111-1111-111111111111",
				"email":   "reviewer@example.com",
				"role":    "REVIEWER",
			},
			withAuth:   true,
			wantStatus: http.StatusOK,
		},
		{
			name: "missing role claim",
			claims: jwt.MapClaims{
				"user_id": "11111111-1111-1111-1111-111111111111",
				"email":   "reviewer@example.com",
			},
			withAuth:   true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "nil role claim",
			claims: jwt.MapClaims{
				"user_id": "11111111-1111-1111-1111-111111111111",
				"email":   "reviewer@example.com",
				"role":    nil,
			},
			withAuth:   true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "non-string role claim",
			claims: jwt.MapClaims{
				"user_id": "11111111-1111-1111-1111-111111111111",
				"email":   "reviewer@example.com",
				"role":    123,
			},
			withAuth:   true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "empty role claim",
			claims: jwt.MapClaims{
				"user_id": "11111111-1111-1111-1111-111111111111",
				"email":   "reviewer@example.com",
				"role":    "",
			},
			withAuth:   true,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name: "role not in allowlist",
			claims: jwt.MapClaims{
				"user_id": "11111111-1111-1111-1111-111111111111",
				"email":   "contractor@example.com",
				"role":    "CONTRACTOR",
			},
			withAuth:   true,
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "no authorization header",
			claims:     jwt.MapClaims{},
			withAuth:   false,
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			router := gin.New()
			mw := Middleware{}
			router.GET("/protected", mw.Authenticate(), mw.OnlyAllow("REVIEWER"), func(ctx *gin.Context) {
				ctx.String(http.StatusOK, "ok")
			})

			request := httptest.NewRequest(http.MethodGet, "/protected", nil)
			if tc.withAuth {
				request.Header.Set("Authorization", "Bearer "+signedToken(t, tc.claims))
			}

			status := performRequestWithoutPanic(t, router, request)
			if status != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, status)
			}
		})
	}
}
