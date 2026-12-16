package modelcenter

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

var (
	ErrInvalidInput       = errors.New("模型配置参数无效")
	ErrProviderNotFound   = errors.New("模型供应商不存在")
	ErrProviderExists     = errors.New("模型供应商配置已存在")
	ErrModelNotFound      = errors.New("模型不存在")
	ErrModelExists        = errors.New("模型编码已存在")
	ErrInvalidModelType   = errors.New("模型类型无效")
	ErrInvalidProvider    = errors.New("不支持的模型供应商")
	ErrProviderHasModels  = errors.New("供应商下仍有模型，不能删除")
	ErrDefaultModelExists = errors.New("该类型已有默认模型")
)

const (
	StatusDisabled int8 = 0
	StatusEnabled  int8 = 1
)

const (
	ProviderDeepSeek   = "deepseek"
	ProviderOpenAI     = "openai"
	ProviderCompatible = "compatible"
)

const (
	ModelTypeChat      = "chat"
	ModelTypeEmbedding = "embedding"
	ModelTypeRerank    = "rerank"
)

type ProviderConfig struct {
	ID               uint64         `gorm:"primaryKey" json:"id"`
	TenantID         uint64         `gorm:"not null;index" json:"tenant_id"`
	Name             string         `gorm:"size:100;not null" json:"name"`
	ProviderCode     string         `gorm:"size:50;not null" json:"provider_code"`
	BaseURL          string         `gorm:"size:500;not null" json:"base_url"`
	APIKeyCiphertext string         `gorm:"type:text;not null" json:"-"`
	Status           int8           `gorm:"not null;default:1" json:"status"`
	CreatedBy        uint64         `gorm:"not null;default:0" json:"created_by"`
	CreatedAt        time.Time      `json:"created_at"`
	UpdatedAt        time.Time      `json:"updated_at"`
	DeletedAt        gorm.DeletedAt `gorm:"index" json:"-"`
}

func (ProviderConfig) TableName() string {
	return "llm_provider_configs"
}

type Model struct {
	ID              uint64         `gorm:"primaryKey" json:"id"`
	TenantID        uint64         `gorm:"not null;index" json:"tenant_id"`
	ProviderID      uint64         `gorm:"not null;index" json:"provider_id"`
	ModelCode       string         `gorm:"size:100;not null" json:"model_code"`
	ModelName       string         `gorm:"size:150;not null" json:"model_name"`
	ModelType       string         `gorm:"size:30;not null" json:"model_type"`
	ContextWindow   uint32         `gorm:"not null;default:0" json:"context_window"`
	MaxOutputTokens uint32         `gorm:"not null;default:0" json:"max_output_tokens"`
	SupportsStream  bool           `gorm:"not null;default:false" json:"supports_stream"`
	Parameters      []byte         `gorm:"type:json" json:"parameters"`
	IsDefault       bool           `gorm:"not null;default:false" json:"is_default"`
	Status          int8           `gorm:"not null;default:1" json:"status"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	DeletedAt       gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Model) TableName() string {
	return "llm_models"
}

// 创建供应商配置
type CreateProviderInput struct {
	TenantID     uint64
	CreatedBy    uint64
	Name         string `json:"name"`
	ProviderCode string `json:"provider_code"`
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"`
}

// 更新供应商配置
type UpdateProviderInput struct {
	TenantID uint64
	ID       uint64
	Name     *string `json:"name"`
	BaseURL  *string `json:"base_url"`
	APIKey   *string `json:"api_key"`
	Status   *int8   `json:"status"`
}

// 创建模型
type CreateModelInput struct {
	TenantID        uint64
	ProviderID      uint64 `json:"provider_id"`
	ModelCode       string `json:"model_code"`
	ModelName       string `json:"model_name"`
	ModelType       string `json:"model_type"`
	ContextWindow   uint32 `json:"context_window"`
	MaxOutputTokens uint32 `json:"max_output_tokens"`
	SupportsStream  bool   `json:"supports_stream"`
	Parameters      []byte `json:"parameters"`
	IsDefault       bool   `json:"is_default"`
}

// 更新模型
type UpdateModelInput struct {
	TenantID        uint64
	ID              uint64
	ProviderID      *uint64 `json:"provider_id"`
	ModelName       *string `json:"model_name"`
	ModelType       *string `json:"model_type"`
	ContextWindow   *uint32 `json:"context_window"`
	MaxOutputTokens *uint32 `json:"max_output_tokens"`
	SupportsStream  *bool   `json:"supports_stream"`
	Parameters      *[]byte `json:"parameters"`
	IsDefault       *bool   `json:"is_default"`
	Status          *int8   `json:"status"`
}

// API响应使用该结构，不包含API Key
type ProviderItem struct {
	ID           uint64    `json:"id"`
	Name         string    `json:"name"`
	ProviderCode string    `json:"provider_code"`
	BaseURL      string    `json:"base_url"`
	Status       int8      `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
