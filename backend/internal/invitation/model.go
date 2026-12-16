package invitation

import (
	"errors"
	"time"
)

const (
	StatusPending  uint8 = 1
	StatusAccepted uint8 = 2
	StatusCanceled uint8 = 3
	StatusExpired  uint8 = 4
)

const DefaultInvitationDays = 7

var (
	ErrInvitationNotFound = errors.New("invitation not found")
	ErrInvitationExists   = errors.New("pending invitation already exists")
	ErrInvitationExpired  = errors.New("invitation expired")
	ErrInvitationCanceled = errors.New("invitation canceled")
	ErrInvitationAccepted = errors.New("invitation already accepted")
	ErrInvitationInvalid  = errors.New("invalid invitation token")
	ErrEmailMismatch      = errors.New("invitation email does not match current user")
	ErrAlreadyMember      = errors.New("user is already a tenant member")
	ErrInvalidRoles       = errors.New("invalid invitation roles")
	ErrInvalidInput       = errors.New("invalid invitation input")
)

type Invitation struct {
	ID             uint64     `gorm:"primaryKey" json:"id"`
	TenantID       uint64     `gorm:"not null;index" json:"tenant_id"`
	Email          string     `gorm:"size:191;not null" json:"email"`
	TokenHash      string     `gorm:"size:64;not null;uniqueIndex" json:"-"`
	InviterID      uint64     `gorm:"not null" json:"inviter_id"`
	AcceptedUserID *uint64    `json:"accepted_user_id"`
	Status         uint8      `gorm:"not null;default:1" json:"status"`
	ExpiresAt      time.Time  `gorm:"not null" json:"expires_at"`
	AcceptedAt     *time.Time `json:"accepted_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (Invitation) TableName() string {
	return "tenant_invitations"
}

type InvitationRole struct {
	ID           uint64 `gorm:"primaryKey"`
	InvitationID uint64 `gorm:"not null"`
	TenantID     uint64 `gorm:"not null"`
	RoleID       uint64 `gorm:"not null"`
	CreatedAt    time.Time
}

func (InvitationRole) TableName() string {
	return "tenant_invitation_roles"
}

type RoleSummary struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

type InvitationListItem struct {
	ID        uint64    `json:"id"`
	Email     string    `json:"email"`
	InviterID uint64    `json:"inviter_id"`
	Status    uint8     `json:"status"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type InvitationDetail struct {
	InvitationListItem
	AcceptedUserID *uint64       `json:"accepted_user_id"`
	AcceptedAt     *time.Time    `json:"accepted_at"`
	Roles          []RoleSummary `json:"roles" gorm:"-"`
}

type ListInvitationsParams struct {
	TenantID uint64
	Page     int
	PageSize int
	Keyword  string
	Status   *uint8
}

type CreateInvitationInput struct {
	TenantID  uint64
	InviterID uint64
	Email     string
	RoleIDs   []uint64
}

type CreateInvitationResult struct {
	Invitation *Invitation
	// Token 只在创建邀请时返回一次，不存储明文。
	Token string
}

type InvitationListResult struct {
	Page       int                  `json:"page"`
	PageSize   int                  `json:"page_size"`
	Total      int64                `json:"total"`
	TotalPages int                  `json:"total_pages"`
	List       []InvitationListItem `json:"list"`
}
