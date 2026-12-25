package mcp

import (
	"encoding/json"
	"errors"
	"time"

	"gorm.io/gorm"
)

var (
	ErrInvalidInput       = errors.New("MCP 参数无效")
	ErrServerNotFound     = errors.New("MCP Server 不存在")
	ErrServerExists       = errors.New("MCP Server 名称已存在")
	ErrServerNotConnected = errors.New("MCP Server 尚未连接")
	ErrServerDisabled     = errors.New("MCP Server 已禁用")
	ErrToolNotFound       = errors.New("MCP Tool 不存在")
	ErrToolDisabled       = errors.New("MCP Tool 未启用")
	ErrToolExists         = errors.New("MCP Tool 已存在")
	ErrInvalidTransport   = errors.New("MCP 传输类型无效")
	ErrInvalidAuthType    = errors.New("MCP 认证类型无效")
	ErrInvalidCredential  = errors.New("MCP 认证凭证无效")
	ErrInvalidToolSchema  = errors.New("MCP Tool 输入 Schema 无效")
)

const (
	ServerStatusDisabled int8 = 0
	ServerStatusEnabled  int8 = 1
)

const (
	ConnectionStatusUntested  int8 = 0
	ConnectionStatusConnected int8 = 1
	ConnectionStatusError     int8 = 2
)

const (
	TransportStreamableHTTP = "streamable_http"
)

const (
	AuthTypeNone   = "none"
	AuthTypeBearer = "bearer"
	AuthTypeAPIKey = "api_key"
)

const (
	ToolStatusDisabled int8 = 0
	ToolStatusEnabled  int8 = 1
)

// MCP Server 配置
type Server struct {
	ID       uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID uint64 `gorm:"not null;index" json:"tenant_id"`

	Name        string `gorm:"size:100;not null" json:"name"`
	Description string `gorm:"size:500;not null;default:''" json:"description"`

	TransportType string `gorm:"size:40;not null;default:streamable_http" json:"transport_type"`
	Endpoint      string `gorm:"size:1000;not null" json:"endpoint"`

	AuthType             string          `gorm:"size:30;not null;default:none" json:"auth_type"`
	ConnectionConfig     json.RawMessage `gorm:"type:json" json:"connection_config"`
	EncryptedCredentials string          `gorm:"type:text" json:"-"`

	Status           int8 `gorm:"not null;default:0" json:"status"`
	ConnectionStatus int8 `gorm:"not null;default:0" json:"connection_status"`

	LastConnectedAt *time.Time `json:"last_connected_at"`
	LastError       string     `gorm:"size:1000" json:"last_error"`

	CreatedBy uint64         `gorm:"not null;default:0" json:"created_by"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Server) TableName() string {
	return "mcp_servers"
}

// MCP Tool 元数据
type Tool struct {
	ID       uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID uint64 `gorm:"not null;index" json:"tenant_id"`
	ServerID uint64 `gorm:"not null;index" json:"server_id"`

	ToolName    string `gorm:"size:150;not null" json:"tool_name"`
	Title       string `gorm:"size:200;not null;default:''" json:"title"`
	Description string `gorm:"type:text" json:"description"`

	InputSchema  json.RawMessage `gorm:"type:json;not null" json:"input_schema"`
	OutputSchema json.RawMessage `gorm:"type:json" json:"output_schema"`
	Annotations  json.RawMessage `gorm:"type:json" json:"annotations"`

	IsEnabled    bool       `gorm:"not null;default:false" json:"is_enabled"`
	DiscoveredAt *time.Time `json:"discovered_at"`

	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

func (Tool) TableName() string {
	return "mcp_tools"
}

// 创建 MCP Server
type CreateServerInput struct {
	TenantID  uint64
	CreatedBy uint64

	Name             string          `json:"name"`
	Description      string          `json:"description"`
	TransportType    string          `json:"transport_type"`
	Endpoint         string          `json:"endpoint"`
	AuthType         string          `json:"auth_type"`
	ConnectionConfig json.RawMessage `json:"connection_config"`
	Credentials      string          `json:"credentials"`
}

// 更新 MCP Server
type UpdateServerInput struct {
	TenantID uint64
	ID       uint64

	Name             *string          `json:"name"`
	Description      *string          `json:"description"`
	Endpoint         *string          `json:"endpoint"`
	AuthType         *string          `json:"auth_type"`
	ConnectionConfig *json.RawMessage `json:"connection_config"`
	Credentials      *string          `json:"credentials"`
	Status           *int8            `json:"status"`
}

// 创建 MCP Tool
type CreateToolInput struct {
	TenantID uint64
	ServerID uint64

	ToolName     string          `json:"tool_name"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"input_schema"`
	OutputSchema json.RawMessage `json:"output_schema"`
	Annotations  json.RawMessage `json:"annotations"`
}

// 更新 MCP Tool
type UpdateToolInput struct {
	TenantID uint64
	ServerID uint64
	ID       uint64

	Title       *string `json:"title"`
	Description *string `json:"description"`
	IsEnabled   *bool   `json:"is_enabled"`
}

// MCP Server API 响应
// 不返回任何认证凭证。
type ServerItem struct {
	ID               uint64          `json:"id"`
	TenantID         uint64          `json:"tenant_id"`
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	TransportType    string          `json:"transport_type"`
	Endpoint         string          `json:"endpoint"`
	AuthType         string          `json:"auth_type"`
	ConnectionConfig json.RawMessage `json:"connection_config"`
	Status           int8            `json:"status"`
	ConnectionStatus int8            `json:"connection_status"`
	LastConnectedAt  *time.Time      `json:"last_connected_at"`
	LastError        string          `json:"last_error"`
	CreatedBy        uint64          `json:"created_by"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// MCP Tool API 响应
type ToolItem struct {
	ID           uint64          `json:"id"`
	TenantID     uint64          `json:"tenant_id"`
	ServerID     uint64          `json:"server_id"`
	ToolName     string          `json:"tool_name"`
	Title        string          `json:"title"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"input_schema"`
	OutputSchema json.RawMessage `json:"output_schema"`
	Annotations  json.RawMessage `json:"annotations"`
	IsEnabled    bool            `json:"is_enabled"`
	DiscoveredAt *time.Time      `json:"discovered_at"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}
