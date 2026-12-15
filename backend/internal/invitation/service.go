package invitation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/mail"
	"strings"
	"time"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// Create 创建企业成员邀请。
func (s *Service) Create(
	ctx context.Context,
	input CreateInvitationInput,
) (*CreateInvitationResult, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))

	if input.TenantID == 0 || input.InviterID == 0 || email == "" {
		return nil, ErrInvalidInput
	}

	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return nil, ErrInvalidInput
	}

	roleIDs := uniqueRoleIDs(input.RoleIDs)
	if len(roleIDs) == 0 {
		return nil, ErrInvalidRoles
	}

	// 生成 32 字节安全随机 Token。
	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return nil, err
	}

	token := base64.RawURLEncoding.EncodeToString(randomBytes)

	// 数据库只保存 Token 的 SHA-256 哈希。
	tokenHash := sha256.Sum256([]byte(token))
	tokenHashString := hex.EncodeToString(tokenHash[:])

	now := time.Now()
	inv := &Invitation{
		TenantID:  input.TenantID,
		Email:     email,
		TokenHash: tokenHashString,
		InviterID: input.InviterID,
		Status:    StatusPending,
		ExpiresAt: now.Add(DefaultInvitationDays * 24 * time.Hour),
	}

	if err := s.repo.Create(ctx, inv, roleIDs); err != nil {
		return nil, err
	}

	return &CreateInvitationResult{
		Invitation: inv,
		Token:      token,
	}, nil
}

// List 查询邀请列表。
func (s *Service) List(
	ctx context.Context,
	params ListInvitationsParams,
) (*InvitationListResult, error) {
	if params.TenantID == 0 {
		return nil, ErrInvalidInput
	}

	if params.Page < 1 {
		params.Page = 1
	}
	if params.PageSize < 1 {
		params.PageSize = 10
	}
	if params.PageSize > 100 {
		params.PageSize = 100
	}

	params.Keyword = strings.TrimSpace(params.Keyword)

	if params.Status != nil {
		if *params.Status < StatusPending || *params.Status > StatusExpired {
			return nil, ErrInvalidInput
		}
	}

	list, total, err := s.repo.List(ctx, params)
	if err != nil {
		return nil, err
	}

	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(params.PageSize) - 1) /
			int64(params.PageSize))
	}

	return &InvitationListResult{
		Page:       params.Page,
		PageSize:   params.PageSize,
		Total:      total,
		TotalPages: totalPages,
		List:       list,
	}, nil
}

// Get 查询邀请详情。
func (s *Service) Get(
	ctx context.Context,
	tenantID uint64,
	invitationID uint64,
) (*InvitationDetail, error) {
	if tenantID == 0 || invitationID == 0 {
		return nil, ErrInvalidInput
	}
	return s.repo.Get(ctx, tenantID, invitationID)
}

// Cancel 取消邀请。
func (s *Service) Cancel(
	ctx context.Context,
	tenantID uint64,
	invitationID uint64,
) error {
	if tenantID == 0 || invitationID == 0 {
		return ErrInvalidInput
	}
	return s.repo.Cancel(ctx, tenantID, invitationID)
}

// Accept 接受邀请。
func (s *Service) Accept(
	ctx context.Context,
	token string,
	userID uint64,
) error {
	token = strings.TrimSpace(token)
	if token == "" || userID == 0 {
		return ErrInvalidInput
	}

	hash := sha256.Sum256([]byte(token))
	tokenHash := hex.EncodeToString(hash[:])

	return s.repo.Accept(ctx, tokenHash, userID)
}

func uniqueRoleIDs(ids []uint64) []uint64 {
	result := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))

	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}
