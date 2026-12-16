package department

import (
	"context"
	"errors"
	"strings"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(
	ctx context.Context,
	input CreateDepartmentInput,
) (*Department, error) {
	input.Name = strings.TrimSpace(input.Name)
	input.Code = strings.TrimSpace(input.Code)
	input.Description = strings.TrimSpace(input.Description)

	if input.TenantID == 0 ||
		input.Name == "" ||
		input.Code == "" ||
		len(input.Name) > 100 ||
		len(input.Code) > 100 ||
		len(input.Description) > 500 {
		return nil, ErrInvalidInput
	}

	if input.ParentID == 0 {
		input.ParentID = 0
	}

	return s.repo.Create(ctx, input)
}

func (s *Service) List(
	ctx context.Context,
	tenantID uint64,
) ([]DepartmentListItem, error) {
	if tenantID == 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.List(ctx, tenantID)
}

func (s *Service) Tree(
	ctx context.Context,
	tenantID uint64,
) ([]*DepartmentTree, error) {
	items, err := s.List(ctx, tenantID)
	if err != nil {
		return nil, err
	}

	nodes := make(map[uint64]*DepartmentTree, len(items))
	for _, item := range items {
		nodes[item.ID] = &DepartmentTree{
			DepartmentListItem: item,
			Children:           make([]*DepartmentTree, 0),
		}
	}

	roots := make([]*DepartmentTree, 0)
	for _, item := range items {
		node := nodes[item.ID]
		if item.ParentID == 0 {
			roots = append(roots, node)
			continue
		}

		parent, exists := nodes[item.ParentID]
		if !exists {
			// 不把跨租户或已删除的父部门关联进树。
			// 发现孤立节点时作为根节点返回，便于管理员排查。
			roots = append(roots, node)
			continue
		}
		parent.Children = append(parent.Children, node)
	}

	return roots, nil
}

func (s *Service) Get(
	ctx context.Context,
	tenantID, departmentID uint64,
) (*DepartmentListItem, error) {
	if tenantID == 0 || departmentID == 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.Get(ctx, tenantID, departmentID)
}

func (s *Service) Update(
	ctx context.Context,
	input UpdateDepartmentInput,
) error {
	if input.TenantID == 0 || input.DepartmentID == 0 {
		return ErrInvalidInput
	}

	if input.Name != nil {
		name := strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 100 {
			return ErrInvalidInput
		}
		input.Name = &name
	}

	if input.Description != nil {
		description := strings.TrimSpace(*input.Description)
		if len(description) > 500 {
			return ErrInvalidInput
		}
		input.Description = &description
	}

	if input.Status != nil &&
		*input.Status != StatusEnabled &&
		*input.Status != StatusDisabled {
		return ErrInvalidInput
	}

	if input.ParentID != nil && *input.ParentID == input.DepartmentID {
		return ErrDepartmentCycle
	}

	return s.repo.Update(ctx, input)
}

func (s *Service) Delete(
	ctx context.Context,
	tenantID, departmentID uint64,
) error {
	if tenantID == 0 || departmentID == 0 {
		return ErrInvalidInput
	}
	return s.repo.Delete(ctx, tenantID, departmentID)
}

func (s *Service) AssignMember(
	ctx context.Context,
	tenantID, departmentID, userID uint64,
) error {
	if tenantID == 0 || departmentID == 0 || userID == 0 {
		return ErrInvalidInput
	}
	return s.repo.AssignMember(ctx, tenantID, departmentID, userID)
}

func (s *Service) RemoveMember(
	ctx context.Context,
	tenantID, departmentID, userID uint64,
) error {
	if tenantID == 0 || departmentID == 0 || userID == 0 {
		return ErrInvalidInput
	}
	return s.repo.RemoveMember(ctx, tenantID, departmentID, userID)
}

func (s *Service) ListMembers(
	ctx context.Context,
	tenantID, departmentID uint64,
) (*DepartmentMemberList, error) {
	if tenantID == 0 || departmentID == 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.ListMembers(ctx, tenantID, departmentID)
}

var _ = errors.Is
