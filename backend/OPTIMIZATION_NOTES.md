# Day 3 + Day 4 优化说明

本版本以用户上传的 backend 项目为基础进行修改，保留原有目录和基础设施模块。

## 已调整

1. `identity.AuthMiddleware` 验证 JWT 后，统一写入 `agent365_identity`、`user_id`、`tenant_id`；RBAC 与 Day 3 使用同一份身份信息。
2. `server.NewRouter` 负责注册 Identity 路由，并创建真正经过 JWT 中间件保护的 RBAC 路由组；不再由 `main.go` 重复注册 Identity。
3. 保留 `middleware.PermissionChecker` 接口解耦，避免 `middleware` 与 `rbac` 循环依赖。
4. RBAC 更新角色支持部分字段更新；不传 `status` 不会意外禁用角色。
5. 角色更新检查 `RowsAffected`；角色删除在事务中清理关联数据并软删除角色。
6. 分配用户角色前校验目标用户是当前租户有效成员；权限检查也要求用户具有有效租户成员关系。
7. 权限 ID、角色 ID 检查重复和无效值，关联数据批量写入。
8. 增加 Day 3 Identity 和 Day 4 RBAC SQL migration。
9. 移除配置文件中上传包内的数据库密码和源码中的 JWT Secret，统一通过 `AGENT365_*` 环境变量提供。
10. Dockerfile、README 的 Go 版本统一到 Go 1.26 系列。

## 运行前必须设置

至少设置：

- `AGENT365_MYSQL_HOST`
- `AGENT365_MYSQL_PORT`
- `AGENT365_MYSQL_USERNAME`
- `AGENT365_MYSQL_PASSWORD`
- `AGENT365_MYSQL_DATABASE`
- `AGENT365_REDIS_HOST`
- `AGENT365_REDIS_PORT`
- `AGENT365_AUTH_JWT_SECRET`（至少 32 个字符）

原上传压缩包中包含真实数据库凭据和 JWT Secret。请先在对应服务端轮换这些凭据，再使用本版本配置。

## 数据库迁移

在确认目标为 `agent365` 数据库并备份后，按顺序执行：

1. `migrations/003_identity.sql`
2. `migrations/004_rbac.sql`

若 Day 3 的表已经存在，`CREATE TABLE IF NOT EXISTS` 不会改造已有表结构。请先核对现有字段和索引与 SQL 一致，不要直接假设已有表结构完全匹配。

## 验证限制

已对修改后的 Go 文件执行 `gofmt`。当前执行环境只有 Go 1.23.2，项目 `go.mod` 要求 Go 1.26.0，且无法联网下载对应 toolchain，因此这里无法完成 `go test ./...`。请在安装 Go 1.26.x 的本机执行完整编译与测试。
