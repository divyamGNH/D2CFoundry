package storage

import "time"

// ClientModel represents the clients table in PostgreSQL
type ClientModel struct {
	ClientID  string    `gorm:"primaryKey;type:varchar(255)"`
	UserID    string    `gorm:"type:varchar(255);index"`
	RoomID    string    `gorm:"type:varchar(255);index"`
	Name      string    `gorm:"type:varchar(255)"`
	AvatarURL string    `gorm:"type:text"`
	JoinedAt  time.Time `gorm:"autoCreateTime"`
	IsAlive   bool      `gorm:"default:true"`
}

// TableName specifies the table name for ClientModel
func (ClientModel) TableName() string {
	return "clients"
}
