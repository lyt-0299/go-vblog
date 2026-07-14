# Vblog stage13 管理面

Vblog 是 Go 运维开发课程的管理面。stage13 在 stage12 的 RBAC、CMDB 和中心审计之上增加异步任务入口；任务事实和 Worker 始终由独立的 `go-pipeline` 执行控制面负责。

## stage13 职责

- 校验用户 Token，并在后端执行 `job:read` / `job:submit` 权限检查；
- 从认证 Context 取得可信用户 ID，调用 go-pipeline 时不转发浏览器自报身份；
- 透传 `X-Request-ID`，把页面错误、Vblog 审计和 pipeline 日志关联起来；
- 通过类型化客户端调用 `POST/GET /api/v1/jobs`，限制 16 KiB 入站提交体和 1 MiB 下游响应体，并区分远端状态、网络失败、读取响应体超时与取消；
- 提供任务列表、节点快照提交和详情轮询页面；
- 继续保存中心审计，且不在本仓库创建 Job 表、启动 Worker 或复制 Redis Lease。

go-pipeline 当前支持的安全任务种类只有 `node.snapshot`，状态流为：

```text
queued -> running -> succeeded
                  -> failed
```

## 配置

默认配置文件是 `configs/config.json`。除 MySQL 外，stage13 新增：

```json
{
  "pipeline": {
    "base_url": "http://127.0.0.1:8090",
    "timeout": "5s"
  }
}
```

环境变量覆盖：

```bash
export BOOK_API_DB_DSN='book_api:book_api_123456@tcp(127.0.0.1:3306)/vblog_stage1_book_api?charset=utf8mb4&parseTime=True&loc=Local'
export BOOK_API_PIPELINE_BASE_URL='http://127.0.0.1:8090'
export BOOK_API_PIPELINE_TIMEOUT='5s'
```

容器内的 `127.0.0.1` 只表示当前容器；若两个服务在同一 Compose 网络，应把地址改成类似 `http://go-pipeline:8090`。

## 运行与验证

先启动 go-pipeline stage13，再运行 Vblog：

```bash
go run ./cmd/vblog server migrate --config configs/config.json
go run ./cmd/vblog server start --config configs/config.json
```

后端检查：

```bash
go test ./...
go test -race ./...
go vet ./...
```

前端检查：

```bash
cd frontend
npm ci
npm test
npm run build
```

登录后打开 `/admin/jobs`。提交表单只接受 go-pipeline 已登记的节点 ID；提交成功得到 `202 Accepted` 并跳转到 `/admin/jobs/:id`。详情页只在 `queued` / `running` 时轮询，终态或页面卸载后停止。

## 跨服务合同

Vblog 对浏览器提供：

| 方法 | 路径 | 权限 |
|---|---|---|
| `POST` | `/api/v1/jobs` | `job:submit` |
| `GET` | `/api/v1/jobs` | `job:read` |
| `GET` | `/api/v1/jobs/:id` | `job:read` |

Vblog 再调用 go-pipeline 的同名接口，并添加由服务端认证结果生成的 `X-User-ID`。当前 Header 身份是课程开发期替身；生产系统需要服务身份、签名用户声明或可信内部 Token。

go-pipeline 的课堂 SQLite 只预置用户 `1`、`2`，本地联调因此假设两端用户编号一致。下游再次返回 401/403 会被 Vblog 视为身份/RBAC 合同漂移并转换为 502，而不是误导成普通用户权限不足；目标或详情超出环境范围仍统一表现为 404。任务失败响应只显示稳定 `error_code` 和安全文案，原始依赖错误与 panic stack 只保留在 pipeline 日志。

stage13 暂无任务取消、增量日志、重试和服务端幂等键。前端禁用重复提交只能改善体验，不能提供 exactly-once 保证；这些能力会在后续 Run/RunStep 与协调阶段建立完整协议。
