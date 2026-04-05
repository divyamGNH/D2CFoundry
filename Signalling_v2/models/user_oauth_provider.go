package models

import "time"

// UserOAuthProvider links a user account to social login providers.
type UserOAuthProvider struct {
	ID             string     `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID         string     `gorm:"type:uuid;not null;index" json:"userId"`
	Provider       string     `gorm:"type:text;not null;uniqueIndex:idx_provider_provider_user,priority:1" json:"provider"`
	ProviderUserID string     `gorm:"type:text;not null;uniqueIndex:idx_provider_provider_user,priority:2" json:"providerUserId"`
	Email          *string    `gorm:"column:provider_email;type:text" json:"email,omitempty"`
	AvatarURL      *string    `gorm:"column:provider_avatar_url;type:text" json:"avatarUrl,omitempty"`
	AccessToken    *string    `gorm:"column:access_token;type:text" json:"-"`
	RefreshToken   *string    `gorm:"column:refresh_token;type:text" json:"-"`
	TokenExpiresAt *time.Time `gorm:"column:token_expires_at" json:"tokenExpiresAt,omitempty"`
	CreatedAt      time.Time  `gorm:"not null;default:CURRENT_TIMESTAMP" json:"createdAt"`
	UpdatedAt      time.Time  `gorm:"not null;default:CURRENT_TIMESTAMP" json:"updatedAt"`
}
