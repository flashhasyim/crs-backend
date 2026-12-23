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

const disciplineGroupRouteTestJWTSecret = "test-secret-key-for-discipline-group-route-tests-123"

type stubDisciplineGroupController struct{}

func (stubDisciplineGroupController) Create(ctx *gin.Context)             { ctx.Status(http.StatusOK) }
func (stubDisciplineGroupController) GetAll(ctx *gin.Context)             { ctx.Status(http.StatusOK) }
func (stubDisciplineGroupController) GetAllConsolidator(ctx *gin.Context) { ctx.Status(http.StatusOK) }
func (stubDisciplineGroupController) GetById(ctx *gin.Context)            { ctx.Status(http.StatusOK) }
func (stubDisciplineGroupController) Update(ctx *gin.Context)             { ctx.Status(http.StatusOK) }
func (stubDisciplineGroupController) Delete(ctx *gin.Context)             { ctx.Status(http.StatusOK) }
func (stubDisciplineGroupController) GeneratePDF(ctx *gin.Context)        { ctx.Status(http.StatusOK) }
func (stubDisciplineGroupController) GenerateExcel(ctx *gin.Context)      { ctx.Status(http.StatusOK) }
func (stubDisciplineGroupController) Statistic(ctx *gin.Context)          { ctx.Status(http.StatusOK) }

var _ controller.DisciplineGroupController = stubDisciplineGroupController{}

func newDisciplineGroupTestRouter(t *testing.T) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)
	t.Setenv("JWT_SECRET", disciplineGroupRouteTestJWTSecret)
	t.Setenv("JWT_AUDIENCE", "crs-backend-test")

	engine := gin.New()
	DisciplineGroup(engine, stubDisciplineGroupController{}, middleware.New(nil))
	return engine
}

func disciplineGroupRouteToken(t *testing.T, role string) string {
	t.Helper()

	t.Setenv("JWT_SECRET", disciplineGroupRouteTestJWTSecret)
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

func doDisciplineGroupRequest(t *testing.T, engine *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

func TestDisciplineGroupMutationsRequireSuperAdmin(t *testing.T) {
	engine := newDisciplineGroupTestRouter(t)

	mutations := []struct {
		name   string
		method string
		path   string
	}{
		{"create", http.MethodPost, "/api/v1/discipline-group"},
		{"update", http.MethodPut, "/api/v1/discipline-group/some-id"},
		{"delete", http.MethodDelete, "/api/v1/discipline-group/some-id"},
	}

	for _, m := range mutations {
		t.Run(m.name+"_rejects_contractor", func(t *testing.T) {
			token := disciplineGroupRouteToken(t, "CONTRACTOR")
			rec := doDisciplineGroupRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for CONTRACTOR on %s, got %d", m.name, rec.Code)
			}
		})

		t.Run(m.name+"_rejects_reviewer", func(t *testing.T) {
			token := disciplineGroupRouteToken(t, "REVIEWER")
			rec := doDisciplineGroupRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 for REVIEWER on %s, got %d", m.name, rec.Code)
			}
		})

		t.Run(m.name+"_allows_super_admin", func(t *testing.T) {
			token := disciplineGroupRouteToken(t, "SUPER ADMIN")
			rec := doDisciplineGroupRequest(t, engine, m.method, m.path, token)
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for SUPER ADMIN on %s, got %d", m.name, rec.Code)
			}
		})
	}
}

func TestDisciplineGroupReadEndpointsAllowAnyAuthenticatedRole(t *testing.T) {
	engine := newDisciplineGroupTestRouter(t)

	for _, role := range []string{"CONTRACTOR", "REVIEWER", "SUPER ADMIN"} {
		token := disciplineGroupRouteToken(t, role)

		rec := doDisciplineGroupRequest(t, engine, http.MethodGet, "/api/v1/discipline-group", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("role %s: expected 200 on list, got %d", role, rec.Code)
		}

		rec = doDisciplineGroupRequest(t, engine, http.MethodGet, "/api/v1/discipline-group/some-id", token)
		if rec.Code != http.StatusOK {
			t.Fatalf("role %s: expected 200 on detail, got %d", role, rec.Code)
		}
	}
}
