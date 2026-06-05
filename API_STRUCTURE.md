# API Structure - Role-Based Access Control

## Overview

This document defines the complete REST API structure for managing Admin Roles and Client Roles with granular module-wise permissions.

### Role Hierarchy

```
System
├── SUPERUSER (Full access)
│
├── ADMIN (Module-wise)
│   ├── Admin Role 1
│   │   ├── users_roles: MANAGE
│   │   ├── dashboard: READ
│   │   ├── leads: MANAGE
│   │   └── clients: NONE
│   │
│   └── Admin Role 2
│       ├── users_roles: READ
│       ├── dashboard: MANAGE
│       ├── leads: READ
│       └── clients: MANAGE
│
└── CLIENT (Fixed)
    ├── CLIENT_OWNER
    │   └── Scope: Organization
    │
    ├── CLIENT_ADMIN
    │   └── Scope: Organization
    │
    └── CLIENT_READ_ONLY
        └── Scope: Organization
```

---

## System Modules

Available modules for permission assignment:

```
1. users_roles       - User and role management
2. dashboard         - Dashboard and analytics
3. leads             - Lead management
4. clients           - Client management
5. billing           - Billing management
6. settings          - System settings
```

Permission levels per module:

- **NONE** - No access
- **READ** - View-only access
- **MANAGE** - Create, Read, Update, Delete

---

## Database Updates

### Update `admin_roles` Table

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

CREATE INDEX idx_admin_roles_name ON admin_roles(name);
CREATE INDEX idx_admin_roles_is_active ON admin_roles(is_active);
```

### Update `admin_role_permissions` Table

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

CREATE INDEX idx_admin_role_permissions_admin_role_id ON admin_role_permissions(admin_role_id);
CREATE INDEX idx_admin_role_permissions_module ON admin_role_permissions(module);
```

### Update `users` Table

```sql
ALTER TABLE users ADD COLUMN admin_role_id UUID REFERENCES admin_roles(id) ON DELETE SET NULL;
ALTER TABLE users ADD COLUMN first_name VARCHAR(100);
ALTER TABLE users ADD COLUMN last_name VARCHAR(100);

CREATE INDEX idx_users_admin_role_id ON users(admin_role_id);
```

### `client_roles` Table

```sql
CREATE TABLE client_roles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(50) UNIQUE NOT NULL, -- 'CLIENT_OWNER', 'CLIENT_ADMIN', 'CLIENT_READ_ONLY'
    description TEXT,
    role_level INTEGER, -- 1: CLIENT_OWNER, 2: CLIENT_ADMIN, 3: CLIENT_READ_ONLY
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
);

-- Seed fixed client roles
INSERT INTO client_roles (name, description, role_level) VALUES
    ('CLIENT_OWNER', 'Client organization owner', 1),
    ('CLIENT_ADMIN', 'Client administrator', 2),
    ('CLIENT_READ_ONLY', 'Client read-only user', 3);

CREATE INDEX idx_client_roles_name ON client_roles(name);
```

---

## API Endpoints Structure

### 1. Admin Roles Management (CRUD)

#### Create Admin Role

**POST** `/api/v1/admin/roles`

**Headers:**

```
Authorization: Bearer {jwt_token}
Content-Type: application/json
```

**Request Body:**

```json
{
  "name": "Sales Manager",
  "description": "Can manage leads and view dashboard",
  "permissions": {
    "users_roles": "READ",
    "dashboard": "MANAGE",
    "leads": "MANAGE",
    "clients": "NONE",
    "billing": "READ",
    "settings": "NONE"
  }
}
```

**Response:** `201 Created`

```json
{
  "success": true,
  "data": {
    "id": "uuid",
    "name": "Sales Manager",
    "description": "Can manage leads and view dashboard",
    "roleType": "ADMIN",
    "isActive": true,
    "permissions": {
      "users_roles": "READ",
      "dashboard": "MANAGE",
      "leads": "MANAGE",
      "clients": "NONE",
      "billing": "READ",
      "settings": "NONE"
    },
    "createdAt": "2026-06-05T22:10:00Z",
    "updatedAt": "2026-06-05T22:10:00Z"
  }
}
```

**Error Response:** `400 Bad Request`

```json
{
  "success": false,
  "error": {
    "code": "INVALID_ROLE_NAME",
    "message": "Role name already exists",
    "details": null
  }
}
```

---

#### Get All Admin Roles

**GET** `/api/v1/admin/roles`

**Query Parameters:**

```
?page=1&limit=20&search=Sales&isActive=true
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "roles": [
      {
        "id": "uuid",
        "name": "Sales Manager",
        "description": "Can manage leads and view dashboard",
        "roleType": "ADMIN",
        "isActive": true,
        "permissionCount": 6,
        "createdAt": "2026-06-05T22:10:00Z",
        "updatedAt": "2026-06-05T22:10:00Z"
      },
      {
        "id": "uuid",
        "name": "Support Lead",
        "description": "Can manage clients",
        "roleType": "ADMIN",
        "isActive": true,
        "permissionCount": 6,
        "createdAt": "2026-06-05T20:00:00Z",
        "updatedAt": "2026-06-05T20:00:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "limit": 20,
      "total": 2,
      "totalPages": 1
    }
  }
}
```

---

#### Get Admin Role by ID

**GET** `/api/v1/admin/roles/{roleId}`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "id": "uuid",
    "name": "Sales Manager",
    "description": "Can manage leads and view dashboard",
    "roleType": "ADMIN",
    "isActive": true,
    "permissions": {
      "users_roles": "READ",
      "dashboard": "MANAGE",
      "leads": "MANAGE",
      "clients": "NONE",
      "billing": "READ",
      "settings": "NONE"
    },
    "usersCount": 5,
    "createdAt": "2026-06-05T22:10:00Z",
    "updatedAt": "2026-06-05T22:10:00Z"
  }
}
```

---

#### Update Admin Role

**PUT** `/api/v1/admin/roles/{roleId}`

**Request Body:**

```json
{
  "name": "Senior Sales Manager",
  "description": "Can manage leads, view dashboard, and manage clients",
  "permissions": {
    "users_roles": "READ",
    "dashboard": "MANAGE",
    "leads": "MANAGE",
    "clients": "MANAGE",
    "billing": "READ",
    "settings": "NONE"
  }
}
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "id": "uuid",
    "name": "Senior Sales Manager",
    "description": "Can manage leads, view dashboard, and manage clients",
    "permissions": {
      "users_roles": "READ",
      "dashboard": "MANAGE",
      "leads": "MANAGE",
      "clients": "MANAGE",
      "billing": "READ",
      "settings": "NONE"
    },
    "updatedAt": "2026-06-05T22:15:00Z"
  }
}
```

---

#### Delete Admin Role

**DELETE** `/api/v1/admin/roles/{roleId}`

**Response:** `200 OK`

```json
{
  "success": true,
  "message": "Admin role deleted successfully",
  "data": {
    "id": "uuid",
    "name": "Sales Manager"
  }
}
```

**Error:** `400 Bad Request` (if role has users assigned)

```json
{
  "success": false,
  "error": {
    "code": "ROLE_IN_USE",
    "message": "Cannot delete role. 5 users are assigned to this role.",
    "affectedUsers": 5
  }
}
```

---

### 2. Admin Users Management

#### Create Admin User

**POST** `/api/v1/admin/users`

**Request Body:**

```json
{
  "firstName": "John",
  "lastName": "Doe",
  "email": "john.doe@company.com",
  "adminRoleId": "uuid",
  "sendInvitation": true
}
```

**Response:** `201 Created`

```json
{
  "success": true,
  "data": {
    "id": "uuid",
    "firstName": "John",
    "lastName": "Doe",
    "email": "john.doe@company.com",
    "userType": "ADMIN",
    "adminRole": {
      "id": "uuid",
      "name": "Sales Manager",
      "permissions": {
        "users_roles": "READ",
        "dashboard": "MANAGE",
        "leads": "MANAGE",
        "clients": "NONE",
        "billing": "READ",
        "settings": "NONE"
      }
    },
    "status": "PENDING_ACTIVATION",
    "keycloakId": null,
    "createdAt": "2026-06-05T22:10:00Z",
    "createdBy": "uuid"
  }
}
```

---

#### Get All Admin Users

**GET** `/api/v1/admin/users`

**Query Parameters:**

```
?page=1&limit=20&search=john&roleId=uuid&isActive=true
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "users": [
      {
        "id": "uuid",
        "firstName": "John",
        "lastName": "Doe",
        "email": "john.doe@company.com",
        "userType": "ADMIN",
        "adminRole": {
          "id": "uuid",
          "name": "Sales Manager"
        },
        "isActive": true,
        "lastLogin": "2026-06-05T10:30:00Z",
        "createdAt": "2026-06-05T22:10:00Z"
      }
    ],
    "pagination": {
      "page": 1,
      "limit": 20,
      "total": 1,
      "totalPages": 1
    }
  }
}
```

---

#### Get Admin User by ID

**GET** `/api/v1/admin/users/{userId}`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "id": "uuid",
    "firstName": "John",
    "lastName": "Doe",
    "email": "john.doe@company.com",
    "userType": "ADMIN",
    "status": "ACTIVE",
    "adminRole": {
      "id": "uuid",
      "name": "Sales Manager",
      "description": "Can manage leads and view dashboard",
      "permissions": {
        "users_roles": "READ",
        "dashboard": "MANAGE",
        "leads": "MANAGE",
        "clients": "NONE",
        "billing": "READ",
        "settings": "NONE"
      }
    },
    "isActive": true,
    "keycloakId": "keycloak-uuid",
    "lastLogin": "2026-06-05T10:30:00Z",
    "createdAt": "2026-06-05T22:10:00Z",
    "createdBy": "uuid"
  }
}
```

---

#### Update Admin User

**PUT** `/api/v1/admin/users/{userId}`

**Request Body:**

```json
{
  "firstName": "John",
  "lastName": "Smith",
  "email": "john.smith@company.com",
  "adminRoleId": "uuid",
  "isActive": true
}
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "id": "uuid",
    "firstName": "John",
    "lastName": "Smith",
    "email": "john.smith@company.com",
    "adminRole": {
      "id": "uuid",
      "name": "Sales Manager"
    },
    "updatedAt": "2026-06-05T22:20:00Z"
  }
}
```

---

#### Delete Admin User

**DELETE** `/api/v1/admin/users/{userId}`

**Response:** `200 OK`

```json
{
  "success": true,
  "message": "Admin user deleted successfully",
  "data": {
    "id": "uuid",
    "email": "john.doe@company.com"
  }
}
```

---

#### Change Admin User Role

**PATCH** `/api/v1/admin/users/{userId}/role`

**Request Body:**

```json
{
  "adminRoleId": "uuid"
}
```

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "userId": "uuid",
    "previousRole": {
      "id": "uuid",
      "name": "Sales Manager"
    },
    "newRole": {
      "id": "uuid",
      "name": "Senior Sales Manager"
    },
    "changedAt": "2026-06-05T22:25:00Z"
  }
}
```

---

### 3. Module Permissions Management

#### Get Available Modules

**GET** `/api/v1/admin/modules`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "modules": [
      {
        "id": "users_roles",
        "name": "Users & Roles",
        "description": "User and role management",
        "icon": "users"
      },
      {
        "id": "dashboard",
        "name": "Dashboard",
        "description": "Dashboard and analytics",
        "icon": "chart"
      },
      {
        "id": "leads",
        "name": "Leads",
        "description": "Lead management",
        "icon": "target"
      },
      {
        "id": "clients",
        "name": "Clients",
        "description": "Client management",
        "icon": "briefcase"
      },
      {
        "id": "billing",
        "name": "Billing",
        "description": "Billing management",
        "icon": "credit-card"
      },
      {
        "id": "settings",
        "name": "Settings",
        "description": "System settings",
        "icon": "cog"
      }
    ]
  }
}
```

---

#### Get Permission Levels

**GET** `/api/v1/admin/permission-levels`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "levels": [
      {
        "value": "NONE",
        "label": "No Access",
        "description": "User cannot access this module"
      },
      {
        "value": "READ",
        "label": "Read Only",
        "description": "User can view module data"
      },
      {
        "value": "MANAGE",
        "label": "Manage",
        "description": "User can create, read, update, and delete"
      }
    ]
  }
}
```

---

### 4. Client Roles Management

#### Get All Client Roles (Fixed)

**GET** `/api/v1/admin/client-roles`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "roles": [
      {
        "id": "uuid",
        "name": "CLIENT_OWNER",
        "description": "Client organization owner - can manage organization and create sub-users",
        "roleLevel": 1,
        "isActive": true,
        "permissions": {
          "scope": "ORGANIZATION",
          "canCreateUsers": true,
          "canManageOrganization": true,
          "canViewBilling": true
        }
      },
      {
        "id": "uuid",
        "name": "CLIENT_ADMIN",
        "description": "Client administrator - can manage organization and users",
        "roleLevel": 2,
        "isActive": true,
        "permissions": {
          "scope": "ORGANIZATION",
          "canCreateUsers": true,
          "canManageOrganization": false,
          "canViewBilling": false
        }
      },
      {
        "id": "uuid",
        "name": "CLIENT_READ_ONLY",
        "description": "Client read-only user - view-only access",
        "roleLevel": 3,
        "isActive": true,
        "permissions": {
          "scope": "ORGANIZATION",
          "canCreateUsers": false,
          "canManageOrganization": false,
          "canViewBilling": false
        }
      }
    ]
  }
}
```

---

### 5. Client User Management (via Admin)

#### Create Client User (by Admin)

**POST** `/api/v1/admin/clients/{clientId}/users`

**Request Body:**

```json
{
  "firstName": "Jane",
  "lastName": "Smith",
  "email": "jane@client.com",
  "clientRoleId": "uuid",
  "sendInvitation": true
}
```

**Response:** `201 Created`

```json
{
  "success": true,
  "data": {
    "id": "uuid",
    "firstName": "Jane",
    "lastName": "Smith",
    "email": "jane@client.com",
    "userType": "CLIENT_ADMIN",
    "clientRole": {
      "id": "uuid",
      "name": "CLIENT_ADMIN"
    },
    "organizationId": "uuid",
    "status": "PENDING_ACTIVATION",
    "createdAt": "2026-06-05T22:10:00Z"
  }
}
```

---

#### Get Client Users (by Admin)

**GET** `/api/v1/admin/clients/{clientId}/users`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "users": [
      {
        "id": "uuid",
        "firstName": "Jane",
        "lastName": "Smith",
        "email": "jane@client.com",
        "userType": "CLIENT_ADMIN",
        "clientRole": {
          "id": "uuid",
          "name": "CLIENT_ADMIN"
        },
        "isActive": true,
        "lastLogin": "2026-06-05T10:30:00Z",
        "createdAt": "2026-06-05T22:10:00Z"
      }
    ]
  }
}
```

---

### 6. Current User Endpoints

#### Get Current Admin User with Permissions

**GET** `/api/v1/user/me`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "id": "uuid",
    "firstName": "John",
    "lastName": "Doe",
    "email": "john.doe@company.com",
    "userType": "ADMIN",
    "adminRole": {
      "id": "uuid",
      "name": "Sales Manager",
      "permissions": {
        "users_roles": "READ",
        "dashboard": "MANAGE",
        "leads": "MANAGE",
        "clients": "NONE",
        "billing": "READ",
        "settings": "NONE"
      }
    },
    "canAccess": {
      "users_roles": true,
      "dashboard": true,
      "leads": true,
      "clients": false,
      "billing": true,
      "settings": false
    }
  }
}
```

---

#### Check Permission for Module

**GET** `/api/v1/user/permissions/{module}`

**Response:** `200 OK`

```json
{
  "success": true,
  "data": {
    "module": "leads",
    "permission": "MANAGE",
    "hasAccess": true,
    "canRead": true,
    "canWrite": true,
    "canDelete": true
  }
}
```

---

## Permission Matrix Reference

### Admin Role Permission Matrix

| Module      | NONE        | READ      | MANAGE                       |
| ----------- | ----------- | --------- | ---------------------------- |
| users_roles | View denied | View only | Create, Read, Update, Delete |
| dashboard   | View denied | View only | View + Modify                |
| leads       | View denied | View only | Create, Read, Update, Delete |
| clients     | View denied | View only | Create, Read, Update, Delete |
| billing     | View denied | View only | Manage billing               |
| settings    | View denied | View only | Modify settings              |

### Client Role Permissions (Fixed)

| Role             | Organization | Billing | Users  | View                               |
| ---------------- | ------------ | ------- | ------ | ---------------------------------- |
| CLIENT_OWNER     | MANAGE       | VIEW    | MANAGE | All subscribed modules             |
| CLIENT_ADMIN     | NONE         | NONE    | MANAGE | All subscribed modules             |
| CLIENT_READ_ONLY | NONE         | NONE    | NONE   | All subscribed modules (READ only) |

---

## Error Codes

```
INVALID_ROLE_NAME          - Role name already exists
ROLE_IN_USE                - Role cannot be deleted (users assigned)
INVALID_PERMISSION_LEVEL   - Invalid permission level
USER_NOT_FOUND             - User does not exist
ROLE_NOT_FOUND             - Role does not exist
UNAUTHORIZED               - User lacks permission
INVALID_MODULE             - Invalid module name
DUPLICATE_EMAIL            - Email already exists
```

---

## Authorization Rules

### Admin Endpoints (Requires SUPERUSER or ADMIN with users_roles:MANAGE)

- POST /api/v1/admin/roles ✓
- PUT /api/v1/admin/roles/{roleId} ✓
- DELETE /api/v1/admin/roles/{roleId} ✓
- POST /api/v1/admin/users ✓
- PUT /api/v1/admin/users/{userId} ✓
- DELETE /api/v1/admin/users/{userId} ✓

### Read-Only Admin Endpoints (Requires users_roles:READ or users_roles:MANAGE)

- GET /api/v1/admin/roles ✓
- GET /api/v1/admin/roles/{roleId} ✓
- GET /api/v1/admin/users ✓
- GET /api/v1/admin/users/{userId} ✓

### Module-Specific Access

Users can access module endpoints only if they have READ or MANAGE permission:

```
/api/v1/dashboard/*      → Requires dashboard:READ or dashboard:MANAGE
/api/v1/leads/*          → Requires leads:READ or leads:MANAGE
/api/v1/clients/*        → Requires clients:READ or clients:MANAGE
/api/v1/billing/*        → Requires billing:READ or billing:MANAGE
```

---

## Implementation Notes

1. **Role-Based Middleware**: Implement middleware to check permissions before each request
2. **Token Claims**: Include `adminRole` and `permissions` in JWT token for faster checks
3. **Audit Logging**: Log all role/permission changes
4. **Keycloak Integration**: Sync admin roles with Keycloak groups
5. **Caching**: Cache role-permission mappings with TTL
6. **Validation**: Validate permission levels and module names against allowed values

---

## Example: Admin Role Creation Flow

```
1. POST /api/v1/admin/roles
   ├── Validate role name uniqueness
   ├── Validate all modules are valid
   ├── Validate permission levels
   ├── Create admin_roles record
   ├── Create admin_role_permissions records (one per module)
   └── Return created role with permissions

2. Middleware checks user permission:
   ├── Verify user is SUPERUSER or ADMIN
   ├── Check user has users_roles:MANAGE
   └── Allow/Deny request
```

---

## Example: Admin User Permission Check

```
1. User requests: GET /api/v1/leads
2. Middleware:
   ├── Extract admin_role_id from user record
   ├── Query admin_role_permissions for 'leads' module
   ├── Check permission_level is 'READ' or 'MANAGE'
   ├── If yes → Allow request
   └── If no → Return 403 Forbidden

3. Response includes:
   ├── Module data user can access
   └── Action buttons based on permission level
```
