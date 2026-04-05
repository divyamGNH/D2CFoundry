package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/D2CFoundry/Signalling_v2/auth"
	"github.com/D2CFoundry/Signalling_v2/middleware"
	"github.com/D2CFoundry/Signalling_v2/models"
	"github.com/D2CFoundry/Signalling_v2/storage"
	"google.golang.org/api/idtoken"
)

type AuthHandler struct {
	repo           storage.AuthRepository
	jwtSecret      string
	accessTokenTTL time.Duration
	refreshTTL     time.Duration
	googleClientID string
}

type AuthConfig struct {
	JWTSecret      string
	AccessTokenTTL time.Duration
	RefreshTTL     time.Duration
	GoogleClientID string
}

func NewAuthHandler(repo storage.AuthRepository, cfg AuthConfig) *AuthHandler {
	if cfg.AccessTokenTTL == 0 {
		cfg.AccessTokenTTL = 15 * time.Minute
	}
	if cfg.RefreshTTL == 0 {
		cfg.RefreshTTL = 30 * 24 * time.Hour
	}
	return &AuthHandler{
		repo:           repo,
		jwtSecret:      cfg.JWTSecret,
		accessTokenTTL: cfg.AccessTokenTTL,
		refreshTTL:     cfg.RefreshTTL,
		googleClientID: cfg.GoogleClientID,
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("writeJSON: encode error: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func ptrStr(s string) *string { return &s }

func (h *AuthHandler) issueTokenPair(w http.ResponseWriter, user *models.User, r *http.Request) {

	rawRefresh, err := auth.GenerateRefreshToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate session token")
		return
	}
	hash := auth.HashRefreshToken(rawRefresh)

	ip := r.RemoteAddr
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip = strings.Split(xff, ",")[0]
	}
	ua := r.UserAgent()
	expiry := time.Now().Add(h.refreshTTL)

	rt := &models.RefreshToken{
		UserID:     user.ID,
		TokenHash:  hash,
		IPAddress:  &ip,
		DeviceInfo: &ua,
		ExpiresAt:  expiry,
	}

	if err := h.repo.CreateRefreshToken(rt); err != nil {
		writeError(w, http.StatusInternalServerError, "could not store session")
		return
	}

	email := ""
	if user.Email != nil {
		email = *user.Email
	}

	accessToken, err := auth.GenerateAccessToken(user.ID, email, user.Role, h.jwtSecret, h.accessTokenTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not generate access token")
		return
	}

	now := time.Now()
	_, _ = h.repo.UpdateUser(user.ID, map[string]interface{}{"last_login_at": now})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"accessToken":  accessToken,
		"refreshToken": rawRefresh,
		"expiresIn":    int64(h.accessTokenTTL.Seconds()),
		"tokenType":    "Bearer",
		"user":         user,
	})
}

// ─── Email/Password Signup ────────────────────────────────────────────────────

// POST /auth/signup
func (h *AuthHandler) Signup(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req struct {
		Email     string  `json:"email"`
		Password  string  `json:"password"`
		FirstName *string `json:"firstName"`
		LastName  *string `json:"lastName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "email and password are required")
		return
	}
	if len(req.Password) < 8 {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}

	// check if emaill is already taken
	if existing, _ := h.repo.GetUserByEmail(req.Email); existing != nil {
		writeError(w, http.StatusConflict, "email already registered")
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not hash password")
		return
	}

	user := &models.User{
		Email:        ptrStr(req.Email),
		PasswordHash: ptrStr(hash),
		FirstName:    req.FirstName,
		LastName:     req.LastName,
		Role:         "user",
		IsActive:     true,
	}

	created, err := h.repo.CreateUser(user)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not create account")
		return
	}

	h.issueTokenPair(w, created, r)
}

// ─── Email/Password Login ────────────────────────────────────────────────────

// POST /auth/login
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	user, err := h.repo.GetUserByEmail(req.Email)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	if user.IsBanned {
		writeError(w, http.StatusForbidden, "account is banned")
		return
	}
	if !user.IsActive {
		writeError(w, http.StatusForbidden, "account is inactive")
		return
	}
	if user.PasswordHash == nil {
		writeError(w, http.StatusBadRequest, "this account uses social login; please sign in with Google")
		return
	}

	if err := auth.CheckPassword(*user.PasswordHash, req.Password); err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	h.issueTokenPair(w, user, r)
}

// ─── Google OAuth ────────────────────────────────────────────────────────────

// POST /auth/google
func (h *AuthHandler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req struct {
		IDToken string `json:"idToken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.IDToken == "" {
		writeError(w, http.StatusBadRequest, "idToken is required")
		return
	}

	payload, err := verifyGoogleIDToken(r.Context(), req.IDToken, h.googleClientID)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid Google token: "+err.Error())
		return
	}

	// Extract claims from the verified payload
	sub := payload.Subject
	email, _ := payload.Claims["email"].(string)
	emailVerified, _ := payload.Claims["email_verified"].(bool)
	givenName, _ := payload.Claims["given_name"].(string)
	familyName, _ := payload.Claims["family_name"].(string)
	picture, _ := payload.Claims["picture"].(string)

	existingProv, _ := h.repo.GetOAuthProvider("google", sub)
	var user *models.User

	if existingProv != nil {
		user, err = h.repo.GetUserByID(existingProv.UserID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "user lookup failed")
			return
		}
	} else {
		if email != "" {
			user, _ = h.repo.GetUserByEmail(email)
		}

		if user == nil {
			newUser := &models.User{
				Email:         ptrStr(email),
				EmailVerified: emailVerified,
				FirstName:     ptrStr(givenName),
				LastName:      ptrStr(familyName),
				AvatarURL:     ptrStr(picture),
				Role:          "user",
				IsActive:      true,
			}
			user, err = h.repo.CreateUser(newUser)
			if err != nil {
				writeError(w, http.StatusInternalServerError, "could not create user")
				return
			}
		}
	}

	if user.IsBanned {
		writeError(w, http.StatusForbidden, "account is banned")
		return
	}

	prov := &models.UserOAuthProvider{
		UserID:         user.ID,
		Provider:       "google",
		ProviderUserID: sub,
		Email:          ptrStr(email),
		AvatarURL:      ptrStr(picture),
	}
	if _, err := h.repo.UpsertOAuthProvider(prov); err != nil {
		log.Printf("google: failed to upsert oauth provider for user %s: %v", user.ID, err)
	}

	h.issueTokenPair(w, user, r)
}

// ─── Refresh Token ────────────────────────────────────────────────────────────

// POST /auth/refresh
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.RefreshToken == "" {
		writeError(w, http.StatusBadRequest, "refreshToken is required")
		return
	}

	hash := auth.HashRefreshToken(req.RefreshToken)
	rt, err := h.repo.GetRefreshTokenByHash(hash)
	if err != nil {
		switch err {
		case storage.ErrRefreshTokenExpired:
			writeError(w, http.StatusUnauthorized, "refresh token expired")
		default:
			writeError(w, http.StatusUnauthorized, "invalid refresh token")
		}
		return
	}

	user, err := h.repo.GetUserByID(rt.UserID)
	if err != nil || user.IsBanned || !user.IsActive {
		writeError(w, http.StatusUnauthorized, "user not authorised")
		return
	}

	_ = h.repo.RevokeRefreshToken(rt.ID, "rotated")

	h.issueTokenPair(w, user, r)
}

// ─── Logout ──────────────────────────────────────────────────────────────────

// POST /auth/logout
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req struct {
		RefreshToken string `json:"refreshToken"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	if req.RefreshToken != "" {
		hash := auth.HashRefreshToken(req.RefreshToken)
		if rt, err := h.repo.GetRefreshTokenByHash(hash); err == nil {
			_ = h.repo.RevokeRefreshToken(rt.ID, "logout")
		}
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "logged out successfully"})
}

// POST /auth/logout-all  (requires auth)
func (h *AuthHandler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	_ = h.repo.RevokeAllUserTokens(userID, "logout-all")
	writeJSON(w, http.StatusOK, map[string]string{"message": "all sessions revoked"})
}

// ─── Profile ──────────────────────────────────────────────────────────────────

// GET /auth/me  (requires auth)
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	user, err := h.repo.GetUserByID(userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}

	providers, _ := h.repo.GetOAuthProvidersByUserID(userID)
	providerNames := make([]string, 0, len(providers))
	for _, p := range providers {
		providerNames = append(providerNames, p.Provider)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"user":      user,
		"providers": providerNames,
	})
}

// PATCH /auth/me  (requires auth)
func (h *AuthHandler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	defer r.Body.Close()
	var req struct {
		FirstName   *string `json:"firstName"`
		LastName    *string `json:"lastName"`
		AvatarURL   *string `json:"avatarUrl"`
		CountryCode *string `json:"countryCode"`
		Phone       *string `json:"phone"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updates := map[string]interface{}{}
	if req.FirstName != nil {
		updates["first_name"] = req.FirstName
	}
	if req.LastName != nil {
		updates["last_name"] = req.LastName
	}
	if req.AvatarURL != nil {
		updates["avatar_url"] = req.AvatarURL
	}
	if req.CountryCode != nil {
		updates["country_code"] = req.CountryCode
	}
	if req.Phone != nil {
		updates["phone"] = req.Phone
	}

	if len(updates) == 0 {
		writeError(w, http.StatusBadRequest, "no fields to update")
		return
	}

	updated, err := h.repo.UpdateUser(userID, updates)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update profile")
		return
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{"user": updated})
}

// PATCH /auth/me/password  (requires auth)
func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}

	defer r.Body.Close()
	var req struct {
		OldPassword string `json:"oldPassword"`
		NewPassword string `json:"newPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if len(req.NewPassword) < 8 {
		writeError(w, http.StatusBadRequest, "new password must be at least 8 characters")
		return
	}

	user, err := h.repo.GetUserByID(userID)
	if err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}

	if user.PasswordHash != nil {
		if err := auth.CheckPassword(*user.PasswordHash, req.OldPassword); err != nil {
			writeError(w, http.StatusUnauthorized, "old password is incorrect")
			return
		}
	}

	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not hash password")
		return
	}

	_, err = h.repo.UpdateUser(userID, map[string]interface{}{"password_hash": newHash})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not update password")
		return
	}

	_ = h.repo.RevokeAllUserTokens(userID, "password-changed")

	writeJSON(w, http.StatusOK, map[string]string{"message": "password updated; all other sessions revoked"})
}

func verifyGoogleIDToken(ctx context.Context, idToken, expectedClientID string) (*idtoken.Payload, error) {
	payload, err := idtoken.Validate(ctx, idToken, expectedClientID)
	if err != nil {
		return nil, fmt.Errorf("google token verification failed: %w", err)
	}
	return payload, nil
}
