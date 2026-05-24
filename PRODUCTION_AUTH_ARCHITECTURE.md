# Production Keycloak BFF Authentication Architecture

## 1. High-Level Architecture

The recommended system is a Backend-for-Frontend (BFF): React/Next.js renders custom application screens, the Go/Gin backend owns the OIDC protocol, and Keycloak remains the internal identity provider.

```mermaid
flowchart LR
  Browser["React / Next.js custom UI"] -->|HTTPS, cookies only| BFF["Go Gin BFF Auth/API"]
  BFF -->|OIDC Authorization Code + PKCE| KC["Keycloak Realm"]
  BFF -->|sessions| Redis["Redis"]
  KC --> PG["PostgreSQL"]
  KC --> SMTP["SMTP"]
  KC --> Google["Google IdP"]
  KC --> GitHub["GitHub IdP"]
  KC --> Azure["Azure AD"]
```

The frontend never stores access tokens, refresh tokens, client secrets, or Keycloak admin credentials. Browser authentication is represented only by an HTTP-only `session_id` cookie.

## 2. Recommended Authentication Strategy

Use Authorization Code Flow with PKCE, state, and nonce. The backend generates PKCE verifier/challenge, stores the verifier in Redis, redirects the browser to Keycloak, validates the callback, exchanges the code, verifies the ID token, and creates an application session.

Important design truth: a backend cannot safely accept user passwords and still use Authorization Code Flow. If users must visually see only your UI, use a production Keycloak custom theme or a hosted login surface that is still part of the Keycloak authorization endpoint. Do not replace this with Resource Owner Password Credentials.

## 3. Full Authentication Flows

### Login

```mermaid
sequenceDiagram
  participant U as User
  participant FE as Frontend
  participant BFF as Go BFF
  participant R as Redis
  participant KC as Keycloak
  U->>FE: Submit email / click login
  FE->>BFF: POST /auth/login
  BFF->>R: Store state, nonce, PKCE verifier
  BFF-->>FE: redirect_url
  FE->>KC: Navigate to authorization URL
  KC->>U: Authenticate with custom theme / broker
  KC->>BFF: GET /auth/callback?code&state
  BFF->>R: Validate one-time state
  BFF->>KC: Exchange code + verifier
  BFF->>BFF: Validate ID token, nonce, claims
  BFF->>R: Store encrypted token material + session
  BFF-->>FE: Set HTTP-only cookie, redirect
```

### Signup and Email Verification

`POST /auth/signup` creates the user through the Keycloak Admin API, sets `emailVerified=false`, assigns `VERIFY_EMAIL`, and calls Keycloak `execute-actions-email`. The user clicks the Keycloak verification link and Keycloak sets `emailVerified=true`. Do not create your own verification token unless Keycloak cannot satisfy a business requirement.

### Forgot and Reset Password

`POST /auth/forgot-password` and `POST /auth/reset-password` both trigger Keycloak `UPDATE_PASSWORD` action email. Always return a generic success response to prevent email enumeration.

### Logout

`POST /auth/logout` deletes the Redis session, revokes the refresh token when available, removes the cookie, and optionally calls Keycloak back-channel logout for realm-wide session termination.

## 4. Keycloak Configuration

Create realm `my-app`.

Create confidential client `my-app-bff`:

- Standard Flow: enabled
- Direct Access Grants: disabled
- Service Accounts: enabled for admin automation if used
- Valid redirect URI: `https://api.example.com/auth/callback`
- Web origins: your frontend origins only
- PKCE: S256 required
- Client authentication: enabled

Realm setup:

- Roles: `admin`, `user`, `support`
- Groups: model organizations/teams separately from roles
- SMTP: configured and tested
- Login: verify email enabled
- Brute force detection: enabled
- Password policy: length, history, not username/email, breached password control where available
- Token settings: short access token TTL, rotating refresh tokens, reasonable SSO idle/max timeout

Identity Providers:

- Google, GitHub, Microsoft Azure AD
- Redirect URI at each provider points back to Keycloak broker endpoint
- Configure first-login flow for profile review and account linking

## 5. Backend Architecture

Suggested packages:

- `cmd/server`: wiring, routes, health
- `internal/config`: environment config
- `internal/handler`: HTTP handlers
- `internal/service`: OIDC, Keycloak Admin API, session orchestration
- `internal/middleware`: authentication, RBAC, security headers
- `internal/repository`: Redis persistence helpers
- `internal/entity`: DTOs and session models

The BFF owns:

- `POST /auth/signup`
- `POST /auth/login`
- `GET /auth/callback`
- `POST /auth/logout`
- `POST /auth/refresh`
- `POST /auth/forgot-password`
- `POST /auth/reset-password`
- `GET /auth/me`
- `GET /auth/sso/google`
- `GET /auth/sso/github`
- `GET /auth/sso/microsoft`

## 6. Frontend Integration

The frontend calls only the BFF:

- login form calls `POST /auth/login`, then navigates to `redirect_url`
- SSO buttons navigate to `/auth/sso/{provider}`
- authenticated pages call `/auth/me` with `credentials: "include"`
- logout calls `POST /auth/logout`
- token refresh is not visible to frontend except a `POST /auth/refresh` retry path

Never put OAuth tokens in `localStorage`, `sessionStorage`, query strings, Redux, React state, or browser-readable cookies.

## 7. Database / Session Design

Redis keys:

- `auth_state:{state}`: one-time login state, PKCE verifier, nonce, IP, user agent, TTL 10 minutes
- `session:{session_id}`: user profile, roles, encrypted token material, expiry, last activity
- `user_sessions:{user_id}`: Redis set of active session IDs for logout-all-devices
- `rate_limit:{scope}:{key}`: fixed or sliding window counters

Session record:

```json
{
  "id": "opaque-random-id",
  "user_id": "keycloak-sub",
  "email": "user@example.com",
  "roles": ["user"],
  "groups": ["/customers/acme"],
  "access_token_hash": "sha256",
  "refresh_token_hash": "sha256",
  "access_token": "aes-gcm encrypted",
  "refresh_token": "aes-gcm encrypted",
  "expires_at": "session expiry",
  "token_expires_at": "access token expiry"
}
```

## 8. Security Best Practices

- PKCE prevents authorization code interception.
- State prevents CSRF against the callback.
- Nonce prevents ID token replay.
- HTTP-only cookies prevent JavaScript token theft.
- `Secure` cookies require HTTPS in production.
- `SameSite=Lax` usually works for OIDC redirects; use `None` only for true cross-site deployments and always with `Secure`.
- CSRF protection is required for state-changing BFF endpoints because cookies are ambient authority.
- Rate-limit login, signup, reset, and callback endpoints.
- Enable Keycloak brute-force detection.
- Validate JWT issuer, audience, expiry, signature, and nonce.
- Store refresh tokens encrypted, not plaintext.
- Rotate refresh tokens and revoke them on logout.
- Use CSP, HSTS, X-Frame-Options, and strict CORS.

## 9. Golang Implementation Examples

This repo includes working examples:

- OIDC provider setup: `internal/service/auth_service.go`
- PKCE login URL creation: `InitiateLogin`
- Authorization callback: `CompleteCallback`
- Redis session storage: `CreateSession`, `GetSession`, `RefreshSession`
- Keycloak Admin API: `CreateKeycloakUser`, `SendPasswordResetEmail`
- Cookie handling: `internal/handler/auth_handler.go`
- RBAC middleware: `internal/middleware/middleware.go`

The code intentionally returns opaque errors to the browser and should log structured internal errors in production.

## 10. Redis Session Strategy

Use Redis Cluster or managed Redis with TLS and authentication. Set maxmemory policy deliberately; avoid evicting active sessions silently in production unless the application can tolerate forced logout. TTL should match session policy. Keep access tokens short-lived and refresh on demand when the BFF calls downstream services.

## 11. SSO Implementation

SSO routes use `kc_idp_hint`:

- `/auth/sso/google` -> `kc_idp_hint=google`
- `/auth/sso/github` -> `kc_idp_hint=github`
- `/auth/sso/microsoft` -> `kc_idp_hint=microsoft`

Provider edge cases:

- duplicate email across local and federated users
- unverified external emails
- first-login profile completion
- account linking approvals
- provider refresh token loss
- organization tenant restrictions for Azure AD

## 12. RBAC Implementation

Use realm roles for coarse application permissions and groups for organization/team membership. The backend reads roles from `realm_access.roles`, stores them in the session, and enforces them with middleware:

```go
admin := router.Group("/admin")
admin.Use(middleware.AuthRequired(authSvc), middleware.RequireRole("admin"))
```

For microservices, either keep authorization at the BFF/API gateway or pass validated user context through signed internal headers or service-issued tokens. Do not let downstream services blindly trust browser input.

## 13. Deployment Architecture

```mermaid
flowchart TB
  Internet --> WAF["WAF / CDN"]
  WAF --> LB["Load Balancer"]
  LB --> FE["Frontend"]
  LB --> API["API Gateway"]
  API --> BFF1["BFF Pod"]
  API --> BFF2["BFF Pod"]
  BFF1 --> Redis["Redis Cluster"]
  BFF2 --> Redis
  BFF1 --> KC1["Keycloak Node 1"]
  BFF2 --> KC2["Keycloak Node 2"]
  KC1 --> DB["PostgreSQL HA"]
  KC2 --> DB
  KC1 --> SMTP["SMTP"]
```

Run Keycloak behind a load balancer with sticky sessions or distributed caches configured according to your Keycloak version and deployment model. Use PostgreSQL HA, backups, restore drills, and database migration discipline.

## 14. Common Pitfalls

- Building a password endpoint in the BFF and accidentally reintroducing password grant.
- Storing tokens in browser storage.
- Forgetting that OIDC callback must be protected with state and nonce.
- Using `SameSite=Strict` when cross-site auth redirects require `Lax` or `None`.
- Allowing wildcard CORS with credentials.
- Not enabling Keycloak brute-force protection.
- Not pinning container versions.
- Reusing one Keycloak client for browser, backend, and admin tasks.
- Scanning Redis for logout-all-device in large systems instead of maintaining user-session indexes.

## 15. Production Recommendations

- Use a custom Keycloak theme for the credential screens so users see your branding while Keycloak still owns authentication.
- Use a separate admin service-account client with least-privilege realm-management roles.
- Keep secrets in a secret manager, not Compose files.
- Require TLS from browser to edge and service-to-service where possible.
- Add structured audit logs for signup, login, logout, reset, session refresh, and RBAC denials.
- Monitor Keycloak latency, token exchange failures, Redis evictions, login error rates, and email delivery.
- Add integration tests with a disposable Keycloak realm import.
- Back up Keycloak PostgreSQL and test restores.
- Prefer short access token TTLs and server-side refresh.
- Document break-glass admin access and incident response for compromised sessions.
