package department

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

var (
	ErrInvalidInput       = errors.New("部门参数无效")
	ErrDepartmentNotFound = errors.New("部门不存在")
	ErrDepartmentExists   = errors.New("部门编码已存在")
	ErrParentNotFound     = errors.New("上级部门不存在")
	ErrDepartmentCycle    = errors.New("不能将部门移动到自身或其下级部门")
	ErrDepartmentNotEmpty = errors.New("部门下仍有子部门或成员，不能删除")
	ErrMemberNotFound     = errors.New("企业成员不存在或已停用")
	ErrMemberAssigned     = errors.New("成员已经分配到部门")
	ErrMemberNotAssigned  = errors.New("成员不属于该部门")
)

const (
	StatusDisabled int8 = 0
	StatusEnabled  int8 = 1
)

type Department struct {
	ID          uint64         `gorm:"primaryKey" json:"id"`
	TenantID    uint64         `gorm:"not null;uniqueIndex:uk_department_tenant_code" json:"tenant_id"`
	ParentID    uint64         `gorm:"not null;default:0;index:idx_department_tenant_parent" json:"parent_id"`
	Name        string         `gorm:"size:100;not null" json:"name"`
	Code        string         `gorm:"size:100;not null;uniqueIndex:uk_department_tenant_code" json:"code"`
	Description string         `gorm:"size:500;not null;default:''" json:"description"`
	Sort        int            `gorm:"not null;default:0" json:"sort"`
	Status      int8           `gorm:"not null;default:1" json:"status"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Department) TableName() string {
	return "departments"
}

type DepartmentMember struct {
	ID           uint64    `gorm:"primaryKey" json:"id"`
	TenantID     uint64    `gorm:"not null;uniqueIndex:uk_department_member_tenant_user" json:"tenant_id"`
	DepartmentID uint64    `gorm:"not null;index:idx_department_member_department" json:"department_id"`
	UserID       uint64    `gorm:"not null;uniqueIndex:uk_department_member_tenant_user" json:"user_id"`
	CreatedAt    time.Time `json:"created_at"`
}

func (DepartmentMember) TableName() string {
	return "department_members"
}

type CreateDepartmentInput struct {
	TenantID    uint64
	ParentID    uint64 `json:"parent_id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	Description string `json:"description"`
	Sort        int    `json:"sort"`
}

type UpdateDepartmentInput struct {
	TenantID     uint64
	DepartmentID uint64
	ParentID     *uint64 `json:"parent_id"`
	Name         *string `json:"name"`
	Description  *string `json:"description"`
	Sort         *int    `json:"sort"`
	Status       *int8   `json:"status"`
}

type DepartmentListItem struct {
	ID          uint64    `json:"id"`
	ParentID    uint64    `json:"parent_id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Description string    `json:"description"`
	Sort        int       `json:"sort"`
	Status      int8      `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	MemberCount int64     `json:"member_count"`
}

type DepartmentTree struct {
	DepartmentListItem
	Children []*DepartmentTree `json:"children"`
}

type DepartmentMemberItem struct {
	UserID    uint64    `json:"user_id"`
	Email     string    `json:"email"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"joined_department_at"`
}

type DepartmentMemberList struct {
	DepartmentID uint64                 `json:"department_id"`
	Total        int64                  `json:"total"`
	List         []DepartmentMemberItem `json:"list"`
}
