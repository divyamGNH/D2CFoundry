package config

import (
	"log"
	"os"
	"strconv"
)

// Config holds application configuration
type Config struct {
	Port            string
	DatabaseURL     string
	CleanupInterval int    // seconds
	STUNPort        string // e.g. 3478
	TURNPort        string // e.g. 3479 (TURN typically uses next port after STUN)
	TURNPublicIP    string // Public IP that TURN can be contacted by (required for TURN)
	TURNUsers       string // List of username=password (e.g. "turnuser=turnpass") - used when TURN_SECRET is not set
	TURNRealm       string // Realm (default pion.ly)
	TURNSecret      string // Shared secret for time-limited TURN credentials (if set, token auth is used)
	TURNMinPort     uint16 // Minimum UDP port for TURN relay allocations (default 60000)
	TURNMaxPort     uint16 // Maximum UDP port for TURN relay allocations (default 60100)
	SFUURL          string // Base URL of the SFU server (e.g. http://localhost:8081)
	TLSCertFile     string // Path to TLS certificate (optional)
	TLSKeyFile      string // Path to TLS key (optional)

	// Auth
	JWTSecret           string // Secret for signing JWT access tokens (required)
	GoogleClientID      string // Google OAuth 2.0 client ID (required for Google login)
	GoogleClientSecret  string // Google OAuth 2.0 client secret
	AccessTokenTTLMin   int    // Access token TTL in minutes (default 15)
	RefreshTokenTTLDays int    // Refresh token TTL in days (default 30)
}

// LoadConfig loads configuration from environment variables
func LoadConfig() *Config {
	log.Println("[CONFIG LOAD] Starting LoadConfig...")
	databaseURL := getEnv("DATABASE_URL", "")
	log.Printf("[CONFIG LOAD] DATABASE_URL from .env: %s (empty=%v)", maskURL(databaseURL), databaseURL == "")

	return &Config{
		Port:            getEnv("PORT", "8080"),
		DatabaseURL:     databaseURL,
		CleanupInterval: 300,                         // 5 minutes default
		STUNPort:        getEnv("STUN_PORT", "3478"), // Standard STUN port
		TURNPort:        getEnv("TURN_PORT", "3479"),
		TURNPublicIP:    getEnv("TURN_PUBLIC_IP", ""), //use your public ip
		TURNUsers:       getEnv("TURN_USERS", "turnuser=turnpass"),
		TURNRealm:       getEnv("TURN_REALM", "pion.ly"),
		TURNSecret:      getEnv("TURN_SECRET", ""),
		TURNMinPort:     getEnvUint16("TURN_MIN_PORT", 60000),
		TURNMaxPort:     getEnvUint16("TURN_MAX_PORT", 60100),
		SFUURL: func() string {
			sfuURL := getEnv("SFU_URL", "")
			if sfuURL == "http://localhost:8081" {
				// Check if it's the default or actually set
				if os.Getenv("SFU_URL") == "" {
					log.Println("[CONFIG LOAD] SFU_URL not set in .env, using default hardcoded value")
				} else {
					log.Println("[CONFIG LOAD] SFU_URL from .env: " + sfuURL)
				}
			} else {
				log.Println("[CONFIG LOAD] SFU_URL from .env: " + sfuURL)
			}
			return sfuURL
		}(),
		TLSCertFile: getEnv("TLS_CERT_FILE", "/app/ssl/cert.pem"),
		TLSKeyFile:  getEnv("TLS_KEY_FILE", "/app/ssl/key.pem"),

		// Auth
		JWTSecret:           getEnv("JWT_SECRET", ""),
		GoogleClientID:      getEnv("GOOGLE_CLIENT_ID", ""),
		GoogleClientSecret:  getEnv("GOOGLE_CLIENT_SECRET", ""),
		AccessTokenTTLMin:   getEnvInt("ACCESS_TOKEN_TTL_MINUTES", 15),
		RefreshTokenTTLDays: getEnvInt("REFRESH_TOKEN_TTL_DAYS", 30),
	}
}

// maskURL masks sensitive parts of a connection string for safe logging
func maskURL(url string) string {
	if len(url) > 20 {
		return url[:20] + "..."
	}
	return url
}

// getEnv gets an environment variable or returns a default value
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvUint16 gets an environment variable as uint16 or returns a default value
func getEnvUint16(key string, defaultValue uint16) uint16 {
	if value := os.Getenv(key); value != "" {
		if v, err := strconv.ParseUint(value, 10, 16); err == nil {
			return uint16(v)
		}
	}
	return defaultValue
}

// getEnvInt gets an environment variable as int or returns a default value
func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if v, err := strconv.Atoi(value); err == nil {
			return v
		}
	}
	return defaultValue
}
