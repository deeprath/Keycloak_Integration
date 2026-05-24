# Quick Reference Card

## 🚀 Start Everything (One Command)
```bash
cd /Users/deep/Desktop/code/Keycloak
docker-compose up -d
```

## 🌐 Access Points
| Service | URL | Credentials |
|---------|-----|-------------|
| Frontend | http://localhost:3000 | N/A |
| Backend API | http://localhost:8080 | N/A |
| Keycloak Admin | http://localhost:8081/auth/admin | admin / admin_password |
| Redis CLI | localhost:6379 | (redis_password) |
| PostgreSQL | localhost:5432 | keycloak / keycloak_password |

## 📋 Key Endpoints

### Public (No Auth)
```
POST /auth/signup
POST /auth/login
GET /auth/callback
GET /auth/sso/:provider (google, github, azure)
POST /auth/forgot-password
POST /auth/reset-password
GET /auth/health
```

### Protected (Requires session_id cookie)
```
GET /auth/me
POST /auth/logout
POST /auth/logout-all
POST /auth/refresh
```

## 🧪 Test Signup
```bash
curl -X POST http://localhost:8080/auth/signup \
  -H "Content-Type: application/json" \
  -d '{
    "email": "test@example.com",
    "password": "TestPass123!",
    "first_name": "Test",
    "last_name": "User",
    "company_name": "TestCorp"
  }'
```

## 🧪 Test Login
```bash
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email": "test@example.com"}'
```

## 🧪 Test Protected Endpoint
```bash
# Replace SESSION_ID with actual cookie value
curl -X GET http://localhost:8080/auth/me \
  -b "session_id=YOUR_SESSION_ID"
```

## 🔐 Password Requirements
- Minimum 12 characters
- At least 1 uppercase letter
- At least 1 lowercase letter
- At least 1 digit
- At least 1 special character

## 🛡️ Security Features Enabled
- ✅ PKCE (Proof Key for Code Exchange)
- ✅ HTTP-Only Cookies (no localStorage tokens)
- ✅ CSRF Protection via state validation
- ✅ XSS Prevention via CSP headers
- ✅ Clickjacking Protection via X-Frame-Options
- ✅ Rate Limiting (10 requests per second per IP)
- ✅ Token Encryption (AES-GCM)
- ✅ Session Timeout (7 days)
- ✅ Multi-device logout
- ✅ Token revocation

## 📝 Environment Variables (Most Important)
```
OIDC_ISSUER              # Keycloak token endpoint
OIDC_CLIENT_ID           # OAuth 2.0 client ID
OIDC_CLIENT_SECRET       # OAuth 2.0 client secret
REDIS_ADDR               # Redis connection
SESSION_TIMEOUT          # Session duration (7 days = 604800 seconds)
ALLOWED_ORIGINS          # CORS origins
LOG_LEVEL                # debug, info, warn, error
```

## 📊 Database Schema (Auto-created)
```
Session (Redis)
  ├── id: string
  ├── user_id: string
  ├── email: string
  ├── roles: []string
  ├── access_token: string (encrypted)
  ├── refresh_token: string (encrypted)
  ├── expires_at: time
  └── ...

AuthState (Redis)
  ├── state: string
  ├── code_verifier: string
  ├── nonce: string
  ├── expires_at: time
  └── ...
```

## 🐛 Common Issues & Fixes

| Issue | Cause | Fix |
|-------|-------|-----|
| `OIDC provider connection failed` | Keycloak not running | `docker-compose ps` |
| `Redis connection refused` | Redis not running | Check `docker-compose logs redis` |
| `CORS error` | Origin not allowed | Add to ALLOWED_ORIGINS |
| `Session expired` | TTL too short | Increase SESSION_TIMEOUT |
| `Email not verified` | SMTP not configured | Configure in Keycloak admin |
| `Can't login` | Client not configured | Create OIDC client in Keycloak |

## 🔍 Logs
```bash
# Backend logs
docker-compose logs backend -f

# Keycloak logs
docker-compose logs keycloak -f

# Redis logs
docker-compose logs redis -f

# All logs
docker-compose logs -f
```

## 🧹 Clean Up
```bash
# Stop all services
docker-compose down

# Remove volumes (WARNING: deletes data)
docker-compose down -v

# Rebuild containers
docker-compose up --build -d
```

## 📊 Architecture Flow
```
User Browser
    ↓
React Frontend (port 3000)
    ↓
Golang Backend API (port 8080) ← Session stored in Redis
    ↓
Keycloak OIDC (port 8081) ← Authenticates user
    ↓
PostgreSQL (port 5432)
```

## 💾 Database Connections
```bash
# Redis CLI
redis-cli -p 6379 -a redis_password
> KEYS session:*        # List all sessions
> GET session:xxx       # View session

# PostgreSQL
psql -h localhost -U keycloak -d keycloak
```

## 🎯 Development Workflow

### 1. Code Changes
```bash
# Modify Go code
vim internal/handler/auth_handler.go

# Rebuild
docker-compose up --build -d backend
```

### 2. Test Changes
```bash
curl -X GET http://localhost:8080/auth/health
```

### 3. View Logs
```bash
docker-compose logs backend -f
```

## 🚀 Deploy to Production

### Build Image
```bash
docker build -t keycloak-backend:latest .
```

### Push to Registry
```bash
docker tag keycloak-backend:latest myregistry/keycloak-backend:latest
docker push myregistry/keycloak-backend:latest
```

### Deploy (Kubernetes)
```bash
kubectl apply -f deployment.yaml
```

## 📚 Documentation Structure
```
/Users/deep/Desktop/code/Keycloak/
├── IMPLEMENTATION_GUIDE.md    ← Read first for setup
├── COMPLETION_REPORT.md       ← What's done
├── ANALYSIS.md                ← Gap analysis
└── README files in docs/
```

## 🎓 Learning Path

1. **First 5 min** - Run `docker-compose up -d` and test `/auth/health`
2. **Next 10 min** - Review `IMPLEMENTATION_GUIDE.md`
3. **Next 20 min** - Look at `internal/handler/auth_handler.go`
4. **Next 30 min** - Review `internal/service/auth_service.go`
5. **Next 15 min** - Understand middleware in `internal/middleware/middleware.go`
6. **Test flows** - Try signup, login, logout using curl
7. **Customize** - Update frontend components for your branding

## 🆘 Get Help
```bash
# Check service status
docker-compose ps

# View errors
docker-compose logs --tail 50

# Test connectivity
curl -v http://localhost:8080/auth/health

# Check Keycloak
curl -s http://localhost:8081/auth/realms/keycloak-realm/.well-known/openid-configuration | jq .
```

---

**Need more help?** Check IMPLEMENTATION_GUIDE.md or review relevant code files.
