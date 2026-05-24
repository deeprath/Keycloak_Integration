package middleware

import (
"fmt"
"net/http"
"time"

"github.com/gin-gonic/gin"
"keycloak-auth-backend/internal/service"
"keycloak-auth-backend/pkg/logger"
)

// AuthRequired validates session cookie
func AuthRequired(authService *service.AuthService) gin.HandlerFunc {
return func(c *gin.Context) {
sessionID, err := c.Cookie("session_id")
if err != nil {
c.JSON(http.StatusUnauthorized, gin.H{
"code":    "UNAUTHORIZED",
"message": "Not authenticated",
})
c.Abort()
return
}

ctx := c.Request.Context()
session, err := authService.GetSession(ctx, sessionID)
if err != nil {
logger.DebugField("failed to get session", map[string]interface{}{
"error": err.Error(),
})
c.JSON(http.StatusUnauthorized, gin.H{
"code":    "UNAUTHORIZED",
"message": "Invalid or expired session",
})
c.Abort()
return
}

c.Set("session", session)
c.Set("userID", session.UserID)
c.Set("roles", session.Roles)

c.Next()
}
}

// RequireRole checks if user has required role
func RequireRole(roles ...string) gin.HandlerFunc {
return func(c *gin.Context) {
userRoles, exists := c.Get("roles")
if !exists {
c.JSON(http.StatusForbidden, gin.H{
"code":    "FORBIDDEN",
"message": "Insufficient permissions",
})
c.Abort()
return
}

userRoleList := userRoles.([]string)

for _, role := range roles {
for _, userRole := range userRoleList {
if userRole == role {
c.Next()
return
}
}
}

c.JSON(http.StatusForbidden, gin.H{
"code":    "FORBIDDEN",
"message": "Insufficient permissions",
})
c.Abort()
}
}

// CORS adds CORS headers
func CORS(allowedOrigins []string) gin.HandlerFunc {
return func(c *gin.Context) {
origin := c.Request.Header.Get("Origin")

allowed := false
for _, o := range allowedOrigins {
if o == origin || o == "*" {
allowed = true
break
}
}

if allowed {
c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS, PATCH")
c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-CSRF-Token, X-Requested-With")
c.Writer.Header().Set("Access-Control-Max-Age", "86400")
}

if c.Request.Method == http.MethodOptions {
c.AbortWithStatus(http.StatusNoContent)
return
}

c.Next()
}
}

// SecurityHeaders adds security headers
func SecurityHeaders() gin.HandlerFunc {
return func(c *gin.Context) {
c.Writer.Header().Set("X-Content-Type-Options", "nosniff")
c.Writer.Header().Set("X-Frame-Options", "DENY")
c.Writer.Header().Set("X-XSS-Protection", "1; mode=block")
c.Writer.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains; preload")
c.Writer.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'")
c.Writer.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
c.Writer.Header().Set("Permissions-Policy", "geolocation=(), camera=(), microphone=()")
c.Next()
}
}

// RateLimitStore tracks request counts per IP
type RateLimitStore struct {
requests map[string][]int64 // IP -> timestamps
}

// RateLimit implements rate limiting
func RateLimit(maxRequests int, windowSeconds int64) gin.HandlerFunc {
store := &RateLimitStore{
requests: make(map[string][]int64),
}

return func(c *gin.Context) {
clientIP := c.ClientIP()
now := time.Now().Unix()
windowStart := now - windowSeconds

if timestamps, exists := store.requests[clientIP]; exists {
// Remove old timestamps outside the window
validTimestamps := []int64{}
for _, ts := range timestamps {
if ts > windowStart {
validTimestamps = append(validTimestamps, ts)
}
}

if len(validTimestamps) >= maxRequests {
c.JSON(http.StatusTooManyRequests, gin.H{
"code":    "RATE_LIMIT_EXCEEDED",
"message": "Too many requests, please try again later",
})
c.Abort()
return
}

store.requests[clientIP] = append(validTimestamps, now)
} else {
store.requests[clientIP] = []int64{now}
}

c.Next()
}
}

// RequestID middleware adds request tracking
func RequestID() gin.HandlerFunc {
return func(c *gin.Context) {
requestID := c.GetHeader("X-Request-ID")
if requestID == "" {
requestID = fmt.Sprintf("%d", time.Now().UnixNano())
}
c.Set("request_id", requestID)
c.Writer.Header().Set("X-Request-ID", requestID)
c.Next()
}
}

// Logger logs HTTP requests
func Logger() gin.HandlerFunc {
return func(c *gin.Context) {
requestID := c.GetString("request_id")
startTime := time.Now()

c.Next()

duration := time.Since(startTime)
statusCode := c.Writer.Status()

logger.WithRequestID(requestID).Infof(
"%s %s %d %dms",
c.Request.Method,
c.Request.URL.Path,
statusCode,
duration.Milliseconds(),
)
}
}
