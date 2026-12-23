package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CRS-Project/crs-backend/internal/api/controller"
	"github.com/CRS-Project/crs-backend/internal/middleware"
	myjwt "github.com/CRS-Project/crs-backend/internal/pkg/jwt"
	"github.com/gin-gonic/gin"
)

const packageRouteTestJWTSecret = "test-secret-key-for-package-route-tests-123456"

// stubPackageController never touches the database; it only lets us verify
// that a request reached the handler (i.e. passed the route middleware).
type stubPackageController struct{}

func (stubPackageController) CreatePackage(ctx *gin.Context) { ctx.Status(http.StatusOK) }
func (stubPackageController) GetAll(ctx *gin.Context)        { ctx.Status(http.StatusOK) }
func (stubPackageController) GetAllByUser(ctx *gin.Context)  { ctx.Status(http.StatusOK) }
func (stubPackageController) UpdatePackage(ctx *gin.Context) { ctx.Status(http.StatusOK) }
func (stubPackageController) DeletePackage(ctx *gin.Context) { ctx.Status(http.StatusOK) }
func (stubPackageController) GetByID(ctx *gin.Context)       { ctx.Status(http.StatusOK) }
func (stubPackageController) GeneratePDF(ctx *gin.Context)   { ctx.Status(http.StatusOK) }
func (stubPackageController) GenerateExcel(ctx *gin.Context) { ctx.Status(http.StatusOK) }

var _ controller.PackageController = stubPackageController{}

func newPackageTestRouter(t *testing.T) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", packageRouteTestJWTSecret)
	t.Setenv("JWT_AUDIENCE", "crs-backend-test")

	engine := gin.New()
	Package(engine, stubPackageController{}, middleware.New(nil))
	return engine
}

func packageRouteToken(t *testing.T, role string) string {
	t.Helper()

	t.Setenv("JWT_SECRET", packageRouteTestJWTSecret)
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

func doPackageRequest(t *testing.T, engine *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestPackageEndpointsRequireAuthentication(t *testing.T) {
	engine := newPackageTestRouter(t)

	cases := []struct {
		name   string
		method string
		path   string
	}{
		{"list", http.MethodGet, "/api/v1/package"},
		{"detail", http.MethodGet, "/api/v1/package/some-id"},
		{"create", http.MethodPost, "/api/v1/package"},
		{"update", http.MethodPut, "/api/v1/package"},
		{"delete", http.MethodDelete, "/api/v1/package/some-id"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doPackageRequest(t, engine, tc.method, tc.path, "")
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("expected 401 without token for %s %s, got %d", tc.method, tc.path, rec.Code)
			}
		})
	}
}

func TestPackageListAndDetailAllowAnyAuthenticatedRole(t *testing.T) {
	engine := newPackageTestRouter(t)

	for _, role := range []string{"CONTRACTOR", "REVIEWER", "SUPER ADMIN"} {
		token := packageRouteToken(t, role)

		rec := doPackageRequest(t, engine, http.MethodGet, "/api/v1/package", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("role %s: expected 200 on list, got %d", role, rec.Code)
		}

		rec = doPackageRequest(t, engine, http.MethodGet, "/api/v1/package/some-id", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("role %s: expected 200 on detail, got %d", role, rec.Code)
		}
	}
}

func TestPackageMutationsRequireSuperAdmin(t *testing.T) {
	engine := newPackageTestRouter(t)

	mutations := []struct {
		name   string
		method string
		path   string
	}{
		{"create", http.MethodPost, "/api/v1/package"},
		{"update", http.MethodPut, "/api/v1/package"},
		{"delete", http.MethodDelete, "/api/v1/package/some-id"},
	}

	for _, m := range mutations {
		t.Run(m.name+"_rejects_contractor", func(t *testing.T) {
			token := packageRouteToken(t, "CONTRACTOR")
			rec := doPackageRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for CONTRACTOR on %s, got %d", m.name, rec.Code)
			}
		})

		t.Run(m.name+"_rejects_reviewer", func(t *testing.T) {
			token := packageRouteToken(t, "REVIEWER")
			rec := doPackageRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for REVIEWER on %s, got %d", m.name, rec.Code)
			}
		})

		t.Run(m.name+"_allows_super_admin", func(t *testing.T) {
			token := packageRouteToken(t, "SUPER ADMIN")
			rec := doPackageRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for SUPER ADMIN on %s, got %d", m.name, rec.Code)
			}
		})
	}
}
