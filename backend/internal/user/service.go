package user

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"
)

var (
	ErrInvalidStatus = errors.New("成员状态只能是0或1")
	ErrInvalidUserID = errors.New("用户ID无效")
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// ListMembers 查询成员列表
func (s *Service) ListMembers(
	ctx context.Context,
	tenantID uint64,
	page, pageSize int,
	keyword string,
) (*Pagination, error) {

	if tenantID == 0 {
		return nil, errors.New("租户ID无效")
	}

	if page < 1 {
		page = 1
	}

	if pageSize < 1 {
		pageSize = 10
	}

	if pageSize > 100 {
		pageSize = 100
	}

	keyword = strings.TrimSpace(keyword)

	return s.repo.ListMembers(
		ctx, tenantID, page, pageSize, keyword,
	)
}

// GetMember 查询成员详情
func (s *Service) GetMember(
	ctx context.Context,
	tenantID, userID uint64,
) (*MemberDetail, error) {

	if tenantID == 0 || userID == 0 {
		return nil, ErrInvalidUserID
	}

	return s.repo.GetMember(ctx, tenantID, userID)
}

// UpdateMemberStatus 修改成员状态
func (s *Service) UpdateMemberStatus(
	ctx context.Context,
	tenantID, userID uint64,
	status uint8,
) error {

	if tenantID == 0 || userID == 0 {
		return ErrInvalidUserID
	}

	if status != 0 && status != 1 {
		return ErrInvalidStatus
	}

	return s.repo.UpdateMemberStatus(
		ctx, tenantID, userID, status,
	)
}

// RemoveMember 移除企业成员
func (s *Service) RemoveMember(
	ctx context.Context,
	tenantID, userID uint64,
) error {

	if tenantID == 0 || userID == 0 {
		return ErrInvalidUserID
	}

	return s.repo.RemoveMember(ctx, tenantID, userID)
}

// IsNotFound 判断是否为记录不存在
func IsNotFound(err error) bool {
	return errors.Is(err, gorm.ErrRecordNotFound)
}
