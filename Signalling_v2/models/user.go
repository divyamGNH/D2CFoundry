package models

import "time"

// User is the core identity record for every account in the system.
type User struct {
	ID            string     `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	Email         *string    `gorm:"type:text;uniqueIndex:idx_users_email,where:email IS NOT NULL" json:"email,omitempty"`
	EmailVerified bool       `gorm:"not null;default:false" json:"emailVerified"`
	PasswordHash  *string    `gorm:"type:text" json:"-"` // nil for OAuth-only accounts
	CountryCode   *string    `gorm:"type:text;default:'US'" json:"countryCode,omitempty"`
	Phone         *string    `gorm:"type:text" json:"phone,omitempty"`
	PhoneVerified bool       `gorm:"not null;default:false" json:"phoneVerified"`
	FirstName     *string    `gorm:"type:text" json:"firstName,omitempty"`
	LastName      *string    `gorm:"type:text" json:"lastName,omitempty"`
	AvatarURL     *string    `gorm:"type:text" json:"avatarUrl,omitempty"`
	Role          string     `gorm:"type:text;not null;default:'user';index:idx_users_role" json:"role"`
	IsActive      bool       `gorm:"type:boolean;not null;default:true" json:"isActive"`
	IsBanned      bool       `gorm:"not null;default:false" json:"isBanned"`
	BannedReason  *string    `gorm:"type:text" json:"bannedReason,omitempty"`
	LastLoginAt   *time.Time `json:"lastLoginAt,omitempty"`
	CreatedAt     time.Time  `gorm:"not null;default:CURRENT_TIMESTAMP" json:"createdAt"`
	UpdatedAt     time.Time  `gorm:"not null;default:CURRENT_TIMESTAMP" json:"updatedAt"`
	DeletedAt     *time.Time `gorm:"index" json:"-"`
}
