package service

import (
	"context"
	"testing"

	"github.com/CRS-Project/crs-backend/internal/dto"
	"github.com/CRS-Project/crs-backend/internal/entity"
	"github.com/CRS-Project/crs-backend/internal/utils"
	"github.com/google/uuid"
)

func stringPointer(value string) *string {
	return &value
}

func newUserServiceForUpdateTest(users ...entity.User) (*userService, *fakeUserRepository) {
	repo := newFakeUserRepository(users...)
	return &userService{
		userRepository:           repo,
		userDisciplineRepository: &fakeUserDisciplineRepository{},
	}, repo
}

func updateUserRequest(target entity.User, newPassword *string, oldPassword *string) dto.UpdateUserRequest {
	return dto.UpdateUserRequest{
		ID:               target.ID.String(),
		Name:             target.Name,
		Email:            target.Email,
		Password:         newPassword,
		OldPassword:      oldPassword,
		Initial:          target.Initial,
		Institution:      target.Institution,
		DisciplineNumber: target.DisciplineNumber,
	}
}

func assertPasswordUpdated(t *testing.T, repo *fakeUserRepository, userID uuid.UUID, expectedOld, expectedNew string) {
	t.Helper()

	updated := repo.byID[userID.String()]
	matchedNew, err := utils.CheckPassword(updated.Password, []byte(expectedNew))
	if err != nil || !matchedNew {
		t.Fatalf("expected new password to verify, matched=%v err=%v", matchedNew, err)
	}
	matchedOld, _ := utils.CheckPassword(updated.Password, []byte(expectedOld))
	if matchedOld {
		t.Fatal("expected old password to no longer verify")
	}
}

func TestRegularUserPasswordUpdateRequiresOldPassword(t *testing.T) {
	user := entity.User{
		ID:               uuid.New(),
		Name:             "Regular User",
		Email:            "regular@example.com",
		Password:         mustHashPassword(t, "OldPass123!"),
		Role:             entity.RoleContractor,
		Initial:          "RU",
		Institution:      "Institution",
		DisciplineNumber: 1,
		UserDisciplineID: uuid.New(),
	}
	service, repo := newUserServiceForUpdateTest(user)

	if _, err := service.Update(context.Background(), user.ID.String(), updateUserRequest(user, stringPointer("NewPass123!"), nil)); err == nil {
		t.Fatal("expected self password update without old_password to be rejected")
	}
	if repo.updateCount != 0 {
		t.Fatalf("expected no update when old_password missing, got %d", repo.updateCount)
	}

	if _, err := service.Update(context.Background(), user.ID.String(), updateUserRequest(user, stringPointer("NewPass123!"), stringPointer("WrongPass123!"))); err == nil {
		t.Fatal("expected self password update with wrong old_password to be rejected")
	}
	if repo.updateCount != 0 {
		t.Fatalf("expected no update when old_password wrong, got %d", repo.updateCount)
	}

	if _, err := service.Update(context.Background(), user.ID.String(), updateUserRequest(user, stringPointer("NewPass123!"), stringPointer("OldPass123!"))); err != nil {
		t.Fatalf("expected self password update with correct old_password to succeed: %v", err)
	}
	if repo.updateCount != 1 {
		t.Fatalf("expected one update, got %d", repo.updateCount)
	}
	assertPasswordUpdated(t, repo, user.ID, "OldPass123!", "NewPass123!")
}

func TestSuperAdminPasswordUpdateRules(t *testing.T) {
	admin := entity.User{
		ID:               uuid.New(),
		Name:             "Super Admin",
		Email:            "admin@example.com",
		Password:         mustHashPassword(t, "AdminOld123!"),
		Role:             entity.RoleSuperAdmin,
		Initial:          "SA",
		Institution:      "Institution",
		DisciplineNumber: 1,
		UserDisciplineID: uuid.New(),
	}
	target := entity.User{
		ID:               uuid.New(),
		Name:             "Target User",
		Email:            "target@example.com",
		Password:         mustHashPassword(t, "TargetOld123!"),
		Role:             entity.RoleReviewer,
		Initial:          "TU",
		Institution:      "Institution",
		DisciplineNumber: 1,
		UserDisciplineID: uuid.New(),
	}

	t.Run("self requires old password", func(t *testing.T) {
		service, repo := newUserServiceForUpdateTest(admin, target)

		if _, err := service.Update(context.Background(), admin.ID.String(), updateUserRequest(admin, stringPointer("AdminNew123!"), nil)); err == nil {
			t.Fatal("expected super admin self password update without old_password to be rejected")
		}
		if repo.updateCount != 0 {
			t.Fatalf("expected no update when old_password missing, got %d", repo.updateCount)
		}

		if _, err := service.Update(context.Background(), admin.ID.String(), updateUserRequest(admin, stringPointer("AdminNew123!"), stringPointer("AdminOld123!"))); err != nil {
			t.Fatalf("expected super admin self update with correct old_password to succeed: %v", err)
		}
		if repo.updateCount != 1 {
			t.Fatalf("expected one update, got %d", repo.updateCount)
		}
		assertPasswordUpdated(t, repo, admin.ID, "AdminOld123!", "AdminNew123!")
	})

	t.Run("other user does not require old password", func(t *testing.T) {
		service, repo := newUserServiceForUpdateTest(admin, target)

		if _, err := service.Update(context.Background(), admin.ID.String(), updateUserRequest(target, stringPointer("TargetNew123!"), nil)); err != nil {
			t.Fatalf("expected super admin to update other user's password without old_password: %v", err)
		}
		if repo.updateCount != 1 {
			t.Fatalf("expected one update, got %d", repo.updateCount)
		}
		assertPasswordUpdated(t, repo, target.ID, "TargetOld123!", "TargetNew123!")
	})
}

func mustHashPassword(t *testing.T, password string) string {
	t.Helper()

	hash, err := utils.HashPassword(password)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	return hash
}
