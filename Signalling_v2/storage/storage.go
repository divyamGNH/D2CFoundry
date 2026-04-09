package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/D2CFoundry/Signalling_v2/models"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var (
	ErrRoomNotFound    = errors.New("room not found")
	ErrClientNotFound  = errors.New("client not found")
	ErrInvalidRoomID   = errors.New("invalid room ID")
	ErrInvalidClientID = errors.New("invalid client ID")
)

// Storage defines the interface for room, client, and message storage
type Storage interface {
	// Room operations
	CreateRoom(hostID string) (*models.Room, error)
	GetRoom(roomID string) (*models.Room, error)
	UpdateRoomHostID(roomID string, hostID string) error
	DeleteRoom(roomID string) error
	GetRoomClients(roomID string) ([]models.ClientInfo, error)

	// Client operations
	CreateClient(roomID, name, userID, avatarURL string) (*models.Client, error)
	GetClient(clientID string) (*models.Client, error)
	DeleteClient(clientID string) error
	IsClientInRoom(clientID string, roomID string) (bool, error)

	// Screen share operations
	StartScreenShare(roomID, clientID string) (previousSharerID string, err error)
	StopScreenShare(roomID, clientID string) error
	GetCurrentScreenSharer(roomID string) (string, error)

	// Permission operations
	CreateDefaultPermissions(roomID, clientID string) error
	GetClientPermissions(roomID, clientID string) (*ClientPermissionModel, error)
	UpdateClientPermissions(roomID, clientID string, canAudio, canVideo, canScreenShare *bool) error
	DeleteClientPermissions(roomID, clientID string) error

	// Host transfer: get the next client (by join time) to become host
	GetNextHost(roomID, excludeClientID string) (string, error)

	// Message operations
	StoreMessage(roomID, fromClientID, toClientID string, msgType models.MessageType, payload interface{}) (*models.Message, error)
	GetUndeliveredMessages(roomID, clientID string) ([]models.Message, error)
	MarkMessagesDelivered(roomID, clientID string) error
}

// generateShortID generates a short random string for room/client IDs
func generateShortID() string {
	return uuid.New().String()[:8]
}

// PostgresStorage implements Storage using PostgreSQL with GORM
type PostgresStorage struct {
	DB *gorm.DB
}

// NewPostgresStorage creates a new PostgreSQL storage instance
func NewPostgresStorage(connectionString string) (*PostgresStorage, error) {
	log.Println("[POSTGRES] NewPostgresStorage called")
	if connectionString == "" {
		log.Println("[POSTGRES] ERROR: connection string is empty!")
		return nil, errors.New("PostgreSQL connection string is required")
	}

	log.Printf("[POSTGRES] Connection string received (length=%d, preview=%s)", len(connectionString), maskConnString(connectionString))
	// Open database connection
	log.Println("[POSTGRES] Attempting to connect to PostgreSQL...")
	db, err := gorm.Open(postgres.Open(connectionString), &gorm.Config{})
	if err != nil {
		log.Printf("[POSTGRES] ERROR connecting to database: %v", err)
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	log.Println("[POSTGRES] Successfully connected to PostgreSQL database")
	// Auto-migrate signalling tables
	log.Println("[POSTGRES] Auto-migrating signalling tables...")
	err = db.AutoMigrate(&RoomModel{}, &ClientModel{}, &MessageModel{}, &ClientPermissionModel{})
	if err != nil {
		log.Printf("[POSTGRES] ERROR migrating signalling tables: %v", err)
		return nil, fmt.Errorf("failed to migrate signalling tables: %w", err)
	}
	log.Println("[POSTGRES] Signalling tables migrated successfully")

	// Auto-migrate auth tables (User, UserOAuthProvider, RefreshToken)
	log.Println("[POSTGRES] Auto-migrating auth tables...")
	if err := MigrateAuthModels(db); err != nil {
		log.Printf("[POSTGRES] ERROR migrating auth tables: %v", err)
		return nil, fmt.Errorf("failed to migrate auth tables: %w", err)
	}
	log.Println("[POSTGRES] Auth tables migrated successfully")

	// Configure connection pool to prevent exhaustion under concurrent load.
	log.Println("[POSTGRES] Configuring connection pool...")
	sqlDB, err := db.DB()
	if err != nil {
		log.Printf("[POSTGRES] WARNING: could not configure connection pool: %v", err)
	} else {
		sqlDB.SetMaxOpenConns(25)
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetConnMaxLifetime(5 * time.Minute)
	}

	log.Println("[POSTGRES] PostgresStorage initialization complete")
	return &PostgresStorage{DB: db}, nil
}

// maskConnString masks the password in a PostgreSQL connection string for safe logging
func maskConnString(connStr string) string {
	if idx := strings.Index(connStr, ":postgres"); idx != -1 {
		return connStr[:20] + "***...***"
	}
	if len(connStr) > 30 {
		return connStr[:30] + "..."
	}
	return connStr
}

// CreateRoom creates a new room
func (s *PostgresStorage) CreateRoom(hostID string) (*models.Room, error) {
	roomID := generateShortID()
	roomModel := RoomModel{
		RoomID:    roomID,
		HostID:    hostID,
		CreatedAt: time.Now(),
		Status:    "active",
	}

	if err := s.DB.Create(&roomModel).Error; err != nil {
		return nil, err
	}

	return &models.Room{
		RoomID:              roomModel.RoomID,
		HostID:              roomModel.HostID,
		CreatedAt:           roomModel.CreatedAt,
		Status:              roomModel.Status,
		CurrentScreenSharer: roomModel.CurrentScreenSharer,
	}, nil
}

// GetRoom retrieves a room by ID
func (s *PostgresStorage) GetRoom(roomID string) (*models.Room, error) {
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}

	return &models.Room{
		RoomID:              roomModel.RoomID,
		HostID:              roomModel.HostID,
		CreatedAt:           roomModel.CreatedAt,
		Status:              roomModel.Status,
		CurrentScreenSharer: roomModel.CurrentScreenSharer,
	}, nil
}

// UpdateRoomHostID updates the host ID of a room
func (s *PostgresStorage) UpdateRoomHostID(roomID string, hostID string) error {
	// Verify room exists
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRoomNotFound
		}
		return err
	}

	// Update host ID
	result := s.DB.Model(&RoomModel{}).
		Where("room_id = ?", roomID).
		Update("host_id", hostID)

	if result.Error != nil {
		return result.Error
	}

	return nil
}

// DeleteRoom removes a room and all its associated data
func (s *PostgresStorage) DeleteRoom(roomID string) error {
	// Use transaction to ensure atomicity
	return s.DB.Transaction(func(tx *gorm.DB) error {
		// Delete all messages in the room
		if err := tx.Where("room_id = ?", roomID).Delete(&MessageModel{}).Error; err != nil {
			return err
		}

		// Delete all clients in the room
		if err := tx.Where("room_id = ?", roomID).Delete(&ClientModel{}).Error; err != nil {
			return err
		}

		// Delete the room
		if err := tx.Where("room_id = ?", roomID).Delete(&RoomModel{}).Error; err != nil {
			return err
		}

		return nil
	})
}

// GetRoomClients returns a list of client information in a room
func (s *PostgresStorage) GetRoomClients(roomID string) ([]models.ClientInfo, error) {
	// Verify room exists
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}

	var clientModels []ClientModel
	if err := s.DB.Where("room_id = ? AND is_alive = ?", roomID, true).Find(&clientModels).Error; err != nil {
		return nil, err
	}

	clientInfos := make([]models.ClientInfo, len(clientModels))
	for i, client := range clientModels {
		clientInfos[i] = models.ClientInfo{
			ClientID:  client.ClientID,
			Name:      client.Name,
			AvatarURL: client.AvatarURL,
		}
	}

	return clientInfos, nil
}

// CreateClient creates a new client in a room
func (s *PostgresStorage) CreateClient(roomID, name, userID, avatarURL string) (*models.Client, error) {
	// Verify room exists
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}

	clientID := generateShortID()
	clientModel := ClientModel{
		ClientID:  clientID,
		UserID:    userID,
		RoomID:    roomID,
		Name:      name,
		AvatarURL: avatarURL,
		JoinedAt:  time.Now(),
		IsAlive:   true,
	}

	if err := s.DB.Create(&clientModel).Error; err != nil {
		return nil, err
	}

	return &models.Client{
		ClientID:  clientModel.ClientID,
		UserID:    clientModel.UserID,
		RoomID:    clientModel.RoomID,
		Name:      clientModel.Name,
		AvatarURL: clientModel.AvatarURL,
		JoinedAt:  clientModel.JoinedAt,
		IsAlive:   clientModel.IsAlive,
	}, nil
}

// GetClient retrieves a client by ID
func (s *PostgresStorage) GetClient(clientID string) (*models.Client, error) {
	var clientModel ClientModel
	if err := s.DB.Where("client_id = ?", clientID).First(&clientModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClientNotFound
		}
		return nil, err
	}

	return &models.Client{
		ClientID:  clientModel.ClientID,
		UserID:    clientModel.UserID,
		RoomID:    clientModel.RoomID,
		Name:      clientModel.Name,
		AvatarURL: clientModel.AvatarURL,
		JoinedAt:  clientModel.JoinedAt,
		IsAlive:   clientModel.IsAlive,
	}, nil
}

// DeleteClient removes a client
func (s *PostgresStorage) DeleteClient(clientID string) error {
	result := s.DB.Where("client_id = ?", clientID).Delete(&ClientModel{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrClientNotFound
	}
	return nil
}

// IsClientInRoom checks if a client belongs to a room
func (s *PostgresStorage) IsClientInRoom(clientID string, roomID string) (bool, error) {
	var clientModel ClientModel
	if err := s.DB.Where("client_id = ? AND room_id = ?", clientID, roomID).First(&clientModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, ErrClientNotFound
		}
		return false, err
	}
	return true, nil
}

// StoreMessage stores a signaling message
func (s *PostgresStorage) StoreMessage(roomID, fromClientID, toClientID string, msgType models.MessageType, payload interface{}) (*models.Message, error) {
	// Verify room exists
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}

	// Serialize payload to JSON
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal payload: %w", err)
	}

	messageID := uuid.New().String()
	messageModel := MessageModel{
		MessageID:    messageID,
		RoomID:       roomID,
		FromClientID: fromClientID,
		ToClientID:   toClientID,
		Type:         string(msgType),
		Payload:      json.RawMessage(payloadJSON),
		Timestamp:    time.Now(),
		Delivered:    false,
	}

	if err := s.DB.Create(&messageModel).Error; err != nil {
		return nil, err
	}

	// Deserialize payload back for response
	var payloadValue interface{}
	if err := json.Unmarshal(payloadJSON, &payloadValue); err != nil {
		payloadValue = string(payloadJSON)
	}

	return &models.Message{
		MessageID:    messageModel.MessageID,
		RoomID:       messageModel.RoomID,
		FromClientID: messageModel.FromClientID,
		ToClientID:   messageModel.ToClientID,
		Type:         models.MessageType(messageModel.Type),
		Payload:      payloadValue,
		Timestamp:    messageModel.Timestamp,
		Delivered:    messageModel.Delivered,
	}, nil
}

// GetUndeliveredMessages retrieves all undelivered messages for a client
func (s *PostgresStorage) GetUndeliveredMessages(roomID, clientID string) ([]models.Message, error) {
	// Verify room exists
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRoomNotFound
		}
		return nil, err
	}

	var messageModels []MessageModel
	if err := s.DB.Where("room_id = ? AND to_client_id = ? AND delivered = ?", roomID, clientID, false).
		Order("timestamp ASC").
		Find(&messageModels).Error; err != nil {
		return nil, err
	}

	messages := make([]models.Message, len(messageModels))
	for i, msgModel := range messageModels {
		// Deserialize payload
		var payloadValue interface{}
		if err := json.Unmarshal(msgModel.Payload, &payloadValue); err != nil {
			payloadValue = string(msgModel.Payload)
		}

		messages[i] = models.Message{
			MessageID:    msgModel.MessageID,
			RoomID:       msgModel.RoomID,
			FromClientID: msgModel.FromClientID,
			ToClientID:   msgModel.ToClientID,
			Type:         models.MessageType(msgModel.Type),
			Payload:      payloadValue,
			Timestamp:    msgModel.Timestamp,
			Delivered:    msgModel.Delivered,
		}
	}

	return messages, nil
}

// MarkMessagesDelivered marks all undelivered messages for a client as delivered
func (s *PostgresStorage) MarkMessagesDelivered(roomID, clientID string) error {
	// Verify room exists
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRoomNotFound
		}
		return err
	}

	result := s.DB.Model(&MessageModel{}).
		Where("room_id = ? AND to_client_id = ? AND delivered = ?", roomID, clientID, false).
		Update("delivered", true)

	return result.Error
}

// StartScreenShare tries to set clientID as the current screen sharer for the room.
// Returns the previous sharer's clientID (empty if none) and an error if any.
func (s *PostgresStorage) StartScreenShare(roomID, clientID string) (string, error) {
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrRoomNotFound
		}
		return "", err
	}

	previousSharer := roomModel.CurrentScreenSharer

	if err := s.DB.Model(&RoomModel{}).
		Where("room_id = ?", roomID).
		Update("current_screen_sharer", clientID).Error; err != nil {
		return "", err
	}

	return previousSharer, nil
}

// StopScreenShare clears the current screen sharer for the room if it matches clientID.
func (s *PostgresStorage) StopScreenShare(roomID, clientID string) error {
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrRoomNotFound
		}
		return err
	}

	// Only clear if the requester is the current sharer
	if roomModel.CurrentScreenSharer != clientID {
		return nil
	}

	return s.DB.Model(&RoomModel{}).
		Where("room_id = ?", roomID).
		Update("current_screen_sharer", "").Error
}

// GetCurrentScreenSharer returns the clientID of the current screen sharer (empty if none).
func (s *PostgresStorage) GetCurrentScreenSharer(roomID string) (string, error) {
	var roomModel RoomModel
	if err := s.DB.Where("room_id = ?", roomID).First(&roomModel).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", ErrRoomNotFound
		}
		return "", err
	}
	return roomModel.CurrentScreenSharer, nil
}

// CreateDefaultPermissions creates default (all-true) permissions for a client in a room.
func (s *PostgresStorage) CreateDefaultPermissions(roomID, clientID string) error {
	perm := ClientPermissionModel{
		RoomID:         roomID,
		ClientID:       clientID,
		CanAudio:       true,
		CanVideo:       true,
		CanScreenShare: true,
	}
	return s.DB.Create(&perm).Error
}

// GetClientPermissions retrieves the permissions for a client in a room.
func (s *PostgresStorage) GetClientPermissions(roomID, clientID string) (*ClientPermissionModel, error) {
	var perm ClientPermissionModel
	if err := s.DB.Where("room_id = ? AND client_id = ?", roomID, clientID).First(&perm).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClientNotFound
		}
		return nil, err
	}
	return &perm, nil
}

// UpdateClientPermissions selectively updates the permission flags for a client.
func (s *PostgresStorage) UpdateClientPermissions(roomID, clientID string, canAudio, canVideo, canScreenShare *bool) error {
	updates := map[string]interface{}{}
	if canAudio != nil {
		updates["can_audio"] = *canAudio
	}
	if canVideo != nil {
		updates["can_video"] = *canVideo
	}
	if canScreenShare != nil {
		updates["can_screen_share"] = *canScreenShare
	}
	if len(updates) == 0 {
		return nil
	}
	result := s.DB.Model(&ClientPermissionModel{}).
		Where("room_id = ? AND client_id = ?", roomID, clientID).
		Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrClientNotFound
	}
	return nil
}

// DeleteClientPermissions removes permissions for a client in a room.
func (s *PostgresStorage) DeleteClientPermissions(roomID, clientID string) error {
	return s.DB.Where("room_id = ? AND client_id = ?", roomID, clientID).Delete(&ClientPermissionModel{}).Error
}

// GetNextHost finds the oldest alive client in the room (by JoinedAt) excluding excludeClientID.
func (s *PostgresStorage) GetNextHost(roomID, excludeClientID string) (string, error) {
	var client ClientModel
	err := s.DB.Where("room_id = ? AND client_id != ? AND is_alive = ?", roomID, excludeClientID, true).
		Order("joined_at ASC").
		First(&client).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil // no other client
		}
		return "", err
	}
	return client.ClientID, nil
}
