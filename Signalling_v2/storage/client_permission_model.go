package storage

// ClientPermissionModel represents the client_permissions table in PostgreSQL.
// One row per client in a room: audio, video, and screen-share permissions.
// NOTE: room_id and client_id logically reference rooms and clients, but we do
// NOT declare GORM associations here to avoid incorrect FK migrations.
type ClientPermissionModel struct {
	RoomID         string `gorm:"primaryKey;type:varchar(255)"`
	ClientID       string `gorm:"primaryKey;type:varchar(255)"`
	CanAudio       bool   `gorm:"default:true"`
	CanVideo       bool   `gorm:"default:true"`
	CanScreenShare bool   `gorm:"default:true"`
}

// TableName specifies the table name for ClientPermissionModel
func (ClientPermissionModel) TableName() string {
	return "client_permissions"
}
