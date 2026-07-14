# Vblog stage15 管理面

Vblog 是 Go 运维开发课程的管理面。stage15 在已有任务与 Kubernetes 入口之上增加发布申请和审批；真正的 Run、RunStep、Deployment 更新和 rollout 观察仍属于 `go-pipeline` 执行控制面。

## stage15 职责

- 持久化 `Release` 和独立 `Approval`，用状态机和数据库 CAS 防止并发审批覆盖；
- 以 `release:read`、`release:apply`、`release:approve` 配合环境数据范围控制列表、申请和审批；
- 禁止申请人审批自己的发布，并要求镜像使用不可变的 `@sha256:` digest；
- 审批提交后用 `vblog-release:<release_id>` 作为稳定幂等键创建 pipeline Run；
- 下游超时或连接中断时让 Release 保持 `approved`，允许用同一发布记录安全重试派发；
- 只保存 `pipeline_run_id`，通过类型化 HTTP DTO 查询 Run/RunStep，不共享 GORM Model；
- 页面取消过期列表/详情请求，终态停止轮询，并展示安全错误和 `request_id`；
- 继续保留 stage14 Kubernetes 页面；Vblog 不持有 kubeconfig，也不直接导入 client-go。

## 配置

Vblog 继续只配置 go-pipeline 地址和调用预算：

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

容器内的 `127.0.0.1` 只表示当前容器；若两个服务在同一 Compose 网络，应使用类似 `http://go-pipeline:8090` 的服务地址。Kubernetes mode、kubeconfig 和环境标记配置在 go-pipeline，不进入 Vblog。

## 运行与验证

先按 go-pipeline stage15 README 配置并启动执行控制面与 Worker，再运行 Vblog：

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

登录后打开 `/admin/releases`。`release:read` 控制路由和列表，`release:apply` 控制申请表单，`release:approve` 控制审批按钮；环境数据范围还会在 Service 层再次约束记录可见性和目标环境。

## 跨服务合同

Vblog 对浏览器提供：

| 方法 | 路径 | 权限 |
|---|---|---|
| `GET` | `/api/v1/releases` | `release:read` |
| `GET` | `/api/v1/releases/:id` | `release:read` |
| `POST` | `/api/v1/releases` | `release:apply` |
| `POST` | `/api/v1/releases/:id/decision` | `release:approve` |

批准时 Vblog 调用 go-pipeline 的 `POST /api/v1/release-runs`；详情查询调用 `GET /api/v1/pipeline-runs/:id`。客户端添加由服务端认证结果生成的 `X-User-ID` 和当前 `X-Request-ID`，限制响应体，并把超时、不可用、坏响应和下游业务错误分开处理。

审批事实与执行事实分开保存：Release 的 `submitted` 只表示 Run 已绑定，不表示发布成功；真正结果看 Run 和 RunStep。数据库事务不能包住远程 HTTP 调用，因此 stage15 使用“本地批准已提交 + 稳定外部键重放 + CAS 绑定”的可重试协议。

stage15 不实现 DAG、Webhook、自动回滚或 Vblog 本地 Worker。取消、租约和更完整的恢复协议在后续阶段按真实并发需求演进。
