package agent

import (
	"context"
	"encoding/json"
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Repository Agent 数据访问层。
type Repository struct {
	db *gorm.DB
}

// NewRepository 创建 Agent Repository。
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// AgentListFilter Agent 列表查询条件。
type AgentListFilter struct {
	TenantID uint64
	Keyword  string
	Status   *AgentStatus
	Page     int
	PageSize int
}

// AgentListResult Agent 列表查询结果。
type AgentListResult struct {
	Items      []Agent `json:"items"`
	Total      int64   `json:"total"`
	Page       int     `json:"page"`
	PageSize   int     `json:"page_size"`
	TotalPages int64   `json:"total_pages"`
}

// CreateWithDraft 在一个事务中创建 Agent 和初始草稿版本。
//
// 执行顺序：
// 1. 创建 Agent。
// 2. 创建初始 Draft。
// 3. 更新 Agent.current_draft_version_id。
//
// 任意步骤失败，整个事务回滚。
func (r *Repository) CreateWithDraft(
	ctx context.Context,
	agent *Agent,
	draft *AgentVersion,
) error {
	if agent == nil || draft == nil {
		return errors.New("agent或draft不能为空")
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(agent).Error; err != nil {
			return err
		}

		draft.TenantID = agent.TenantID
		draft.AgentID = agent.ID
		draft.CreatedBy = agent.CreatedBy

		if err := tx.Create(draft).Error; err != nil {
			return err
		}

		result := tx.Model(&Agent{}).
			Where("tenant_id = ? AND id = ?", agent.TenantID, agent.ID).
			Update("current_draft_version_id", draft.ID)

		if result.Error != nil {
			return result.Error
		}

		if result.RowsAffected != 1 {
			return errors.New("更新Agent草稿版本指针失败")
		}

		agent.CurrentDraftVersionID = &draft.ID

		return nil
	})
}

// GetByID 根据租户 ID 和 Agent ID 查询 Agent。
func (r *Repository) GetByID(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*Agent, error) {
	var item Agent

	err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, agentID).
		First(&item).Error

	if err != nil {
		return nil, err
	}

	return &item, nil
}

// GetDraftVersion 获取 Agent 当前草稿版本。
func (r *Repository) GetDraftVersion(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) (*AgentVersion, error) {
	var item Agent

	if err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, agentID).
		First(&item).Error; err != nil {
		return nil, err
	}

	if item.CurrentDraftVersionID == nil ||
		*item.CurrentDraftVersionID == 0 {
		return nil, gorm.ErrRecordNotFound
	}

	var version AgentVersion

	err := r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND agent_id = ? AND id = ? AND status = ?",
			tenantID,
			agentID,
			*item.CurrentDraftVersionID,
			AgentVersionStatusDraft,
		).
		First(&version).Error

	if err != nil {
		return nil, err
	}

	return &version, nil
}

// UpdateDraftVersion 更新 Agent 当前草稿版本。
// 通过锁定 Agent 和 Version，避免并发更新与发布造成版本错乱。
func (r *Repository) UpdateDraftVersion(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
	updates map[string]interface{},
) (*AgentVersion, error) {
	if len(updates) == 0 {
		return nil, errors.New("没有需要更新的草稿配置")
	}

	var version AgentVersion

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 锁定 Agent，确保草稿指针在本事务内稳定。
		var item Agent

		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, agentID).
			First(&item).Error; err != nil {
			return err
		}

		if item.CurrentDraftVersionID == nil ||
			*item.CurrentDraftVersionID == 0 {
			return gorm.ErrRecordNotFound
		}

		// 2. 锁定当前草稿版本。
		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND agent_id = ? AND id = ? AND status = ?",
				tenantID,
				agentID,
				*item.CurrentDraftVersionID,
				AgentVersionStatusDraft,
			).
			First(&version).Error; err != nil {
			return err
		}

		// 3. 只更新当前 Draft。
		result := tx.Model(&AgentVersion{}).
			Where(
				"tenant_id = ? AND agent_id = ? AND id = ? AND status = ?",
				tenantID,
				agentID,
				version.ID,
				AgentVersionStatusDraft,
			).
			Updates(updates)

		if result.Error != nil {
			return result.Error
		}

		// 4. 读取更新后的配置。
		return tx.
			Where(
				"tenant_id = ? AND agent_id = ? AND id = ?",
				tenantID,
				agentID,
				version.ID,
			).
			First(&version).Error
	})

	if err != nil {
		return nil, err
	}

	return &version, nil
}

// List 分页查询 Agent。
func (r *Repository) List(
	ctx context.Context,
	filter AgentListFilter,
) (*AgentListResult, error) {
	query := r.db.WithContext(ctx).
		Model(&Agent{}).
		Where("tenant_id = ?", filter.TenantID)

	if filter.Keyword != "" {
		keyword := "%" + filter.Keyword + "%"
		query = query.Where(
			"(name LIKE ? OR description LIKE ?)",
			keyword,
			keyword,
		)
	}

	if filter.Status != nil {
		query = query.Where("status = ?", *filter.Status)
	}

	var total int64

	if err := query.Count(&total).Error; err != nil {
		return nil, err
	}

	offset := (filter.Page - 1) * filter.PageSize

	var items []Agent

	err := query.
		Order("created_at DESC").
		Order("id DESC").
		Offset(offset).
		Limit(filter.PageSize).
		Find(&items).Error

	if err != nil {
		return nil, err
	}

	totalPages := total / int64(filter.PageSize)
	if total%int64(filter.PageSize) != 0 {
		totalPages++
	}

	return &AgentListResult{
		Items:      items,
		Total:      total,
		Page:       filter.Page,
		PageSize:   filter.PageSize,
		TotalPages: totalPages,
	}, nil
}

// Update 更新 Agent 基本信息。
//
// updates 由 Service 层构造，禁止直接透传客户端任意字段。
func (r *Repository) Update(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
	updates map[string]interface{},
) error {
	if len(updates) == 0 {
		return errors.New("没有需要更新的字段")
	}

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item Agent

		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, agentID).
			First(&item).Error; err != nil {
			return err
		}

		result := tx.Model(&Agent{}).
			Where("tenant_id = ? AND id = ?", tenantID, agentID).
			Updates(updates)

		return result.Error
	})
}

// SoftDelete 软删除 Agent。
func (r *Repository) SoftDelete(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var item Agent

		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, agentID).
			First(&item).Error; err != nil {
			return err
		}

		return tx.Delete(&item).Error
	})
}

// ListKnowledgeBindings 查询 Agent 当前草稿版本绑定的知识库。
// 只返回当前 Draft 的绑定，不读取已发布版本的绑定。
func (r *Repository) ListKnowledgeBindings(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) ([]AgentVersionKnowledgeBinding, error) {
	version, err := r.GetDraftVersion(ctx, tenantID, agentID)
	if err != nil {
		return nil, err
	}

	var bindings []AgentVersionKnowledgeBinding

	err = r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND version_id = ?",
			tenantID,
			version.ID,
		).
		Order("id ASC").
		Find(&bindings).Error

	if err != nil {
		return nil, err
	}

	if bindings == nil {
		bindings = []AgentVersionKnowledgeBinding{}
	}

	return bindings, nil
}

// ReplaceKnowledgeBindings 整体替换 Agent 当前草稿版本的知识库绑定。
// 通过事务锁定 Agent 和 Draft Version，避免绑定操作与版本发布并发冲突。
// knowledgeBaseIDs 为空时，清空当前 Draft 的全部知识库绑定。
func (r *Repository) ReplaceKnowledgeBindings(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
	knowledgeBaseIDs []uint64,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 锁定 Agent，确保当前 Draft 指针稳定。
		var item Agent

		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, agentID).
			First(&item).Error; err != nil {
			return err
		}

		if item.CurrentDraftVersionID == nil ||
			*item.CurrentDraftVersionID == 0 {
			return gorm.ErrRecordNotFound
		}

		// 2. 锁定当前 Draft Version。
		var version AgentVersion

		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND agent_id = ? AND id = ? AND status = ?",
				tenantID,
				agentID,
				*item.CurrentDraftVersionID,
				AgentVersionStatusDraft,
			).
			First(&version).Error; err != nil {
			return err
		}

		// 3. 删除当前 Draft 原有的知识库绑定。
		if err := tx.
			Where(
				"tenant_id = ? AND version_id = ?",
				tenantID,
				version.ID,
			).
			Delete(&AgentVersionKnowledgeBinding{}).Error; err != nil {
			return err
		}

		// 4. 去重，避免违反数据库唯一约束。
		uniqueIDs := make([]uint64, 0, len(knowledgeBaseIDs))
		seen := make(map[uint64]struct{}, len(knowledgeBaseIDs))

		for _, id := range knowledgeBaseIDs {
			if id == 0 {
				return ErrInvalidInput
			}

			if _, exists := seen[id]; exists {
				continue
			}

			seen[id] = struct{}{}
			uniqueIDs = append(uniqueIDs, id)
		}

		// 5. 写入新的绑定记录。
		for _, knowledgeBaseID := range uniqueIDs {
			binding := AgentVersionKnowledgeBinding{
				TenantID:        tenantID,
				VersionID:       version.ID,
				KnowledgeBaseID: knowledgeBaseID,
			}

			if err := tx.Create(&binding).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

// ListToolBindings 查询 Agent 当前草稿版本绑定的 MCP 工具。
// 只读取当前 Draft，不读取已发布版本。
func (r *Repository) ListToolBindings(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
) ([]AgentVersionToolBinding, error) {
	version, err := r.GetDraftVersion(ctx, tenantID, agentID)
	if err != nil {
		return nil, err
	}

	var bindings []AgentVersionToolBinding

	err = r.db.WithContext(ctx).
		Where(
			"tenant_id = ? AND version_id = ?",
			tenantID,
			version.ID,
		).
		Order("id ASC").
		Find(&bindings).Error

	if err != nil {
		return nil, err
	}

	if bindings == nil {
		bindings = []AgentVersionToolBinding{}
	}

	return bindings, nil
}

// ReplaceToolBindings 整体替换 Agent 当前草稿版本的 MCP 工具绑定。
// 通过事务锁定 Agent 和 Draft Version，避免绑定操作与版本发布并发冲突。
// bindings 为空时，清空当前 Draft 的全部工具绑定。
func (r *Repository) ReplaceToolBindings(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
	bindings []AgentVersionToolBinding,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 锁定 Agent，确保当前 Draft 指针稳定。
		var item Agent

		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, agentID).
			First(&item).Error; err != nil {
			return err
		}

		if item.CurrentDraftVersionID == nil ||
			*item.CurrentDraftVersionID == 0 {
			return gorm.ErrRecordNotFound
		}

		// 2. 锁定当前 Draft Version。
		var version AgentVersion

		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND agent_id = ? AND id = ? AND status = ?",
				tenantID,
				agentID,
				*item.CurrentDraftVersionID,
				AgentVersionStatusDraft,
			).
			First(&version).Error; err != nil {
			return err
		}

		// 3. 删除当前 Draft 原有的工具绑定。
		if err := tx.
			Where(
				"tenant_id = ? AND version_id = ?",
				tenantID,
				version.ID,
			).
			Delete(&AgentVersionToolBinding{}).Error; err != nil {
			return err
		}

		// 4. 校验输入并按 ToolID 去重。
		uniqueBindings := make([]AgentVersionToolBinding, 0, len(bindings))
		seen := make(map[uint64]struct{}, len(bindings))

		for _, binding := range bindings {
			if binding.ServerID == 0 ||
				binding.ToolID == 0 ||
				binding.ToolName == "" {
				return ErrInvalidInput
			}

			if _, exists := seen[binding.ToolID]; exists {
				continue
			}

			seen[binding.ToolID] = struct{}{}
			uniqueBindings = append(uniqueBindings, binding)
		}

		// 5. 写入新的工具绑定。
		for _, binding := range uniqueBindings {
			record := AgentVersionToolBinding{
				TenantID:   tenantID,
				VersionID:  version.ID,
				ServerID:   binding.ServerID,
				ToolID:     binding.ToolID,
				ToolName:   binding.ToolName,
				ToolPolicy: binding.ToolPolicy,
				IsEnabled:  binding.IsEnabled,
			}

			if err := tx.Create(&record).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

// UpdateDraftVersionSnapshotSections 在事务中更新 Draft Version 的多个 Snapshot 节点及节点字段。
//
// snapshotSections：完整替换指定节点，例如 harness。
// snapshotSectionFields：只更新指定节点中的字段，例如 prompt.template。
// updates：同时更新的 AgentVersion 数据库字段，不允许直接传入 config_snapshot。
//
// 所有 Snapshot 修改均基于事务内锁定后读取的最新版本，避免并发配置更新互相覆盖。
func (r *Repository) UpdateDraftVersionSnapshotSections(
	ctx context.Context,
	tenantID uint64,
	agentID uint64,
	snapshotSections map[string]interface{},
	snapshotSectionFields map[string]map[string]interface{},
	updates map[string]interface{},
) (*AgentVersion, error) {
	if tenantID == 0 || agentID == 0 {
		return nil, ErrInvalidInput
	}

	// 预先检查参数，避免进入事务后才发现配置键无效。
	for key := range snapshotSections {
		if key == "" {
			return nil, ErrInvalidInput
		}
		if _, exists := snapshotSectionFields[key]; exists {
			// 同一节点不能同时执行完整替换和字段合并。
			return nil, ErrInvalidInput
		}
	}

	for key, fields := range snapshotSectionFields {
		if key == "" || len(fields) == 0 {
			return nil, ErrInvalidInput
		}
		for field := range fields {
			if field == "" {
				return nil, ErrInvalidInput
			}
		}
	}

	updateFields := make(map[string]interface{}, len(updates)+1)
	for key, value := range updates {
		if key == "" || key == "config_snapshot" {
			return nil, ErrInvalidInput
		}
		updateFields[key] = value
	}

	var version AgentVersion

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 1. 锁定 Agent，确保当前 Draft 指针稳定。
		var item Agent
		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, agentID).
			First(&item).Error; err != nil {
			return err
		}

		if item.CurrentDraftVersionID == nil ||
			*item.CurrentDraftVersionID == 0 {
			return gorm.ErrRecordNotFound
		}

		// 2. 锁定当前 Draft Version。
		if err := tx.
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND agent_id = ? AND id = ? AND status = ?",
				tenantID,
				agentID,
				*item.CurrentDraftVersionID,
				AgentVersionStatusDraft,
			).
			First(&version).Error; err != nil {
			return err
		}

		// 3. 在锁内读取最新 Snapshot。
		snapshot := make(map[string]json.RawMessage)
		if len(version.ConfigSnapshot) > 0 {
			if err := json.Unmarshal(version.ConfigSnapshot, &snapshot); err != nil {
				return err
			}
			if snapshot == nil {
				snapshot = make(map[string]json.RawMessage)
			}
		}

		// 4. 完整替换指定节点。
		for key, value := range snapshotSections {
			sectionJSON, err := json.Marshal(value)
			if err != nil {
				return err
			}
			snapshot[key] = sectionJSON
		}

		// 5. 合并指定节点中的字段，保留该节点其他字段。
		for key, fields := range snapshotSectionFields {
			section := make(map[string]json.RawMessage)

			if raw, exists := snapshot[key]; exists && len(raw) > 0 {
				if err := json.Unmarshal(raw, &section); err != nil {
					return err
				}
				if section == nil {
					section = make(map[string]json.RawMessage)
				}
			}

			for field, value := range fields {
				fieldJSON, err := json.Marshal(value)
				if err != nil {
					return err
				}
				section[field] = fieldJSON
			}

			sectionJSON, err := json.Marshal(section)
			if err != nil {
				return err
			}
			snapshot[key] = sectionJSON
		}

		// 6. 序列化最新 Snapshot。
		configSnapshot, err := json.Marshal(snapshot)
		if err != nil {
			return err
		}
		updateFields["config_snapshot"] = configSnapshot

		// 7. Snapshot 与业务字段在同一事务中更新。
		result := tx.Model(&AgentVersion{}).
			Where(
				"tenant_id = ? AND agent_id = ? AND id = ? AND status = ?",
				tenantID,
				agentID,
				version.ID,
				AgentVersionStatusDraft,
			).
			Updates(updateFields)

		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}

		// 8. 读取更新后的版本。
		return tx.
			Where(
				"tenant_id = ? AND agent_id = ? AND id = ?",
				tenantID,
				agentID,
				version.ID,
			).
			First(&version).Error
	})

	if err != nil {
		return nil, err
	}

	return &version, nil
}
