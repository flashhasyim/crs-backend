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

const documentRouteTestJWTSecret = "test-secret-key-for-document-route-tests-123456"

type stubDocumentController struct{}

func (stubDocumentController) Create(ctx *gin.Context)     { ctx.Status(http.StatusOK) }
func (stubDocumentController) CreateBulk(ctx *gin.Context) { ctx.Status(http.StatusOK) }
func (stubDocumentController) GetByID(ctx *gin.Context)    { ctx.Status(http.StatusOK) }
func (stubDocumentController) GetAll(ctx *gin.Context)     { ctx.Status(http.StatusOK) }
func (stubDocumentController) Update(ctx *gin.Context)     { ctx.Status(http.StatusOK) }
func (stubDocumentController) Delete(ctx *gin.Context)     { ctx.Status(http.StatusOK) }

var _ controller.DocumentController = stubDocumentController{}

func newDocumentTestRouter(t *testing.T) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", documentRouteTestJWTSecret)
	t.Setenv("JWT_AUDIENCE", "crs-backend-test")

	engine := gin.New()
	Document(engine, stubDocumentController{}, middleware.New(nil))
	return engine
}

func documentRouteToken(t *testing.T, role string) string {
	t.Helper()

	t.Setenv("JWT_SECRET", documentRouteTestJWTSecret)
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

func doDocumentRequest(t *testing.T, engine *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestDocumentMutationsRequireContractorOrSuperAdmin(t *testing.T) {
	engine := newDocumentTestRouter(t)

	mutations := []struct {
		name   string
		method string
		path   string
	}{
		{"update", http.MethodPut, "/api/v1/document/some-id"},
		{"delete", http.MethodDelete, "/api/v1/document/some-id"},
	}

	for _, m := range mutations {
		t.Run(m.name+"_rejects_reviewer", func(t *testing.T) {
			token := documentRouteToken(t, "REVIEWER")
			rec := doDocumentRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for REVIEWER on %s, got %d", m.name, rec.Code)
			}
		})

		t.Run(m.name+"_allows_contractor", func(t *testing.T) {
			token := documentRouteToken(t, "CONTRACTOR")
			rec := doDocumentRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for CONTRACTOR on %s, got %d", m.name, rec.Code)
			}
		})

		t.Run(m.name+"_allows_super_admin", func(t *testing.T) {
			token := documentRouteToken(t, "SUPER ADMIN")
			rec := doDocumentRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for SUPER ADMIN on %s, got %d", m.name, rec.Code)
			}
		})
	}
}

func TestDocumentListAndDetailAllowAnyAuthenticatedRole(t *testing.T) {
	engine := newDocumentTestRouter(t)

	for _, role := range []string{"CONTRACTOR", "REVIEWER", "SUPER ADMIN"} {
		token := documentRouteToken(t, role)

		rec := doDocumentRequest(t, engine, http.MethodGet, "/api/v1/document", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("role %s: expected 200 on list, got %d", role, rec.Code)
		}

		rec = doDocumentRequest(t, engine, http.MethodGet, "/api/v1/document/some-id", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("role %s: expected 200 on detail, got %d", role, rec.Code)
		}
	}
}
