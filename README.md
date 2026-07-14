# Vblog stage18 管理面：可验证交付

Vblog 是课程项目的管理面，负责认证与 Token、RBAC、CMDB、中心审计、Release 申请/审批、运行概览和管理前端。实际 Job、Kubernetes 与 Pipeline Run 由 go-pipeline 执行，Vblog 只通过受控 HTTP 客户端调用它。

stage18 在 stage17 完整业务与质量证据上增加交付边界：显式迁移、结构化 Doctor、可追溯构建、readiness、非 root 镜像和 one-shot Compose 迁移。它不包含 stage19 的独立 Agent 或 stage20 的 Kafka Consumer。

## 前置条件

- Go 1.26；
- Node.js 20+ 与 npm（构建管理前端）；
- MySQL 8；
- 可选 Docker/Compose；
- go-pipeline stage18（演示发布执行与运行概览时需要）。

## 配置

默认配置位于 `configs/config.json`。其中的 `change-me` 是无效占位值，运行前通过环境变量提供开发或 Secret 管理系统下发的 DSN：

```bash
export BOOK_API_DB_DSN='book_api:your-password@tcp(127.0.0.1:3306)/vblog_stage1_book_api?charset=utf8mb4&parseTime=True&loc=Local'
export BOOK_API_PIPELINE_BASE_URL='http://127.0.0.1:8090'
export BOOK_API_PROMETHEUS_URL='http://127.0.0.1:9090'
```

常用覆盖：

| 环境变量 | 作用 |
| --- | --- |
| `BOOK_API_HTTP_ADDR` | 业务监听地址 |
| `BOOK_API_DB_DSN` | MySQL DSN；不要提交真实凭据 |
| `BOOK_API_PIPELINE_BASE_URL` | go-pipeline 地址 |
| `BOOK_API_PIPELINE_TIMEOUT` | 单次执行面调用预算 |
| `BOOK_API_PROMETHEUS_URL` | Prometheus 地址 |
| `BOOK_API_PROMETHEUS_QUERY_TIMEOUT` | 单次面板查询预算 |
| `BOOK_API_DIAGNOSTICS_ADDR` | 独立 pprof 地址；与 Token 成对设置 |
| `BOOK_API_DIAGNOSTICS_TOKEN` | 至少 16 字节，只从环境注入 |

`database.auto_migrate` 必须为 `false`。服务进程不再在启动时修改 schema。

## 最短启动路径

先显式迁移：

```bash
go run ./cmd/vblog --config configs/config.json server migrate
```

启动前运行 Doctor。离线模式只验证配置，不代表数据库健康：

```bash
go run ./cmd/vblog --config configs/config.json doctor --offline
go run ./cmd/vblog --config configs/config.json doctor --timeout 8s
```

可选地验证一个 HTTP readiness 合同：

```bash
go run ./cmd/vblog --config configs/config.json doctor \
  --ready-url http://127.0.0.1:8090/readyz
```

然后启动服务：

```bash
go run ./cmd/vblog --config configs/config.json server start
```

成功特征：

```bash
curl -fsS http://127.0.0.1:8081/healthz
curl -fsS http://127.0.0.1:8081/readyz
go run ./cmd/vblog version
```

`healthz` 只证明进程能响应；`readyz` 会在短预算内 Ping MySQL。readyz 的失败正文保持脱敏，底层原因在服务端日志中排查。

## Doctor 合同

stdout 只包含一个 JSON 文档。所有 required 检查通过时退出 0；任一 required 检查失败时退出 1。报告包含 `schema_version`、总状态以及有序检查结果：

```json
{
  "schema_version": "v1",
  "status": "passed",
  "checks": [
    {
      "name": "configuration",
      "status": "passed",
      "required": true,
      "duration_ms": 0,
      "message": "check passed"
    }
  ]
}
```

报告不会回显 DSN、Token 或底层网络错误。`--offline` 与 `--ready-url` 互斥，避免把离线报告误标成联机检查。

## Docker Compose

```bash
docker compose build
docker compose up
```

Compose 先等待 MySQL 健康，再运行一次 `migrate`；只有迁移退出 0 才启动 API。镜像以非 root 用户运行，healthcheck 使用 `/readyz`。Compose 中的密码只用于本地开发，生产必须改用 Secret。

## 构建身份

```bash
make build VERSION=v0.18.0
./bin/vblog version
```

Makefile 注入版本、完整 Git commit 和 UTC 构建时间。Docker 构建可用同名 `VERSION`、`COMMIT`、`BUILD_TIME` 参数。发布记录还应保存镜像 digest；不要用可漂移 tag 代替制品身份。

## 验证

后端：

```bash
go test ./...
go test -race ./...
go vet ./...
make fuzz
make bench
```

前端：

```bash
cd frontend
npm ci
npm test
npm run typecheck
npm run build
```

完整本地门禁：

```bash
make delivery
```

## 管理面合同

浏览器只调用 Vblog；Vblog 再调用 go-pipeline：

| 方法 | 路径 | 权限 |
| --- | --- | --- |
| `GET` | `/api/v1/releases` | `release:read` |
| `POST` | `/api/v1/releases` | `release:apply` |
| `POST` | `/api/v1/releases/:id/decision` | `release:approve` |
| `GET` | `/api/v1/observability/overview` | `observability:read` |

批准 Release 后，Vblog 使用稳定外部键调用 go-pipeline 创建 Run，再以 CAS 绑定 Run ID。数据库事务不能覆盖远程 HTTP，因此超时表示“结果未知”，调用方应查询或使用同一幂等键重试，不能直接制造第二个发布。

## 故障定位

| 现象 | 先检查 | 不要做 |
| --- | --- | --- |
| Doctor 配置失败 | JSON 格式、超时、地址、`auto_migrate=false` | 先启动服务碰运气 |
| Doctor 数据库失败 | 网络、账号、MySQL、Secret 注入 | 把 DSN 打进日志或工单 |
| `/healthz=200`、`/readyz=503` | MySQL 与连接池日志 | 重启所有副本放大故障 |
| 发布审批超时 | request ID、Release 与 Run 查询 | 换幂等键重复提交 |
| pprof 无法访问 | 地址和 Token 是否成对、Bearer Token | 暴露在业务 Router 或公网 |

SIGTERM 会停止新请求，在预算内等待 HTTP 请求结束，然后按 IoC 逆序停止后台组件并关闭数据库。关闭预算耗尽时应保留日志证据，而不是无限等待。
