# Keycloak Authentication System - Implementation Guide

## Overview

This is a **production-grade authentication system** using Keycloak with BFF (Backend for Frontend) pattern. All authentication is orchestrated by the backend, keeping your Keycloak instance hidden from the frontend.

## Architecture

```
Frontend (React/Next.js)
    ↓
Backend (Golang + Gin) ← Session & Auth Logic
    ↓
Keycloak (Identity Provider)
    ↓
Redis (Session Store)
```

## What's Implemented

### ✅ Backend (Golang)

#### Core Services
- **Auth Service** - Complete OIDC with PKCE
  - InitiateLogin() - Generates auth URL with PKCE challenge
  - CompleteCallback() - Exchanges code for tokens
  - CreateSession() - Creates secure Redis session
  - RefreshSession() - Token rotation
  - DeleteSession() / DeleteUserSessions() - Logout logic
  - Token encryption with AES-GCM
  - Keycloak Admin API integration

- **Handlers** - All REST endpoints
  - POST /auth/signup - Create user in Keycloak
  - POST /auth/login - Initiate PKCE flow
  - GET /auth/callback - Handle OAuth callback
  - POST /auth/logout - Single device logout
  - POST /auth/logout-all - All devices logout
  - POST /auth/refresh - Token refresh
  - GET /auth/me - Current user info
  - POST /auth/forgot-password - Password reset email
  - POST /auth/reset-password - Reset password
  - GET /auth/sso/:provider - SSO redirects (Google, GitHub, Azure)
  - GET /auth/health - Health check

#### Security
- **Middleware**
  - AuthRequired() - Session validation
  - RequireRole() - RBAC enforcement
  - CORS() - Cross-origin handling
  - SecurityHeaders() - XSS/Clickjacking prevention
  - RateLimit() - DDoS protection
  - RequestID() - Distributed tracing
  - Logger() - Request/response logging

#### Data Models
- Session - Encrypted token storage
- User - Basic user info
- AuthState - PKCE flow tracking

#### Configuration
- Environment-based config with 12-factor app pattern
- All settings via ENV variables with sensible defaults
- Type-safe config loading

#### Validators
- Email validation
- Password strength (12+ chars, complexity)
- Custom validation errors

#### Logging
- Structured JSON logging
- Log level configuration
- Request ID tracking

### ✅ Frontend (React)

#### Components
- **LoginPage.tsx** - Custom login UI
- **SignupPage.tsx** - Self-service signup
- **AuthContext.tsx** - Global auth state
- **ProtectedRoute.tsx** - Protected route wrapper

#### Features
- No tokens in localStorage (secure HTTP-only cookies only)
- User persistence on page reload
- Login/logout functionality
- Role-based access control
- Automatic session refresh

## Quick Start

### 1. Prerequisites
```bash
- Docker & Docker Compose
- Golang 1.21+
- Node.js 18+
- Redis (or use Docker Compose)
```

### 2. Setup Environment
```bash
cp .env.example .env
# Edit .env with your values
```

### 3. Start Everything
```bash
docker-compose up -d
```

This will start:
- PostgreSQL (Keycloak database)
- Keycloak (port 8081)
- Redis (port 6379)
- Backend API (port 8080)
- Frontend React (port 3000)

### 4. Configure Keycloak

1. Go to http://localhost:8081/auth
2. Login with admin/admin_password
3. Create realm: `keycloak-realm`
4. Create OIDC client:
   - Client ID: `keycloak-client`
   - Client Secret: `keycloak_client_secret`
   - Redirect URI: `http://localhost:8080/auth/callback`
5. Configure email verification (if SMTP available)

### 5. Test Endpoints
```bash
# Signup
curl -X POST http://localhost:8080/auth/signup \
  -H "Content-Type: application/json" \
  -d '{
    "email": "test@example.com",
    "password": "StrongPass123!",
    "first_name": "John",
    "last_name": "Doe",
    "company_name": "Acme Corp"
  }'

# Login
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email": "test@example.com"}'

# Get user (requires valid session cookie)
curl -b "session_id=<session_id>" http://localhost:8080/auth/me

# Logout
curl -X POST http://localhost:8080/auth/logout \
  -b "session_id=<session_id>"
```

## Project Structure

```
keycloak-auth-backend/
├── cmd/server/
│   └── main.go                      # Entry point
├── internal/
│   ├── config/
│   │   └── config.go               # Configuration management
│   ├── entity/
│   │   └── models.go               # Data models & DTOs
│   ├── handler/
│   │   ├── auth_handler.go         # HTTP endpoints
│   │   ├── error.go                # Error types & responses
│   │   └── response.go             # Response helpers
│   ├── service/
│   │   └── auth_service.go         # OIDC & session logic
│   ├── middleware/
│   │   └── middleware.go           # HTTP middleware
│   └── repository/
│       └── session_repository.go   # Redis operations
├── pkg/
│   ├── logger/
│   │   └── logger.go               # Logging
│   └── validator/
│       └── validator.go            # Input validation
├── frontend/
│   ├── pages/
│   │   ├── LoginPage.tsx
│   │   └── SignupPage.tsx
│   ├── components/
│   │   ├── AuthContext.tsx
│   │   └── ProtectedRoute.tsx
│   └── styles/
├── docker-compose.yml              # Full stack
├── Dockerfile                      # Production build
└── .env.example                    # Configuration template
```

## API Endpoints

### Public Endpoints

```
POST /auth/signup
  Request: { email, password, first_name, last_name, company_name }
  Response: { user_id, email, message }

POST /auth/login
  Request: { email, remember_me?, redirect_to? }
  Response: { auth_url }

GET /auth/callback?code=...&state=...
  Keycloak redirects here
  Response: { user, redirect_to }

POST /auth/forgot-password
  Request: { email }
  Response: { message }

POST /auth/reset-password
  Request: { token, password, password_confirm }
  Response: { message }

GET /auth/sso/:provider
  Params: provider (google, github, azure)
  Response: Redirect to provider

GET /auth/health
  Response: { status }
```

### Protected Endpoints (require session_id cookie)

```
GET /auth/me
  Response: { id, email, name, roles, groups }

POST /auth/logout
  Response: { message }

POST /auth/logout-all
  Response: { message }

POST /auth/refresh
  Response: { user }
```

## Session Flow

### Login
1. Frontend → Backend: POST /auth/login with email
2. Backend generates PKCE challenge, stores state in Redis
3. Backend → Frontend: OAuth auth URL
4. Frontend redirects to Keycloak login
5. User authenticates with Keycloak
6. Keycloak → Backend: /auth/callback with code + state
7. Backend verifies PKCE, exchanges code for tokens
8. Backend creates session in Redis
9. Backend → Frontend: Set session_id cookie (HTTP-only)
10. Frontend → Backend: Now has session cookie

### Logout
1. Frontend → Backend: POST /auth/logout
2. Backend invalidates session in Redis
3. Backend clears session_id cookie
4. Frontend redirected to login

### Token Refresh
- Session auto-refreshes on each request
- If access token expires, refresh token is used
- New access/refresh token pair generated
- Old tokens revoked at Keycloak

## Security Features

✅ **OAuth 2.0 + PKCE** - Authorization code flow with proof key

✅ **HTTP-Only Cookies** - Tokens inaccessible to JavaScript (XSS protection)

✅ **Session Validation** - Redis-backed sessions with TTL

✅ **CSRF Protection** - Token validation on state-changing operations

✅ **Rate Limiting** - Per-IP request throttling

✅ **Security Headers** - XSS, Clickjacking, HSTS protection

✅ **Token Encryption** - AES-GCM encryption of tokens in Redis

✅ **Nonce Validation** - Replay attack prevention

✅ **State Validation** - OAuth state parameter verification

✅ **Email Verification** - Required before account activation

✅ **Password Requirements** - 12+ chars, complexity enforced

✅ **Secure Logout** - Token revocation at Keycloak

✅ **Multi-Device Logout** - Logout from all sessions

## Environment Variables

```bash
# Server
SERVER_HOST=0.0.0.0
SERVER_PORT=8080
ENVIRONMENT=development

# OIDC
OIDC_ISSUER=http://keycloak:8080/auth/realms/keycloak-realm
OIDC_CLIENT_ID=keycloak-client
OIDC_CLIENT_SECRET=keycloak_client_secret
OIDC_REDIRECT_URI=http://localhost:8080/auth/callback

# Keycloak Admin
KEYCLOAK_ADMIN_URL=http://keycloak:8080/auth
KEYCLOAK_ADMIN_USER=admin
KEYCLOAK_ADMIN_PASSWORD=admin_password
KEYCLOAK_REALM=keycloak-realm

# Redis
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=
REDIS_DB=0

# Security
SESSION_TIMEOUT=604800
TOKEN_ENCRYPTION_KEY=
COOKIE_SECURE=true
COOKIE_SAME_SITE=Strict

# CORS
ALLOWED_ORIGINS=http://localhost:3000,http://localhost:8080

# Logging
LOG_LEVEL=info
```

## Production Deployment

### Docker Build
```bash
docker build -t keycloak-backend:latest .
```

### Environment Setup
```bash
# Generate secure keys
openssl rand -base64 32  # JWT_SECRET
openssl rand -base64 32  # TOKEN_ENCRYPTION_KEY

# Use strong Keycloak admin password
# Use managed Redis (AWS ElastiCache, Redis Cloud)
# Use managed Keycloak (Keycloak Cloud, AWS Cognito alternative)
```

### Kubernetes
```bash
# Deploy backend
kubectl apply -f k8s/deployment.yaml

# Deploy with ingress for HTTPS
kubectl apply -f k8s/ingress.yaml

# ConfigMap for environment
kubectl create configmap auth-config --from-env-file=.env
```

## Testing Workflows

### 1. Signup Flow
```
1. Go to /signup
2. Fill form (all fields required)
3. Submit
4. Check email for verification link
5. Click link to verify
6. Account activated
```

### 2. Login Flow
```
1. Go to /login
2. Enter email
3. Redirect to Keycloak login
4. Enter credentials
5. Redirect back to app with session
6. Can access protected pages
```

### 3. SSO Flow
```
1. Go to /login
2. Click "Sign in with Google"
3. Redirect to Keycloak SSO
4. Select Google provider
5. Google login
6. Account linked/created
7. Session created
```

### 4. Logout Flow
```
1. Click "Logout"
2. Session invalidated
3. Tokens revoked
4. Redirected to login
5. Cannot access protected pages
```

## Troubleshooting

### "OIDC provider connection failed"
- Verify KEYCLOAK_ISSUER is correct
- Check Keycloak is running
- Verify network connectivity between backend and Keycloak

### "Email verification failed"
- Configure SMTP in Keycloak
- Check email templates in Keycloak admin console
- Verify sender email address

### "Session expired"
- Increase SESSION_TIMEOUT if needed
- Check Redis is running and accessible
- Verify Redis has enough memory

### "CORS errors"
- Add frontend URL to ALLOWED_ORIGINS
- Check Access-Control headers in response
- Ensure credentials: true in fetch/axios calls

## Next Steps

1. **Database Integration** - Add GORM models for audit logs, user profiles
2. **SSO Providers** - Configure Google, GitHub, Azure in Keycloak
3. **MFA** - Add TOTP/SMS second factor
4. **Account Linking** - Link multiple social accounts
5. **Custom Attributes** - Store company, role, department in user profile
6. **API Keys** - Generate API keys for service-to-service auth
7. **Audit Logging** - Log all authentication events
8. **Metrics** - Prometheus integration for monitoring
9. **Alerting** - Alert on suspicious activity
10. **Documentation** - OpenAPI/Swagger documentation

## Support

For issues or questions:
1. Check logs: `docker-compose logs backend`
2. Check Keycloak admin: http://localhost:8081/auth/admin
3. Verify Redis: `redis-cli ping`
4. Check environment variables: `cat .env`
