# Vblog stage17 管理面：测试质量与性能诊断

Vblog 是 Go 运维开发课程的管理面。stage17 完整继承 stage16 的 RBAC、CMDB、审计、Release、Pipeline Client、运行概览和前端；本阶段只在真实业务上增加可重复的 Fuzz、Benchmark、Race 与受控 pprof 证据，不新增另一套 Job、Kubernetes 执行器或 DAG。

## stage17 增量

- `FuzzSanitizeJSON` 对任意字节检查合法 JSON、输入所有权、确定性、幂等、独立敏感键合同和输出上限；
- `BenchmarkSanitizeJSON` 测量真实审计 payload 的递归脱敏成本与分配；
- 可选 diagnostics Server 使用私有 `ServeMux`、Bearer Token、独立监听地址和 IoC 生命周期；
- `Makefile` 提供 fmt、test、race、vet、Fuzz、Benchmark 及前端测试/类型检查/构建入口；
- pprof 默认关闭，Token 只从环境变量/Secret 注入，不进入 JSON 配置和源码。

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
  },
  "diagnostics": {
    "addr": ""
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

需要临时采集 pprof 时成对设置；排障结束后删除并重启：

```bash
export BOOK_API_DIAGNOSTICS_ADDR='127.0.0.1:6060'
export BOOK_API_DIAGNOSTICS_TOKEN='replace-with-a-random-secret'
```

只设置地址或 Token、Token 少于 16 字节、地址与业务端口重叠都会在启动前失败。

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
make fuzz
make bench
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

stage17 不把微基准结果冒充端到端延迟，也不让 pprof 进入业务 Router。Agent、gRPC 和消息消费仍留给后续阶段。
