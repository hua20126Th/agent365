package identity

import "time"

type User struct {
	ID           uint64 `gorm:"primaryKey"`
	Email        string `gorm:"size:191;not null;uniqueIndex:uk_users_email"`
	PasswordHash string `gorm:"size:255;not null"`
	Name         string `gorm:"size:100;not null"`
	Status       uint8  `gorm:"not null;default:1"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (User) TableName() string { return "users" }

type Tenant struct {
	ID        uint64 `gorm:"primaryKey"`
	Name      string `gorm:"size:150;not null"`
	Slug      string `gorm:"size:191;not null;uniqueIndex:uk_tenants_slug"`
	Status    uint8  `gorm:"not null;default:1"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Tenant) TableName() string { return "tenants" }

type TenantMember struct {
	ID        uint64 `gorm:"primaryKey"`
	TenantID  uint64 `gorm:"not null;uniqueIndex:uk_tenant_user"`
	UserID    uint64 `gorm:"not null;uniqueIndex:uk_tenant_user;index:idx_members_user_id"`
	Role      string `gorm:"size:32;not null;default:member"`
	Status    uint8  `gorm:"not null;default:1"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (TenantMember) TableName() string { return "tenant_members" }
