package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/CRS-Project/crs-backend/internal/api/repository"
	"github.com/CRS-Project/crs-backend/internal/dto"
	mailer "github.com/CRS-Project/crs-backend/internal/pkg/email"
	myerror "github.com/CRS-Project/crs-backend/internal/pkg/error"
	"github.com/CRS-Project/crs-backend/internal/pkg/google/oauth"
	myjwt "github.com/CRS-Project/crs-backend/internal/pkg/jwt"
	mylog "github.com/CRS-Project/crs-backend/internal/pkg/logger"
	"github.com/CRS-Project/crs-backend/internal/utils"

	"net/http"
	"os"
	"time"

	"gorm.io/gorm"
)

type (
	AuthService interface {
		Login(ctx context.Context, req dto.LoginRequest) (dto.LoginResponse, error)
		ForgetPassword(ctx context.Context, req dto.ForgetPasswordRequest) error
		ChangePassword(ctx context.Context, req dto.ChangePasswordRequest) error
		ChangeCurrentPassword(ctx context.Context, userId string, req dto.ChangeCurrentPasswordRequest) error
		GetMe(ctx context.Context, userId string) (dto.GetMe, error)
	}

	authService struct {
		userRepository repository.UserRepository
		mailService    mailer.Mailer
		oauthService   oauth.Oauth
		db             *gorm.DB
	}
)

func NewAuth(userRepository repository.UserRepository,
	mailService mailer.Mailer,
	oauthService oauth.Oauth,
	db *gorm.DB) AuthService {
	return &authService{
		userRepository: userRepository,
		mailService:    mailService,
		oauthService:   oauthService,
		db:             db,
	}
}

func (s *authService) Login(ctx context.Context, req dto.LoginRequest) (dto.LoginResponse, error) {
	user, err := s.userRepository.GetByEmail(ctx, nil, req.Email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return dto.LoginResponse{}, myerror.New("email or password invalid", http.StatusBadRequest)
		}
		return dto.LoginResponse{}, err
	}

	if !user.IsVerified {
		return dto.LoginResponse{}, myerror.New("user is not verify", http.StatusUnauthorized)
	}

	checkPassword, err := utils.CheckPassword(user.Password, []byte(req.Password))
	if !checkPassword || err != nil {
		return dto.LoginResponse{}, myerror.New("email or password invalid", http.StatusBadRequest)
	}

	token, err := myjwt.GenerateAccessToken(map[string]string{
		"user_id": user.ID.String(),
		"email":   user.Email,
		"role":    string(user.Role),
	}, 24*time.Hour)
	if err != nil {
		return dto.LoginResponse{}, err
	}

	return dto.LoginResponse{
		Token: token,
		Role:  string(user.Role),
	}, nil
}

// ForgetPassword always returns nil for an unknown or unverified email, so
// the response the caller sees cannot be used to enumerate which emails are
// registered or verified. The real reason (if any) is only logged
// server-side.
func (s *authService) ForgetPassword(ctx context.Context, req dto.ForgetPasswordRequest) error {
	user, err := s.userRepository.GetByEmail(ctx, nil, req.Email)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		return err
	}

	if !user.IsVerified {
		mylog.Errorln("forget password requested for an unverified user:", user.Email)
		return nil
	}

	token, err := myjwt.GeneratePasswordResetToken(user.ID.String(), user.Email, myjwt.PasswordResetTokenTTL)
	if err != nil {
		return err
	}

	// generate token
	token = fmt.Sprintf("%s/reset-password/%s", os.Getenv("APP_URL"), token)
	if err := s.mailService.MakeMail("./internal/pkg/email/template/forget_password_email.html", map[string]any{
		"Fullname": user.Name,
		"Link":     token,
	}).Send(user.Email, "Forget Password").Error; err != nil {
		return err
	}

	return nil
}

func (s *authService) ChangePassword(ctx context.Context, req dto.ChangePasswordRequest) error {
	user, err := s.userRepository.GetById(ctx, nil, req.UserID)
	if err != nil {
		return err
	}

	// Defense in depth: a reset token's user_id is the source of truth so a
	// deleted/recreated account cannot reuse a stale token via its old email,
	// and a token issued before an email change is rejected.
	if user.Email != req.Email {
		return myerror.New("token invalid", http.StatusUnauthorized)
	}

	// Single-use: reject replay of the exact token that was last consumed
	// (robust at sub-second resolution), and reject any token issued strictly
	// before the last credential change (defends tokens minted before an
	// email/password change).
	if req.TokenJTI != "" && req.TokenJTI == user.LastResetPasswordJTI {
		return myerror.New("token invalid", http.StatusUnauthorized)
	}
	if user.PasswordChangedAt != nil && req.TokenIssuedAt < user.PasswordChangedAt.Unix() {
		return myerror.New("token invalid", http.StatusUnauthorized)
	}

	hashedPassword, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}

	now := time.Now()
	user.Password = hashedPassword
	user.PasswordChangedAt = &now
	user.LastResetPasswordJTI = req.TokenJTI

	_, err = s.userRepository.Update(ctx, nil, user)
	if err != nil {
		return err
	}

	return nil
}

func (s *authService) ChangeCurrentPassword(ctx context.Context, userId string, req dto.ChangeCurrentPasswordRequest) error {
	user, err := s.userRepository.GetById(ctx, nil, userId)
	if err != nil {
		return err
	}

	validPassword, err := utils.CheckPassword(user.Password, []byte(req.OldPassword))
	if err != nil || !validPassword {
		return myerror.New("old password invalid", http.StatusBadRequest)
	}

	hashedPassword, err := utils.HashPassword(req.NewPassword)
	if err != nil {
		return err
	}

	now := time.Now()
	user.Password = hashedPassword
	user.PasswordChangedAt = &now

	_, err = s.userRepository.Update(ctx, nil, user)
	if err != nil {
		return err
	}

	return nil
}

func (s *authService) GetMe(ctx context.Context, userId string) (dto.GetMe, error) {
	user, err := s.userRepository.GetById(ctx, nil, userId, "UserDiscipline", "Package")
	if err != nil {
		return dto.GetMe{}, err
	}

	var packageAccess *dto.PackageInfo
	if user.Package != nil {
		packageAccess = &dto.PackageInfo{
			ID:          user.PackageID.String(),
			Name:        user.Package.Name,
			Description: user.Package.Description,
		}
	}

	return dto.GetMe{
		PersonalInfo: dto.PersonalInfo{
			ID:           userId,
			Name:         user.Name,
			Email:        user.Email,
			Institution:  user.Institution,
			PhotoProfile: user.PhotoProfile,
			Initial:      user.Initial,
			Role:         string(user.Role),
		},
		UserDisciplineInfo: dto.UserDisciplineInfo{
			ID:               user.UserDisciplineID.String(),
			Discipline:       user.UserDiscipline.Name,
			Initial:          user.UserDiscipline.Initial,
			DisciplineNumber: user.DisciplineNumber,
		},
		PackageAccess: packageAccess,
	}, nil
}
