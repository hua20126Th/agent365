package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type executorTestCaller func(
	ctx context.Context,
	server *Server,
	toolName string,
	arguments json.RawMessage,
) (*sdk.CallToolResult, error)

func (f executorTestCaller) CallTool(
	ctx context.Context,
	server *Server,
	toolName string,
	arguments json.RawMessage,
) (*sdk.CallToolResult, error) {
	return f(ctx, server, toolName, arguments)
}

func newExecutorTestFixture(
	t *testing.T,
) (*Repository, *Server, *Tool) {
	t.Helper()

	repo := newTestRepository(t)
	ctx := context.Background()

	server := createTestServer(t, repo, 1001)

	if err := repo.db.WithContext(ctx).
		Model(&Server{}).
		Where("id = ? AND tenant_id = ?", server.ID, 1001).
		Update("connection_status", ConnectionStatusConnected).
		Error; err != nil {
		t.Fatalf("set server connection status: %v", err)
	}

	tool := &Tool{
		TenantID:    1001,
		ServerID:    server.ID,
		ToolName:    "search",
		Title:       "Search",
		Description: "Test search tool",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		IsEnabled:   true,
	}

	if err := repo.CreateTool(ctx, tool); err != nil {
		t.Fatalf("create tool: %v", err)
	}

	return repo, server, tool
}

func TestExecutorExecuteSuccess(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	called := false

	caller := executorTestCaller(func(
		ctx context.Context,
		gotServer *Server,
		toolName string,
		arguments json.RawMessage,
	) (*sdk.CallToolResult, error) {
		called = true

		if gotServer.ID != server.ID {
			t.Fatalf("unexpected server ID: got %d, want %d", gotServer.ID, server.ID)
		}

		if toolName != "search" {
			t.Fatalf("unexpected tool name: %s", toolName)
		}

		if string(arguments) != `{"query":"agent365"}` {
			t.Fatalf("unexpected arguments: %s", arguments)
		}

		return &sdk.CallToolResult{
			StructuredContent: map[string]any{
				"count": 2,
				"ok":    true,
			},
		}, nil
	})

	executor := NewExecutor(repo, caller)

	result, err := executor.Execute(
		context.Background(),
		1001,
		server.ID,
		tool.ID,
		json.RawMessage(`{"query":"agent365"}`),
	)
	if err != nil {
		t.Fatalf("execute tool: %v", err)
	}

	if !called {
		t.Fatal("expected MCP caller to be invoked")
	}

	if result == nil {
		t.Fatal("expected non-nil result")
	}

	if result.IsError {
		t.Fatal("expected successful tool result")
	}

	if string(result.Content) != "[]" {
		t.Fatalf("expected empty content array, got %s", result.Content)
	}

	var structured map[string]any
	if err := json.Unmarshal(result.StructuredContent, &structured); err != nil {
		t.Fatalf("unmarshal structured content: %v", err)
	}

	if structured["ok"] != true {
		t.Fatalf("unexpected structured content: %#v", structured)
	}
}

func TestExecutorRejectsDisabledServer(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	if err := repo.db.Model(&Server{}).
		Where("id = ? AND tenant_id = ?", server.ID, 1001).
		Update("status", ServerStatusDisabled).
		Error; err != nil {
		t.Fatalf("disable server: %v", err)
	}

	called := false
	caller := executorTestCaller(func(
		context.Context,
		*Server,
		string,
		json.RawMessage,
	) (*sdk.CallToolResult, error) {
		called = true
		return &sdk.CallToolResult{}, nil
	})

	executor := NewExecutor(repo, caller)

	_, err := executor.Execute(
		context.Background(),
		1001,
		server.ID,
		tool.ID,
		json.RawMessage(`{}`),
	)

	if !errors.Is(err, ErrServerDisabled) {
		t.Fatalf("expected ErrServerDisabled, got %v", err)
	}

	if called {
		t.Fatal("MCP caller must not be invoked for disabled server")
	}
}

func TestExecutorRejectsUnconnectedServer(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	if err := repo.db.Model(&Server{}).
		Where("id = ? AND tenant_id = ?", server.ID, 1001).
		Update("connection_status", ConnectionStatusUntested).
		Error; err != nil {
		t.Fatalf("reset server connection status: %v", err)
	}

	called := false
	caller := executorTestCaller(func(
		context.Context,
		*Server,
		string,
		json.RawMessage,
	) (*sdk.CallToolResult, error) {
		called = true
		return &sdk.CallToolResult{}, nil
	})

	executor := NewExecutor(repo, caller)

	_, err := executor.Execute(
		context.Background(),
		1001,
		server.ID,
		tool.ID,
		json.RawMessage(`{}`),
	)

	if !errors.Is(err, ErrServerNotConnected) {
		t.Fatalf("expected ErrServerNotConnected, got %v", err)
	}

	if called {
		t.Fatal("MCP caller must not be invoked for unconnected server")
	}
}

func TestExecutorRejectsDisabledTool(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	disabled := false
	if err := repo.UpdateTool(context.Background(), UpdateToolInput{
		TenantID:  1001,
		ServerID:  server.ID,
		ID:        tool.ID,
		IsEnabled: &disabled,
	}); err != nil {
		t.Fatalf("disable tool: %v", err)
	}

	called := false
	caller := executorTestCaller(func(
		context.Context,
		*Server,
		string,
		json.RawMessage,
	) (*sdk.CallToolResult, error) {
		called = true
		return &sdk.CallToolResult{}, nil
	})

	executor := NewExecutor(repo, caller)

	_, err := executor.Execute(
		context.Background(),
		1001,
		server.ID,
		tool.ID,
		json.RawMessage(`{}`),
	)

	if !errors.Is(err, ErrToolDisabled) {
		t.Fatalf("expected ErrToolDisabled, got %v", err)
	}

	if called {
		t.Fatal("MCP caller must not be invoked for disabled tool")
	}
}

func TestExecutorTenantIsolation(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	called := false
	caller := executorTestCaller(func(
		context.Context,
		*Server,
		string,
		json.RawMessage,
	) (*sdk.CallToolResult, error) {
		called = true
		return &sdk.CallToolResult{}, nil
	})

	executor := NewExecutor(repo, caller)

	_, err := executor.Execute(
		context.Background(),
		1002,
		server.ID,
		tool.ID,
		json.RawMessage(`{}`),
	)

	if !errors.Is(err, ErrServerNotFound) {
		t.Fatalf("expected ErrServerNotFound, got %v", err)
	}

	if called {
		t.Fatal("MCP caller must not be invoked across tenants")
	}
}

func TestExecutorRejectsInvalidArguments(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	caller := executorTestCaller(func(
		context.Context,
		*Server,
		string,
		json.RawMessage,
	) (*sdk.CallToolResult, error) {
		t.Fatal("MCP caller must not be invoked for invalid arguments")
		return nil, nil
	})

	executor := NewExecutor(repo, caller)

	tests := []struct {
		name string
		args json.RawMessage
	}{
		{
			name: "empty",
			args: nil,
		},
		{
			name: "invalid JSON",
			args: json.RawMessage(`{"query":`),
		},
		{
			name: "array",
			args: json.RawMessage(`[]`),
		},
		{
			name: "string",
			args: json.RawMessage(`"hello"`),
		},
		{
			name: "number",
			args: json.RawMessage(`123`),
		},
		{
			name: "null",
			args: json.RawMessage(`null`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := executor.Execute(
				context.Background(),
				1001,
				server.ID,
				tool.ID,
				tt.args,
			)

			if !errors.Is(err, ErrInvalidToolArguments) {
				t.Fatalf("expected ErrInvalidToolArguments, got %v", err)
			}
		})
	}
}

func TestExecutorPreservesToolLevelError(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	caller := executorTestCaller(func(
		context.Context,
		*Server,
		string,
		json.RawMessage,
	) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{
			IsError: true,
			StructuredContent: map[string]any{
				"message": "remote tool reported an error",
			},
		}, nil
	})

	executor := NewExecutor(repo, caller)

	result, err := executor.Execute(
		context.Background(),
		1001,
		server.ID,
		tool.ID,
		json.RawMessage(`{}`),
	)
	if err != nil {
		t.Fatalf("tool-level error should not become protocol error: %v", err)
	}

	if result == nil || !result.IsError {
		t.Fatal("expected IsError=true in tool result")
	}
}

func TestExecutorTimeout(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	canceled := make(chan struct{})

	caller := executorTestCaller(func(
		ctx context.Context,
		_ *Server,
		_ string,
		_ json.RawMessage,
	) (*sdk.CallToolResult, error) {
		<-ctx.Done()
		close(canceled)
		return nil, ctx.Err()
	})

	executor := NewExecutor(repo, caller)
	executor.timeout = 20 * time.Millisecond

	start := time.Now()

	_, err := executor.Execute(
		context.Background(),
		1001,
		server.ID,
		tool.ID,
		json.RawMessage(`{}`),
	)

	elapsed := time.Since(start)

	if !errors.Is(err, ErrToolExecutionTimeout) {
		t.Fatalf("expected ErrToolExecutionTimeout, got %v", err)
	}

	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("expected caller context to be canceled")
	}

	if elapsed > time.Second {
		t.Fatalf("execution timeout took too long: %v", elapsed)
	}
}

func TestExecutorRejectsOversizedResult(t *testing.T) {
	repo, server, tool := newExecutorTestFixture(t)

	caller := executorTestCaller(func(
		context.Context,
		*Server,
		string,
		json.RawMessage,
	) (*sdk.CallToolResult, error) {
		return &sdk.CallToolResult{
			StructuredContent: map[string]any{
				"data": strings.Repeat("x", maxMCPToolResultSize),
			},
		}, nil
	})

	executor := NewExecutor(repo, caller)

	_, err := executor.Execute(
		context.Background(),
		1001,
		server.ID,
		tool.ID,
		json.RawMessage(`{}`),
	)

	if !errors.Is(err, ErrToolResultTooLarge) {
		t.Fatalf("expected ErrToolResultTooLarge, got %v", err)
	}
}

// newHTTPMCPTestClient 创建真实 MCP Streamable HTTP 测试环境。
// HTTP Client 工厂仅注入到当前测试实例，不修改生产安全策略。
func newHTTPMCPTestClient(
	t *testing.T,
	toolName string,
	handler sdk.ToolHandler,
) (*MCPClient, string) {
	t.Helper()

	mcpServer := sdk.NewServer(
		&sdk.Implementation{
			Name:    "agent365-test-server",
			Version: "1.0.0",
		},
		nil,
	)

	mcpServer.AddTool(
		&sdk.Tool{
			Name:        toolName,
			Description: "MCP HTTP integration test tool",
			InputSchema: map[string]any{
				"type": "object",
			},
		},
		handler,
	)

	httpHandler := sdk.NewStreamableHTTPHandler(
		func(*http.Request) *sdk.Server {
			return mcpServer
		},
		nil,
	)

	httpServer := httptest.NewServer(httpHandler)
	t.Cleanup(httpServer.Close)

	client := NewMCPClient(nil)
	client.httpClientFactory = func(*Server) (*http.Client, error) {
		return httpServer.Client(), nil
	}

	return client, httpServer.URL
}

func TestMCPClientCallToolHTTPProtocolSuccess(t *testing.T) {
	client, endpoint := newHTTPMCPTestClient(
		t,
		"search",
		func(
			_ context.Context,
			request *sdk.CallToolRequest,
		) (*sdk.CallToolResult, error) {
			if request == nil || request.Params == nil {
				t.Fatal("expected tool request and params")
			}

			var arguments map[string]any
			if err := json.Unmarshal(
				request.Params.Arguments,
				&arguments,
			); err != nil {
				t.Fatalf("unmarshal arguments: %v", err)
			}

			if arguments["query"] != "agent365" {
				t.Fatalf("unexpected query: %#v", arguments["query"])
			}

			return &sdk.CallToolResult{
				StructuredContent: map[string]any{
					"ok":    true,
					"count": 2,
				},
			}, nil
		},
	)

	result, err := client.CallTool(
		context.Background(),
		&Server{
			Endpoint: endpoint,
			AuthType: AuthTypeNone,
		},
		"search",
		json.RawMessage(`{"query":"agent365"}`),
	)
	if err != nil {
		t.Fatalf("CallTool failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected non-nil result")
	}

	if result.IsError {
		t.Fatal("expected successful tool result")
	}

	if result.StructuredContent == nil {
		t.Fatal("expected structured content")
	}

	data, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}

	var structured map[string]any
	if err := json.Unmarshal(data, &structured); err != nil {
		t.Fatalf("unmarshal structured content: %v", err)
	}

	if structured["ok"] != true {
		t.Fatalf("unexpected structured content: %#v", structured)
	}
}

func TestMCPClientCallToolHTTPProtocolToolError(t *testing.T) {
	client, endpoint := newHTTPMCPTestClient(
		t,
		"search",
		func(
			context.Context,
			*sdk.CallToolRequest,
		) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{
				IsError: true,
				StructuredContent: map[string]any{
					"message": "remote tool execution failed",
				},
			}, nil
		},
	)

	result, err := client.CallTool(
		context.Background(),
		&Server{
			Endpoint: endpoint,
			AuthType: AuthTypeNone,
		},
		"search",
		json.RawMessage(`{}`),
	)
	if err != nil {
		t.Fatalf("tool-level error should not become protocol error: %v", err)
	}

	if result == nil || !result.IsError {
		t.Fatal("expected IsError=true")
	}
}

func TestMCPClientCallToolHTTPProtocolUnknownTool(t *testing.T) {
	client, endpoint := newHTTPMCPTestClient(
		t,
		"search",
		func(
			context.Context,
			*sdk.CallToolRequest,
		) (*sdk.CallToolResult, error) {
			return &sdk.CallToolResult{}, nil
		},
	)

	result, err := client.CallTool(
		context.Background(),
		&Server{
			Endpoint: endpoint,
			AuthType: AuthTypeNone,
		},
		"unknown_tool",
		json.RawMessage(`{}`),
	)

	if !errors.Is(err, ErrToolExecutionFailed) {
		t.Fatalf("expected ErrToolExecutionFailed, got %v", err)
	}

	if result != nil {
		t.Fatalf("expected nil result, got %#v", result)
	}
}

func TestMCPClientCallToolRejectsInvalidArguments(t *testing.T) {
	client := NewMCPClient(nil)

	tests := []struct {
		name string
		args json.RawMessage
	}{
		{
			name: "empty",
			args: nil,
		},
		{
			name: "invalid JSON",
			args: json.RawMessage(`{"query":`),
		},
		{
			name: "array",
			args: json.RawMessage(`[]`),
		},
		{
			name: "null",
			args: json.RawMessage(`null`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := client.CallTool(
				context.Background(),
				&Server{
					Endpoint: "http://invalid.local/mcp",
					AuthType: AuthTypeNone,
				},
				"search",
				tt.args,
			)

			if !errors.Is(err, ErrInvalidToolArguments) {
				t.Fatalf("expected ErrInvalidToolArguments, got %v", err)
			}

			if result != nil {
				t.Fatalf("expected nil result, got %#v", result)
			}
		})
	}
}
