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

func newTestPackage(name string) entity.Package {
	return entity.Package{ID: uuid.New(), Name: name}
}

func newTestUserForPackage(role entity.Role, pkgID *uuid.UUID) entity.User {
	return entity.User{
		ID:               uuid.New(),
		Name:             "Test User",
		Email:            uuid.New().String() + "@example.com",
		Role:             role,
		UserDisciplineID: uuid.New(),
		PackageID:        pkgID,
	}
}

func TestDocumentGetByIDRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)
	superAdmin := newTestUserForPackage(entity.RoleSuperAdmin, nil)

	document := entity.Document{
		ID:        uuid.New(),
		PackageID: pkgA.ID,
		Package:   &pkgA,
		Status:    entity.StatusDocumentIFR,
	}

	userRepo := newFakeUserRepository(contractorA, contractorB, superAdmin)
	packageRepo := newFakePackageRepository(pkgA, pkgB)
	documentRepo := newFakeDocumentRepository(document)

	service := &documentService{
		documentRepository: documentRepo,
		packageRepository:  packageRepo,
		userRepository:     userRepo,
	}

	t.Run("same package contractor can access", func(t *testing.T) {
		_, err := service.GetByID(context.Background(), contractorA.ID.String(), document.ID.String())
		if err != nil {
			t.Fatalf("expected contractor from the same package to access the document, got error: %v", err)
		}
	})

	t.Run("super admin can access any package", func(t *testing.T) {
		_, err := service.GetByID(context.Background(), superAdmin.ID.String(), document.ID.String())
		if err != nil {
			t.Fatalf("expected super admin to access the document, got error: %v", err)
		}
	})

	t.Run("cross package contractor is rejected", func(t *testing.T) {
		_, err := service.GetByID(context.Background(), contractorB.ID.String(), document.ID.String())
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
	})
}

func TestDocumentCreateRejectsInvalidStatus(t *testing.T) {
	pkgA := newTestPackage("Package A")
	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)

	service := &documentService{
		documentRepository: newFakeDocumentRepository(),
		packageRepository:  newFakePackageRepository(pkgA),
		userRepository:     newFakeUserRepository(contractorA),
	}

	baseReq := dto.CreateDocumentRequest{
		UserID:                   contractorA.ID.String(),
		PackageID:                pkgA.ID.String(),
		DocumentSerialNumber:     "SN-1",
		CompanyDocumentNumber:    "CDN-1",
		ContractorDocumentNumber: "CTD-1",
		DocumentTitle:            "Title",
		DocumentType:             "Type",
		DocumentCategory:         "Category",
	}

	t.Run("invalid status is rejected", func(t *testing.T) {
		req := baseReq
		req.Status = "BOGUS_STATUS"
		_, err := service.Create(context.Background(), req)
		assertBadRequest(t, err)
	})

	t.Run("valid status is accepted", func(t *testing.T) {
		req := baseReq
		req.Status = string(entity.StatusDocumentIFR)
		_, err := service.Create(context.Background(), req)
		if err != nil {
			t.Fatalf("expected create to succeed, got error: %v", err)
		}
	})
}

func TestDocumentUpdateRejectsInvalidStatus(t *testing.T) {
	pkgA := newTestPackage("Package A")
	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)

	document := entity.Document{
		ID:        uuid.New(),
		PackageID: pkgA.ID,
		Package:   &pkgA,
		Status:    entity.StatusDocumentIFR,
	}

	service := &documentService{
		documentRepository: newFakeDocumentRepository(document),
		packageRepository:  newFakePackageRepository(pkgA),
		userRepository:     newFakeUserRepository(contractorA),
	}

	baseReq := dto.UpdateDocumentRequest{
		ID:                       document.ID.String(),
		UserID:                   contractorA.ID.String(),
		DocumentSerialNumber:     "SN-1",
		CompanyDocumentNumber:    "CDN-1",
		ContractorDocumentNumber: "CTD-1",
		DocumentTitle:            "Title",
		DocumentType:             "Type",
		DocumentCategory:         "Category",
	}

	t.Run("invalid status is rejected", func(t *testing.T) {
		req := baseReq
		req.Status = "BOGUS_STATUS"
		_, err := service.Update(context.Background(), req)
		assertBadRequest(t, err)
	})

	t.Run("valid status is accepted", func(t *testing.T) {
		req := baseReq
		req.Status = string(entity.StatusDocumentIFU)
		_, err := service.Update(context.Background(), req)
		if err != nil {
			t.Fatalf("expected update to succeed, got error: %v", err)
		}
	})
}
