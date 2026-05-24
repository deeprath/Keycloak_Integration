package handler

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
	"keycloak-auth-backend/internal/config"
	"keycloak-auth-backend/internal/entity"
	"keycloak-auth-backend/internal/service"
)

type AuthHandler struct {
	authService *service.AuthService
	cfg         *config.Config
}

func NewAuthHandler(as *service.AuthService, cfg *config.Config) *AuthHandler {
	return &AuthHandler{authService: as, cfg: cfg}
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req entity.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	authURL, err := h.authService.InitiateLogin(c.Request.Context(), req.Email, c.ClientIP(), c.Request.UserAgent(), "", req.RedirectTo, req.RememberMe)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to initiate login"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"redirect_url": authURL})
}

func (h *AuthHandler) SSO(c *gin.Context) {
	provider := strings.ToLower(c.Param("provider"))
	hints := map[string]string{
		"google":    "google",
		"github":    "github",
		"microsoft": "microsoft",
		"azuread":   "microsoft",
	}
	idpHint, ok := hints[provider]
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unsupported identity provider"})
		return
	}

	authURL, err := h.authService.InitiateLogin(c.Request.Context(), "", c.ClientIP(), c.Request.UserAgent(), idpHint, c.Query("redirect_to"), true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to initiate SSO"})
		return
	}
	c.Redirect(http.StatusTemporaryRedirect, authURL)
}

func (h *AuthHandler) Callback(c *gin.Context) {
	code := c.Query("code")
	state := c.Query("state")
	if errorCode := c.Query("error"); errorCode != "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": errorCode, "description": c.Query("error_description")})
		return
	}
	if code == "" || state == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing code or state"})
		return
	}

	session, redirectTo, err := h.authService.CompleteCallback(c.Request.Context(), code, state, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Authentication failed"})
		return
	}

	h.setSessionCookie(c, session.ID, session.RememberMe)
	target := h.safeRedirect(redirectTo)
	c.Redirect(http.StatusTemporaryRedirect, target)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	sessionID, err := c.Cookie("session_id")
	if err == nil && sessionID != "" {
		_ = h.authService.DeleteSession(c.Request.Context(), sessionID)
	}
	h.clearSessionCookie(c)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "Logged out successfully"})
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	sessionID, err := c.Cookie("session_id")
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not authenticated"})
		return
	}
	session, err := h.authService.RefreshSession(c.Request.Context(), sessionID)
	if err != nil {
		h.clearSessionCookie(c)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Session refresh failed"})
		return
	}
	h.setSessionCookie(c, session.ID, session.RememberMe)
	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *AuthHandler) GetMe(c *gin.Context) {
	user, exists := c.Get("user")
	if !exists {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not authenticated"})
		return
	}

	session := user.(*entity.Session)
	c.JSON(http.StatusOK, gin.H{
		"id":     session.UserID,
		"email":  session.Email,
		"name":   session.Name,
		"roles":  session.Roles,
		"groups": session.Groups,
	})
}

func (h *AuthHandler) Signup(c *gin.Context) {
	var req entity.SignupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	userID, err := h.authService.CreateKeycloakUser(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unable to create account"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true, "userId": userID, "message": "Signup successful. Check your email to verify your account."})
}

func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required,email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	_ = h.authService.SendPasswordResetEmail(c.Request.Context(), req.Email)
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "If an account exists for this email, you will receive a password reset link"})
}

func (h *AuthHandler) ResetPassword(c *gin.Context) {
	h.ForgotPassword(c)
}

func (h *AuthHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (h *AuthHandler) CSRF(c *gin.Context) {
	token := randomHex(32)
	c.SetSameSite(sameSiteMode(h.cfg.CookieSameSite))
	c.SetCookie("csrf_token", token, h.cfg.CookieMaxAge, "/", h.cfg.CookieDomain, h.cfg.CookieSecure, false)
	c.JSON(http.StatusOK, gin.H{"csrf_token": token})
}

func (h *AuthHandler) setSessionCookie(c *gin.Context, sessionID string, rememberMe bool) {
	maxAge := 0
	if rememberMe {
		maxAge = h.cfg.CookieMaxAge
	}
	c.SetSameSite(sameSiteMode(h.cfg.CookieSameSite))
	c.SetCookie("session_id", sessionID, maxAge, "/", h.cfg.CookieDomain, h.cfg.CookieSecure, true)
}

func randomHex(length int) string {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return hex.EncodeToString(bytes)
}

func (h *AuthHandler) clearSessionCookie(c *gin.Context) {
	c.SetSameSite(sameSiteMode(h.cfg.CookieSameSite))
	c.SetCookie("session_id", "", -1, "/", h.cfg.CookieDomain, h.cfg.CookieSecure, true)
}

func (h *AuthHandler) safeRedirect(redirectTo string) string {
	if redirectTo == "" {
		return h.cfg.FrontendRedirectURI
	}
	parsed, err := url.Parse(redirectTo)
	if err != nil || parsed.Host != "" {
		return h.cfg.FrontendRedirectURI
	}
	base := strings.TrimRight(h.cfg.FrontendRedirectURI, "/")
	return base + "/" + strings.TrimLeft(parsed.String(), "/")
}

func sameSiteMode(value string) http.SameSite {
	switch strings.ToLower(value) {
	case "lax":
		return http.SameSiteLaxMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteStrictMode
	}
}
