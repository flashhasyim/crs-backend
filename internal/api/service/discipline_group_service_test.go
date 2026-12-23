package service

import (
	"context"
	"net/http"
	"testing"

	"github.com/CRS-Project/crs-backend/internal/dto"
	"github.com/CRS-Project/crs-backend/internal/entity"
	myerror "github.com/CRS-Project/crs-backend/internal/pkg/error"
	"github.com/google/uuid"
)

func newDisciplineGroupTestService(pkgA, pkgB entity.Package, group entity.DisciplineGroup, users ...entity.User) *disciplineGroupService {
	return &disciplineGroupService{
		disciplineGroupRepository:             newFakeDisciplineGroupRepository(group),
		disciplineGroupConsolidatorRepository: &fakeDisciplineGroupConsolidatorRepository{},
		packageRepository:                     newFakePackageRepository(pkgA, pkgB),
		userRepository:                        newFakeUserRepository(users...),
	}
}

func assertUnauthorized(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected cross-package access to be rejected")
	}
	myErr, ok := err.(myerror.Error)
	if !ok {
		t.Fatalf("expected myerror.Error, got %T", err)
	}
	if myErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, myErr.StatusCode)
	}
}

func assertBadRequest(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected request to be rejected")
	}
	myErr, ok := err.(myerror.Error)
	if !ok {
		t.Fatalf("expected myerror.Error, got %T", err)
	}
	if myErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected status %d, got %d", http.StatusBadRequest, myErr.StatusCode)
	}
}

func TestDisciplineGroupCreateIgnoresPackageIDFromBodyForRestrictedUser(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	consolidatorSamePackage := newTestUserForPackage(entity.RoleReviewer, &pkgA.ID)

	service := &disciplineGroupService{
		disciplineGroupRepository:             newFakeDisciplineGroupRepository(),
		disciplineGroupConsolidatorRepository: &fakeDisciplineGroupConsolidatorRepository{},
		packageRepository:                     newFakePackageRepository(pkgA, pkgB),
		userRepository:                        newFakeUserRepository(contractorA, consolidatorSamePackage),
	}

	result, err := service.Create(context.Background(), dto.DisciplineGroupRequest{
		UserId:            contractorA.ID.String(),
		ReviewFocus:       "Focus",
		UserDiscipline:    "Discipline",
		DisciplineInitial: "D",
		PackageID:         pkgB.ID.String(), // attacker tries to create under a different package
		DisciplineGroupConsolidators: []dto.DisciplineGroupConsolidatorRequest{
			{UserID: consolidatorSamePackage.ID.String()},
		},
	})
	if err != nil {
		t.Fatalf("expected create to succeed, got error: %v", err)
	}
	if result.Package != pkgA.Name {
		t.Fatalf("expected discipline group to be created under the user's own package %q, got %q", pkgA.Name, result.Package)
	}
}

func TestDisciplineGroupCreateRejectsConsolidatorFromDifferentPackage(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	consolidatorOtherPackage := newTestUserForPackage(entity.RoleReviewer, &pkgB.ID)

	service := &disciplineGroupService{
		disciplineGroupRepository:             newFakeDisciplineGroupRepository(),
		disciplineGroupConsolidatorRepository: &fakeDisciplineGroupConsolidatorRepository{},
		packageRepository:                     newFakePackageRepository(pkgA, pkgB),
		userRepository:                        newFakeUserRepository(contractorA, consolidatorOtherPackage),
	}

	_, err := service.Create(context.Background(), dto.DisciplineGroupRequest{
		UserId:            contractorA.ID.String(),
		ReviewFocus:       "Focus",
		UserDiscipline:    "Discipline",
		DisciplineInitial: "D",
		PackageID:         pkgA.ID.String(),
		DisciplineGroupConsolidators: []dto.DisciplineGroupConsolidatorRequest{
			{UserID: consolidatorOtherPackage.ID.String()},
		},
	})
	assertBadRequest(t, err)
}

func TestDisciplineGroupUpdateRejectsConsolidatorFromDifferentPackage(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	consolidatorOtherPackage := newTestUserForPackage(entity.RoleReviewer, &pkgB.ID)
	consolidatorSamePackage := newTestUserForPackage(entity.RoleReviewer, &pkgA.ID)

	t.Run("consolidator from different package is rejected", func(t *testing.T) {
		service := &disciplineGroupService{
			disciplineGroupRepository:             newFakeDisciplineGroupRepository(group),
			disciplineGroupConsolidatorRepository: newFakeDisciplineGroupConsolidatorRepository(),
			packageRepository:                     newFakePackageRepository(pkgA, pkgB),
			userRepository:                        newFakeUserRepository(contractorA, consolidatorOtherPackage),
		}

		err := service.Update(context.Background(), dto.DisciplineGroupRequest{
			ID:                group.ID.String(),
			UserId:            contractorA.ID.String(),
			ReviewFocus:       "Focus",
			UserDiscipline:    "Discipline",
			DisciplineInitial: "D",
			DisciplineGroupConsolidators: []dto.DisciplineGroupConsolidatorRequest{
				{UserID: consolidatorOtherPackage.ID.String()},
			},
		})
		assertBadRequest(t, err)
	})

	t.Run("consolidator from the same package is accepted", func(t *testing.T) {
		service := &disciplineGroupService{
			disciplineGroupRepository:             newFakeDisciplineGroupRepository(group),
			disciplineGroupConsolidatorRepository: newFakeDisciplineGroupConsolidatorRepository(),
			packageRepository:                     newFakePackageRepository(pkgA, pkgB),
			userRepository:                        newFakeUserRepository(contractorA, consolidatorSamePackage),
		}

		err := service.Update(context.Background(), dto.DisciplineGroupRequest{
			ID:                group.ID.String(),
			UserId:            contractorA.ID.String(),
			ReviewFocus:       "Focus",
			UserDiscipline:    "Discipline",
			DisciplineInitial: "D",
			DisciplineGroupConsolidators: []dto.DisciplineGroupConsolidatorRequest{
				{UserID: consolidatorSamePackage.ID.String()},
			},
		})
		if err != nil {
			t.Fatalf("expected update to succeed, got error: %v", err)
		}
	})
}

func TestDisciplineGroupGetByIdRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID, Package: &pkgA}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)
	superAdmin := newTestUserForPackage(entity.RoleSuperAdmin, nil)

	service := newDisciplineGroupTestService(pkgA, pkgB, group, contractorA, contractorB, superAdmin)

	t.Run("same package contractor can access", func(t *testing.T) {
		if _, err := service.GetById(context.Background(), contractorA.ID.String(), group.ID.String()); err != nil {
			t.Fatalf("expected same-package contractor to access the discipline group, got error: %v", err)
		}
	})

	t.Run("super admin can access any package", func(t *testing.T) {
		if _, err := service.GetById(context.Background(), superAdmin.ID.String(), group.ID.String()); err != nil {
			t.Fatalf("expected super admin to access the discipline group, got error: %v", err)
		}
	})

	t.Run("cross package contractor is rejected", func(t *testing.T) {
		_, err := service.GetById(context.Background(), contractorB.ID.String(), group.ID.String())
		assertUnauthorized(t, err)
	})
}

func TestDisciplineGroupGetAllConsolidatorRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID, Package: &pkgA}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)

	service := newDisciplineGroupTestService(pkgA, pkgB, group, contractorA, contractorB)

	t.Run("same package contractor can list consolidators", func(t *testing.T) {
		if _, err := service.GetAllConsolidator(context.Background(), "", contractorA.ID.String(), group.ID.String()); err != nil {
			t.Fatalf("expected same-package contractor to list consolidators, got error: %v", err)
		}
	})

	t.Run("cross package contractor is rejected", func(t *testing.T) {
		_, err := service.GetAllConsolidator(context.Background(), "", contractorB.ID.String(), group.ID.String())
		assertUnauthorized(t, err)
	})
}

func TestDisciplineGroupGeneratePDFRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID, Package: &pkgA}

	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)

	service := newDisciplineGroupTestService(pkgA, pkgB, group, contractorB)

	_, _, err := service.GeneratePDF(context.Background(), contractorB.ID.String(), group.ID.String())
	assertUnauthorized(t, err)
}

func TestDisciplineGroupGetStatisticRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID, Package: &pkgA}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)
	superAdmin := newTestUserForPackage(entity.RoleSuperAdmin, nil)

	service := newDisciplineGroupTestService(pkgA, pkgB, group, contractorA, contractorB, superAdmin)

	t.Run("same package contractor can view statistic", func(t *testing.T) {
		if _, err := service.GetStatistic(context.Background(), contractorA.ID.String(), pkgA.ID.String()); err != nil {
			t.Fatalf("expected same-package contractor to view statistic, got error: %v", err)
		}
	})

	t.Run("super admin can view any package statistic", func(t *testing.T) {
		if _, err := service.GetStatistic(context.Background(), superAdmin.ID.String(), pkgA.ID.String()); err != nil {
			t.Fatalf("expected super admin to view statistic, got error: %v", err)
		}
	})

	t.Run("cross package contractor is rejected", func(t *testing.T) {
		_, err := service.GetStatistic(context.Background(), contractorB.ID.String(), pkgA.ID.String())
		assertUnauthorized(t, err)
	})
}

func TestDisciplineGroupGenerateExcelRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID, Package: &pkgA}

	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)

	service := newDisciplineGroupTestService(pkgA, pkgB, group, contractorB)

	_, _, err := service.GenerateExcel(context.Background(), contractorB.ID.String(), group.ID.String())
	assertUnauthorized(t, err)
}
