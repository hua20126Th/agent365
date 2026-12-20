package rbac

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

type Repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

func uniqueIDs(ids []uint64) ([]uint64, error) {
	seen := make(map[uint64]struct{}, len(ids))
	out := make([]uint64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			return nil, errors.New("ID不能为0")
		}
		if _, ok := seen[id]; ok {
			return nil, fmt.Errorf("ID %d 重复", id)
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func (r *Repository) CreateRole(ctx context.Context, role *Role) error {
	return r.db.WithContext(ctx).Create(role).Error
}
func (r *Repository) GetRole(ctx context.Context, tenantID, roleID uint64) (*Role, error) {
	var role Role
	if err := r.db.WithContext(ctx).Where("tenant_id = ? AND id = ?", tenantID, roleID).First(&role).Error; err != nil {
		return nil, err
	}
	return &role, nil
}
func (r *Repository) ListRoles(ctx context.Context, tenantID uint64) ([]Role, error) {
	var roles []Role
	err := r.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Order("id DESC").Find(&roles).Error
	return roles, err
}
func (r *Repository) UpdateRole(ctx context.Context, tenantID, roleID uint64, values map[string]interface{}) error {
	result := r.db.WithContext(ctx).Model(&Role{}).Where("tenant_id = ? AND id = ?", tenantID, roleID).Updates(values)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
func (r *Repository) DeleteRole(ctx context.Context, tenantID, roleID uint64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var role Role
		if err := tx.Where("tenant_id = ? AND id = ?", tenantID, roleID).First(&role).Error; err != nil {
			return err
		}
		if err := tx.Where("tenant_id = ? AND role_id = ?", tenantID, roleID).Delete(&UserRole{}).Error; err != nil {
			return err
		}
		if err := tx.Where("role_id = ?", roleID).Delete(&RolePermission{}).Error; err != nil {
			return err
		}
		return tx.Delete(&role).Error // soft delete
	})
}
func (r *Repository) ListPermissions(ctx context.Context) ([]Permission, error) {
	var items []Permission
	err := r.db.WithContext(ctx).Order("id ASC").Find(&items).Error
	return items, err
}

// ListRolePermissionIDs 查询指定租户角色已分配的权限 ID
func (r *Repository) ListRolePermissionIDs(
	ctx context.Context,
	tenantID uint64,
	roleID uint64,
) ([]uint64, error) {

	// 先检查角色是否属于当前租户
	var role Role
	if err := r.db.WithContext(ctx).
		Where("tenant_id = ? AND id = ?", tenantID, roleID).
		First(&role).Error; err != nil {
		return nil, err
	}

	// 查询角色已关联的权限 ID
	permissionIDs := make([]uint64, 0)

	err := r.db.WithContext(ctx).
		Model(&RolePermission{}).
		Where("role_id = ?", roleID).
		Order("permission_id ASC").
		Pluck("permission_id", &permissionIDs).Error

	if err != nil {
		return nil, err
	}

	return permissionIDs, nil
}

func (r *Repository) ReplaceRolePermissions(ctx context.Context, tenantID, roleID uint64, permissionIDs []uint64) error {
	ids, err := uniqueIDs(permissionIDs)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var role Role
		if err := tx.Where("tenant_id = ? AND id = ?", tenantID, roleID).First(&role).Error; err != nil {
			return err
		}
		if len(ids) > 0 {
			var count int64
			if err := tx.Model(&Permission{}).Where("id IN ?", ids).Count(&count).Error; err != nil {
				return err
			}
			if count != int64(len(ids)) {
				return errors.New("存在无效的权限ID")
			}
		}
		if err := tx.Where("role_id = ?", roleID).Delete(&RolePermission{}).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		items := make([]RolePermission, 0, len(ids))
		for _, id := range ids {
			items = append(items, RolePermission{RoleID: roleID, PermissionID: id})
		}
		return tx.Create(&items).Error
	})
}
func (r *Repository) ReplaceUserRoles(ctx context.Context, tenantID, userID uint64, roleIDs []uint64) error {
	ids, err := uniqueIDs(roleIDs)
	if err != nil {
		return err
	}
	if tenantID == 0 || userID == 0 {
		return errors.New("租户ID和用户ID不能为空")
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A user must be an active member of this tenant before roles can be assigned.
		var members int64
		if err := tx.Table("tenant_members").Where("tenant_id = ? AND user_id = ? AND status = 1", tenantID, userID).Count(&members).Error; err != nil {
			return err
		}
		if members == 0 {
			return errors.New("目标用户不是当前租户的有效成员")
		}
		if len(ids) > 0 {
			var count int64
			if err := tx.Model(&Role{}).Where("tenant_id = ? AND id IN ? AND status = 1", tenantID, ids).Count(&count).Error; err != nil {
				return err
			}
			if count != int64(len(ids)) {
				return errors.New("存在不属于当前租户、已禁用或无效的角色ID")
			}
		}
		if err := tx.Where("tenant_id = ? AND user_id = ?", tenantID, userID).Delete(&UserRole{}).Error; err != nil {
			return err
		}
		if len(ids) == 0 {
			return nil
		}
		items := make([]UserRole, 0, len(ids))
		for _, id := range ids {
			items = append(items, UserRole{TenantID: tenantID, UserID: userID, RoleID: id})
		}
		return tx.Create(&items).Error
	})
}
func (r *Repository) ListUserRoles(ctx context.Context, tenantID, userID uint64) ([]Role, error) {
	var roles []Role
	err := r.db.WithContext(ctx).Table("sys_roles AS r").Select("r.*").
		Joins("JOIN sys_user_roles ur ON ur.role_id = r.id AND ur.tenant_id = r.tenant_id").
		Where("ur.tenant_id = ? AND ur.user_id = ? AND r.tenant_id = ? AND r.status = 1", tenantID, userID, tenantID).
		Order("r.id ASC").Scan(&roles).Error
	return roles, err
}
func (r *Repository) HasPermission(ctx context.Context, tenantID, userID uint64, permissionCode string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Table("sys_user_roles ur").
		Joins("JOIN tenant_members tm ON tm.tenant_id = ur.tenant_id AND tm.user_id = ur.user_id AND tm.status = 1").
		Joins("JOIN sys_roles r ON r.id = ur.role_id AND r.tenant_id = ur.tenant_id").
		Joins("JOIN sys_role_permissions rp ON rp.role_id = r.id").
		Joins("JOIN sys_permissions p ON p.id = rp.permission_id").
		Where("ur.tenant_id = ? AND ur.user_id = ? AND r.status = 1 AND p.code = ?", tenantID, userID, permissionCode).
		Count(&count).Error
	return count > 0, err
}

// ListUserPermissionCodes 查询用户在指定租户下拥有的全部权限编码。
func (r *Repository) ListUserPermissionCodes(
	ctx context.Context,
	tenantID uint64,
	userID uint64,
) ([]string, error) {
	codes := make([]string, 0)

	err := r.db.WithContext(ctx).
		Table("sys_user_roles ur").
		Joins(`
            JOIN tenant_members tm
              ON tm.tenant_id = ur.tenant_id
             AND tm.user_id = ur.user_id
             AND tm.status = 1
        `).
		Joins(`
            JOIN sys_roles r
              ON r.id = ur.role_id
             AND r.tenant_id = ur.tenant_id
        `).
		Joins("JOIN sys_role_permissions rp ON rp.role_id = r.id").
		Joins("JOIN sys_permissions p ON p.id = rp.permission_id").
		Where(
			"ur.tenant_id = ? AND ur.user_id = ? AND r.status = 1",
			tenantID,
			userID,
		).
		Distinct("p.code").
		Order("p.code ASC").
		Pluck("p.code", &codes).Error

	if err != nil {
		return nil, err
	}

	return codes, nil
}
