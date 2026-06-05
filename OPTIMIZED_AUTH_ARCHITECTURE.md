# Optimized Authentication & Authorization Architecture

## Overview

This document outlines an optimized, production-grade authentication system supporting:

- **Token-based authentication** (JWT with refresh tokens)
- **Cookie-based sessions** (Secure, HttpOnly, SameSite)
- **SSO integration** (Google, GitHub, Azure AD, Keycloak)
- **Multi-user identity mapping** (Email linking, SSO connections)
- **Optimized permission checking** (Cached permissions, middleware)

---

## Architecture Diagram

```
┌─────────────────────────────────────────────────────────────────────┐
│                        Client Applications                          │
│  (Web, Mobile, Desktop) - Both Browser & API Clients               │
└──────────────┬──────────────────────────────────────┬───────────────┘
               │                                      │
         ┌─────▼─────┐                         ┌─────▼─────┐
         │  Browser  │                         │  Mobile   │
         │(Cookies)  │                         │(JWT Token)│
         └─────┬─────┘                         └─────┬─────┘
               │                                      │
               └──────────────┬───────────────────────┘
                              │
               ┌──────────────▼──────────────┐
               │   OAuth2/OpenID Connect     │
               │    (Keycloak as IDP)        │
               └──────────┬───────┬──────────┘
                          │       │
          ┌───────────────┘       └────────────────┐
          │                                        │
    ┌─────▼──────┐              ┌────────────┐  ┌─▼─────────┐
    │  SSO Login │              │JWT Handler │  │   Refresh │
    │(Google etc)│              │(API Calls) │  │   Tokens  │
    └─────┬──────┘              └────────────┘  └─┬─────────┘
          │                                       │
          └───────────────┬───────────────────────┘
                          │
                ┌─────────▼──────────┐
                │ Backend API Server │
                │ (Node/Go)          │
                └─────────┬──────────┘
                          │
        ┌─────────────────┼─────────────────┐
        │                 │                 │
    ┌───▼──┐        ┌────▼────┐      ┌───▼────┐
    │  DB  │        │  Cache  │      │  Auth  │
    │(Roles)       │(Perms)  │      │Logic   │
    └──────┘        └─────────┘      └────────┘
```

---

## Authentication Methods

### 1. JWT Token-Based (API Clients)

**Use Case:** Mobile apps, desktop apps, API consumers, SPAs

**Flow:**

```
1. POST /auth/login
   ├─ Email/Password OR
   ├─ SSO Code
   └─ Username/Password

2. Backend validates credentials against Keycloak
   ├─ Query/Create user in DB
   ├─ Fetch admin role & permissions
   └─ Cache permissions (Redis with TTL)

3. Generate tokens:
   ├─ Access Token (JWT, 15 min, HttpOnly cookie + Response body)
   ├─ Refresh Token (Secure, 7 days, HttpOnly cookie only)
   └─ ID Token (Contains user claims)

4. Return tokens + user profile + permissions

5. Client sends: Authorization: Bearer {access_token}
```

**Token Claims (Access Token):**

```json
{
  "sub": "user-uuid",
  "email": "user@example.com",
  "name": "John Doe",
  "user_type": "ADMIN",
  "admin_role_id": "role-uuid",
  "organization_id": "org-uuid",
  "keycloak_id": "keycloak-uuid",
  "permissions": {
    "users_roles": "MANAGE",
    "dashboard": "READ",
    "leads": "MANAGE",
    "clients": "NONE",
    "billing": "READ",
    "settings": "NONE"
  },
  "iat": 1717612439,
  "exp": 1717613339,
  "iss": "https://api.example.com",
  "aud": "app-client"
}
```

**Refresh Token:**

```json
{
  "sub": "user-uuid",
  "type": "refresh",
  "device_id": "device-uuid",
  "iat": 1717612439,
  "exp": 1718217239
}
```

### 2. Cookie-Based Sessions (Browser Clients)

**Use Case:** Web apps accessed from browsers

**Flow:**

```
1. POST /auth/login
   ├─ Validate credentials
   ├─ Create session in DB/Redis
   └─ Generate secure cookies

2. Set cookies (HttpOnly, Secure, SameSite=Strict):
   ├─ access_token (JWT, 15 min)
   ├─ refresh_token (7 days)
   ├─ session_id (UUID, for tracking)
   └─ csrf_token (CSRF protection)

3. Client automatically includes cookies
   ├─ No Authorization header needed
   ├─ CSRF token sent in X-CSRF-Token header
   └─ All requests include session context

4. Backend validates session
   ├─ Check session in Redis
   ├─ Verify CSRF token
   ├─ Load permissions from cache
   └─ Allow request
```

**Cookie Details:**

```
access_token:
  - HttpOnly: true (no JS access)
  - Secure: true (HTTPS only)
  - SameSite: Strict (CSRF protection)
  - Path: /
  - Domain: .example.com
  - Max-Age: 900 (15 minutes)

refresh_token:
  - HttpOnly: true
  - Secure: true
  - SameSite: Strict
  - Path: /auth/refresh
  - Max-Age: 604800 (7 days)

session_id:
  - HttpOnly: true
  - Secure: true
  - Max-Age: 604800
  - Tracks browser session

csrf_token:
  - Accessible to JS (for sending in headers)
  - Changes with each response
  - Validated on state-changing requests
```

### 3. SSO Integration

**Supported Providers:**

- Keycloak (Primary)
- Google OAuth2
- GitHub OAuth2
- Azure AD / Microsoft OAuth2
- Generic OpenID Connect

**User Mapping Flow:**

```
1. User clicks "Login with Google"
2. Redirect to OAuth2 provider
3. Provider returns auth code
4. Backend exchanges code for tokens
5. Extract user info (email, name, avatar, etc.)
6. Check if email exists in users table:
   ├─ If exists:
   │  ├─ Link SSO identity to existing user
   │  ├─ Update last_login
   │  └─ Load permissions
   │
   └─ If new:
      ├─ Create new user record
      ├─ Assign default role (if config)
      ├─ Create sso_identity record
      └─ Send welcome email
```

---

## Database Updates for Optimized Auth

### New Tables

#### `sso_identities`

```sql
CREATE TABLE sso_identities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider VARCHAR(50) NOT NULL, -- 'keycloak', 'google', 'github', 'azure', 'custom'
    provider_user_id VARCHAR(255) NOT NULL,
    provider_email VARCHAR(255),
    provider_name VARCHAR(255),
    provider_avatar_url TEXT,
    extra_data JSONB, -- Store additional provider info
    linked_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE(provider, provider_user_id)
);

CREATE INDEX idx_sso_identities_user_id ON sso_identities(user_id);
CREATE INDEX idx_sso_identities_provider ON sso_identities(provider);
```

#### `sessions`

```sql
CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_type VARCHAR(50) NOT NULL, -- 'cookie', 'token', 'mobile'
    token_family VARCHAR(255), -- For refresh token rotation
    ip_address INET,
    user_agent TEXT,
    device_id VARCHAR(255), -- Mobile device identifier
    last_activity TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP NOT NULL,
    is_revoked BOOLEAN DEFAULT false,
    revoked_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_sessions_user_id ON sessions(user_id);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);
CREATE INDEX idx_sessions_is_revoked ON sessions(is_revoked);
```

#### `permissions_cache`

```sql
CREATE TABLE permissions_cache (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permissions JSONB NOT NULL, -- Cached permission object
    admin_role_id UUID,
    cached_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP NOT NULL,
    UNIQUE(user_id)
);

CREATE INDEX idx_permissions_cache_user_id ON permissions_cache(user_id);
CREATE INDEX idx_permissions_cache_expires_at ON permissions_cache(expires_at);
```

#### `token_blacklist`

```sql
CREATE TABLE token_blacklist (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    jti VARCHAR(255) UNIQUE NOT NULL, -- JWT ID
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    token_type VARCHAR(50), -- 'access', 'refresh'
    revoked_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP NOT NULL
);

CREATE INDEX idx_token_blacklist_user_id ON token_blacklist(user_id);
CREATE INDEX idx_token_blacklist_expires_at ON token_blacklist(expires_at);
```

#### `audit_auth_log`

```sql
CREATE TABLE audit_auth_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    event_type VARCHAR(100), -- 'login', 'logout', 'token_refresh', 'sso_link', 'permission_change'
    status VARCHAR(20), -- 'SUCCESS', 'FAILED'
    provider VARCHAR(50),
    ip_address INET,
    user_agent TEXT,
    error_message TEXT,
    metadata JSONB,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_audit_auth_log_user_id ON audit_auth_log(user_id);
CREATE INDEX idx_audit_auth_log_event_type ON audit_auth_log(event_type);
CREATE INDEX idx_audit_auth_log_created_at ON audit_auth_log(created_at);
```

---

## API Endpoints - Optimized

### Authentication Endpoints

#### Login with Email/Password

**POST** `/api/v1/auth/login`

**Request Body:**

```json
{
  "email": "john@example.com",
  "password": "secure-password",
  "rememberMe": false,
  "clientType": "web" // or "mobile", "desktop"
}
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "user": {
      "id": "uuid",
      "email": "john@example.com",
      "firstName": "John",
      "lastName": "Doe",
      "userType": "ADMIN",
      "adminRole": {
        "id": "uuid",
        "name": "Sales Manager"
      }
    },
    "tokens": {
      "accessToken": "eyJhbGc...",
      "refreshToken": "eyJhbGc...",
      "expiresIn": 900,
      "tokenType": "Bearer"
    },
    "permissions": {
      "users_roles": "MANAGE",
      "dashboard": "READ",
      "leads": "MANAGE",
      "clients": "NONE",
      "billing": "READ",
      "settings": "NONE"
    }
  },
  "headers": {
    "Set-Cookie": [
      "access_token=eyJhbGc...; HttpOnly; Secure; SameSite=Strict; Max-Age=900",
      "refresh_token=eyJhbGc...; HttpOnly; Secure; SameSite=Strict; Max-Age=604800",
      "session_id=uuid; HttpOnly; Secure; Max-Age=604800",
      "csrf_token=token; SameSite=Strict"
    ]
  }
}
```

---

#### SSO Login / Callback

**POST** `/api/v1/auth/sso/callback`

**Request Body:**

```json
{
  "provider": "google",
  "code": "auth_code_from_provider",
  "codeVerifier": "pkce_code_verifier",
  "redirectUri": "https://app.example.com/auth/callback"
}
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "user": {
      "id": "uuid",
      "email": "john@gmail.com",
      "firstName": "John",
      "lastName": "Smith",
      "userType": "CLIENT_OWNER",
      "organization": {
        "id": "org-uuid",
        "name": "Acme Corp"
      },
      "ssoProviders": ["google", "keycloak"]
    },
    "tokens": {
      "accessToken": "eyJhbGc...",
      "refreshToken": "eyJhbGc...",
      "expiresIn": 900
    },
    "permissions": {...}
  }
}
```

---

#### Refresh Token

**POST** `/api/v1/auth/refresh`

**Request Body:**

```json
{
  "refreshToken": "eyJhbGc..." // optional if using cookies
}
```

**Headers (if mobile):**

```
Authorization: Bearer {refresh_token}
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "accessToken": "eyJhbGc...",
    "refreshToken": "eyJhbGc...", // New refresh token (rotation)
    "expiresIn": 900
  }
}
```

---

#### Link SSO Identity

**POST** `/api/v1/auth/link-sso`

**Request Body:**

```json
{
  "provider": "google",
  "code": "auth_code",
  "redirectUri": "https://app.example.com/settings/auth"
}
```

**Response:** `200 OK`

```json
{
  "success": true,
  "message": "Google account linked successfully",
  "data": {
    "linkedProviders": ["keycloak", "google"],
    "email": "john@gmail.com"
  }
}
```

---

#### Unlink SSO Identity

**DELETE** `/api/v1/auth/unlink-sso/{provider}`

**Response:** `200 OK`

```json
{
  "success": true,
  "message": "Google account unlinked",
  "data": {
    "linkedProviders": ["keycloak"]
  }
}
```

---

#### Logout

**POST** `/api/v1/auth/logout`

**Response:** `200 OK`

```json
{
  "success": true,
  "message": "Logged out successfully",
  "headers": {
    "Set-Cookie": [
      "access_token=; Max-Age=0; HttpOnly; Secure; SameSite=Strict",
      "refresh_token=; Max-Age=0; HttpOnly; Secure; SameSite=Strict",
      "session_id=; Max-Age=0; HttpOnly; Secure",
      "csrf_token=; Max-Age=0"
    ]
  }
}
```

---

#### Logout All Devices

**POST** `/api/v1/auth/logout-all`

**Response:** `200 OK`

```json
{
  "success": true,
  "message": "Logged out from all devices",
  "data": {
    "sessionsRevoked": 5
  }
}
```

---

#### Get Active Sessions

**GET** `/api/v1/auth/sessions`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "sessions": [
      {
        "id": "session-uuid",
        "deviceId": "optional",
        "type": "browser",
        "ipAddress": "192.168.1.1",
        "userAgent": "Mozilla/5.0...",
        "lastActivity": "2026-06-05T22:30:00Z",
        "createdAt": "2026-06-01T10:00:00Z",
        "expiresAt": "2026-06-08T22:33:59Z",
        "isCurrent": true
      }
    ]
  }
}
```

---

#### Revoke Session

**DELETE** `/api/v1/auth/sessions/{sessionId}`

**Response:** `200 OK`

```json
{
  "success": true,
  "message": "Session revoked"
}
```

---

### User Profile Endpoints

#### Get Current User with Permissions

**GET** `/api/v1/user/me`

**Headers:**

```
Authorization: Bearer {access_token}
(or via cookie for browser)
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "user": {
      "id": "uuid",
      "email": "john@example.com",
      "firstName": "John",
      "lastName": "Doe",
      "userType": "ADMIN",
      "status": "ACTIVE",
      "lastLogin": "2026-06-05T22:30:00Z",
      "createdAt": "2026-06-01T10:00:00Z",
      "adminRole": {
        "id": "uuid",
        "name": "Sales Manager"
      }
    },
    "organization": {
      "id": "uuid",
      "name": "Company Inc"
    },
    "permissions": {
      "users_roles": "MANAGE",
      "dashboard": "READ",
      "leads": "MANAGE",
      "clients": "NONE",
      "billing": "READ",
      "settings": "NONE"
    },
    "linkedProviders": ["keycloak", "google"],
    "sessionInfo": {
      "sessionId": "uuid",
      "deviceType": "web",
      "ipAddress": "192.168.1.1",
      "createdAt": "2026-06-05T10:00:00Z"
    }
  }
}
```

---

## Middleware Architecture

### Authentication Middleware

```typescript
// Check token validity and extract user info
authMiddleware(req, res, next) {
  // 1. Extract token from Authorization header or cookies
  const token = req.headers.authorization?.split(' ')[1] || req.cookies.access_token;

  if (!token) {
    return res.status(401).json({ error: 'Token required' });
  }

  // 2. Validate JWT signature
  const decoded = verifyJWT(token, SECRET_KEY);
  if (!decoded) {
    return res.status(401).json({ error: 'Invalid token' });
  }

  // 3. Check token blacklist
  if (isTokenBlacklisted(decoded.jti)) {
    return res.status(401).json({ error: 'Token revoked' });
  }

  // 4. Verify session still exists
  const session = getSession(decoded.sessionId);
  if (!session || session.is_revoked) {
    return res.status(401).json({ error: 'Session invalid' });
  }

  // 5. Update last_activity
  updateSessionActivity(session.id);

  // 6. Attach user to request
  req.user = decoded;
  req.session = session;

  next();
}
```

### Permission Middleware

```typescript
// Check if user has permission for resource
permissionMiddleware(requiredPermission) {
  return (req, res, next) => {
    const { module, action } = parsePermission(requiredPermission);

    // 1. Check if superuser
    if (req.user.user_type === 'SUPERUSER') {
      return next();
    }

    // 2. Get cached permissions (Redis)
    const cached = getPermissionCache(req.user.id);

    if (cached && !cached.isExpired()) {
      const permission = cached.permissions[module];
      if (hasPermission(permission, action)) {
        return next();
      }
      return res.status(403).json({ error: 'Permission denied' });
    }

    // 3. Query database if cache miss
    const permissions = queryPermissions(req.user.id);
    const permission = permissions[module];

    // 4. Cache result (5 min TTL)
    cachePermissions(req.user.id, permissions, 300);

    // 5. Check permission
    if (hasPermission(permission, action)) {
      req.permissions = permissions;
      return next();
    }

    return res.status(403).json({ error: 'Permission denied' });
  };
}
```

### CSRF Protection Middleware

```typescript
// Protect against CSRF attacks
csrfMiddleware(req, res, next) {
  // Skip for GET/HEAD/OPTIONS
  if (['GET', 'HEAD', 'OPTIONS'].includes(req.method)) {
    return next();
  }

  // 1. Get CSRF token from header or body
  const tokenFromRequest = req.headers['x-csrf-token'] || req.body._csrf;

  // 2. Get CSRF token from cookie
  const tokenFromCookie = req.cookies.csrf_token;

  // 3. Verify tokens match
  if (!tokenFromRequest || tokenFromRequest !== tokenFromCookie) {
    return res.status(403).json({ error: 'CSRF validation failed' });
  }

  // 4. Generate new CSRF token for response
  const newToken = generateToken(32);
  res.cookie('csrf_token', newToken, {
    secure: true,
    sameSite: 'strict'
  });
  res.setHeader('X-CSRF-Token', newToken);

  next();
}
```

### Rate Limiting Middleware

```typescript
// Rate limit by IP and user
rateLimitMiddleware = rateLimit({
  store: new RedisStore(),
  keyGenerator: (req) => {
    // Rate limit per user if authenticated, else by IP
    return req.user?.id || req.ip;
  },
  skip: (req) => req.user?.user_type === "SUPERUSER",
  windowMs: 15 * 60 * 1000, // 15 minutes
  max: (req) => {
    // Stricter for auth endpoints
    if (req.path.includes("/auth/login")) return 5;
    if (req.path.includes("/auth/")) return 10;
    return 100;
  },
  message: "Too many requests, please try again later",
});
```

---

## Security Features

### Token Security

```
1. Short-lived access tokens (15 minutes)
   ├─ Minimizes exposure if token is compromised
   ├─ Stored in memory or HttpOnly cookie
   └─ Signed with RS256 (asymmetric)

2. Refresh token rotation
   ├─ Issued new refresh token on each refresh
   ├─ Old token invalidated after rotation
   ├─ Detect token reuse (breach detection)
   └─ Stored securely (HttpOnly, Secure, SameSite)

3. Token family tracking
   ├─ Group related refresh tokens
   ├─ If old token reused → revoke entire family
   └─ Alert user of potential breach

4. JTI (JWT ID) tracking
   ├─ Unique ID per token
   ├─ Track in blacklist
   ├─ Prevent token reuse
   └─ Enable selective revocation
```

### Session Management

```
1. Multiple concurrent sessions
   ├─ Users can have multiple active sessions
   ├─ Track device, IP, user-agent
   ├─ Logout all devices feature
   └─ Session revocation per device

2. Session timeout
   ├─ Idle timeout (30 min default)
   ├─ Absolute timeout (24 hours)
   ├─ Sliding window (extend on activity)
   └─ Configurable per user type

3. Suspicious activity detection
   ├─ Flag logins from new IP addresses
   ├─ Alert on multiple device logins
   ├─ Require MFA for risky logins
   └─ Geolocation checking
```

### SSO Security

```
1. PKCE (Proof Key for Code Exchange)
   ├─ Required for mobile/desktop apps
   ├─ Prevents authorization code interception
   ├─ code_challenge + code_verifier

2. State parameter validation
   ├─ Prevent CSRF attacks on SSO callback
   ├─ Match state in request/response
   ├─ Use secure random generation

3. Nonce validation
   ├─ Prevent token replay attacks
   ├─ Validate ID token nonce claim
   └─ Match with initial request

4. Email verification
   ├─ Verify email from SSO provider
   ├─ Link only if email verified
   └─ Update email on re-login if changed
```

---

## Caching Strategy

### Redis Cache Schema

```
// User Permissions Cache (5 min TTL)
permissions:{user_id} → {
  users_roles: "MANAGE",
  dashboard: "READ",
  leads: "MANAGE",
  clients: "NONE",
  billing: "READ",
  settings: "NONE"
}

// Session Cache (duration of session)
session:{session_id} → {
  user_id: "uuid",
  type: "cookie",
  ip_address: "192.168.1.1",
  last_activity: "timestamp",
  expires_at: "timestamp"
}

// Token Blacklist (until expiration)
token_blacklist:{jti} → true

// Rate Limit Counter (per minute)
ratelimit:{identifier}:count → number

// Refresh Token Family (7 days TTL)
refresh_token_family:{family_id} → {
  user_id: "uuid",
  current_token_jti: "jti",
  issued_at: "timestamp"
}
```

---

## Login Flow Examples

### Browser Login (Cookie-based)

```
1. User enters credentials on login page
   ↓
2. POST /api/v1/auth/login
   ├─ { email, password, clientType: "web" }
   ↓
3. Backend validates:
   ├─ Email exists
   ├─ Password matches
   ├─ MFA required? → Send MFA challenge
   ├─ Account locked? → Reject
   └─ Normal login flow
   ↓
4. Generate tokens:
   ├─ Access token (15 min)
   ├─ Refresh token (7 days)
   ├─ Session ID
   ├─ CSRF token
   ↓
5. Set cookies (HttpOnly, Secure, SameSite)
   ├─ access_token
   ├─ refresh_token
   ├─ session_id
   ├─ csrf_token
   ↓
6. Return response:
   ├─ User info
   ├─ Permissions
   ├─ Access token (in body too)
   ↓
7. Browser automatically includes cookies
   ├─ No Authorization header needed
   ├─ CSRF token sent in X-CSRF-Token header
   └─ Middleware validates
```

### Mobile SSO Login (Token-based)

```
1. User taps "Login with Google"
   ↓
2. App opens Google OAuth URL with PKCE
   ├─ code_challenge = BASE64(SHA256(code_verifier))
   ├─ state = secure_random()
   ├─ nonce = secure_random()
   ↓
3. User logs in with Google
   ↓
4. Google redirects to app://callback with:
   ├─ code (authorization code)
   ├─ state (verify matches)
   ↓
5. App calls: POST /api/v1/auth/sso/callback
   ├─ { provider: "google", code, codeVerifier, state, nonce }
   ↓
6. Backend:
   ├─ Exchange code for ID token with PKCE
   ├─ Verify state matches
   ├─ Verify nonce matches
   ├─ Extract email from ID token
   ├─ Find/create user
   ├─ Link SSO identity
   ├─ Generate access + refresh tokens
   ↓
7. Return tokens (in response body, app stores in keychain)
   ├─ Access token
   ├─ Refresh token
   ├─ User info
   ├─ Permissions
   ↓
8. App includes: Authorization: Bearer {access_token}
```

---

## Optimization Tips

### 1. Permission Caching

```python
# Cache permissions for 5 minutes
@cache(ttl=300)
def get_user_permissions(user_id):
    user = User.get(id=user_id)
    if user.user_type == 'SUPERUSER':
        return ALL_PERMISSIONS

    role = AdminRole.get(id=user.admin_role_id)
    permissions = {}
    for perm in role.admin_role_permissions:
        permissions[perm.module] = perm.permission_level

    return permissions
```

### 2. Lazy Permission Checking

```python
# Check only what's needed
def has_permission(permissions, module, action):
    permission_level = permissions.get(module, 'NONE')

    if permission_level == 'NONE':
        return False
    elif permission_level == 'READ':
        return action in ['READ', 'VIEW']
    elif permission_level == 'MANAGE':
        return True

    return False
```

### 3. Token Refresh Optimization

```python
# Only refresh if close to expiration
if (token_expires_in < 5 * 60):  # Less than 5 minutes
    new_tokens = refresh_tokens(refresh_token)
else:
    new_tokens = None
```

### 4. Batch Permission Queries

```python
# Load permissions for multiple users at once
def get_users_permissions(user_ids):
    # Check cache first
    cached = cache.get_many(['permissions:' + uid for uid in user_ids])

    # Query DB only for missing
    missing_ids = [uid for uid in user_ids if uid not in cached]
    if missing_ids:
        db_results = query_permissions_batch(missing_ids)
        # Cache all results
        cache.set_many({f'permissions:{uid}': perms for uid, perms in db_results})

    return {**cached, **db_results}
```

---

## Configuration Example

```yaml
# config.yml

auth:
  # Token settings
  access_token_expiry: 900 # 15 minutes
  refresh_token_expiry: 604800 # 7 days
  token_algorithm: RS256

  # Session settings
  session_idle_timeout: 1800 # 30 minutes
  session_absolute_timeout: 86400 # 24 hours
  session_sliding_window: true

  # Cookie settings
  cookie:
    secure: true
    httpOnly: true
    sameSite: Strict
    domain: .example.com
    path: /

  # SSO providers
  sso:
    google:
      clientId: ${GOOGLE_CLIENT_ID}
      clientSecret: ${GOOGLE_CLIENT_SECRET}
      redirectUri: https://app.example.com/auth/google/callback
      scopes:
        - openid
        - email
        - profile

    keycloak:
      realm: example
      serverUrl: https://keycloak.example.com
      clientId: app-client
      clientSecret: ${KEYCLOAK_CLIENT_SECRET}

  # MFA settings
  mfa:
    enabled: true
    required_for: ["SUPERUSER", "ADMIN"]
    methods: ["totp", "email"]

  # Rate limiting
  rateLimit:
    window: 900 # 15 minutes
    maxRequests: 100
    authEndpointMax: 5

  # Caching
  cache:
    ttl: 300 # 5 minutes
    backend: redis
    redisUrl: ${REDIS_URL}
```

---

## Security Checklist

- [ ] HTTPS only (enforce in production)
- [ ] Secure cookies (HttpOnly, Secure, SameSite)
- [ ] CSRF protection on state-changing requests
- [ ] Rate limiting on auth endpoints
- [ ] Token refresh rotation
- [ ] Refresh token family tracking
- [ ] Token blacklist cleanup (remove expired tokens)
- [ ] Session timeout enforcement
- [ ] Audit logging for auth events
- [ ] MFA for sensitive user types
- [ ] Email verification for SSO
- [ ] PKCE for mobile apps
- [ ] State/Nonce validation
- [ ] IP whitelisting (optional, for enterprise)
- [ ] Device fingerprinting (optional, for fraud detection)
