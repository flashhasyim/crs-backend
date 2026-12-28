package entity

import (
	"time"

	"github.com/CRS-Project/crs-backend/internal/dto"
	"github.com/google/uuid"
)

type Role string

const (
	RoleSuperAdmin Role = "SUPER ADMIN"
	RoleContractor Role = "CONTRACTOR"
	RoleReviewer   Role = "REVIEWER"
)

type User struct {
	ID         uuid.UUID `json:"id" gorm:"type:uuid;primaryKey;default:uuid_generate_v4()"`
	Name       string    `json:"name" gorm:"not null"`
	Email      string    `json:"email" gorm:"not null"`
	Password   string    `json:"password" gorm:"not null"`
	IsVerified bool      `json:"is_verified" gorm:"default:false;not null"`
	Role       Role      `json:"role" gorm:"default:REVIEWER;not null"`

	// PasswordChangedAt marks the last time the credentials (password or
	// email) changed. Access/reset tokens issued before this instant are
	// rejected, so a stolen token stops working after the owner (or an admin)
	// changes the account's credentials.
	PasswordChangedAt *time.Time `json:"-" gorm:""`

	// LastResetPasswordJTI is the id of the most recently consumed password-
	// reset token. It makes a reset token single-use: replaying the same token
	// is rejected even when issuance and use fall in the same clock second,
	// where the second-granular iat comparison cannot distinguish them.
	LastResetPasswordJTI string `json:"-" gorm:""`

	Initial          string  `json:"initial" gorm:"not null"`
	Institution      string  `json:"institution" gorm:"not null"`
	PhotoProfile     *string `json:"photo_profile" gorm:""`
	DisciplineNumber int     `json:"discipline_number" gorm:"not null"`

	UserDisciplineID uuid.UUID  `json:"user_discipline_id" gorm:"not null"`
	PackageID        *uuid.UUID `json:"package_id" gorm:""` // super admin akan null (berarti punya semua akses)

	UpdatedBy uuid.UUID `json:"updated_by" gorm:"type:uuid"`
	DeletedBy uuid.UUID `json:"deleted_by" gorm:"type:uuid"`
	Timestamp

	UserDiscipline *UserDiscipline `json:"user_discipline,omitempty" gorm:"foreignKey:UserDisciplineID"`
	Package        *Package        `json:"package,omitempty" gorm:"foreignKey:PackageID"`
}

func (u *User) TableName() string {
	return "users"
}

func (u *User) ToInfo() dto.PersonalInfo {
	return dto.PersonalInfo{
		ID:           u.ID.String(),
		Name:         u.Name,
		Email:        u.Email,
		Initial:      u.Initial,
		Institution:  u.Institution,
		PhotoProfile: u.PhotoProfile,
		Role:         string(u.Role),
	}
}
