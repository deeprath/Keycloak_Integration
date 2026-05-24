# Production Keycloak BFF Authentication System

This workspace contains a reference implementation for a custom-UI authentication system backed by Keycloak.

## Start Here

Read [PRODUCTION_AUTH_ARCHITECTURE.md](/Users/deep/Desktop/code/Keycloak/PRODUCTION_AUTH_ARCHITECTURE.md) for the complete 15-section design:

1. High-level architecture
2. Recommended authentication strategy
3. Full authentication flows
4. Keycloak configuration
5. Backend architecture
6. Frontend integration
7. Database/session design
8. Security best practices
9. Golang implementation examples
10. Redis session strategy
11. SSO implementation
12. RBAC implementation
13. Deployment architecture
14. Common pitfalls
15. Production recommendations

## What Is Implemented

- Go/Gin BFF auth service
- OIDC Authorization Code Flow with PKCE
- State and nonce validation
- Redis-backed sessions
- HTTP-only session cookies
- CSRF token endpoint and middleware
- Refresh token handling
- Logout and refresh token revocation
- Keycloak Admin API signup
- Keycloak email verification action email
- Keycloak password reset action email
- SSO routes using `kc_idp_hint`
- RBAC middleware
- Docker Compose for Keycloak, PostgreSQL, Redis, backend, and frontend

## Important Security Posture

The frontend never receives Keycloak tokens. It only receives a secure session cookie from the backend.

Do not add:

- Resource Owner Password Credentials flow
- tokens in `localStorage`
- browser-side Keycloak Admin API calls
- frontend-managed refresh tokens
- wildcard CORS with credentials

## Local Verification

The backend currently builds with:

```bash
GOCACHE=/private/tmp/go-build-cache go test ./...
```

## Run Everything In Docker

The Docker stack includes:

- PostgreSQL for Keycloak
- Keycloak with an imported `my-app` realm
- Redis for sessions
- Go/Gin backend
- Vite React frontend

Start it:

```bash
docker compose up --build
```

Open:

- Frontend: http://localhost:3000
- Backend health: http://localhost:8080/auth/health
- Keycloak admin: http://localhost:8081/auth/admin

Admin credentials:

```text
username: admin
password: admin_password
```

Demo users:

```text
demo@example.com / DemoPassword123!
admin@example.com / AdminPassword123!
```

Login flow:

1. Open http://localhost:3000
2. Enter `demo@example.com`
3. You are redirected to the custom-themed Keycloak login page
4. Enter `DemoPassword123!`
5. Keycloak redirects back to `http://localhost:8080/auth/callback`
6. Backend creates the Redis session and sends you back to the frontend

Reset local state:

```bash
docker compose down -v
docker compose up --build
```

The first run imports [keycloak/import/my-app-realm.json](/Users/deep/Desktop/code/Keycloak/keycloak/import/my-app-realm.json). If the PostgreSQL volume already exists, Keycloak will not re-import the realm unless you reset volumes.

## Local Docker Notes

For local OIDC, the stack uses `http://host.docker.internal:8081/auth/realms/my-app` as the issuer so both the backend container and your browser can reach the same Keycloak issuer. Docker Desktop supports this name by default. On Linux, the Compose file also adds `host.docker.internal:host-gateway` for the backend container.

Signup and forgot-password endpoints are implemented, but email delivery needs SMTP configured in Keycloak before real verification/reset emails can be sent.
