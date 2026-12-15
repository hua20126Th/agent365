package user

import "time"

// MemberListItem 企业成员列表
type MemberListItem struct {
	UserID     uint64    `json:"user_id"`
	MemberID   uint64    `json:"member_id"`
	Email      string    `json:"email"`
	Name       string    `json:"name"`
	UserStatus uint8     `json:"user_status"`
	Status     uint8     `json:"status"`
	MemberRole string    `json:"member_role"`
	CreatedAt  time.Time `json:"created_at"`
}

// MemberDetail 企业成员详情
type MemberDetail struct {
	MemberListItem
	UpdatedAt time.Time     `json:"updated_at"`
	Roles     []RoleSummary `json:"roles" gorm:"-"`
}

// RoleSummary 用户在当前租户中的 RBAC 角色
type RoleSummary struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

// Pagination 分页结构
type Pagination struct {
	Page       int              `json:"page"`
	PageSize   int              `json:"page_size"`
	Total      int64            `json:"total"`
	TotalPages int              `json:"total_pages"`
	List       []MemberListItem `json:"list"`
}
