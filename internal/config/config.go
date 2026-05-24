package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	// Server
	ServerPort  int
	ServerHost  string
	Environment string

	// OIDC/Keycloak
	OIDCIssuer          string
	OIDCClientID        string
	OIDCClientSecret    string
	OIDCRedirectURI     string
	OIDCInternalBaseURL string
	FrontendRedirectURI string

	// Keycloak Admin API
	KeycloakAdminURL      string
	KeycloakRealm         string
	KeycloakAdminClientID string
	KeycloakAdminSecret   string
	KeycloakAdminUser     string
	KeycloakAdminPass     string

	// Database
	DatabaseURL string

	// Redis
	RedisAddr     string
	RedisPassword string
	RedisDB       int

	// Security
	CookieDomain       string
	CookieSecure       bool
	CookieSameSite     string
	CookieMaxAge       int
	SessionTimeout     time.Duration
	TokenEncryptionKey string

	// CORS
	AllowedOrigins []string

	// Logging
	LogLevel string
}

func Load() *Config {
	return &Config{
		ServerPort:  getInt("SERVER_PORT", 8080),
		ServerHost:  getEnv("SERVER_HOST", "0.0.0.0"),
		Environment: getEnv("ENVIRONMENT", "development"),

		OIDCIssuer:          getEnv("OIDC_ISSUER", ""),
		OIDCClientID:        getEnv("OIDC_CLIENT_ID", ""),
		OIDCClientSecret:    getEnv("OIDC_CLIENT_SECRET", ""),
		OIDCRedirectURI:     getEnv("OIDC_REDIRECT_URI", getEnv("OIDC_CALLBACK_URL", "")),
		OIDCInternalBaseURL: getEnv("OIDC_INTERNAL_BASE_URL", ""),
		FrontendRedirectURI: getEnv("FRONTEND_REDIRECT_URI", "http://localhost:3000"),

		KeycloakAdminURL:      getEnv("KEYCLOAK_ADMIN_URL", ""),
		KeycloakRealm:         getEnv("KEYCLOAK_REALM", "my-app"),
		KeycloakAdminClientID: getEnv("KEYCLOAK_ADMIN_CLIENT_ID", ""),
		KeycloakAdminSecret:   getEnv("KEYCLOAK_ADMIN_CLIENT_SECRET", ""),
		KeycloakAdminUser:     getEnv("KEYCLOAK_ADMIN_USER", ""),
		KeycloakAdminPass:     getEnv("KEYCLOAK_ADMIN_PASSWORD", ""),

		DatabaseURL: getEnv("DATABASE_URL", ""),

		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       getInt("REDIS_DB", 0),

		CookieDomain:       getEnv("COOKIE_DOMAIN", ""),
		CookieSecure:       getBool("COOKIE_SECURE", true),
		CookieSameSite:     getEnv("COOKIE_SAME_SITE", "Strict"),
		CookieMaxAge:       getInt("COOKIE_MAX_AGE", 604800),
		SessionTimeout:     getDuration("SESSION_TIMEOUT", 7*24*time.Hour),
		TokenEncryptionKey: getEnv("TOKEN_ENCRYPTION_KEY", ""),

		AllowedOrigins: getEnvSlice("ALLOWED_ORIGINS", []string{}),

		LogLevel: getEnv("LOG_LEVEL", "info"),
	}
}

func getEnv(key, defaultVal string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultVal
}

func getInt(key string, defaultVal int) int {
	if value := os.Getenv(key); value != "" {
		if intVal, err := strconv.Atoi(value); err == nil {
			return intVal
		}
	}
	return defaultVal
}

func getBool(key string, defaultVal bool) bool {
	if value := os.Getenv(key); value != "" {
		return value == "true" || value == "1"
	}
	return defaultVal
}

func getDuration(key string, defaultVal time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultVal
}

func getEnvSlice(key string, defaultVal []string) []string {
	if value := os.Getenv(key); value != "" {
		return strings.Split(value, ",")
	}
	return defaultVal
}
