# Agent 365 Backend — Day 3 Identity + Day 4 RBAC

## Requirements

- Go 1.26.x (matches `go.mod`)
- MySQL 8.x compatible service
- Redis 7.x

## Configuration

Copy `.env.example` values into your PowerShell process or deployment secret manager. Viper reads environment variables with the `AGENT365_` prefix; it does not load `.env` automatically.

```powershell
$env:AGENT365_MYSQL_HOST = "your-mysql-host"
$env:AGENT365_MYSQL_PORT = "3306"
$env:AGENT365_MYSQL_USERNAME = "your-db-user"
$env:AGENT365_MYSQL_PASSWORD = "your-db-password"
$env:AGENT365_MYSQL_DATABASE = "agent365"
$env:AGENT365_REDIS_HOST = "127.0.0.1"
$env:AGENT365_REDIS_PORT = "6379"
$env:AGENT365_AUTH_JWT_SECRET = "replace-with-a-random-secret-at-least-32-characters"
```

Use a newly generated JWT secret. Never commit production credentials. The previous database password and JWT secret that appeared in the supplied archive should be rotated before reuse.

## Database migrations

Run these scripts against the `agent365` database, in order, after backing up the database:

1. `migrations/003_identity.sql` — users, tenants, tenant_members.
2. `migrations/004_rbac.sql` — roles, permissions and relation tables.

Both scripts use `CREATE TABLE IF NOT EXISTS`; inspect existing schemas before applying if the tables already exist. These scripts do not modify the Eino RAG database.

## Run

Run commands from this directory (`backend`):

```powershell
go mod tidy
go mod verify
go test ./...
go run ./cmd/server
```

## Main endpoints

- `POST /api/v1/auth/register`
- `POST /api/v1/auth/login`
- `GET /api/v1/auth/me` (JWT)
- `GET /api/v1/tenants/current` (JWT)
- `GET /api/v1/rbac/roles` (JWT + `role:read`)
- `POST /api/v1/rbac/roles` (JWT + `role:create`)
- `PUT /api/v1/rbac/roles/:id` (JWT + `role:update`)
- `DELETE /api/v1/rbac/roles/:id` (JWT + `role:delete`)
- `GET /api/v1/rbac/permissions` (JWT + `role:read`)
- `PUT /api/v1/rbac/roles/:id/permissions` (JWT + `role:assign`)
- `PUT /api/v1/rbac/users/:id/roles` (JWT + `role:assign`)
- `GET /api/v1/rbac/users/:id/roles` (JWT + `role:read`)

## Bootstrap first tenant owner

After registering the first account, obtain its `user_id` and `tenant_id`, then run the following SQL with the real IDs. This grants the first owner all currently seeded permissions. Protect this operation and do not expose it as a public API.

```sql
SET @tenant_id = 1;
SET @user_id = 1;

INSERT INTO sys_roles (tenant_id, name, code, description, status)
VALUES (@tenant_id, '租户管理员', 'tenant_admin', '租户初始管理员角色', 1)
ON DUPLICATE KEY UPDATE id = LAST_INSERT_ID(id);
SET @role_id = LAST_INSERT_ID();

INSERT IGNORE INTO sys_role_permissions (role_id, permission_id)
SELECT @role_id, id FROM sys_permissions;

INSERT IGNORE INTO sys_user_roles (tenant_id, user_id, role_id)
VALUES (@tenant_id, @user_id, @role_id);
```

## Important notes

- RBAC permission middleware depends on the Day 3 JWT middleware setting `user_id` and `tenant_id` as `uint64` values. This project now does that centrally.
- Role records are soft-deleted. Their user-role and role-permission links are removed in the same transaction.
- User-role assignment verifies that the target user is an active member of the current tenant.
- This is a development baseline. Before production, add audit logs, rate limiting, TLS, CSRF/CORS policy as appropriate, token revocation/rotation, and stronger bootstrap/admin safeguards.
