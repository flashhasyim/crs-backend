package service

import (
	"context"
	"testing"

	"github.com/CRS-Project/crs-backend/internal/dto"
	"github.com/CRS-Project/crs-backend/internal/entity"
	"github.com/CRS-Project/crs-backend/internal/pkg/meta"
	"github.com/google/uuid"
)

func newDisciplineListDocumentTestService(pkgA, pkgB entity.Package, group entity.DisciplineGroup, dld entity.DisciplineListDocument, users ...entity.User) *disciplineListDocumentService {
	return &disciplineListDocumentService{
		disciplineListDocumentRepository: newFakeDisciplineListDocumentRepository(dld),
		disciplineGroupRepository:        newFakeDisciplineGroupRepository(group),
		packageRepository:                newFakePackageRepository(pkgA, pkgB),
		userRepository:                   newFakeUserRepository(users...),
	}
}

func TestDisciplineListDocumentCreateRejectsCrossPackageRelations(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")

	groupA := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID}
	groupB := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgB.ID}
	documentA := entity.Document{ID: uuid.New(), PackageID: pkgA.ID, Status: entity.StatusDocumentIFR}
	documentB := entity.Document{ID: uuid.New(), PackageID: pkgB.ID, Status: entity.StatusDocumentIFR}
	consolidatorA := entity.DisciplineGroupConsolidator{ID: uuid.New(), DisciplineGroupID: groupA.ID}
	consolidatorB := entity.DisciplineGroupConsolidator{ID: uuid.New(), DisciplineGroupID: groupB.ID}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)

	newService := func() *disciplineListDocumentService {
		return &disciplineListDocumentService{
			disciplineListDocumentRepository:      newFakeDisciplineListDocumentRepository(),
			disciplineGroupRepository:             newFakeDisciplineGroupRepository(groupA, groupB),
			disciplineGroupConsolidatorRepository: newFakeDisciplineGroupConsolidatorRepository(consolidatorA, consolidatorB),
			packageRepository:                     newFakePackageRepository(pkgA, pkgB),
			documentRepository:                    newFakeDocumentRepository(documentA, documentB),
			userRepository:                        newFakeUserRepository(contractorA),
		}
	}

	t.Run("discipline group from a different package is rejected", func(t *testing.T) {
		_, err := newService().Create(context.Background(), dto.DisciplineListDocumentRequest{
			UserId:            contractorA.ID.String(),
			DisciplineGroupID: groupB.ID.String(),
			DocumentID:        documentA.ID.String(),
			PackageID:         pkgA.ID.String(),
		})
		assertUnauthorized(t, err)
	})

	t.Run("document from a different package is rejected", func(t *testing.T) {
		_, err := newService().Create(context.Background(), dto.DisciplineListDocumentRequest{
			UserId:            contractorA.ID.String(),
			DisciplineGroupID: groupA.ID.String(),
			DocumentID:        documentB.ID.String(),
			PackageID:         pkgA.ID.String(),
		})
		assertUnauthorized(t, err)
	})

	t.Run("consolidator from a different discipline group is rejected", func(t *testing.T) {
		_, err := newService().Create(context.Background(), dto.DisciplineListDocumentRequest{
			UserId:            contractorA.ID.String(),
			DisciplineGroupID: groupA.ID.String(),
			DocumentID:        documentA.ID.String(),
			PackageID:         pkgA.ID.String(),
			Consolidators: []dto.DisciplineListDocumentConsolidatorRequest{
				{DisciplineGroupConsolidatorID: consolidatorB.ID.String()},
			},
		})
		assertBadRequest(t, err)
	})

	t.Run("valid relations are accepted", func(t *testing.T) {
		_, err := newService().Create(context.Background(), dto.DisciplineListDocumentRequest{
			UserId:            contractorA.ID.String(),
			DisciplineGroupID: groupA.ID.String(),
			DocumentID:        documentA.ID.String(),
			PackageID:         pkgA.ID.String(),
			Consolidators: []dto.DisciplineListDocumentConsolidatorRequest{
				{DisciplineGroupConsolidatorID: consolidatorA.ID.String()},
			},
		})
		if err != nil {
			t.Fatalf("expected create to succeed, got error: %v", err)
		}
	})
}

func TestDisciplineListDocumentUpdateRejectsCrossPackageRelations(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")

	groupA := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID}
	documentA := entity.Document{ID: uuid.New(), PackageID: pkgA.ID, Status: entity.StatusDocumentIFR}
	documentB := entity.Document{ID: uuid.New(), PackageID: pkgB.ID, Status: entity.StatusDocumentIFR}
	consolidatorA := entity.DisciplineGroupConsolidator{ID: uuid.New(), DisciplineGroupID: groupA.ID}
	consolidatorOther := entity.DisciplineGroupConsolidator{ID: uuid.New(), DisciplineGroupID: uuid.New()}

	existingDLD := entity.DisciplineListDocument{
		ID:                uuid.New(),
		PackageID:         pkgA.ID,
		DisciplineGroupID: groupA.ID,
		DocumentID:        documentA.ID,
	}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)

	newService := func() *disciplineListDocumentService {
		return &disciplineListDocumentService{
			disciplineListDocumentRepository:             newFakeDisciplineListDocumentRepository(existingDLD),
			disciplineGroupConsolidatorRepository:        newFakeDisciplineGroupConsolidatorRepository(consolidatorA, consolidatorOther),
			disciplineListDocumentConsolidatorRepository: &fakeDisciplineListDocumentConsolidatorRepository{},
			packageRepository:                            newFakePackageRepository(pkgA, pkgB),
			documentRepository:                           newFakeDocumentRepository(documentA, documentB),
			userRepository:                               newFakeUserRepository(contractorA),
		}
	}

	t.Run("document from a different package is rejected", func(t *testing.T) {
		err := newService().Update(context.Background(), dto.UpdateDisciplineListDocumentRequest{
			ID:         existingDLD.ID.String(),
			UserId:     contractorA.ID.String(),
			DocumentID: documentB.ID.String(),
		})
		assertUnauthorized(t, err)
	})

	t.Run("consolidator from a different discipline group is rejected", func(t *testing.T) {
		err := newService().Update(context.Background(), dto.UpdateDisciplineListDocumentRequest{
			ID:         existingDLD.ID.String(),
			UserId:     contractorA.ID.String(),
			DocumentID: documentA.ID.String(),
			Consolidators: []dto.DisciplineListDocumentConsolidatorRequest{
				{DisciplineGroupConsolidatorID: consolidatorOther.ID.String()},
			},
		})
		assertBadRequest(t, err)
	})

	t.Run("valid relations are accepted", func(t *testing.T) {
		err := newService().Update(context.Background(), dto.UpdateDisciplineListDocumentRequest{
			ID:         existingDLD.ID.String(),
			UserId:     contractorA.ID.String(),
			DocumentID: documentA.ID.String(),
			Consolidators: []dto.DisciplineListDocumentConsolidatorRequest{
				{DisciplineGroupConsolidatorID: consolidatorA.ID.String()},
			},
		})
		if err != nil {
			t.Fatalf("expected update to succeed, got error: %v", err)
		}
	})
}

func TestDisciplineListDocumentGetByIdRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	document := entity.Document{ID: uuid.New()}
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID}
	dld := entity.DisciplineListDocument{
		ID:                uuid.New(),
		PackageID:         pkgA.ID,
		Package:           &pkgA,
		Document:          &document,
		DisciplineGroupID: group.ID,
	}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)
	superAdmin := newTestUserForPackage(entity.RoleSuperAdmin, nil)

	service := newDisciplineListDocumentTestService(pkgA, pkgB, group, dld, contractorA, contractorB, superAdmin)

	t.Run("same package contractor can access", func(t *testing.T) {
		if _, err := service.GetById(context.Background(), contractorA.ID.String(), dld.ID.String()); err != nil {
			t.Fatalf("expected same-package contractor to access the discipline list document, got error: %v", err)
		}
	})

	t.Run("super admin can access any package", func(t *testing.T) {
		if _, err := service.GetById(context.Background(), superAdmin.ID.String(), dld.ID.String()); err != nil {
			t.Fatalf("expected super admin to access the discipline list document, got error: %v", err)
		}
	})

	t.Run("cross package contractor is rejected", func(t *testing.T) {
		_, err := service.GetById(context.Background(), contractorB.ID.String(), dld.ID.String())
		assertUnauthorized(t, err)
	})
}

func TestDisciplineListDocumentGetAllRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID}
	dld := entity.DisciplineListDocument{ID: uuid.New(), PackageID: pkgA.ID, DisciplineGroupID: group.ID}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)

	service := newDisciplineListDocumentTestService(pkgA, pkgB, group, dld, contractorA, contractorB)

	t.Run("same package contractor can list", func(t *testing.T) {
		if _, _, err := service.GetAll(context.Background(), group.ID.String(), contractorA.ID.String(), meta.Meta{}); err != nil {
			t.Fatalf("expected same-package contractor to list discipline list documents, got error: %v", err)
		}
	})

	t.Run("cross package contractor is rejected", func(t *testing.T) {
		_, _, err := service.GetAll(context.Background(), group.ID.String(), contractorB.ID.String(), meta.Meta{})
		assertUnauthorized(t, err)
	})
}

func TestDisciplineListDocumentGenerateExcelRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")
	group := entity.DisciplineGroup{ID: uuid.New(), PackageID: pkgA.ID}
	dld := entity.DisciplineListDocument{ID: uuid.New(), PackageID: pkgA.ID, DisciplineGroupID: group.ID}

	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)

	service := newDisciplineListDocumentTestService(pkgA, pkgB, group, dld, contractorB)

	_, _, err := service.GenerateExcel(context.Background(), contractorB.ID.String(), dld.ID.String())
	assertUnauthorized(t, err)
}
