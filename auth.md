# Authentication & Authorization Schema

## Overview

This document outlines the authentication and authorization architecture for the Keycloak integration system. We use **Keycloak as the IAM provider** and PostgreSQL for storing application-specific authorization data (roles, permissions, and mappings).

### Architecture

```
┌─────────────────────────────────────────────┐
│         Keycloak (IAM Provider)             │
│  - User Authentication                      │
│  - Token Management (JWT)                   │
│  - Basic User Info Storage                  │
└─────────────┬───────────────────────────────┘
              │
              ↓
┌─────────────────────────────────────────────┐
│   Application Backend (OAuth2 Client)       │
│  - Token Validation                         │
│  - Role-based Access Control                │
│  - Permission Management                    │
└─────────────┬───────────────────────────────┘
              │
              ↓
┌─────────────────────────────────────────────┐
│    PostgreSQL Database                      │
│  - Roles & Permissions                      │
│  - User-Role Mappings                       │
│  - Module Access Control                    │
│  - Org/Client Hierarchies                   │
└─────────────────────────────────────────────┘
```

---

## User Hierarchy & Roles

### 1. Superuser

- **Created by**: Backend (system initialization)
- **Keycloak Mapping**: Assigned to a special Keycloak group `superusers`
- **Permissions**: Full access to all modules (all operations)
- **Lifecycle**: One superuser per system
- **Database Role**: `SUPERUSER`

### 2. Admin Users

- **Created by**: Backend (manual or scripted)
- **Keycloak Mapping**: Assigned to Keycloak group `admins`
- **Fields**: first_name, last_name, email, admin_role_id
- **Permissions**: Module-wise (manage and view)
  - Assigned a specific Admin Role with granular permissions
  - Cannot manage other admin users or their roles (superuser only)
  - Can manage client users and their roles (if they have users_roles:MANAGE)
- **Database Role**: `ADMIN` (with specific admin role assigned)
- **Available Modules**:
  - `users_roles` - User and role management
  - `dashboard` - Dashboard and analytics
  - `leads` - Lead management
  - `clients` - Client management
  - `billing` - Billing management
  - `settings` - System settings
- **Permission Levels per Module**:
  - `NONE` - No access
  - `READ` - View-only access
  - `MANAGE` - Create, Read, Update, Delete
- **Admin Roles (Examples)**:
  - `Sales Manager` - leads:MANAGE, dashboard:MANAGE, users_roles:READ, others:NONE
  - `Support Lead` - clients:MANAGE, dashboard:MANAGE, users_roles:NONE, others:READ
  - Custom roles created by superuser with specific permissions

### 3. Client Users (Client-Owner)

- **Created by**: Admin users
- **Keycloak Mapping**: Assigned to Keycloak group `clients`
- **Permissions**:
  - Can manage their own organization/client
  - Can create sub-users (client-admin, client-read-only)
  - Module access based on client license/subscription
- **Database Role**: `CLIENT_OWNER`
- **Scope**: Org/Client-level

### 4. Client Sub-Users

- **Client Admin**
  - Created by: Client-owner
  - Permissions: Full access within client scope
  - Database Role: `CLIENT_ADMIN`
- **Client Read-Only**
  - Created by: Client-owner or Client-admin
  - Permissions: View-only access within client scope
  - Database Role: `CLIENT_READ_ONLY`

---

## Database Schema

### Extended Organization & Subscription Data

Client users (Client-Owner and their sub-users) have access to rich organization and subscription details:

```
Organization (Company)
├── Organization Details
│   ├── Name, Display Name, Description
│   ├── Industry, Website, Phone
│   └── Logo URL
├── Billing Information
│   ├── Billing Email
│   ├── Address (Line 1, Line 2, City, State, Postal Code, Country)
│   ├── Tax ID
│   └── Primary Contact (Name, Email, Phone)
├── Subscription Plan
│   ├── Plan Type (Free, Starter, Professional, Enterprise)
│   ├── Pricing & Billing Cycle
│   ├── Usage Limits (Users, API Calls, Storage)
│   ├── Feature Entitlements
│   └── Renewal & Trial Info
└── Localization
    ├── Timezone
    └── Locale/Language
```

### Core Tables

#### 1. `users`

```sql
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    keycloak_id VARCHAR(255) UNIQUE NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    first_name VARCHAR(100),
    last_name VARCHAR(100),
    user_type VARCHAR(50) NOT NULL, -- 'SUPERUSER', 'ADMIN', 'CLIENT_OWNER', 'CLIENT_ADMIN', 'CLIENT_READ_ONLY'
    admin_role_id UUID, -- NULL for non-admin users, references admin_roles for ADMIN users
    is_active BOOLEAN DEFAULT true,
    organization_id UUID,  -- NULL for superuser/admin, set for client users
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    last_login TIMESTAMP
);

CREATE INDEX idx_users_keycloak_id ON users(keycloak_id);
CREATE INDEX idx_users_admin_role_id ON users(admin_role_id);
CREATE INDEX idx_users_organization_id ON users(organization_id);
CREATE INDEX idx_users_user_type ON users(user_type);
```

#### 1a. `admin_roles`

```sql
CREATE TABLE admin_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL UNIQUE,
    description TEXT,
    role_type VARCHAR(50) DEFAULT 'ADMIN', -- 'ADMIN', 'CUSTOM'
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

-- Add foreign key constraint to users table
ALTER TABLE users ADD CONSTRAINT fk_users_admin_role 
    FOREIGN KEY (admin_role_id) REFERENCES admin_roles(id) ON DELETE SET NULL;

CREATE INDEX idx_admin_roles_name ON admin_roles(name);
CREATE INDEX idx_admin_roles_is_active ON admin_roles(is_active);
```

#### 1b. `admin_role_permissions`

```sql
CREATE TABLE admin_role_permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_role_id UUID NOT NULL REFERENCES admin_roles(id) ON DELETE CASCADE,
    module VARCHAR(100) NOT NULL, -- 'users_roles', 'dashboard', 'leads', 'clients', 'billing', 'settings'
    permission_level VARCHAR(50) NOT NULL, -- 'NONE', 'READ', 'MANAGE'
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE(admin_role_id, module)
);

-- Seed default admin roles (optional)
INSERT INTO admin_roles (name, description, role_type) VALUES
    ('Super Admin', 'Full system access', 'ADMIN'),
    ('Sales Manager', 'Manage leads and view dashboard', 'CUSTOM'),
    ('Support Lead', 'Manage clients', 'CUSTOM');

-- Seed permissions for Super Admin (all MANAGE)
INSERT INTO admin_role_permissions (admin_role_id, module, permission_level)
SELECT id, module_name, 'MANAGE'
FROM admin_roles, (
    SELECT 'users_roles' as module_name
    UNION ALL SELECT 'dashboard'
    UNION ALL SELECT 'leads'
    UNION ALL SELECT 'clients'
    UNION ALL SELECT 'billing'
    UNION ALL SELECT 'settings'
) modules
WHERE admin_roles.name = 'Super Admin';

CREATE INDEX idx_admin_role_permissions_admin_role_id ON admin_role_permissions(admin_role_id);
CREATE INDEX idx_admin_role_permissions_module ON admin_role_permissions(module);
```

#### 2. `client_roles`

```sql
CREATE TABLE client_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(50) NOT NULL UNIQUE, -- 'CLIENT_OWNER', 'CLIENT_ADMIN', 'CLIENT_READ_ONLY'
    description TEXT,
    role_level INTEGER, -- 1: CLIENT_OWNER, 2: CLIENT_ADMIN, 3: CLIENT_READ_ONLY
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

-- Seed fixed client roles
INSERT INTO client_roles (name, description, role_level) VALUES
    ('CLIENT_OWNER', 'Client organization owner - can manage organization and create sub-users', 1),
    ('CLIENT_ADMIN', 'Client administrator - can manage organization and users', 2),
    ('CLIENT_READ_ONLY', 'Client read-only user - view-only access', 3);

CREATE INDEX idx_client_roles_name ON client_roles(name);
```

#### 3. `roles`

```sql
CREATE TABLE roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) UNIQUE NOT NULL,
    description TEXT,
    role_type VARCHAR(50) NOT NULL, -- 'SYSTEM', 'ORGANIZATION', 'MODULE'
    scope VARCHAR(50), -- 'GLOBAL', 'ORG', 'MODULE'
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

-- Legacy roles table - kept for backward compatibility
-- Note: Admin roles should use admin_roles table instead
-- Note: Client roles should use client_roles table instead

CREATE INDEX idx_roles_name ON roles(name);
CREATE INDEX idx_roles_role_type ON roles(role_type);
```

#### 4. `permissions`

```sql
CREATE TABLE permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    description TEXT,
    module VARCHAR(100) NOT NULL, -- e.g., 'users', 'billing', 'settings', 'reports'
    action VARCHAR(50) NOT NULL, -- e.g., 'CREATE', 'READ', 'UPDATE', 'DELETE', 'MANAGE', 'VIEW'
    resource_type VARCHAR(100),
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE(module, action, resource_type)
);

CREATE INDEX idx_permissions_module ON permissions(module);
CREATE INDEX idx_permissions_action ON permissions(action);

-- Seed with default permissions for each module
-- Example for 'users' module
INSERT INTO permissions (name, description, module, action, resource_type) VALUES
    ('MANAGE_USERS', 'Create, update, delete users', 'users', 'MANAGE', 'user'),
    ('VIEW_USERS', 'View user information', 'users', 'VIEW', 'user'),
    ('MANAGE_BILLING', 'Manage billing settings', 'billing', 'MANAGE', 'billing'),
    ('VIEW_BILLING', 'View billing information', 'billing', 'VIEW', 'billing'),
    ('MANAGE_SETTINGS', 'Manage system settings', 'settings', 'MANAGE', 'setting'),
    ('VIEW_SETTINGS', 'View system settings', 'settings', 'VIEW', 'setting');
```

#### 5. `role_permissions`

```sql
CREATE TABLE role_permissions (
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    scope VARCHAR(50), -- NULL for global, 'ORG' for org-specific
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (role_id, permission_id)
);

CREATE INDEX idx_role_permissions_role_id ON role_permissions(role_id);
CREATE INDEX idx_role_permissions_permission_id ON role_permissions(permission_id);
```

#### 6. `user_roles`

```sql
CREATE TABLE user_roles (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    organization_id UUID, -- For org-scoped roles
    assigned_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    assigned_by UUID REFERENCES users(id),
    PRIMARY KEY (user_id, role_id, organization_id)
);

CREATE INDEX idx_user_roles_user_id ON user_roles(user_id);
CREATE INDEX idx_user_roles_role_id ON user_roles(role_id);
CREATE INDEX idx_user_roles_organization_id ON user_roles(organization_id);
```

#### 7. `organizations`

```sql
CREATE TABLE organizations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    display_name VARCHAR(255),
    description TEXT,
    owner_id UUID REFERENCES users(id) ON DELETE SET NULL,
    parent_org_id UUID REFERENCES organizations(id), -- For sub-clients
    status VARCHAR(50) DEFAULT 'ACTIVE', -- 'ACTIVE', 'INACTIVE', 'SUSPENDED'
    
    -- Organization Details
    industry VARCHAR(100),
    company_website VARCHAR(255),
    phone_number VARCHAR(20),
    
    -- Billing & Address Information
    billing_email VARCHAR(255),
    billing_address_line1 VARCHAR(255),
    billing_address_line2 VARCHAR(255),
    billing_city VARCHAR(100),
    billing_state VARCHAR(100),
    billing_postal_code VARCHAR(20),
    billing_country VARCHAR(100),
    billing_tax_id VARCHAR(50),
    
    -- Contact Information
    primary_contact_name VARCHAR(255),
    primary_contact_email VARCHAR(255),
    primary_contact_phone VARCHAR(20),
    
    -- Organization Settings
    timezone VARCHAR(50),
    locale VARCHAR(10),
    logo_url TEXT,
    
    metadata JSONB, -- Store additional config
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

CREATE INDEX idx_organizations_owner_id ON organizations(owner_id);
CREATE INDEX idx_organizations_parent_org_id ON organizations(parent_org_id);
CREATE INDEX idx_organizations_status ON organizations(status);
```

#### 7. `subscription_plans`

```sql
CREATE TABLE subscription_plans (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL UNIQUE,
    description TEXT,
    plan_type VARCHAR(50) NOT NULL, -- 'FREE', 'STARTER', 'PROFESSIONAL', 'ENTERPRISE'
    monthly_price DECIMAL(10, 2),
    yearly_price DECIMAL(10, 2),
    max_users INTEGER, -- -1 for unlimited
    max_api_calls_per_month BIGINT, -- -1 for unlimited
    storage_gb INTEGER, -- -1 for unlimited
    features JSONB, -- Array of feature flags: {features: ['reports', 'analytics', 'api_access', 'sso', 'custom_branding']}
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

-- Seed default plans
INSERT INTO subscription_plans (name, description, plan_type, monthly_price, yearly_price, max_users, max_api_calls_per_month, storage_gb, features) VALUES
    ('Free', 'Free tier with basic features', 'FREE', 0, 0, 5, 1000, 1, '{"features": ["basic_reporting"]}'),
    ('Starter', 'For small teams', 'STARTER', 29.99, 299.90, 20, 100000, 10, '{"features": ["basic_reporting", "api_access", "sso"]}'),
    ('Professional', 'For growing businesses', 'PROFESSIONAL', 99.99, 999.90, 100, 1000000, 100, '{"features": ["reports", "analytics", "api_access", "sso", "custom_branding", "priority_support"]}'),
    ('Enterprise', 'For large organizations', 'ENTERPRISE', NULL, NULL, -1, -1, -1, '{"features": ["reports", "analytics", "api_access", "sso", "custom_branding", "priority_support", "dedicated_account_manager", "custom_integration"]}');

CREATE INDEX idx_subscription_plans_plan_type ON subscription_plans(plan_type);
CREATE INDEX idx_subscription_plans_is_active ON subscription_plans(is_active);
```

#### 8. `organization_subscriptions`

```sql
CREATE TABLE organization_subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID NOT NULL UNIQUE REFERENCES organizations(id) ON DELETE CASCADE,
    plan_id UUID NOT NULL REFERENCES subscription_plans(id),
    subscription_status VARCHAR(50) DEFAULT 'ACTIVE', -- 'ACTIVE', 'INACTIVE', 'SUSPENDED', 'CANCELLED', 'TRIAL'
    subscription_start_date TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    subscription_end_date TIMESTAMP,
    trial_end_date TIMESTAMP,
    is_trial BOOLEAN DEFAULT false,
    auto_renewal BOOLEAN DEFAULT true,
    billing_cycle VARCHAR(50), -- 'MONTHLY', 'YEARLY'
    next_billing_date TIMESTAMP,
    current_api_usage BIGINT DEFAULT 0,
    current_storage_usage_gb DECIMAL(10, 2) DEFAULT 0,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

CREATE INDEX idx_organization_subscriptions_organization_id ON organization_subscriptions(organization_id);
CREATE INDEX idx_organization_subscriptions_plan_id ON organization_subscriptions(plan_id);
CREATE INDEX idx_organization_subscriptions_subscription_status ON organization_subscriptions(subscription_status);
```

#### 9. `module_access`

```sql
CREATE TABLE module_access (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    module VARCHAR(100) NOT NULL,
    permission_level VARCHAR(50), -- 'NONE', 'VIEW', 'MANAGE', 'ADMIN'
    is_active BOOLEAN DEFAULT true,
    activated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    UNIQUE(organization_id, module)
);

CREATE INDEX idx_module_access_organization_id ON module_access(organization_id);
CREATE INDEX idx_module_access_module ON module_access(module);
```

#### 10. `audit_log`

```sql
CREATE TABLE audit_log (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    action VARCHAR(100) NOT NULL,
    resource_type VARCHAR(100),
    resource_id UUID,
    organization_id UUID,
    changes JSONB, -- Track what changed
    ip_address INET,
    user_agent TEXT,
    status VARCHAR(20), -- 'SUCCESS', 'FAILURE'
    error_message TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_audit_log_actor_id ON audit_log(actor_id);
CREATE INDEX idx_audit_log_resource_id ON audit_log(resource_id);
CREATE INDEX idx_audit_log_organization_id ON audit_log(organization_id);
CREATE INDEX idx_audit_log_created_at ON audit_log(created_at);
```

---

## Client User Data Retrieval

### Query: Get Complete Client Profile with Subscription

```sql
SELECT 
    u.id,
    u.email,
    u.first_name,
    u.last_name,
    u.user_type,
    -- Organization Info
    o.id as org_id,
    o.name as org_name,
    o.display_name,
    o.industry,
    o.company_website,
    o.phone_number,
    o.billing_email,
    o.primary_contact_name,
    o.primary_contact_email,
    o.timezone,
    o.locale,
    o.logo_url,
    -- Billing Address
    o.billing_address_line1,
    o.billing_address_line2,
    o.billing_city,
    o.billing_state,
    o.billing_postal_code,
    o.billing_country,
    -- Subscription Info
    sp.name as plan_name,
    sp.plan_type,
    sp.monthly_price,
    sp.yearly_price,
    sp.max_users,
    sp.max_api_calls_per_month,
    sp.storage_gb,
    sp.features as plan_features,
    os.subscription_status,
    os.subscription_start_date,
    os.subscription_end_date,
    os.trial_end_date,
    os.is_trial,
    os.auto_renewal,
    os.billing_cycle,
    os.next_billing_date,
    os.current_api_usage,
    os.current_storage_usage_gb
FROM users u
JOIN organizations o ON u.organization_id = o.id
JOIN organization_subscriptions os ON o.id = os.organization_id
JOIN subscription_plans sp ON os.plan_id = sp.id
WHERE u.id = $1;
```

### Query: Get Client's Module Access

```sql
SELECT 
    o.name as organization_name,
    ma.module,
    ma.permission_level,
    ma.is_active,
    ma.activated_at,
    ma.expires_at
FROM organizations o
JOIN module_access ma ON o.id = ma.organization_id
WHERE o.id = $1
ORDER BY ma.module;
```

### Query: Check Subscription Feature Availability

```sql
SELECT 
    o.name as organization_name,
    sp.features,
    o.status as org_status,
    os.subscription_status
FROM organizations o
JOIN organization_subscriptions os ON o.id = os.organization_id
JOIN subscription_plans sp ON os.plan_id = sp.id
WHERE o.id = $1
AND os.subscription_status = 'ACTIVE';
```

### Query: Check Usage Limits

```sql
SELECT 
    sp.name as plan_name,
    sp.max_users,
    sp.max_api_calls_per_month,
    sp.storage_gb,
    os.current_api_usage,
    os.current_storage_usage_gb,
    (SELECT COUNT(*) FROM users WHERE organization_id = $1) as current_user_count,
    CASE 
        WHEN sp.max_users = -1 THEN 'Unlimited'
        ELSE ((sp.max_users - (SELECT COUNT(*) FROM users WHERE organization_id = $1))::text)
    END as available_user_slots,
    CASE 
        WHEN sp.max_api_calls_per_month = -1 THEN 'Unlimited'
        ELSE ((sp.max_api_calls_per_month - os.current_api_usage)::text)
    END as available_api_calls
FROM organizations o
JOIN organization_subscriptions os ON o.id = os.organization_id
JOIN subscription_plans sp ON os.plan_id = sp.id
WHERE o.id = $1;
```

---

## Permission Model

### Module-wise Permissions

Each module has two primary permission levels:

```
Module: users
├── MANAGE_USERS (Create, Update, Delete)
└── VIEW_USERS (Read-only)

Module: billing
├── MANAGE_BILLING (Create, Update, Delete)
└── VIEW_BILLING (Read-only)

Module: settings
├── MANAGE_SETTINGS
└── VIEW_SETTINGS

Module: reports
├── MANAGE_REPORTS (Create, Modify)
└── VIEW_REPORTS (Read-only)
```

### Role-Permission Mapping

```
SUPERUSER
├── All permissions on all modules
└── Scope: GLOBAL

ADMIN
├── Can have module-specific permissions
│   ├── MANAGE_<MODULE>
│   └── VIEW_<MODULE>
└── Scope: GLOBAL

CLIENT_OWNER
├── VIEW permissions on all subscribed modules
├── MANAGE permissions on organization settings
└── Scope: ORGANIZATION

CLIENT_ADMIN
├── Inherits CLIENT_OWNER permissions
├── Can manage sub-users (within org)
└── Scope: ORGANIZATION

CLIENT_READ_ONLY
├── VIEW permissions on subscribed modules
└── Scope: ORGANIZATION
```

---

## API Integration Points

### 1. Keycloak Token Flow

```
Client App
    ↓
OAuth2 Authorization Request
    ↓
Keycloak Authentication
    ↓
Return JWT Token (access_token, refresh_token)
    ↓
Backend validates token & extracts claims
    ↓
Query user_roles & permissions from PostgreSQL
    ↓
Return with role context
```

### 2. Token Claims

```json
{
  "sub": "keycloak-user-id",
  "email": "user@example.com",
  "preferred_username": "username",
  "email_verified": true,
  "name": "User Name",
  "groups": ["admins", "clients"],
  "realm_access": {
    "roles": ["default-roles-keycloak", "admin"]
  }
}
```

### 3. Middleware Validation

```
Request arrives with JWT
    ↓
Validate JWT signature with Keycloak public key
    ↓
Extract keycloak_id from token
    ↓
Query users table to get user_id
    ↓
Query user_roles to get roles
    ↓
Query role_permissions to check access
    ↓
Allow/Deny request
```

---

## User Creation Flow

### Superuser (System Init)

```
1. Backend script runs during system setup
2. Creates user with user_type = 'SUPERUSER'
3. Assigns SUPERUSER role
4. No Keycloak user creation (created manually or via admin)
```

### Admin Users

```
1. Superuser or existing admin creates admin user
2. Optionally creates Keycloak user (or manual creation)
3. Creates user record with user_type = 'ADMIN'
4. Assigns ADMIN role + module-specific permissions
5. Logs action in audit_log
```

### Client Users (Client-Owner)

```
1. Admin creates client organization
2. Creates user with user_type = 'CLIENT_OWNER'
3. Links user to organization (organization_id)
4. Assigns CLIENT_OWNER role
5. Logs action in audit_log
```

### Client Sub-Users

```
1. Client-owner initiates user creation
2. Backend creates user record
3. Links to parent organization
4. Assigns CLIENT_ADMIN or CLIENT_READ_ONLY role
5. Adds organization_id
6. Logs action in audit_log
```

### Client Onboarding Flow

```
1. Admin creates organization (via backend API)
2. Admin creates CLIENT_OWNER user
   - Keycloak user created (auto-generated credentials)
   - User record inserted with organization_id
   - CLIENT_OWNER role assigned
3. Admin assigns subscription plan
   - Creates organization_subscription record
   - Subscription starts (or trial if applicable)
   - Module access records created based on plan features
4. Client receives welcome email with:
   - Portal URL
   - Initial credentials
   - Documentation links
5. Client-owner logs in and can:
   - View organization details
   - Manage billing information
   - Create sub-users (CLIENT_ADMIN, CLIENT_READ_ONLY)
   - Manage team members
   - View subscription usage and limits
```

---

## Permission Checking Logic

```python
def has_permission(user_id, module, action):
    """Check if user has permission for module + action"""

    # Get user
    user = db.query(User).filter(id=user_id).first()
    if not user or not user.is_active:
        return False

    # Superuser bypass
    if user.user_type == 'SUPERUSER':
        return True

    # Get user roles
    roles = db.query(UserRole).filter(user_id=user_id).all()

    # Get permissions for those roles
    for role in roles:
        permissions = db.query(Permission)\
            .join(RolePermission)\
            .filter(
                RolePermission.role_id == role.role_id,
                Permission.module == module,
                Permission.action == action
            ).first()

        if permissions:
            return True

    return False
```

---

## Security Considerations

1. **Token Validation**: Always validate JWT tokens against Keycloak public key
2. **Token Expiration**: Implement refresh token flow; short-lived access tokens (5-15 min)
3. **Audit Logging**: Log all permission checks and role changes
4. **Rate Limiting**: Implement rate limiting on auth endpoints
5. **HTTPS Only**: All auth communication over TLS
6. **Password Policy**: Enforce strong passwords in Keycloak
7. **MFA**: Enable MFA for admin and superuser accounts
8. **Session Management**: Clear sessions on logout/token revocation
9. **Organization Isolation**: Ensure users can only access their organization's data
10. **Least Privilege**: Assign minimum required permissions to roles

---

## Environment Configuration

```env
# Keycloak Configuration
KEYCLOAK_URL=https://keycloak.example.com
KEYCLOAK_REALM=your-realm
KEYCLOAK_CLIENT_ID=your-app-client
KEYCLOAK_CLIENT_SECRET=your-secret

# JWT Validation
JWT_ALGORITHM=RS256
JWT_AUDIENCE=your-app-client
JWT_ISSUER=https://keycloak.example.com/auth/realms/your-realm

# Database
DATABASE_URL=postgresql://user:password@localhost:5432/keycloak_app

# Session
SESSION_TIMEOUT_MINUTES=30
TOKEN_REFRESH_THRESHOLD_MINUTES=5
```

---

## Default Role-Permission Setup

### Superuser Permissions

- All permissions on all modules with scope `GLOBAL`

### Admin Permissions (Configurable)

Admin roles are flexible and can be assigned specific module permissions:

| Role Name            | Module  | Action | Scope  |
| -------------------- | ------- | ------ | ------ |
| ADMIN_MANAGE_USERS   | users   | MANAGE | GLOBAL |
| ADMIN_VIEW_USERS     | users   | VIEW   | GLOBAL |
| ADMIN_MANAGE_BILLING | billing | MANAGE | GLOBAL |
| ADMIN_VIEW_BILLING   | billing | VIEW   | GLOBAL |

### Client-Owner Permissions

- VIEW permissions on licensed/subscribed modules
- MANAGE organization settings
- Scope: ORGANIZATION

### Client-Admin Permissions

- Same as CLIENT_OWNER
- Plus manage sub-users
- Scope: ORGANIZATION

### Client-Read-Only Permissions

- VIEW permissions on subscribed modules
- Scope: ORGANIZATION

---

## API Endpoints for User/Role Management

```
# Admin Endpoints
POST   /api/admin/users                    # Create admin user
POST   /api/admin/users/:id/roles          # Assign role to user
DELETE /api/admin/users/:id/roles/:role_id # Remove role from user
GET    /api/admin/roles                    # List all roles
GET    /api/admin/permissions              # List all permissions
GET    /api/admin/organizations            # List all organizations
POST   /api/admin/organizations            # Create organization

# Organization Management
POST   /api/admin/organizations/:id/subscription  # Assign subscription plan
GET    /api/admin/organizations/:id/details      # Get org details + subscription
PUT    /api/admin/organizations/:id              # Update organization info

# Client Endpoints
POST   /api/client/users                   # Create client user (by client-owner)
POST   /api/client/users/:id/roles         # Assign role to client user
GET    /api/client/users                   # List organization users
GET    /api/client/organization            # Get organization details with subscription
PUT    /api/client/organization            # Update organization info (billing, contact)
GET    /api/client/organization/subscription    # Get subscription details
GET    /api/client/organization/usage           # Get usage statistics
GET    /api/client/modules                      # Get available modules based on subscription

# User Profile Endpoints
GET    /api/user/me                        # Get current user with roles & org
GET    /api/user/permissions               # Get current user's permissions
GET    /api/user/organization              # Get user's organization details
PUT    /api/user/profile                   # Update user profile

# Audit Endpoints
GET    /api/audit/logs                     # Get audit logs (admin only)
GET    /api/audit/logs/organization        # Get org's audit logs (client-owner only)
```

## Client User Data Model

### Response: Get Client Profile with All Details

```json
{
  "user": {
    "id": "uuid",
    "email": "owner@company.com",
    "firstName": "John",
    "lastName": "Doe",
    "userType": "CLIENT_OWNER",
    "isActive": true,
    "lastLogin": "2026-06-05T15:30:00Z"
  },
  "organization": {
    "id": "uuid",
    "name": "Acme Corp",
    "displayName": "ACME",
    "description": "Enterprise Software Solutions",
    "industry": "Software",
    "website": "https://acme.com",
    "phone": "+1-555-0123",
    "timezone": "America/New_York",
    "locale": "en_US",
    "logoUrl": "https://cdn.example.com/logos/acme.png",
    "billing": {
      "email": "billing@acme.com",
      "address": {
        "line1": "123 Main St",
        "line2": "Suite 100",
        "city": "New York",
        "state": "NY",
        "postalCode": "10001",
        "country": "US"
      },
      "taxId": "12-3456789"
    },
    "primaryContact": {
      "name": "John Doe",
      "email": "john@acme.com",
      "phone": "+1-555-0123"
    },
    "status": "ACTIVE",
    "createdAt": "2026-01-15T10:00:00Z"
  },
  "subscription": {
    "id": "uuid",
    "planName": "Professional",
    "planType": "PROFESSIONAL",
    "pricing": {
      "monthlyPrice": 99.99,
      "yearlyPrice": 999.90,
      "billingCycle": "YEARLY",
      "nextBillingDate": "2027-06-05T00:00:00Z"
    },
    "limits": {
      "maxUsers": 100,
      "maxApiCallsPerMonth": 1000000,
      "storageGb": 100
    },
    "features": [
      "reports",
      "analytics",
      "api_access",
      "sso",
      "custom_branding",
      "priority_support"
    ],
    "status": "ACTIVE",
    "isTrial": false,
    "autoRenewal": true,
    "startDate": "2026-06-05T00:00:00Z",
    "endDate": null,
    "usage": {
      "currentApiUsage": 450000,
      "currentStorageUsageGb": 45.5,
      "currentUserCount": 25,
      "usagePercentage": {
        "apiCalls": 45,
        "storage": 45.5,
        "users": 25
      }
    }
  },
  "modules": [
    {
      "module": "users",
      "permissionLevel": "MANAGE",
      "isActive": true,
      "activatedAt": "2026-06-05T00:00:00Z"
    },
    {
      "module": "reports",
      "permissionLevel": "MANAGE",
      "isActive": true,
      "activatedAt": "2026-06-05T00:00:00Z"
    },
    {
      "module": "billing",
      "permissionLevel": "VIEW",
      "isActive": true,
      "activatedAt": "2026-06-05T00:00:00Z"
    }
  ],
  "roles": [
    {
      "id": "uuid",
      "name": "CLIENT_OWNER",
      "description": "Client owner role",
      "scope": "ORGANIZATION"
    }
  ]
}
```

---

## Next Steps

1. **Create PostgreSQL schema** using provided SQL
2. **Set up Keycloak realm** and OAuth2 client
3. **Implement middleware** for JWT validation
4. **Create API endpoints** for user/role management
5. **Seed initial roles and permissions**
6. **Implement audit logging**
7. **Set up MFA** for admin/superuser accounts
8. **Create admin UI** for role management
