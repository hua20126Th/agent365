package rbac

import (
	"context"
	"errors"
	"strings"
)

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) CreateRole(ctx context.Context, tenantID uint64, name, code, description string) (*Role, error) {
	name, code = strings.TrimSpace(name), strings.TrimSpace(code)
	if tenantID == 0 {
		return nil, errors.New("租户ID不能为空")
	}
	if name == "" || code == "" {
		return nil, errors.New("角色名称和编码不能为空")
	}
	if len(name) > 100 || len(code) > 100 || len(description) > 500 {
		return nil, errors.New("角色字段长度超出限制")
	}
	role := &Role{TenantID: tenantID, Name: name, Code: code, Description: strings.TrimSpace(description), Status: 1}
	if err := s.repo.CreateRole(ctx, role); err != nil {
		return nil, err
	}
	return role, nil
}
func (s *Service) ListRoles(ctx context.Context, tenantID uint64) ([]Role, error) {
	if tenantID == 0 {
		return nil, errors.New("租户ID不能为空")
	}
	return s.repo.ListRoles(ctx, tenantID)
}
func (s *Service) UpdateRole(ctx context.Context, tenantID, roleID uint64, values map[string]interface{}) error {
	if tenantID == 0 || roleID == 0 {
		return errors.New("租户ID和角色ID不能为空")
	}
	if len(values) == 0 {
		return errors.New("没有需要更新的字段")
	}
	if status, ok := values["status"]; ok {
		if status != int8(0) && status != int8(1) {
			return errors.New("角色状态只能是0或1")
		}
	}
	if name, ok := values["name"]; ok {
		v, _ := name.(string)
		v = strings.TrimSpace(v)
		if v == "" || len(v) > 100 {
			return errors.New("角色名称不能为空且不能超过100个字符")
		}
		values["name"] = v
	}
	if description, ok := values["description"]; ok {
		v, _ := description.(string)
		if len(v) > 500 {
			return errors.New("角色描述不能超过500个字符")
		}
		values["description"] = strings.TrimSpace(v)
	}
	return s.repo.UpdateRole(ctx, tenantID, roleID, values)
}
func (s *Service) DeleteRole(ctx context.Context, tenantID, roleID uint64) error {
	if tenantID == 0 || roleID == 0 {
		return errors.New("租户ID和角色ID不能为空")
	}
	return s.repo.DeleteRole(ctx, tenantID, roleID)
}
func (s *Service) ListPermissions(ctx context.Context) ([]Permission, error) {
	return s.repo.ListPermissions(ctx)
}

// ListRolePermissionIDs 查询角色已分配的权限 ID
func (s *Service) ListRolePermissionIDs(
	ctx context.Context,
	tenantID uint64,
	roleID uint64,
) ([]uint64, error) {

	if tenantID == 0 || roleID == 0 {
		return nil, errors.New("租户ID和角色ID不能为空")
	}

	return s.repo.ListRolePermissionIDs(ctx, tenantID, roleID)
}

func (s *Service) AssignPermissions(ctx context.Context, tenantID, roleID uint64, ids []uint64) error {
	if tenantID == 0 || roleID == 0 {
		return errors.New("租户ID和角色ID不能为空")
	}
	return s.repo.ReplaceRolePermissions(ctx, tenantID, roleID, ids)
}
func (s *Service) AssignUserRoles(ctx context.Context, tenantID, userID uint64, ids []uint64) error {
	return s.repo.ReplaceUserRoles(ctx, tenantID, userID, ids)
}
func (s *Service) ListUserRoles(ctx context.Context, tenantID, userID uint64) ([]Role, error) {
	if tenantID == 0 || userID == 0 {
		return nil, errors.New("租户ID和用户ID不能为空")
	}
	return s.repo.ListUserRoles(ctx, tenantID, userID)
}
func (s *Service) CheckPermission(ctx context.Context, tenantID, userID uint64, code string) (bool, error) {
	if tenantID == 0 || userID == 0 || strings.TrimSpace(code) == "" {
		return false, errors.New("权限检查参数无效")
	}
	return s.repo.HasPermission(ctx, tenantID, userID, code)
}

// ListUserPermissionCodes 查询当前用户拥有的权限编码。
func (s *Service) ListUserPermissionCodes(
	ctx context.Context,
	tenantID uint64,
	userID uint64,
) ([]string, error) {
	if tenantID == 0 || userID == 0 {
		return nil, errors.New("租户ID和用户ID不能为空")
	}

	return s.repo.ListUserPermissionCodes(ctx, tenantID, userID)
}
