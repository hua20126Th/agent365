package mcp

import "time"

// MCP Tool 执行状态。
const (
	ExecutionStatusSuccess uint8 = 1
	ExecutionStatusFailed  uint8 = 2
	ExecutionStatusTimeout uint8 = 3
)

// ExecutionLog MCP Tool 执行审计日志。
//
// 注意：
// 1. 记录租户、用户、Server 和 Tool 的快照信息。
// 2. 不保存调用参数和完整执行结果。
// 3. Server 或 Tool 被删除后，历史审计记录仍然保留。
type ExecutionLog struct {
	ID         uint64 `gorm:"primaryKey;autoIncrement" json:"id"`
	TenantID   uint64 `gorm:"not null" json:"tenant_id"`
	UserID     uint64 `gorm:"not null" json:"user_id"`
	ServerID   uint64 `gorm:"not null" json:"server_id"`
	ServerName string `gorm:"size:100;not null;default:''" json:"server_name"`
	ToolID     uint64 `gorm:"not null" json:"tool_id"`
	ToolName   string `gorm:"size:150;not null;default:''" json:"tool_name"`

	Status       uint8  `gorm:"not null" json:"status"`
	DurationMS   uint64 `gorm:"not null;default:0" json:"duration_ms"`
	ErrorMessage string `gorm:"size:1000;not null;default:''" json:"error_message"`

	CreatedAt time.Time `gorm:"not null;autoCreateTime" json:"created_at"`
}

// TableName 指定 MCP 执行审计日志表。
func (ExecutionLog) TableName() string {
	return "mcp_tool_execution_logs"
}

// ExecutionLogQuery 执行审计日志查询条件。
type ExecutionLogQuery struct {
	TenantID uint64
	ServerID uint64
	ToolID   uint64
	Status   *uint8

	Offset int
	Limit  int
}

// ExecutionLogList 执行审计日志分页结果。
type ExecutionLogList struct {
	Items  []ExecutionLog `json:"items"`
	Total  int64          `json:"total"`
	Offset int            `json:"offset"`
	Limit  int            `json:"limit"`
}
