package service

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/redis/go-redis/v9"
	"golang.org/x/oauth2"

	"keycloak-auth-backend/internal/config"
	"keycloak-auth-backend/internal/entity"
)

type AuthService struct {
	config       *config.Config
	oauth2Config *oauth2.Config
	oidcProvider *oidc.Provider
	verifier     *oidc.IDTokenVerifier
	redisClient  *redis.Client
	httpClient   *http.Client
}

type keycloakClaims struct {
	Subject       string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	PreferredName string `json:"preferred_username"`
	RealmAccess   struct {
		Roles []string `json:"roles"`
	} `json:"realm_access"`
	Groups []string `json:"groups"`
	Nonce  string   `json:"nonce"`
}

func NewAuthService(cfg *config.Config, rc *redis.Client) (*AuthService, error) {
	httpClient := keycloakHTTPClient(cfg)
	ctx := oidcClientContext(context.Background(), httpClient)

	var provider *oidc.Provider
	var err error
	for attempt := 1; attempt <= 60; attempt++ {
		provider, err = oidc.NewProvider(ctx, cfg.OIDCIssuer)
		if err == nil {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to create OIDC provider: %w", err)
	}

	oauth2Config := &oauth2.Config{
		ClientID:     cfg.OIDCClientID,
		ClientSecret: cfg.OIDCClientSecret,
		RedirectURL:  cfg.OIDCRedirectURI,
		Endpoint:     provider.Endpoint(),
		Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
	}

	return &AuthService{
		config:       cfg,
		oauth2Config: oauth2Config,
		oidcProvider: provider,
		verifier:     provider.Verifier(&oidc.Config{ClientID: cfg.OIDCClientID}),
		redisClient:  rc,
		httpClient:   httpClient,
	}, nil
}

func (s *AuthService) GetSessionTimeout() time.Duration {
	return s.config.SessionTimeout
}

func (s *AuthService) InitiateLogin(ctx context.Context, email, ipAddress, userAgent, idpHint, redirectTo string, rememberMe bool) (string, error) {
	codeVerifier, codeChallenge := s.generatePKCE()
	state := s.generateRandomString(32)
	nonce := s.generateRandomString(32)

	authState := &entity.AuthState{
		State:        state,
		CodeVerifier: codeVerifier,
		Nonce:        nonce,
		Email:        email,
		IDPHint:      idpHint,
		RedirectTo:   redirectTo,
		CreatedAt:    time.Now(),
		ExpiresAt:    time.Now().Add(10 * time.Minute),
		IPAddress:    ipAddress,
		UserAgent:    userAgent,
		RememberMe:   rememberMe,
	}

	if err := s.storeAuthState(ctx, authState); err != nil {
		return "", err
	}

	opts := []oauth2.AuthCodeOption{
		oauth2.SetAuthURLParam("nonce", nonce),
		oauth2.SetAuthURLParam("code_challenge", codeChallenge),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	}
	if email != "" {
		opts = append(opts, oauth2.SetAuthURLParam("login_hint", email))
	}
	if idpHint != "" {
		opts = append(opts, oauth2.SetAuthURLParam("kc_idp_hint", idpHint))
	}

	return s.oauth2Config.AuthCodeURL(state, opts...), nil
}

func (s *AuthService) CompleteCallback(ctx context.Context, code, state, ipAddress, userAgent string) (*entity.Session, string, error) {
	authState, err := s.getAuthState(ctx, state)
	if err != nil {
		return nil, "", err
	}
	defer s.deleteAuthState(ctx, state)

	if time.Now().After(authState.ExpiresAt) {
		return nil, "", errors.New("authorization state expired")
	}
	if authState.IPAddress != "" && authState.IPAddress != ipAddress {
		return nil, "", errors.New("authorization state ip mismatch")
	}

	ctx = oidcClientContext(ctx, s.httpClient)
	token, err := s.oauth2Config.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", authState.CodeVerifier))
	if err != nil {
		return nil, "", fmt.Errorf("failed to exchange authorization code: %w", err)
	}

	rawIDToken, ok := token.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return nil, "", errors.New("missing id_token")
	}

	idToken, err := s.verifier.Verify(ctx, rawIDToken)
	if err != nil {
		return nil, "", fmt.Errorf("failed to verify id_token: %w", err)
	}
	if idToken.Nonce != authState.Nonce {
		return nil, "", errors.New("invalid nonce")
	}

	var claims keycloakClaims
	if err := idToken.Claims(&claims); err != nil {
		return nil, "", fmt.Errorf("failed to parse id_token claims: %w", err)
	}
	if !claims.EmailVerified {
		return nil, "", errors.New("email is not verified")
	}

	session, err := s.CreateSession(ctx, claims.Subject, claims.Email, displayName(claims), claims.RealmAccess.Roles, claims.Groups, token.AccessToken, token.RefreshToken, rawIDToken, token.Expiry, ipAddress, userAgent, authState.RememberMe)
	if err != nil {
		return nil, "", err
	}

	return session, authState.RedirectTo, nil
}

func (s *AuthService) CreateSession(ctx context.Context, userID, email, name string, roles, groups []string, accessToken, refreshToken, idToken string, tokenExpiry time.Time, ipAddress, userAgent string, rememberMe bool) (*entity.Session, error) {
	sessionID := s.generateRandomString(48)
	expiresAt := time.Now().Add(s.config.SessionTimeout)

	session := &entity.Session{
		ID:               sessionID,
		UserID:           userID,
		Email:            email,
		Name:             name,
		Roles:            roles,
		Groups:           groups,
		AccessTokenHash:  s.hashToken(accessToken),
		RefreshTokenHash: s.hashToken(refreshToken),
		AccessToken:      s.encryptToken(accessToken),
		RefreshToken:     s.encryptToken(refreshToken),
		IDToken:          s.encryptToken(idToken),
		CreatedAt:        time.Now(),
		LastActivity:     time.Now(),
		ExpiresAt:        expiresAt,
		TokenExpiresAt:   tokenExpiry,
		IPAddress:        ipAddress,
		UserAgent:        userAgent,
		MFAVerified:      true,
		RememberMe:       rememberMe,
	}

	if err := s.saveSession(ctx, session, s.config.SessionTimeout); err != nil {
		return nil, err
	}
	if err := s.redisClient.SAdd(ctx, fmt.Sprintf("user_sessions:%s", userID), sessionID).Err(); err != nil {
		return nil, fmt.Errorf("failed to index user session: %w", err)
	}
	_ = s.redisClient.Expire(ctx, fmt.Sprintf("user_sessions:%s", userID), s.config.SessionTimeout).Err()

	return session, nil
}

func (s *AuthService) GetSession(ctx context.Context, sessionID string) (*entity.Session, error) {
	key := fmt.Sprintf("session:%s", sessionID)
	val, err := s.redisClient.Get(ctx, key).Result()
	if err == redis.Nil {
		return nil, fmt.Errorf("session not found")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to retrieve session: %w", err)
	}

	var session entity.Session
	if err := json.Unmarshal([]byte(val), &session); err != nil {
		return nil, fmt.Errorf("failed to unmarshal session: %w", err)
	}
	if time.Now().After(session.ExpiresAt) {
		_ = s.DeleteSession(ctx, sessionID)
		return nil, fmt.Errorf("session expired")
	}

	session.LastActivity = time.Now()
	_ = s.saveSession(ctx, &session, time.Until(session.ExpiresAt))
	return &session, nil
}

func (s *AuthService) RefreshSession(ctx context.Context, sessionID string) (*entity.Session, error) {
	session, err := s.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	refreshToken := s.decryptToken(session.RefreshToken)
	if refreshToken == "" {
		_ = s.DeleteSession(ctx, sessionID)
		return nil, errors.New("refresh token unavailable")
	}

	ctx = oidcClientContext(ctx, s.httpClient)
	source := s.oauth2Config.TokenSource(ctx, &oauth2.Token{RefreshToken: refreshToken})
	token, err := source.Token()
	if err != nil {
		_ = s.DeleteSession(ctx, sessionID)
		return nil, fmt.Errorf("failed to refresh token: %w", err)
	}

	session.AccessTokenHash = s.hashToken(token.AccessToken)
	session.AccessToken = s.encryptToken(token.AccessToken)
	session.TokenExpiresAt = token.Expiry
	if token.RefreshToken != "" && token.RefreshToken != refreshToken {
		session.RefreshTokenHash = s.hashToken(token.RefreshToken)
		session.RefreshToken = s.encryptToken(token.RefreshToken)
	}
	session.LastActivity = time.Now()

	if err := s.saveSession(ctx, session, time.Until(session.ExpiresAt)); err != nil {
		return nil, err
	}
	return session, nil
}

func (s *AuthService) DeleteSession(ctx context.Context, sessionID string) error {
	session, _ := s.GetSession(ctx, sessionID)
	if session != nil {
		_ = s.revokeRefreshToken(ctx, s.decryptToken(session.RefreshToken))
		_ = s.redisClient.SRem(ctx, fmt.Sprintf("user_sessions:%s", session.UserID), sessionID).Err()
	}
	return s.redisClient.Del(ctx, fmt.Sprintf("session:%s", sessionID)).Err()
}

func (s *AuthService) DeleteUserSessions(ctx context.Context, userID string) error {
	key := fmt.Sprintf("user_sessions:%s", userID)
	sessionIDs, err := s.redisClient.SMembers(ctx, key).Result()
	if err != nil {
		return err
	}
	for _, sessionID := range sessionIDs {
		_ = s.DeleteSession(ctx, sessionID)
	}
	return s.redisClient.Del(ctx, key).Err()
}

func (s *AuthService) CreateKeycloakUser(ctx context.Context, req entity.SignupRequest) (string, error) {
	adminToken, err := s.adminAccessToken(ctx)
	if err != nil {
		return "", err
	}

	body := map[string]any{
		"username":      req.Email,
		"email":         req.Email,
		"firstName":     req.FirstName,
		"lastName":      req.LastName,
		"enabled":       true,
		"emailVerified": false,
		"attributes": map[string][]string{
			"company_name": {req.CompanyName},
		},
		"credentials": []map[string]any{{
			"type":      "password",
			"value":     req.Password,
			"temporary": false,
		}},
		"requiredActions": []string{"VERIFY_EMAIL"},
	}
	payload, _ := json.Marshal(body)

	endpoint := fmt.Sprintf("%s/admin/realms/%s/users", strings.TrimRight(s.config.KeycloakAdminURL, "/"), url.PathEscape(s.config.KeycloakRealm))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+adminToken)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusConflict {
		return "", errors.New("user already exists")
	}
	if resp.StatusCode != http.StatusCreated {
		return "", keycloakError(resp, "failed to create keycloak user")
	}

	location := resp.Header.Get("Location")
	userID := location[strings.LastIndex(location, "/")+1:]
	if userID == "" {
		return "", errors.New("keycloak did not return user id")
	}
	_ = s.SendVerifyEmail(ctx, userID)
	return userID, nil
}

func (s *AuthService) SendPasswordResetEmail(ctx context.Context, email string) error {
	userID, err := s.findUserIDByEmail(ctx, email)
	if err != nil || userID == "" {
		return nil
	}
	return s.executeActionsEmail(ctx, userID, []string{"UPDATE_PASSWORD"})
}

func (s *AuthService) SendVerifyEmail(ctx context.Context, userID string) error {
	return s.executeActionsEmail(ctx, userID, []string{"VERIFY_EMAIL"})
}

func (s *AuthService) ValidateAccessToken(ctx context.Context, rawToken string) (*oidc.IDToken, error) {
	return s.verifier.Verify(ctx, rawToken)
}

func (s *AuthService) saveSession(ctx context.Context, session *entity.Session, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = s.config.SessionTimeout
	}
	data, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("failed to marshal session: %w", err)
	}
	return s.redisClient.Set(ctx, fmt.Sprintf("session:%s", session.ID), data, ttl).Err()
}

func (s *AuthService) storeAuthState(ctx context.Context, authState *entity.AuthState) error {
	data, err := json.Marshal(authState)
	if err != nil {
		return fmt.Errorf("failed to marshal auth state: %w", err)
	}
	return s.redisClient.Set(ctx, fmt.Sprintf("auth_state:%s", authState.State), data, 10*time.Minute).Err()
}

func (s *AuthService) getAuthState(ctx context.Context, state string) (*entity.AuthState, error) {
	val, err := s.redisClient.Get(ctx, fmt.Sprintf("auth_state:%s", state)).Result()
	if err == redis.Nil {
		return nil, fmt.Errorf("auth state not found")
	}
	if err != nil {
		return nil, err
	}
	var authState entity.AuthState
	if err := json.Unmarshal([]byte(val), &authState); err != nil {
		return nil, err
	}
	return &authState, nil
}

func (s *AuthService) deleteAuthState(ctx context.Context, state string) {
	_ = s.redisClient.Del(ctx, fmt.Sprintf("auth_state:%s", state)).Err()
}

func (s *AuthService) executeActionsEmail(ctx context.Context, userID string, actions []string) error {
	adminToken, err := s.adminAccessToken(ctx)
	if err != nil {
		return err
	}
	payload, _ := json.Marshal(actions)
	endpoint := fmt.Sprintf("%s/admin/realms/%s/users/%s/execute-actions-email", strings.TrimRight(s.config.KeycloakAdminURL, "/"), url.PathEscape(s.config.KeycloakRealm), url.PathEscape(userID))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", "Bearer "+adminToken)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return keycloakError(resp, "failed to send action email")
	}
	return nil
}

func (s *AuthService) findUserIDByEmail(ctx context.Context, email string) (string, error) {
	adminToken, err := s.adminAccessToken(ctx)
	if err != nil {
		return "", err
	}
	endpoint := fmt.Sprintf("%s/admin/realms/%s/users?email=%s&exact=true", strings.TrimRight(s.config.KeycloakAdminURL, "/"), url.PathEscape(s.config.KeycloakRealm), url.QueryEscape(email))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Authorization", "Bearer "+adminToken)

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", keycloakError(resp, "failed to find keycloak user")
	}

	var users []struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&users); err != nil {
		return "", err
	}
	if len(users) == 0 {
		return "", nil
	}
	return users[0].ID, nil
}

func (s *AuthService) adminAccessToken(ctx context.Context) (string, error) {
	form := url.Values{}
	if s.config.KeycloakAdminClientID != "" && s.config.KeycloakAdminSecret != "" {
		form.Set("grant_type", "client_credentials")
		form.Set("client_id", s.config.KeycloakAdminClientID)
		form.Set("client_secret", s.config.KeycloakAdminSecret)
	} else {
		form.Set("grant_type", "password")
		form.Set("client_id", "admin-cli")
		form.Set("username", s.config.KeycloakAdminUser)
		form.Set("password", s.config.KeycloakAdminPass)
	}

	endpoint := fmt.Sprintf("%s/realms/master/protocol/openid-connect/token", strings.TrimRight(s.config.KeycloakAdminURL, "/"))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", keycloakError(resp, "failed to get keycloak admin token")
	}

	var tokenResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return "", err
	}
	return tokenResp.AccessToken, nil
}

func (s *AuthService) revokeRefreshToken(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	form := url.Values{}
	form.Set("client_id", s.config.OIDCClientID)
	form.Set("client_secret", s.config.OIDCClientSecret)
	form.Set("token", refreshToken)
	form.Set("token_type_hint", "refresh_token")
	endpoint := strings.TrimRight(s.config.OIDCIssuer, "/") + "/protocol/openid-connect/revoke"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

func (s *AuthService) generatePKCE() (string, string) {
	verifier := s.generateRandomString(96)
	hash := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(hash[:])
}

func (s *AuthService) generateRandomString(length int) string {
	bytes := make([]byte, length)
	if _, err := rand.Read(bytes); err != nil {
		panic(err)
	}
	return hex.EncodeToString(bytes)[:length]
}

func (s *AuthService) hashToken(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}

func (s *AuthService) encryptToken(token string) string {
	if token == "" {
		return ""
	}
	key := s.tokenKey()
	block, err := aes.NewCipher(key)
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ""
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return ""
	}
	ciphertext := gcm.Seal(nonce, nonce, []byte(token), nil)
	return base64.RawURLEncoding.EncodeToString(ciphertext)
}

func (s *AuthService) decryptToken(encrypted string) string {
	if encrypted == "" {
		return ""
	}
	data, err := base64.RawURLEncoding.DecodeString(encrypted)
	if err != nil {
		return ""
	}
	block, err := aes.NewCipher(s.tokenKey())
	if err != nil {
		return ""
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(data) < gcm.NonceSize() {
		return ""
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return ""
	}
	return string(plaintext)
}

func (s *AuthService) tokenKey() []byte {
	if s.config.TokenEncryptionKey != "" {
		if decoded, err := base64.StdEncoding.DecodeString(s.config.TokenEncryptionKey); err == nil && len(decoded) == 32 {
			return decoded
		}
	}
	seed := s.config.OIDCClientSecret
	if seed == "" {
		seed = "development-only-token-key"
	}
	sum := sha256.Sum256([]byte(seed))
	return sum[:]
}

func displayName(claims keycloakClaims) string {
	if claims.Name != "" {
		return claims.Name
	}
	return claims.PreferredName
}

func keycloakError(resp *http.Response, fallback string) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return fmt.Errorf("%s: status=%d body=%s", fallback, resp.StatusCode, string(body))
}

func keycloakHTTPClient(cfg *config.Config) *http.Client {
	client := &http.Client{Timeout: 10 * time.Second}
	if cfg.OIDCInternalBaseURL == "" {
		return client
	}

	publicBase, err := publicIssuerBase(cfg.OIDCIssuer)
	if err != nil {
		return client
	}
	internalBase, err := url.Parse(strings.TrimRight(cfg.OIDCInternalBaseURL, "/"))
	if err != nil {
		return client
	}

	client.Transport = &rewriteTransport{
		publicBase:   publicBase,
		internalBase: internalBase,
		next:         http.DefaultTransport,
	}
	return client
}

func oidcClientContext(ctx context.Context, client *http.Client) context.Context {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, client)
	return oidc.ClientContext(ctx, client)
}

func publicIssuerBase(issuer string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimRight(issuer, "/"))
	if err != nil {
		return nil, err
	}
	realmPath := "/realms/"
	idx := strings.Index(parsed.Path, realmPath)
	if idx >= 0 {
		parsed.Path = parsed.Path[:idx]
	}
	return parsed, nil
}

type rewriteTransport struct {
	publicBase   *url.URL
	internalBase *url.URL
	next         http.RoundTripper
}

func (t *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.next == nil {
		t.next = http.DefaultTransport
	}
	if req.URL.Scheme == t.publicBase.Scheme &&
		req.URL.Host == t.publicBase.Host &&
		(req.URL.Path == t.publicBase.Path || strings.HasPrefix(req.URL.Path, strings.TrimRight(t.publicBase.Path, "/")+"/")) {
		clone := req.Clone(req.Context())
		rewrittenURL := *req.URL
		clone.URL = &rewrittenURL
		clone.URL.Scheme = t.internalBase.Scheme
		clone.URL.Host = t.internalBase.Host
		clone.URL.Path = strings.TrimRight(t.internalBase.Path, "/") + strings.TrimPrefix(req.URL.Path, strings.TrimRight(t.publicBase.Path, "/"))
		clone.Host = req.URL.Host
		return t.next.RoundTrip(clone)
	}
	return t.next.RoundTrip(req)
}
