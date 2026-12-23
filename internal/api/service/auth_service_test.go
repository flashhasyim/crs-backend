package service

import (
	"context"
	"testing"
	"time"

	"github.com/CRS-Project/crs-backend/internal/dto"
	"github.com/CRS-Project/crs-backend/internal/entity"
	myjwt "github.com/CRS-Project/crs-backend/internal/pkg/jwt"
	"github.com/CRS-Project/crs-backend/internal/utils"
	"github.com/google/uuid"
)

const authServiceTestSecret = "auth-service-test-secret-key-1234567890"

func newTestAuthUser(t *testing.T, password string) entity.User {
	t.Helper()

	hash, err := utils.HashPassword(password)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	return entity.User{
		ID:               uuid.New(),
		Name:             "Test User",
		Email:            "user@example.com",
		Password:         hash,
		IsVerified:       true,
		Role:             entity.RoleReviewer,
		UserDisciplineID: uuid.New(),
	}
}

func TestLoginIssuesAccessTokenWithAccessPurpose(t *testing.T) {
	t.Setenv("JWT_SECRET", authServiceTestSecret)
	t.Setenv("JWT_AUDIENCE", "crs-backend-test")

	user := newTestAuthUser(t, "OldPass123!")
	repo := newFakeUserRepository(user)
	service := &authService{userRepository: repo}

	result, err := service.Login(context.Background(), dto.LoginRequest{
		Email:    user.Email,
		Password: "OldPass123!",
	})
	if err != nil {
		t.Fatalf("expected login to succeed: %v", err)
	}

	payload, err := myjwt.ParseAccessToken(result.Token)
	if err != nil {
		t.Fatalf("expected access token to be accepted by access parser: %v", err)
	}
	if payload["purpose"] != myjwt.TokenPurposeAccess {
		t.Fatalf("expected access purpose, got %q", payload["purpose"])
	}
	if payload["role"] != string(user.Role) {
		t.Fatalf("expected role %q, got %q", user.Role, payload["role"])
	}

	if _, err := myjwt.ParsePasswordResetToken(result.Token); err == nil {
		t.Fatal("expected access token to be rejected by reset token parser")
	}
}

func TestChangeCurrentPasswordRequiresCorrectOldPassword(t *testing.T) {
	user := newTestAuthUser(t, "OldPass123!")
	repo := newFakeUserRepository(user)
	service := &authService{userRepository: repo}

	wrongErr := service.ChangeCurrentPassword(context.Background(), user.ID.String(), dto.ChangeCurrentPasswordRequest{
		OldPassword: "WrongPass123!",
		NewPassword: "NewPass123!",
	})
	if wrongErr == nil {
		t.Fatal("expected wrong old password to be rejected")
	}
	if repo.updateCount != 0 {
		t.Fatalf("expected no update on wrong old password, got %d", repo.updateCount)
	}

	validErr := service.ChangeCurrentPassword(context.Background(), user.ID.String(), dto.ChangeCurrentPasswordRequest{
		OldPassword: "OldPass123!",
		NewPassword: "NewPass123!",
	})
	if validErr != nil {
		t.Fatalf("expected correct old password to be accepted: %v", validErr)
	}
	if repo.updateCount != 1 {
		t.Fatalf("expected one update, got %d", repo.updateCount)
	}

	updated := repo.byID[user.ID.String()]
	matchedNew, err := utils.CheckPassword(updated.Password, []byte("NewPass123!"))
	if err != nil || !matchedNew {
		t.Fatalf("expected new password to verify, matched=%v err=%v", matchedNew, err)
	}
	matchedOld, _ := utils.CheckPassword(updated.Password, []byte("OldPass123!"))
	if matchedOld {
		t.Fatal("expected old password to no longer verify")
	}
}

func TestChangePasswordResetFlowUpdatesPassword(t *testing.T) {
	user := newTestAuthUser(t, "OldPass123!")
	repo := newFakeUserRepository(user)
	service := &authService{userRepository: repo}

	if err := service.ChangePassword(context.Background(), dto.ChangePasswordRequest{
		UserID:      user.ID.String(),
		Email:       user.Email,
		NewPassword: "ResetPass123!",
	}); err != nil {
		t.Fatalf("expected reset password flow to succeed: %v", err)
	}
	if repo.updateCount != 1 {
		t.Fatalf("expected one update, got %d", repo.updateCount)
	}

	updated := repo.byID[user.ID.String()]
	matchedNew, err := utils.CheckPassword(updated.Password, []byte("ResetPass123!"))
	if err != nil || !matchedNew {
		t.Fatalf("expected reset password to verify, matched=%v err=%v", matchedNew, err)
	}
}

// TestChangePasswordResetFlowRejectsEmailUserIDMismatch covers L-02: the
// reset token's user_id must resolve to the same account as its email claim,
// so a stale token cannot reset a different account that later reused the
// same email address (e.g. after the original account was soft-deleted).
func TestChangePasswordResetFlowRejectsEmailUserIDMismatch(t *testing.T) {
	originalUser := newTestAuthUser(t, "OldPass123!")

	newUser := newTestAuthUser(t, "OtherPass123!")
	newUser.ID = uuid.New()
	newUser.Email = originalUser.Email // same email reused by a different account

	repo := newFakeUserRepository(newUser)
	service := &authService{userRepository: repo}

	err := service.ChangePassword(context.Background(), dto.ChangePasswordRequest{
		UserID:      originalUser.ID.String(), // stale token still references the old account id
		Email:       originalUser.Email,
		NewPassword: "ResetPass123!",
	})
	if err == nil {
		t.Fatal("expected stale token with mismatched user_id to be rejected")
	}
	if repo.updateCount != 0 {
		t.Fatalf("expected no password update, got %d", repo.updateCount)
	}

	stillNew := repo.byID[newUser.ID.String()]
	matchedOther, matchErr := utils.CheckPassword(stillNew.Password, []byte("OtherPass123!"))
	if matchErr != nil || !matchedOther {
		t.Fatalf("expected other account's password to be untouched, matched=%v err=%v", matchedOther, matchErr)
	}
}

func TestChangePasswordResetFlowRejectsUnknownUserID(t *testing.T) {
	user := newTestAuthUser(t, "OldPass123!")
	repo := newFakeUserRepository(user)
	service := &authService{userRepository: repo}

	err := service.ChangePassword(context.Background(), dto.ChangePasswordRequest{
		UserID:      uuid.New().String(),
		Email:       user.Email,
		NewPassword: "ResetPass123!",
	})
	if err == nil {
		t.Fatal("expected unknown user_id to be rejected")
	}
	if repo.updateCount != 0 {
		t.Fatalf("expected no password update, got %d", repo.updateCount)
	}
}

func TestResetTokenTTLIsFifteenMinutes(t *testing.T) {
	if myjwt.PasswordResetTokenTTL != 15*time.Minute {
		t.Fatalf("expected reset token TTL 15m, got %v", myjwt.PasswordResetTokenTTL)
	}
}
