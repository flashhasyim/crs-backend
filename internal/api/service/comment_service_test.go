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

func TestCommentGetByIdRejectsCrossPackageAccess(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)
	contractorB := newTestUserForPackage(entity.RoleContractor, &pkgB.ID)
	superAdmin := newTestUserForPackage(entity.RoleSuperAdmin, nil)

	document := entity.Document{ID: uuid.New()}
	disciplineListDocument := entity.DisciplineListDocument{
		ID:        uuid.New(),
		PackageID: pkgA.ID,
		Document:  &document,
	}
	commentAuthor := newTestUserForPackage(entity.RoleReviewer, &pkgA.ID)
	comment := entity.Comment{
		ID:                     uuid.New(),
		DisciplineListDocument: &disciplineListDocument,
		User:                   &commentAuthor,
	}

	userRepo := newFakeUserRepository(contractorA, contractorB, superAdmin, commentAuthor)
	commentRepo := newFakeCommentRepository(comment)

	service := &commentService{
		commentRepository: commentRepo,
		userRepository:    userRepo,
	}

	t.Run("same package user can access", func(t *testing.T) {
		_, err := service.GetById(context.Background(), contractorA.ID.String(), comment.ID.String())
		if err != nil {
			t.Fatalf("expected same-package user to access the comment, got error: %v", err)
		}
	})

	t.Run("super admin can access any package", func(t *testing.T) {
		_, err := service.GetById(context.Background(), superAdmin.ID.String(), comment.ID.String())
		if err != nil {
			t.Fatalf("expected super admin to access the comment, got error: %v", err)
		}
	})

	t.Run("cross package user is rejected", func(t *testing.T) {
		_, err := service.GetById(context.Background(), contractorB.ID.String(), comment.ID.String())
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

func TestCommentReplyRejectsCommentFromDifferentDisciplineListDocument(t *testing.T) {
	pkgA := newTestPackage("Package A")
	pkgB := newTestPackage("Package B")

	document := entity.Document{ID: uuid.New()}
	dldX := entity.DisciplineListDocument{ID: uuid.New(), PackageID: pkgA.ID, Document: &document}
	dldY := entity.DisciplineListDocument{ID: uuid.New(), PackageID: pkgB.ID}

	commentInDldX := entity.Comment{ID: uuid.New(), DisciplineListDocumentID: dldX.ID}
	commentInDldY := entity.Comment{ID: uuid.New(), DisciplineListDocumentID: dldY.ID}

	contractorA := newTestUserForPackage(entity.RoleContractor, &pkgA.ID)

	newService := func() *commentService {
		return &commentService{
			commentRepository:                newFakeCommentRepository(commentInDldX, commentInDldY),
			disciplineListDocumentRepository: newFakeDisciplineListDocumentRepository(dldX),
			userRepository:                   newFakeUserRepository(contractorA),
		}
	}

	t.Run("reply targeting a comment from another discipline list document is rejected", func(t *testing.T) {
		_, err := newService().Reply(context.Background(), dto.CommentRequest{
			UserId:                   contractorA.ID.String(),
			DisciplineListDocumentId: dldX.ID.String(),
			ReplyId:                  commentInDldY.ID.String(),
			Comment:                  "trying to close out a foreign comment",
		})
		if err == nil {
			t.Fatal("expected reply to a foreign comment to be rejected")
		}
		myErr, ok := err.(myerror.Error)
		if !ok {
			t.Fatalf("expected myerror.Error, got %T", err)
		}
		if myErr.StatusCode != http.StatusUnauthorized {
			t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, myErr.StatusCode)
		}
	})

	t.Run("reply targeting a comment from the same discipline list document is accepted", func(t *testing.T) {
		_, err := newService().Reply(context.Background(), dto.CommentRequest{
			UserId:                   contractorA.ID.String(),
			DisciplineListDocumentId: dldX.ID.String(),
			ReplyId:                  commentInDldX.ID.String(),
			Comment:                  "legitimate reply",
		})
		if err != nil {
			t.Fatalf("expected reply to succeed, got error: %v", err)
		}
	})
}

func statusPtr(s string) *string { return &s }

func TestCommentUpdateStatusRequiresReviewerOrSuperAdminRoleAndValidEnum(t *testing.T) {
	pkgA := newTestPackage("Package A")

	document := entity.Document{ID: uuid.New()}
	dld := entity.DisciplineListDocument{ID: uuid.New(), PackageID: pkgA.ID, Document: &document}

	reviewerOwner := newTestUserForPackage(entity.RoleReviewer, &pkgA.ID)
	superAdmin := newTestUserForPackage(entity.RoleSuperAdmin, nil)
	// Data inconsistency edge case: a non-reviewer/non-admin role somehow has no PackageID.
	// The explicit role check must still reject it, instead of relying on PackageID == nil.
	contractorWithNilPackage := entity.User{
		ID:               uuid.New(),
		Name:             "Inconsistent Contractor",
		Email:            uuid.New().String() + "@example.com",
		Role:             entity.RoleContractor,
		UserDisciplineID: uuid.New(),
		PackageID:        nil,
	}

	parentOwnedByReviewer := entity.Comment{ID: uuid.New(), DisciplineListDocumentID: dld.ID, UserID: reviewerOwner.ID}
	parentOwnedBySomeoneElse := entity.Comment{ID: uuid.New(), DisciplineListDocumentID: dld.ID, UserID: uuid.New()}

	newService := func() *commentService {
		return &commentService{
			commentRepository:                newFakeCommentRepository(parentOwnedByReviewer, parentOwnedBySomeoneElse),
			disciplineListDocumentRepository: newFakeDisciplineListDocumentRepository(dld),
			userRepository:                   newFakeUserRepository(reviewerOwner, superAdmin, contractorWithNilPackage),
		}
	}

	t.Run("reviewer can set a valid status on their own comment", func(t *testing.T) {
		err := newService().Update(context.Background(), dto.UpdateCommentRequest{
			ID:                       parentOwnedByReviewer.ID.String(),
			UserId:                   reviewerOwner.ID.String(),
			DisciplineListDocumentId: dld.ID.String(),
			Comment:                  "updated",
			Status:                   statusPtr("ACCEPTED"),
		})
		if err != nil {
			t.Fatalf("expected update to succeed, got error: %v", err)
		}
	})

	t.Run("invalid status value is rejected", func(t *testing.T) {
		err := newService().Update(context.Background(), dto.UpdateCommentRequest{
			ID:                       parentOwnedByReviewer.ID.String(),
			UserId:                   reviewerOwner.ID.String(),
			DisciplineListDocumentId: dld.ID.String(),
			Comment:                  "updated",
			Status:                   statusPtr("BOGUS_STATUS"),
		})
		assertBadRequest(t, err)
	})

	t.Run("super admin can set status on a comment they do not own", func(t *testing.T) {
		err := newService().Update(context.Background(), dto.UpdateCommentRequest{
			ID:                       parentOwnedBySomeoneElse.ID.String(),
			UserId:                   superAdmin.ID.String(),
			DisciplineListDocumentId: dld.ID.String(),
			Comment:                  "updated by admin",
			Status:                   statusPtr("REJECT"),
		})
		if err != nil {
			t.Fatalf("expected super admin update to succeed, got error: %v", err)
		}
	})

	t.Run("a role without PackageID that is not reviewer or super admin is rejected", func(t *testing.T) {
		err := newService().Update(context.Background(), dto.UpdateCommentRequest{
			ID:                       parentOwnedBySomeoneElse.ID.String(),
			UserId:                   contractorWithNilPackage.ID.String(),
			DisciplineListDocumentId: dld.ID.String(),
			Comment:                  "trying to set status without being a reviewer or admin",
			Status:                   statusPtr("ACCEPTED"),
		})
		assertUnauthorized(t, err)
	})
}
