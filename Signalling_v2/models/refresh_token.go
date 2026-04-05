package models

import "time"


type RefreshToken struct {
	ID            string     `gorm:"type:uuid;default:gen_random_uuid();primaryKey" json:"id"`
	UserID        string     `gorm:"type:uuid;not null;index" json:"userId"`
	TokenHash     string     `gorm:"type:text;not null;uniqueIndex" json:"-"`
	DeviceInfo    *string    `gorm:"type:text" json:"deviceInfo,omitempty"`
	IPAddress     *string    `gorm:"column:ip_address;type:text" json:"ipAddress,omitempty"`
	ExpiresAt     time.Time  `gorm:"not null" json:"expiresAt"`
	Revoked       bool       `gorm:"not null;default:false" json:"revoked"`
	RevokedAt     *time.Time `json:"revokedAt,omitempty"`
	RevokedReason *string    `gorm:"type:text" json:"revokedReason,omitempty"`
	LastUsedAt    *time.Time `json:"lastUsedAt,omitempty"`
	CreatedAt     time.Time  `gorm:"not null;default:CURRENT_TIMESTAMP" json:"createdAt"`
}
