package identity

import (
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type Handler struct {
	db     *gorm.DB
	secret []byte
}
type registerRequest struct {
	Email      string `json:"email" binding:"required,email"`
	Password   string `json:"password" binding:"required,min=10,max=72"`
	Name       string `json:"name" binding:"required,min=1,max=100"`
	TenantName string `json:"tenant_name" binding:"required,min=2,max=150"`
}
type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=1,max=72"`
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if c.ShouldBindJSON(&req) != nil {
		writeError(c, 400, "invalid request fields")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Name = strings.TrimSpace(req.Name)
	req.TenantName = strings.TrimSpace(req.TenantName)
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(c, 500, "password hashing failed")
		return
	}
	b := make([]byte, 4)
	if _, err = rand.Read(b); err != nil {
		writeError(c, 500, "tenant id generation failed")
		return
	}
	var u User
	var t Tenant
	err = h.db.Transaction(func(tx *gorm.DB) error {
		u = User{Email: req.Email, PasswordHash: string(hash), Name: req.Name, Status: 1}
		if e := tx.Create(&u).Error; e != nil {
			return e
		}
		t = Tenant{Name: req.TenantName, Slug: "tenant-" + hex.EncodeToString(b), Status: 1}
		if e := tx.Create(&t).Error; e != nil {
			return e
		}
		return tx.Create(&TenantMember{TenantID: t.ID, UserID: u.ID, Role: "owner", Status: 1}).Error
	})
	if err != nil {
		writeError(c, 409, "registration failed; email may already exist")
		return
	}
	token, exp, err := issueToken(h.secret, u.ID, t.ID, "owner")
	if err != nil {
		writeError(c, 500, "token creation failed")
		return
	}
	writeSuccess(c, gin.H{"user": gin.H{"id": u.ID, "email": u.Email, "name": u.Name}, "tenant": gin.H{"id": t.ID, "name": t.Name, "slug": t.Slug, "role": "owner"}, "access_token": token, "token_type": "Bearer", "expires_at": exp})
}
func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if c.ShouldBindJSON(&req) != nil {
		writeError(c, 400, "invalid email or password")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	var u User
	if h.db.Where("email = ? AND status = 1", req.Email).First(&u).Error != nil || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		writeError(c, 401, "email or password is incorrect")
		return
	}
	var m TenantMember
	if h.db.Where("user_id = ? AND status = 1", u.ID).Order("id ASC").First(&m).Error != nil {
		writeError(c, 403, "no active tenant membership")
		return
	}
	var t Tenant
	if h.db.Where("id = ? AND status = 1", m.TenantID).First(&t).Error != nil {
		writeError(c, 403, "tenant unavailable")
		return
	}
	token, exp, err := issueToken(h.secret, u.ID, t.ID, m.Role)
	if err != nil {
		writeError(c, 500, "token creation failed")
		return
	}
	writeSuccess(c, gin.H{"user": gin.H{"id": u.ID, "email": u.Email, "name": u.Name}, "tenant": gin.H{"id": t.ID, "name": t.Name, "slug": t.Slug, "role": m.Role}, "access_token": token, "token_type": "Bearer", "expires_at": exp})
}
func (h *Handler) Me(c *gin.Context) {
	id, ok := currentIdentity(c)
	if !ok {
		writeError(c, 401, "unauthorized")
		return
	}
	var u User
	if h.db.Select("id", "email", "name", "status", "created_at").First(&u, id.UserID).Error != nil {
		writeError(c, 401, "user not found")
		return
	}
	writeSuccess(c, gin.H{"id": u.ID, "email": u.Email, "name": u.Name, "status": u.Status, "tenant_id": id.TenantID, "role": id.Role})
}
func (h *Handler) CurrentTenant(c *gin.Context) {
	id, ok := currentIdentity(c)
	if !ok {
		writeError(c, 401, "unauthorized")
		return
	}
	var t Tenant
	if h.db.Where("id = ? AND status = 1", id.TenantID).First(&t).Error != nil {
		writeError(c, 404, "tenant not found")
		return
	}
	writeSuccess(c, gin.H{"id": t.ID, "name": t.Name, "slug": t.Slug, "role": id.Role})
}

type tenantListItem struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
	Role string `json:"role"`
}

type switchTenantRequest struct {
	TenantID uint64 `json:"tenant_id" binding:"required,gt=0"`
}

// ListTenants 获取当前用户加入的所有有效租户。
func (h *Handler) ListTenants(c *gin.Context) {
	id, ok := currentIdentity(c)
	if !ok {
		writeError(c, 401, "unauthorized")
		return
	}

	var tenants []tenantListItem

	err := h.db.WithContext(c.Request.Context()).
		Table("tenant_members AS tm").
		Select("t.id, t.name, t.slug, tm.role").
		Joins("JOIN tenants AS t ON t.id = tm.tenant_id").
		Where(
			"tm.user_id = ? AND tm.status = 1 AND t.status = 1",
			id.UserID,
		).
		Order("tm.id ASC").
		Scan(&tenants).Error

	if err != nil {
		writeError(c, 500, "failed to query tenant memberships")
		return
	}

	writeSuccess(c, gin.H{
		"items": tenants,
		"total": len(tenants),
	})
}

// SwitchTenant 切换当前用户的工作租户并签发新 JWT。
func (h *Handler) SwitchTenant(c *gin.Context) {
	id, ok := currentIdentity(c)
	if !ok {
		writeError(c, 401, "unauthorized")
		return
	}

	var req switchTenantRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, 400, "invalid tenant_id")
		return
	}

	// 必须同时验证成员关系和租户状态。
	var result struct {
		TenantID uint64
		Name     string
		Slug     string
		Role     string
	}

	err := h.db.WithContext(c.Request.Context()).
		Table("tenant_members AS tm").
		Select(
			"t.id AS tenant_id, t.name, t.slug, tm.role",
		).
		Joins("JOIN tenants AS t ON t.id = tm.tenant_id").
		Where(
			"tm.user_id = ? AND tm.tenant_id = ? AND tm.status = 1 AND t.status = 1",
			id.UserID,
			req.TenantID,
		).
		Take(&result).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			writeError(c, 403, "tenant membership unavailable")
			return
		}

		writeError(c, 500, "failed to verify tenant membership")
		return
	}

	// 角色由数据库读取，不接受前端传入的角色。
	token, exp, err := issueToken(
		h.secret,
		id.UserID,
		result.TenantID,
		result.Role,
	)
	if err != nil {
		writeError(c, 500, "token creation failed")
		return
	}

	writeSuccess(c, gin.H{
		"tenant": gin.H{
			"id":   result.TenantID,
			"name": result.Name,
			"slug": result.Slug,
			"role": result.Role,
		},
		"access_token": token,
		"token_type":   "Bearer",
		"expires_at":   exp,
	})
}
