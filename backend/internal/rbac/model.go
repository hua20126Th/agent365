package rbac

import (
	"time"

	"gorm.io/gorm"
)

type Role struct {
	ID          uint64         `gorm:"primaryKey" json:"id"`
	TenantID    uint64         `gorm:"not null;uniqueIndex:uk_tenant_role_code" json:"tenant_id"`
	Name        string         `gorm:"size:100;not null" json:"name"`
	Code        string         `gorm:"size:100;not null;uniqueIndex:uk_tenant_role_code" json:"code"`
	Description string         `gorm:"size:500;not null;default:''" json:"description"`
	Status      int8           `gorm:"not null;default:1" json:"status"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	DeletedAt   gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Role) TableName() string { return "sys_roles" }

type Permission struct {
	ID          uint64    `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:100;not null" json:"name"`
	Code        string    `gorm:"size:150;uniqueIndex;not null" json:"code"`
	Resource    string    `gorm:"size:100;not null" json:"resource"`
	Action      string    `gorm:"size:30;not null" json:"action"`
	Description string    `gorm:"size:500;not null;default:''" json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Permission) TableName() string { return "sys_permissions" }

type UserRole struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	TenantID  uint64    `gorm:"not null;uniqueIndex:uk_tenant_user_role" json:"tenant_id"`
	UserID    uint64    `gorm:"not null;uniqueIndex:uk_tenant_user_role" json:"user_id"`
	RoleID    uint64    `gorm:"not null;uniqueIndex:uk_tenant_user_role" json:"role_id"`
	CreatedAt time.Time `json:"created_at"`
}

func (UserRole) TableName() string { return "sys_user_roles" }

type RolePermission struct {
	ID           uint64    `gorm:"primaryKey" json:"id"`
	RoleID       uint64    `gorm:"not null;uniqueIndex:uk_role_permission" json:"role_id"`
	PermissionID uint64    `gorm:"not null;uniqueIndex:uk_role_permission" json:"permission_id"`
	CreatedAt    time.Time `json:"created_at"`
}

func (RolePermission) TableName() string { return "sys_role_permissions" }
