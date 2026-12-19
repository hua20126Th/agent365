# Agent 365 - knowledge 模块

本目录基于用户上传的 `knowledge.zip` 整理，包含知识库 CRUD、文档上传/下载/删除、文本解析、文本清洗、Chunk 分块及解析状态接口。

## 1. 放置位置

将本目录整体复制到：

`agent-365/backend/internal/knowledge/`

不要只复制单个 `.go` 文件。

## 2. 路由注册

在完成 JWT 认证中间件配置、拿到已经挂载认证中间件的 `authenticated` 路由组后，只调用一次：

```go
knowledge.RegisterRoutes(authenticated, db)
```

不要再在 `server.go` 中单独创建第二个 `LocalStorage`、`DocumentProcessingService`，也不要把文档解析路由注册到未认证的 `v1` 路由组。

认证中间件需要向 Gin Context 写入：

- `tenant_id`：当前租户 ID
- `user_id`：当前用户 ID（知识库创建接口需要）

支持 `uint64`、`uint`、`int`、`int64`、数字字符串类型。

## 3. 文件存储

默认文件目录：`./storage/knowledge`

可以通过环境变量 `AGENT365_STORAGE_ROOT` 指定绝对路径。Windows 示例：

```powershell
$env:AGENT365_STORAGE_ROOT = "D:\work\golang\agent-365\storage\knowledge"
```

上传和解析必须使用同一个存储根目录。路由注册函数会创建并复用同一个 `LocalStorage` 实例。

## 4. 数据库

现有 `knowledge_bases` 和 `knowledge_documents` 表按项目中已经建立的结构使用。本模块新增的 `document_chunks` 表结构见同目录 `schema.sql`，请在 `agent365` 数据库中执行一次。

## 5. API 路由

以下路径均挂载在项目 API 版本前缀及认证路由组下：

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/knowledge-bases` | 创建知识库 |
| GET | `/knowledge-bases` | 知识库列表 |
| GET | `/knowledge-bases/:id` | 知识库详情 |
| PUT | `/knowledge-bases/:id` | 更新知识库 |
| PATCH | `/knowledge-bases/:id/status` | 启用/禁用知识库 |
| DELETE | `/knowledge-bases/:id` | 删除知识库 |
| POST | `/knowledge-bases/:id/documents` | 上传文档，multipart 字段名 `file` |
| GET | `/knowledge-bases/:id/documents` | 文档列表 |
| GET | `/knowledge-bases/:id/documents/:document_id` | 文档详情 |
| GET | `/knowledge-bases/:id/documents/:document_id/download` | 下载原文件 |
| DELETE | `/knowledge-bases/:id/documents/:document_id` | 删除文档 |
| POST | `/knowledge-bases/:id/documents/:document_id/parse` | 首次解析文档 |
| POST | `/knowledge-bases/:id/documents/:document_id/reparse` | 重新解析文档 |
| GET | `/knowledge-bases/:id/documents/:document_id/chunks` | 分页查询 Chunk |
| GET | `/knowledge-bases/:id/documents/:document_id/parse-status` | 查询解析状态 |

## 6. 当前解析能力说明

- 支持 PDF、DOCX、TXT、MD。
- PDF 使用文本层提取；扫描件/图片型 PDF 暂不包含 OCR。
- ChunkSize/ChunkOverlap 当前按 Unicode 字符数计算，不是模型 Token 数。
- `token_count` 暂时保存为 0；后续接入 BGE-M3 tokenizer 后再写入真实 Token 数。
- 当前模块完成文本解析与 Chunk 持久化，不包含向量 Embedding 和 Qdrant 写入。

## 7. 编译与测试

本目录不包含项目 `go.mod`、JWT 中间件和完整后端依赖，必须放回现有 `agent-365/backend` 模块中进行编译。建议在项目根目录执行：

```powershell
cd D:\work\golang\agent-365\backend
go test ./internal/knowledge/...
go test ./...
```

接口测试请使用 Apifox，并在请求中携带登录后取得的 Bearer Token。
