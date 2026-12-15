package invitation

import (
	"context"
	"strings"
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

// Create 创建邀请及其角色关联。
// 先锁定租户记录，使同一租户的邀请创建串行化，降低重复邀请竞争风险。
func (r *Repository) Create(
	ctx context.Context,
	inv *Invitation,
	roleIDs []uint64,
) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var tenant struct {
			ID     uint64
			Status uint8
		}

		err := tx.Table("tenants").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Select("id", "status").
			Where("id = ?", inv.TenantID).
			Take(&tenant).Error
		if err != nil {
			return err
		}
		if tenant.Status != 1 {
			return gorm.ErrRecordNotFound
		}

		now := time.Now()

		// 将已经过期但仍处于待接受状态的邀请更新为过期。
		if err := tx.Model(&Invitation{}).
			Where("tenant_id = ? AND status = ? AND expires_at <= ?",
				inv.TenantID, StatusPending, now).
			Update("status", StatusExpired).Error; err != nil {
			return err
		}

		// 同一企业、同一邮箱只允许存在一条有效待处理邀请。
		var count int64
		if err := tx.Model(&Invitation{}).
			Where("tenant_id = ? AND email = ? AND status = ? AND expires_at > ?",
				inv.TenantID, inv.Email, StatusPending, now).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return ErrInvitationExists
		}

		// 检查邀请角色必须属于当前租户，且角色处于启用状态。
		var validRoleIDs []uint64
		if err := tx.Table("sys_roles").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND id IN ? AND status = 1 AND deleted_at IS NULL",
				inv.TenantID,
				roleIDs,
			).
			Pluck("id", &validRoleIDs).Error; err != nil {
			return err
		}

		if len(validRoleIDs) != len(roleIDs) {
			return ErrInvalidRoles
		}

		if err := tx.Create(inv).Error; err != nil {
			return err
		}

		relations := make([]InvitationRole, 0, len(roleIDs))
		for _, roleID := range roleIDs {
			relations = append(relations, InvitationRole{
				InvitationID: inv.ID,
				TenantID:     inv.TenantID,
				RoleID:       roleID,
			})
		}

		if len(relations) > 0 {
			if err := tx.Create(&relations).Error; err != nil {
				return err
			}
		}

		return nil
	})
}

// List 查询当前租户的邀请记录。
func (r *Repository) List(
	ctx context.Context,
	params ListInvitationsParams,
) ([]InvitationListItem, int64, error) {
	query := r.db.WithContext(ctx).
		Table("tenant_invitations").
		Where("tenant_id = ?", params.TenantID)

	if params.Keyword != "" {
		keyword := "%" + params.Keyword + "%"
		query = query.Where("email LIKE ?", keyword)
	}

	if params.Status != nil {
		query = query.Where("status = ?", *params.Status)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var list []InvitationListItem
	offset := (params.Page - 1) * params.PageSize

	err := query.
		Select("id, email, inviter_id, status, expires_at, created_at").
		Order("id DESC").
		Limit(params.PageSize).
		Offset(offset).
		Scan(&list).Error

	return list, total, err
}

// Get 查询邀请详情，必须限制 tenant_id。
func (r *Repository) Get(
	ctx context.Context,
	tenantID uint64,
	invitationID uint64,
) (*InvitationDetail, error) {
	var item InvitationDetail

	err := r.db.WithContext(ctx).
		Table("tenant_invitations").
		Select(`
			id,
			email,
			inviter_id,
			status,
			expires_at,
			created_at,
			accepted_user_id,
			accepted_at
		`).
		Where("tenant_id = ? AND id = ?", tenantID, invitationID).
		Take(&item).Error

	if err != nil {
		return nil, err
	}

	var roles []RoleSummary
	err = r.db.WithContext(ctx).
		Table("tenant_invitation_roles AS ir").
		Select("r.id, r.name, r.code").
		Joins("JOIN sys_roles AS r ON r.id = ir.role_id").
		Where(
			"ir.tenant_id = ? AND ir.invitation_id = ? AND r.tenant_id = ? AND r.deleted_at IS NULL",
			tenantID,
			invitationID,
			tenantID,
		).
		Order("r.id ASC").
		Scan(&roles).Error
	if err != nil {
		return nil, err
	}

	item.Roles = roles
	return &item, nil
}

// Cancel 只允许取消待接受的邀请。
func (r *Repository) Cancel(
	ctx context.Context,
	tenantID uint64,
	invitationID uint64,
) error {
	var resultErr error

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var inv Invitation

		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND id = ?", tenantID, invitationID).
			Take(&inv).Error
		if err != nil {
			return err
		}

		if inv.Status == StatusAccepted {
			resultErr = ErrInvitationAccepted
			return nil
		}
		if inv.Status == StatusCanceled {
			resultErr = ErrInvitationCanceled
			return nil
		}
		if inv.Status == StatusExpired || time.Now().After(inv.ExpiresAt) {
			if inv.Status == StatusPending {
				if err := tx.Model(&Invitation{}).
					Where("id = ?", inv.ID).
					Update("status", StatusExpired).Error; err != nil {
					return err
				}
			}
			resultErr = ErrInvitationExpired
			return nil
		}
		if inv.Status != StatusPending {
			resultErr = ErrInvitationInvalid
			return nil
		}

		return tx.Model(&Invitation{}).
			Where("id = ? AND tenant_id = ? AND status = ?",
				invitationID, tenantID, StatusPending).
			Update("status", StatusCanceled).Error
	})

	if err != nil {
		return err
	}
	return resultErr
}

// Accept 接受邀请。
// 所有关键写操作在同一个事务内完成。
func (r *Repository) Accept(
	ctx context.Context,
	tokenHash string,
	userID uint64,
) error {
	var resultErr error

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var inv Invitation

		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("token_hash = ?", tokenHash).
			Take(&inv).Error
		if err != nil {
			if err == gorm.ErrRecordNotFound {
				resultErr = ErrInvitationInvalid
				return nil
			}
			return err
		}

		if inv.Status == StatusAccepted {
			resultErr = ErrInvitationAccepted
			return nil
		}
		if inv.Status == StatusCanceled {
			resultErr = ErrInvitationCanceled
			return nil
		}
		if inv.Status == StatusExpired {
			resultErr = ErrInvitationExpired
			return nil
		}
		if inv.Status != StatusPending {
			resultErr = ErrInvitationInvalid
			return nil
		}

		now := time.Now()
		if !inv.ExpiresAt.After(now) {
			if err := tx.Model(&Invitation{}).
				Where("id = ?", inv.ID).
				Update("status", StatusExpired).Error; err != nil {
				return err
			}
			resultErr = ErrInvitationExpired
			return nil
		}

		// 当前用户必须存在，且邮箱必须与邀请邮箱一致。
		var user struct {
			ID     uint64
			Email  string
			Status uint8
		}
		if err := tx.Table("users").
			Where("id = ?", userID).
			Take(&user).Error; err != nil {
			return err
		}

		if user.Status != 1 {
			resultErr = ErrInvitationInvalid
			return nil
		}

		if !strings.EqualFold(strings.TrimSpace(user.Email), inv.Email) {
			resultErr = ErrEmailMismatch
			return nil
		}

		// 企业必须仍然处于启用状态。
		var tenantStatus uint8
		if err := tx.Table("tenants").
			Select("status").
			Where("id = ?", inv.TenantID).
			Scan(&tenantStatus).Error; err != nil {
			return err
		}
		if tenantStatus != 1 {
			resultErr = ErrInvitationInvalid
			return nil
		}

		// 已经是企业成员时，不重复创建成员关系。
		var memberCount int64
		if err := tx.Table("tenant_members").
			Where("tenant_id = ? AND user_id = ?", inv.TenantID, userID).
			Count(&memberCount).Error; err != nil {
			return err
		}
		if memberCount > 0 {
			resultErr = ErrAlreadyMember
			return nil
		}

		// 读取邀请时指定的角色，并再次校验角色仍然有效。
		var roleIDs []uint64
		if err := tx.Table("tenant_invitation_roles").
			Where("tenant_id = ? AND invitation_id = ?", inv.TenantID, inv.ID).
			Order("role_id ASC").
			Pluck("role_id", &roleIDs).Error; err != nil {
			return err
		}
		if len(roleIDs) == 0 {
			resultErr = ErrInvalidRoles
			return nil
		}

		var validRoleIDs []uint64
		if err := tx.Table("sys_roles").
			Clauses(clause.Locking{Strength: "UPDATE"}).
			Where(
				"tenant_id = ? AND id IN ? AND status = 1 AND deleted_at IS NULL",
				inv.TenantID,
				roleIDs,
			).
			Pluck("id", &validRoleIDs).Error; err != nil {
			return err
		}
		if len(validRoleIDs) != len(roleIDs) {
			resultErr = ErrInvalidRoles
			return nil
		}

		// 创建企业成员关系。tenant_members.role 是旧的 owner/member 标记，
		// 正式 RBAC 权限由 sys_user_roles 管理。
		member := map[string]interface{}{
			"tenant_id": inv.TenantID,
			"user_id":   userID,
			"role":      "member",
			"status":    1,
		}
		if err := tx.Table("tenant_members").Create(member).Error; err != nil {
			return err
		}

		// 分配正式 RBAC 角色。
		userRoles := make([]map[string]interface{}, 0, len(roleIDs))
		for _, roleID := range roleIDs {
			userRoles = append(userRoles, map[string]interface{}{
				"tenant_id": inv.TenantID,
				"user_id":   userID,
				"role_id":   roleID,
			})
		}
		if err := tx.Table("sys_user_roles").Create(&userRoles).Error; err != nil {
			return err
		}

		// 标记邀请已接受。
		return tx.Model(&Invitation{}).
			Where("id = ? AND status = ?", inv.ID, StatusPending).
			Updates(map[string]interface{}{
				"status":           StatusAccepted,
				"accepted_user_id": userID,
				"accepted_at":      now,
			}).Error
	})

	if err != nil {
		return err
	}
	return resultErr
}
