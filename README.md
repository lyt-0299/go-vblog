# Vblog stage16 管理面

Vblog 是 Go 运维开发课程的管理面。stage16 保留发布申请和审批，并增加自身指标、Prometheus 受控查询与运行概览；真正的 Run、RunStep、Deployment 更新和执行指标仍属于 `go-pipeline` 执行控制面。

## stage16 职责

- 持久化 `Release` 和独立 `Approval`，用状态机和数据库 CAS 防止并发审批覆盖；
- 以 `release:read`、`release:apply`、`release:approve` 配合环境数据范围控制列表、申请和审批；
- 禁止申请人审批自己的发布，并要求镜像使用不可变的 `@sha256:` digest；
- 审批提交后用 `vblog-release:<release_id>` 作为稳定幂等键创建 pipeline Run；
- 下游超时或连接中断时让 Release 保持 `approved`，允许用同一发布记录安全重试派发；
- 只保存 `pipeline_run_id`，通过类型化 HTTP DTO 查询 Run/RunStep，不共享 GORM Model；
- 页面取消过期列表/详情请求，终态停止轮询，并展示安全错误和 `request_id`；
- 继续保留 stage14 Kubernetes 页面；Vblog 不持有 kubeconfig，也不直接导入 client-go。
- 使用独立 Prometheus Registry 暴露 Vblog HTTP、Release、审计丢弃和刷新状态指标；
- 后台按超时 Context 刷新 Vblog 自有 Release Gauge，失败时保留最后成功值并记录陈旧证据；
- 以 `observability:read` 保护固定六项 PromQL 的 Overview API，不允许浏览器提交任意查询；
- 区分 `/healthz` 进程存活、`/readyz` 数据库就绪和 `/metrics` 抓取合同；
- 概览页并行加载 health、readiness 和 Prometheus 面板，保留部分成功并阻止旧请求覆盖新状态；
- Prometheus 配置同时抓取 Vblog 与 go-pipeline，各服务只暴露自己拥有的指标。

## 配置

Vblog 配置 go-pipeline 调用预算，以及服务端 Prometheus 查询地址和单面板预算：

```json
{
  "pipeline": {
    "base_url": "http://127.0.0.1:8090",
    "timeout": "5s"
  },
  "observability": {
    "prometheus_url": "http://127.0.0.1:9090",
    "query_timeout": "3s"
  }
}
```

环境变量覆盖：

```bash
export BOOK_API_DB_DSN='book_api:book_api_123456@tcp(127.0.0.1:3306)/vblog_stage1_book_api?charset=utf8mb4&parseTime=True&loc=Local'
export BOOK_API_PIPELINE_BASE_URL='http://127.0.0.1:8090'
export BOOK_API_PIPELINE_TIMEOUT='5s'
export BOOK_API_PROMETHEUS_URL='http://127.0.0.1:9090'
export BOOK_API_PROMETHEUS_QUERY_TIMEOUT='3s'
```

容器内的 `127.0.0.1` 只表示当前容器；若两个服务在同一 Compose 网络，应使用类似 `http://go-pipeline:8090` 的服务地址。Kubernetes mode、kubeconfig 和环境标记配置在 go-pipeline，不进入 Vblog。

## 运行与验证

先按 go-pipeline stage16 README 配置并启动执行控制面与 Worker，再运行 Vblog：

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

登录后可打开 `/admin/releases` 和 `/admin/overview`。发布权限仍由 `release:*` 与环境数据范围控制；运行概览同时在前端路由和后端 Handler 检查 `observability:read`。页面只调用 Vblog 的受控 Overview API，不直接解析 `/metrics`。

## 跨服务合同

Vblog 对浏览器提供：

| 方法 | 路径 | 权限 |
|---|---|---|
| `GET` | `/api/v1/releases` | `release:read` |
| `GET` | `/api/v1/releases/:id` | `release:read` |
| `POST` | `/api/v1/releases` | `release:apply` |
| `POST` | `/api/v1/releases/:id/decision` | `release:approve` |
| `GET` | `/api/v1/observability/overview` | `observability:read` |

批准时 Vblog 调用 go-pipeline 的 `POST /api/v1/release-runs`；详情查询调用 `GET /api/v1/pipeline-runs/:id`。客户端添加由服务端认证结果生成的 `X-User-ID` 和当前 `X-Request-ID`，限制响应体，并把超时、不可用、坏响应和下游业务错误分开处理。

审批事实与执行事实分开保存：Release 的 `submitted` 只表示 Run 已绑定，不表示发布成功；真正结果看 Run 和 RunStep。数据库事务不能包住远程 HTTP 调用，因此 stage15 使用“本地批准已提交 + 稳定外部键重放 + CAS 绑定”的可重试协议。

stage16 不把 Alertmanager 适配器冒充已经持久化接线的告警中心，也不提前展开 pprof、gRPC Agent 或消息消费。取消、租约和更完整的恢复协议仍按后续阶段的真实并发需求演进。
