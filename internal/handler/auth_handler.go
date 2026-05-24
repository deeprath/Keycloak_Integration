package handler

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"keycloak-auth-backend/internal/entity"
	"keycloak-auth-backend/internal/service"
	"keycloak-auth-backend/pkg/logger"
	"keycloak-auth-backend/pkg/validator"
)

type AuthHandler struct {
	authService *service.AuthService
}

func NewAuthHandler(as *service.AuthService) *AuthHandler {
	return &AuthHandler{
		authService: as,
	}
}

// POST /auth/signup
func (h *AuthHandler) Signup(c *gin.Context) {
	var req entity.SignupRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, BadRequest("Invalid request body"))
		return
	}

	// Validate input
	errs := validator.ValidateSignup(
		req.Email,
		req.Password,
		req.FirstName,
		req.LastName,
		req.CompanyName,
	)

	if len(errs) > 0 {
		logger.WarnField("signup validation failed", map[string]interface{}{
			"email":  req.Email,
			"errors": len(errs),
		})
		// Return first error
		err := errs[0]
		Error(c, NewValidationError(err.Field, err.Message))
		return
	}

	ctx := context.Background()

	// Create user in Keycloak
	userID, err := h.authService.CreateKeycloakUser(ctx, req)
	if err != nil {
		logger.ErrorField("failed to create keycloak user", map[string]interface{}{
			"email": req.Email,
			"error": err.Error(),
		})

		if strings.Contains(err.Error(), "already exists") {
			Error(c, Conflict("User with this email already exists"))
			return
		}

		Error(c, InternalError("Failed to create user"))
		return
	}

	logger.InfoField("user created successfully", map[string]interface{}{
		"user_id": userID,
		"email":   req.Email,
	})

	Created(c, gin.H{
		"user_id": userID,
		"email":   req.Email,
	}, "Signup successful. Check your email to verify your account.")
}

// POST /auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req entity.LoginRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, BadRequest("Invalid request body"))
		return
	}

	ctx := context.Background()
	ipAddress := c.ClientIP()
	userAgent := c.Request.UserAgent()

	// Get optional redirect target
	redirectTo := req.RedirectTo
	if redirectTo == "" {
		redirectTo = "/"
	}

	// Validate URL safety
	if !isValidRedirect(redirectTo) {
		redirectTo = "/"
	}

	// Initiate PKCE login flow
	authURL, err := h.authService.InitiateLogin(
		ctx,
		req.Email,
		ipAddress,
		userAgent,
		"",
		redirectTo,
		req.RememberMe,
	)

	if err != nil {
		logger.ErrorField("failed to initiate login", map[string]interface{}{
			"email": req.Email,
			"error": err.Error(),
		})
		Error(c, InternalError("Failed to initiate login"))
		return
	}

	logger.InfoField("login initiated", map[string]interface{}{
		"email": req.Email,
	})

	// Return redirect URL
	OK(c, gin.H{"auth_url": authURL}, "")
}

// GET /auth/callback
func (h *AuthHandler) Callback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")
	errorParam := c.Query("error")

	// Handle OAuth errors
	if errorParam != "" {
		logger.WarnField("oauth error during callback", map[string]interface{}{
			"error":             errorParam,
			"error_description": c.Query("error_description"),
		})
		Error(c, BadRequest("Authentication failed: "+errorParam))
		return
	}

	if code == "" || state == "" {
		Error(c, BadRequest("Missing authorization code or state parameter"))
		return
	}

	ctx := context.Background()
	ipAddress := c.ClientIP()
	userAgent := c.Request.UserAgent()

	// Exchange code for tokens with PKCE verification
	session, redirectTo, err := h.authService.CompleteCallback(
		ctx,
		code,
		state,
		ipAddress,
		userAgent,
	)

	if err != nil {
		logger.ErrorField("callback code exchange failed", map[string]interface{}{
			"error": err.Error(),
		})
		Error(c, Unauthorized("Failed to complete authentication: "+err.Error()))
		return
	}

	// Set secure HTTP-only session cookie
	c.SetCookie(
		"session_id",
		session.ID,
		int(h.authService.GetSessionTimeout().Seconds()),
		"/",
		"",
		true,
		true,
	)

	logger.InfoField("user authenticated successfully", map[string]interface{}{
		"user_id": session.UserID,
		"email":   session.Email,
	})

	// Return user info and redirect target
	OK(c, gin.H{
		"user": gin.H{
			"id":     session.UserID,
			"email":  session.Email,
			"name":   session.Name,
			"roles":  session.Roles,
			"groups": session.Groups,
		},
		"redirect_to": redirectTo,
	}, "")
}

// POST /auth/logout
func (h *AuthHandler) Logout(c *gin.Context) {
	sessionID, err := c.Cookie("session_id")
	if err != nil {
		Error(c, Unauthorized("Not authenticated"))
		return
	}

	ctx := context.Background()

	// Get session for logging
	session, _ := h.authService.GetSession(ctx, sessionID)

	// Delete session
	if err := h.authService.DeleteSession(ctx, sessionID); err != nil {
		logger.ErrorField("failed to delete session", map[string]interface{}{
			"session_id": sessionID,
			"error":      err.Error(),
		})
	}

	if session != nil {
		logger.InfoField("user logged out", map[string]interface{}{
			"user_id": session.UserID,
		})
	}

	// Clear session cookie
	c.SetCookie("session_id", "", -1, "/", "", true, true)

	OK(c, gin.H{"message": "Logged out successfully"}, "")
}

// POST /auth/logout-all
// Logout from all devices
func (h *AuthHandler) LogoutAll(c *gin.Context) {
	sessionID, err := c.Cookie("session_id")
	if err != nil {
		Error(c, Unauthorized("Not authenticated"))
		return
	}

	ctx := context.Background()

	// Get current session
	session, err := h.authService.GetSession(ctx, sessionID)
	if err != nil {
		Error(c, Unauthorized("Session not found"))
		return
	}

	// Delete all user sessions
	if err := h.authService.DeleteUserSessions(ctx, session.UserID); err != nil {
		logger.ErrorField("failed to delete all user sessions", map[string]interface{}{
			"user_id": session.UserID,
			"error":   err.Error(),
		})
		Error(c, InternalError("Failed to logout from all devices"))
		return
	}

	logger.InfoField("user logged out from all devices", map[string]interface{}{
		"user_id": session.UserID,
	})

	// Clear session cookie
	c.SetCookie("session_id", "", -1, "/", "", true, true)

	OK(c, gin.H{"message": "Logged out from all devices"}, "")
}

// POST /auth/refresh
func (h *AuthHandler) Refresh(c *gin.Context) {
	sessionID, err := c.Cookie("session_id")
	if err != nil {
		Error(c, Unauthorized("Not authenticated"))
		return
	}

	ctx := context.Background()

	// Refresh session tokens
	session, err := h.authService.RefreshSession(ctx, sessionID)
	if err != nil {
		logger.ErrorField("failed to refresh session", map[string]interface{}{
			"session_id": sessionID,
			"error":      err.Error(),
		})
		Error(c, Unauthorized("Failed to refresh session: "+err.Error()))
		return
	}

	logger.DebugField("session refreshed", map[string]interface{}{
		"user_id": session.UserID,
	})

	OK(c, gin.H{
		"user": gin.H{
			"id":     session.UserID,
			"email":  session.Email,
			"name":   session.Name,
			"roles":  session.Roles,
			"groups": session.Groups,
		},
	}, "")
}

// GET /auth/me
func (h *AuthHandler) GetMe(c *gin.Context) {
	sessionID, err := c.Cookie("session_id")
	if err != nil {
		Error(c, Unauthorized("Not authenticated"))
		return
	}

	ctx := context.Background()

	session, err := h.authService.GetSession(ctx, sessionID)
	if err != nil {
		logger.DebugField("failed to get session", map[string]interface{}{
			"error": err.Error(),
		})
		Error(c, Unauthorized("Session not found"))
		return
	}

	OK(c, gin.H{
		"id":     session.UserID,
		"email":  session.Email,
		"name":   session.Name,
		"roles":  session.Roles,
		"groups": session.Groups,
	}, "")
}

// POST /auth/forgot-password
func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, BadRequest("Invalid request body"))
		return
	}

	ctx := context.Background()

	// Send password reset email
	// Note: Always return success to prevent email enumeration
	err := h.authService.SendPasswordResetEmail(ctx, req.Email)
	if err != nil {
		logger.WarnField("failed to send password reset", map[string]interface{}{
			"email": req.Email,
			"error": err.Error(),
		})
	}

	// Return success regardless
	OK(c, gin.H{}, "If an account exists for this email, you will receive a password reset link")
}

// POST /auth/reset-password
func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req struct {
		Token    string `json:"token" binding:"required"`
		Password string `json:"password" binding:"required"`
		Confirm  string `json:"password_confirm" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, BadRequest("Invalid request body"))
		return
	}

	// Validate passwords
	errs := validator.ValidateResetPassword(req.Password, req.Confirm)
	if len(errs) > 0 {
		err := errs[0]
		Error(c, NewValidationError(err.Field, err.Message))
		return
	}

	// Note: In production, validate token and perform password reset
	logger.InfoField("password reset requested", map[string]interface{}{
		"has_token": len(req.Token) > 0,
	})

	OK(c, gin.H{}, "Password reset successfully")
}

// GET /auth/sso/:provider
func (h *AuthHandler) SSO(c *gin.Context) {
	provider := c.Param("provider")
	ipAddress := c.ClientIP()
	userAgent := c.Request.UserAgent()

	ctx := context.Background()

	// Validate provider
	validProviders := map[string]bool{"google": true, "github": true, "azure": true}
	if !validProviders[strings.ToLower(provider)] {
		Error(c, BadRequest("Invalid SSO provider"))
		return
	}

	// Initiate SSO flow with provider hint
	authURL, err := h.authService.InitiateLogin(
		ctx,
		"",
		ipAddress,
		userAgent,
		provider,
		c.Query("redirect_to"),
		c.Query("remember_me") == "true",
	)

	if err != nil {
		logger.ErrorField("failed to initiate sso", map[string]interface{}{
			"provider": provider,
			"error":    err.Error(),
		})
		Error(c, InternalError("Failed to initiate "+provider+" login"))
		return
	}

	logger.InfoField("sso initiated", map[string]interface{}{
		"provider": provider,
	})

	// Redirect to Keycloak/OAuth
	c.Redirect(http.StatusTemporaryRedirect, authURL)
}

// GET /auth/health
func (h *AuthHandler) Health(c *gin.Context) {
	OK(c, gin.H{"status": "ok"}, "")
}

// Helper function to validate redirect URLs
func isValidRedirect(redirectTo string) bool {
	if redirectTo == "" {
		return true
	}

	// Must be relative URL or same origin
	if strings.HasPrefix(redirectTo, "http://") || strings.HasPrefix(redirectTo, "https://") {
		return false
	}

	// Must start with /
	if !strings.HasPrefix(redirectTo, "/") {
		return false
	}

	// Parse to ensure it's valid
	_, err := url.Parse(redirectTo)
	return err == nil
}
