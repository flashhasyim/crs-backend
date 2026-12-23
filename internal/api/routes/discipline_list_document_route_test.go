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

const disciplineListDocumentRouteTestJWTSecret = "test-secret-key-for-dld-route-tests-1234567890"

type stubDisciplineListDocumentController struct{}

func (stubDisciplineListDocumentController) Create(ctx *gin.Context)  { ctx.Status(http.StatusOK) }
func (stubDisciplineListDocumentController) GetAll(ctx *gin.Context)  { ctx.Status(http.StatusOK) }
func (stubDisciplineListDocumentController) GetById(ctx *gin.Context) { ctx.Status(http.StatusOK) }
func (stubDisciplineListDocumentController) Update(ctx *gin.Context)  { ctx.Status(http.StatusOK) }
func (stubDisciplineListDocumentController) Delete(ctx *gin.Context)  { ctx.Status(http.StatusOK) }
func (stubDisciplineListDocumentController) GenerateExcel(ctx *gin.Context) {
	ctx.Status(http.StatusOK)
}

var _ controller.DisciplineListDocumentController = stubDisciplineListDocumentController{}

func newDisciplineListDocumentTestRouter(t *testing.T) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", disciplineListDocumentRouteTestJWTSecret)
	t.Setenv("JWT_AUDIENCE", "crs-backend-test")

	engine := gin.New()
	DisciplineListDocument(engine, stubDisciplineListDocumentController{}, middleware.New(nil))
	return engine
}

func disciplineListDocumentRouteToken(t *testing.T, role string) string {
	t.Helper()

	t.Setenv("JWT_SECRET", disciplineListDocumentRouteTestJWTSecret)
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

func doDisciplineListDocumentRequest(t *testing.T, engine *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

const disciplineListDocumentBasePath = "/api/v1/discipline-group/some-group-id/discipline-list-document"

func TestDisciplineListDocumentMutationsRequireContractorOrSuperAdmin(t *testing.T) {
	engine := newDisciplineListDocumentTestRouter(t)

	mutations := []struct {
		name   string
		method string
		path   string
	}{
		{"create", http.MethodPost, disciplineListDocumentBasePath},
		{"update", http.MethodPut, disciplineListDocumentBasePath + "/some-id"},
		{"delete", http.MethodDelete, disciplineListDocumentBasePath + "/some-id"},
	}

	for _, m := range mutations {
		t.Run(m.name+"_rejects_reviewer", func(t *testing.T) {
			token := disciplineListDocumentRouteToken(t, "REVIEWER")
			rec := doDisciplineListDocumentRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for REVIEWER on %s, got %d", m.name, rec.Code)
			}
		})

		t.Run(m.name+"_allows_contractor", func(t *testing.T) {
			token := disciplineListDocumentRouteToken(t, "CONTRACTOR")
			rec := doDisciplineListDocumentRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for CONTRACTOR on %s, got %d", m.name, rec.Code)
			}
		})

		t.Run(m.name+"_allows_super_admin", func(t *testing.T) {
			token := disciplineListDocumentRouteToken(t, "SUPER ADMIN")
			rec := doDisciplineListDocumentRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for SUPER ADMIN on %s, got %d", m.name, rec.Code)
			}
		})
	}
}

func TestDisciplineListDocumentReadEndpointsAllowAnyAuthenticatedRole(t *testing.T) {
	engine := newDisciplineListDocumentTestRouter(t)

	for _, role := range []string{"CONTRACTOR", "REVIEWER", "SUPER ADMIN"} {
		token := disciplineListDocumentRouteToken(t, role)

		rec := doDisciplineListDocumentRequest(t, engine, http.MethodGet, disciplineListDocumentBasePath, token)
		if rec.Code != http.StatusOK {
			t.Fatalf("role %s: expected 200 on list, got %d", role, rec.Code)
		}

		rec = doDisciplineListDocumentRequest(t, engine, http.MethodGet, disciplineListDocumentBasePath+"/some-id", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("role %s: expected 200 on detail, got %d", role, rec.Code)
		}
	}
}
