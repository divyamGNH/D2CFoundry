package storage

import (
	"errors"
	"time"

	"github.com/D2CFoundry/Signalling_v2/models"
	"gorm.io/gorm"
)

var (
	ErrUserNotFound        = errors.New("user not found")
	ErrEmailAlreadyExists  = errors.New("email already registered")
	ErrUserBanned          = errors.New("user is banned")
	ErrUserInactive        = errors.New("user account is inactive")
	ErrRefreshTokenInvalid = errors.New("refresh token not found or revoked")
	ErrRefreshTokenExpired = errors.New("refresh token has expired")
	ErrOAuthProviderPaired = errors.New("oauth provider already linked to another account")
)

type AuthRepository interface {
	// User
	CreateUser(user *models.User) (*models.User, error)
	GetUserByID(id string) (*models.User, error)
	GetUserByEmail(email string) (*models.User, error)
	UpdateUser(id string, updates map[string]interface{}) (*models.User, error)

	// OAuth
	UpsertOAuthProvider(prov *models.UserOAuthProvider) (*models.UserOAuthProvider, error)
	GetOAuthProvider(provider, providerUserID string) (*models.UserOAuthProvider, error)
	GetOAuthProvidersByUserID(userID string) ([]models.UserOAuthProvider, error)

	// RefreshToken
	CreateRefreshToken(rt *models.RefreshToken) error
	GetRefreshTokenByHash(hash string) (*models.RefreshToken, error)
	RevokeRefreshToken(id, reason string) error
	RevokeAllUserTokens(userID, reason string) error
	TouchRefreshToken(id string) error
}

type authRepo struct {
	db *gorm.DB
}

func NewAuthRepository(db *gorm.DB) AuthRepository {
	return &authRepo{db: db}
}

// ─── User ────────────────────────────────────────────────────────────────────

func (r *authRepo) CreateUser(user *models.User) (*models.User, error) {
	if err := r.db.Create(user).Error; err != nil {
		return nil, err
	}
	return user, nil
}

func (r *authRepo) GetUserByID(id string) (*models.User, error) {
	var u models.User
	if err := r.db.Where("id = ? AND deleted_at IS NULL", id).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *authRepo) GetUserByEmail(email string) (*models.User, error) {
	var u models.User
	if err := r.db.Where("email = ? AND deleted_at IS NULL", email).First(&u).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

func (r *authRepo) UpdateUser(id string, updates map[string]interface{}) (*models.User, error) {
	updates["updated_at"] = time.Now()
	if err := r.db.Model(&models.User{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, err
	}
	return r.GetUserByID(id)
}

// ─── OAuth Provider ──────────────────────────────────────────────────────────

func (r *authRepo) UpsertOAuthProvider(prov *models.UserOAuthProvider) (*models.UserOAuthProvider, error) {

	result := r.db.
		Where("provider = ? AND provider_user_id = ?", prov.Provider, prov.ProviderUserID).
		Assign(models.UserOAuthProvider{
			Email:          prov.Email,
			AvatarURL:      prov.AvatarURL,
			AccessToken:    prov.AccessToken,
			RefreshToken:   prov.RefreshToken,
			TokenExpiresAt: prov.TokenExpiresAt,
			UpdatedAt:      time.Now(),
		}).
		FirstOrCreate(prov)

	if result.Error != nil {
		return nil, result.Error
	}
	return prov, nil
}

func (r *authRepo) GetOAuthProvider(provider, providerUserID string) (*models.UserOAuthProvider, error) {
	var prov models.UserOAuthProvider
	err := r.db.Where("provider = ? AND provider_user_id = ?", provider, providerUserID).First(&prov).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &prov, nil
}

func (r *authRepo) GetOAuthProvidersByUserID(userID string) ([]models.UserOAuthProvider, error) {
	var provs []models.UserOAuthProvider
	if err := r.db.Where("user_id = ?", userID).Find(&provs).Error; err != nil {
		return nil, err
	}
	return provs, nil
}

// ─── RefreshToken ─────────────────────────────────────────────────────────────

func (r *authRepo) CreateRefreshToken(rt *models.RefreshToken) error {
	return r.db.Create(rt).Error
}

func (r *authRepo) GetRefreshTokenByHash(hash string) (*models.RefreshToken, error) {
	var rt models.RefreshToken
	if err := r.db.Where("token_hash = ?", hash).First(&rt).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRefreshTokenInvalid
		}
		return nil, err
	}

	if rt.Revoked {
		return nil, ErrRefreshTokenInvalid
	}
	if time.Now().After(rt.ExpiresAt) {
		return nil, ErrRefreshTokenExpired
	}

	return &rt, nil
}

func (r *authRepo) RevokeRefreshToken(id, reason string) error {
	now := time.Now()
	return r.db.Model(&models.RefreshToken{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"revoked":        true,
			"revoked_at":     now,
			"revoked_reason": reason,
		}).Error
}

func (r *authRepo) RevokeAllUserTokens(userID, reason string) error {
	now := time.Now()
	return r.db.Model(&models.RefreshToken{}).
		Where("user_id = ? AND revoked = false", userID).
		Updates(map[string]interface{}{
			"revoked":        true,
			"revoked_at":     now,
			"revoked_reason": reason,
		}).Error
}

func (r *authRepo) TouchRefreshToken(id string) error {
	now := time.Now()
	return r.db.Model(&models.RefreshToken{}).
		Where("id = ?", id).
		Update("last_used_at", now).Error
}

func MigrateAuthModels(db *gorm.DB) error {
	return db.AutoMigrate(
		&models.User{},
		&models.UserOAuthProvider{},
		&models.RefreshToken{},
	)
}
