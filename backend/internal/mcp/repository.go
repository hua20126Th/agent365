package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// CreateServer 创建 MCP Server。
func (r *Repository) CreateServer(ctx context.Context, server *Server) error {
	return r.db.WithContext(ctx).Create(server).Error
}

// GetServer 根据租户和 Server ID 查询 Server。
func (r *Repository) GetServer(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
) (*Server, error) {
	var server Server

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, serverID).
		First(&server).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrServerNotFound
	}
	if err != nil {
		return nil, err
	}

	return &server, nil
}

// ListServers 查询租户下的 MCP Server。
func (r *Repository) ListServers(
	ctx context.Context,
	tenantID uint64,
	offset int,
	limit int,
) ([]Server, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	var servers []Server

	err := r.db.WithContext(ctx).
		Where("tenant_id = ?", tenantID).
		Order("id DESC").
		Offset(offset).
		Limit(limit).
		Find(&servers).Error

	return servers, err
}

// UpdateServer 更新 MCP Server。
// encryptedCredentials 为 nil 时保留原有凭证。
func (r *Repository) UpdateServer(
	ctx context.Context,
	input UpdateServerInput,
	encryptedCredentials *string,
) error {
	updates := make(map[string]interface{})

	if input.Name != nil {
		updates["name"] = *input.Name
	}
	if input.Description != nil {
		updates["description"] = *input.Description
	}
	if input.Endpoint != nil {
		updates["endpoint"] = *input.Endpoint
	}
	if input.AuthType != nil {
		updates["auth_type"] = *input.AuthType
	}
	if input.ConnectionConfig != nil {
		updates["connection_config"] = *input.ConnectionConfig
	}
	if input.Credentials != nil && encryptedCredentials != nil {
		updates["encrypted_credentials"] = *encryptedCredentials
	}
	if input.Status != nil {
		updates["status"] = *input.Status
	}

	if len(updates) == 0 {
		return nil
	}

	result := r.db.WithContext(ctx).
		Model(&Server{}).
		Where("tenant_id = ? AND id = ?", input.TenantID, input.ID).
		Updates(updates)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrServerNotFound
	}

	return nil
}

// UpdateServerConnectionStatus 更新 Server 连接状态。
// 由连接测试逻辑调用。
func (r *Repository) UpdateServerConnectionStatus(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	status int8,
	lastError string,
) error {
	updates := map[string]interface{}{
		"connection_status": status,
		"last_error":        lastError,
	}

	if status == ConnectionStatusConnected {
		updates["last_connected_at"] = gorm.Expr("CURRENT_TIMESTAMP")
	}

	result := r.db.WithContext(ctx).
		Model(&Server{}).
		Where("tenant_id = ? AND id = ?", tenantID, serverID).
		Updates(updates)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrServerNotFound
	}

	return nil
}

// DeleteServer 软删除 Server 及其所属 Tools。
// 使用事务保证两类数据的删除操作一致。
func (r *Repository) DeleteServer(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var server Server

		err := tx.
			Where("tenant_id = ? AND id = ?", tenantID, serverID).
			First(&server).Error

		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrServerNotFound
		}
		if err != nil {
			return err
		}

		if err := tx.
			Where("tenant_id = ? AND server_id = ?", tenantID, serverID).
			Delete(&Tool{}).Error; err != nil {
			return err
		}

		if err := tx.Delete(&server).Error; err != nil {
			return err
		}

		return nil
	})
}

// CreateTool 创建 MCP Tool。
func (r *Repository) CreateTool(ctx context.Context, tool *Tool) error {
	// 先确认所属 Server 存在且属于当前租户。
	var server Server

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tool.TenantID, tool.ServerID).
		First(&server).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrServerNotFound
	}
	if err != nil {
		return err
	}

	return r.db.WithContext(ctx).Create(tool).Error
}

// GetTool 根据租户、Server ID 和 Tool ID 查询 Tool。
func (r *Repository) GetTool(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	toolID uint64,
) (*Tool, error) {
	var tool Tool

	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND server_id = ? AND id = ?",
			tenantID,
			serverID,
			toolID,
		).
		First(&tool).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrToolNotFound
	}
	if err != nil {
		return nil, err
	}

	return &tool, nil
}

// ListTools 查询指定 Server 下的 Tools。
func (r *Repository) ListTools(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	offset int,
	limit int,
) ([]Tool, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	var tools []Tool

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND server_id = ?", tenantID, serverID).
		Order("id ASC").
		Offset(offset).
		Limit(limit).
		Find(&tools).Error

	return tools, err
}

// UpdateTool 更新 Tool 的管理信息。
func (r *Repository) UpdateTool(
	ctx context.Context,
	input UpdateToolInput,
) error {
	updates := make(map[string]interface{})

	if input.Title != nil {
		updates["title"] = *input.Title
	}
	if input.Description != nil {
		updates["description"] = *input.Description
	}
	if input.IsEnabled != nil {
		updates["is_enabled"] = *input.IsEnabled
	}

	if len(updates) == 0 {
		return nil
	}

	result := r.db.WithContext(ctx).
		Model(&Tool{}).
		Where(
			"tenant_id = ? AND server_id = ? AND id = ?",
			input.TenantID,
			input.ServerID,
			input.ID,
		).
		Updates(updates)

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrToolNotFound
	}

	return nil
}

// DeleteTool 软删除指定 Tool。
func (r *Repository) DeleteTool(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	toolID uint64,
) error {
	result := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND server_id = ? AND id = ?",
			tenantID,
			serverID,
			toolID,
		).
		Delete(&Tool{})

	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrToolNotFound
	}

	return nil
}

// ToolSyncResult 表示一次远端 Tool 同步的统计结果。
type ToolSyncResult struct {
	Created   int `json:"created"`
	Updated   int `json:"updated"`
	Unchanged int `json:"unchanged"`
	Removed   int `json:"removed"`
}

// SyncDiscoveredTools 在单个事务中同步远端发现的全部 Tool。
// 不修改 Server 连接状态。
// 新工具默认禁用；定义变化的工具自动禁用；未变化的工具保留原启用状态。
// 远端已删除的工具进行软删除，之后重新出现时恢复原记录并要求重新审核。
func (r *Repository) SyncDiscoveredTools(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	discovered []DiscoveredTool,
) (ToolSyncResult, error) {
	return r.syncDiscoveredTools(ctx, tenantID, serverID, discovered, false)
}

// SyncDiscoveredToolsAndConnect 同步远端 Tool，
// 并在同一个事务中将 Server 标记为已连接。
func (r *Repository) SyncDiscoveredToolsAndConnect(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	discovered []DiscoveredTool,
) (ToolSyncResult, error) {
	return r.syncDiscoveredTools(ctx, tenantID, serverID, discovered, true)
}

// syncDiscoveredTools 是 Tool 同步的内部实现。
// markConnected 为 true 时，同步成功后在同一个事务中更新 Server 连接状态。
func (r *Repository) syncDiscoveredTools(
	ctx context.Context,
	tenantID uint64,
	serverID uint64,
	discovered []DiscoveredTool,
	markConnected bool,
) (ToolSyncResult, error) {
	var syncResult ToolSyncResult

	if tenantID == 0 || serverID == 0 {
		return syncResult, ErrInvalidInput
	}

	remoteByName := make(map[string]DiscoveredTool, len(discovered))

	for _, item := range discovered {
		if item.Name == "" || len(item.Name) > 150 {
			return syncResult, ErrInvalidInput
		}

		if _, exists := remoteByName[item.Name]; exists {
			return syncResult, ErrToolExists
		}

		if err := validateToolSchema(item.InputSchema); err != nil {
			return syncResult, err
		}

		if len(item.OutputSchema) > 0 && !json.Valid(item.OutputSchema) {
			return syncResult, ErrInvalidToolSchema
		}

		if len(item.Annotations) > 0 && !json.Valid(item.Annotations) {
			return syncResult, ErrInvalidInput
		}

		remoteByName[item.Name] = item
	}

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 锁定并验证 Server，确保同步操作始终属于当前租户。
		var server Server

		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, serverID).
			First(&server).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrServerNotFound
			}
			return err
		}

		// Unscoped 用于识别此前软删除的 Tool，避免重新发现时产生重复记录。
		var existingTools []Tool

		if err := tx.Unscoped().
			Where("tenant_id = ? AND server_id = ?", tenantID, serverID).
			Find(&existingTools).Error; err != nil {
			return err
		}

		existingByName := make(map[string]*Tool, len(existingTools))

		for i := range existingTools {
			existingByName[existingTools[i].ToolName] = &existingTools[i]
		}

		now := time.Now()
		seen := make(map[string]struct{}, len(remoteByName))

		for name, remote := range remoteByName {
			seen[name] = struct{}{}

			current, exists := existingByName[name]

			if !exists {
				tool := &Tool{
					TenantID:     tenantID,
					ServerID:     serverID,
					ToolName:     remote.Name,
					Title:        remote.Title,
					Description:  remote.Description,
					InputSchema:  remote.InputSchema,
					OutputSchema: remote.OutputSchema,
					Annotations:  remote.Annotations,
					IsEnabled:    false,
					DiscoveredAt: &now,
				}

				if err := tx.Create(tool).Error; err != nil {
					return err
				}

				syncResult.Created++
				continue
			}

			changed := !toolDefinitionsEqual(current, remote)
			wasDeleted := current.DeletedAt.Valid

			updates := map[string]interface{}{
				"discovered_at": now,
			}

			if changed || wasDeleted {
				updates["title"] = remote.Title
				updates["description"] = remote.Description
				updates["input_schema"] = remote.InputSchema
				updates["output_schema"] = nullableJSON(remote.OutputSchema)
				updates["annotations"] = nullableJSON(remote.Annotations)
				updates["is_enabled"] = false
				updates["deleted_at"] = nil
			}

			if err := tx.Unscoped().
				Model(&Tool{}).
				Where(
					"tenant_id = ? AND server_id = ? AND id = ?",
					tenantID,
					serverID,
					current.ID,
				).
				Updates(updates).Error; err != nil {
				return err
			}

			if changed || wasDeleted {
				syncResult.Updated++
			} else {
				syncResult.Unchanged++
			}
		}

		// 将本次远端清单中不存在的活动 Tool 软删除。
		for _, current := range existingTools {
			if current.DeletedAt.Valid {
				continue
			}

			if _, exists := seen[current.ToolName]; exists {
				continue
			}

			if err := tx.
				Where(
					"tenant_id = ? AND server_id = ? AND id = ?",
					tenantID,
					serverID,
					current.ID,
				).
				Delete(&Tool{}).Error; err != nil {
				return err
			}

			syncResult.Removed++
		}

		// Tool 同步成功后，在同一事务中更新 Server 连接状态。
		if markConnected {
			result := tx.Model(&Server{}).
				Where("tenant_id = ? AND id = ?", tenantID, serverID).
				Updates(map[string]interface{}{
					"connection_status": ConnectionStatusConnected,
					"last_error":        "",
					"last_connected_at": gorm.Expr("CURRENT_TIMESTAMP"),
				})

			if result.Error != nil {
				return result.Error
			}

			if result.RowsAffected == 0 {
				return ErrServerNotFound
			}
		}

		return nil
	})

	if err != nil {
		return ToolSyncResult{}, err
	}

	return syncResult, nil
}

// toolDefinitionsEqual 比较远端 Tool 的定义，不比较本地启用状态。
func toolDefinitionsEqual(current *Tool, remote DiscoveredTool) bool {
	if current.Title != remote.Title ||
		current.Description != remote.Description {
		return false
	}

	return jsonEqual(current.InputSchema, remote.InputSchema) &&
		jsonEqual(current.OutputSchema, remote.OutputSchema) &&
		jsonEqual(current.Annotations, remote.Annotations)
}

// jsonEqual 比较两个 JSON 文档的语义内容。
func jsonEqual(left, right json.RawMessage) bool {
	if len(left) == 0 && len(right) == 0 {
		return true
	}

	if len(left) == 0 || len(right) == 0 {
		return false
	}

	var leftValue interface{}
	var rightValue interface{}

	if json.Unmarshal(left, &leftValue) != nil ||
		json.Unmarshal(right, &rightValue) != nil {
		return false
	}

	leftJSON, err := json.Marshal(leftValue)
	if err != nil {
		return false
	}

	rightJSON, err := json.Marshal(rightValue)
	if err != nil {
		return false
	}

	return bytes.Equal(leftJSON, rightJSON)
}

// nullableJSON 将空 JSON 转为 SQL NULL。
func nullableJSON(value json.RawMessage) interface{} {
	if len(value) == 0 {
		return nil
	}

	return value
}

// ---------------- MCP Execution Logs ----------------

// CreateExecutionLog 写入 MCP Tool 执行审计日志。
func (r *Repository) CreateExecutionLog(
	ctx context.Context,
	log *ExecutionLog,
) error {
	if r == nil || r.db == nil || log == nil {
		return ErrInvalidInput
	}

	if log.TenantID == 0 ||
		log.UserID == 0 ||
		log.ServerID == 0 ||
		log.ToolID == 0 {
		return ErrInvalidInput
	}

	if log.Status < ExecutionStatusSuccess ||
		log.Status > ExecutionStatusTimeout {
		return ErrInvalidInput
	}

	return r.db.WithContext(ctx).Create(log).Error
}

// executionLogQueryBuilder 构建统一的执行日志筛选条件。
// 列表查询和总数统计必须共用此方法。
func executionLogQueryBuilder(
	db *gorm.DB,
	query ExecutionLogQuery,
) *gorm.DB {
	tx := db.Model(&ExecutionLog{}).
		Where("tenant_id = ?", query.TenantID)

	if query.ServerID > 0 {
		tx = tx.Where("server_id = ?", query.ServerID)
	}

	if query.ToolID > 0 {
		tx = tx.Where("tool_id = ?", query.ToolID)
	}

	if query.Status != nil {
		tx = tx.Where("status = ?", *query.Status)
	}

	return tx
}

// normalizeExecutionLogPagination 统一处理分页参数。
func normalizeExecutionLogPagination(query *ExecutionLogQuery) {
	if query.Offset < 0 {
		query.Offset = 0
	}

	if query.Limit <= 0 {
		query.Limit = 20
	}

	if query.Limit > 100 {
		query.Limit = 100
	}
}

// ListExecutionLogs 分页查询 MCP Tool 执行审计日志。
func (r *Repository) ListExecutionLogs(
	ctx context.Context,
	query ExecutionLogQuery,
) ([]ExecutionLog, error) {
	if r == nil || r.db == nil || query.TenantID == 0 {
		return nil, ErrInvalidInput
	}

	normalizeExecutionLogPagination(&query)

	var logs []ExecutionLog

	err := executionLogQueryBuilder(
		r.db.WithContext(ctx),
		query,
	).
		Order("id DESC").
		Offset(query.Offset).
		Limit(query.Limit).
		Find(&logs).Error

	if err != nil {
		return nil, err
	}

	if logs == nil {
		logs = make([]ExecutionLog, 0)
	}

	return logs, nil
}

// CountExecutionLogs 统计符合筛选条件的执行审计日志总数。
func (r *Repository) CountExecutionLogs(
	ctx context.Context,
	query ExecutionLogQuery,
) (int64, error) {
	if r == nil || r.db == nil || query.TenantID == 0 {
		return 0, ErrInvalidInput
	}

	var total int64

	err := executionLogQueryBuilder(
		r.db.WithContext(ctx),
		query,
	).Count(&total).Error

	return total, err
}
