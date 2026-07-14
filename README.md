# Vblog stage14 管理面

Vblog 是 Go 运维开发课程的管理面。stage14 在 stage13 的任务入口之上增加 Kubernetes Deployment 页面，但 client-go 和集群凭据只属于 `go-pipeline` 执行控制面。

## stage14 职责

- 校验用户 Token，并在 Vblog 入口执行 `k8s:deployment:list` / `k8s:deployment:patch` 权限检查；
- 从认证 Context 取得可信用户 ID 和 `request_id`，通过既有类型化客户端调用 go-pipeline；
- 提供 Namespace、label selector、limit 与不透明 continue token 的 Deployment 列表代理；
- 只允许提交“目标容器 + 新镜像”，不接受浏览器上传完整 Deployment；
- 在 Vblog 和 pipeline 两端限制 16 KiB 更新体，在客户端限制 1 MiB 下游响应体；
- 页面取消过期列表请求，阻止旧响应覆盖新筛选，并展示安全错误与 `request_id`；
- 更新成功后显示 generation / resourceVersion，并明确“API 已接受”不等于 rollout 完成；
- 继续保存中心审计，不在本仓库保存 kubeconfig、创建 Kubernetes Model 或构造 Clientset。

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

先按 go-pipeline stage14 README 配置并启动执行控制面，再运行 Vblog：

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

登录后打开 `/admin/kubernetes/deployments`。没有 `k8s:deployment:list` 时路由和后端都拒绝访问；只有 `k8s:deployment:patch` 时才显示镜像更新入口。

## 跨服务合同

Vblog 对浏览器提供：

| 方法 | 路径 | 权限 |
|---|---|---|
| `GET` | `/api/v1/kube/namespaces/:namespace/deployments` | `k8s:deployment:list` |
| `PATCH` | `/api/v1/kube/namespaces/:namespace/deployments/:name/image` | `k8s:deployment:patch` |

Vblog 调用 go-pipeline 的同名接口，并添加由服务端认证结果生成的 `X-User-ID`。当前 Header 身份是课堂替身；下游 401/403 会被视为身份或 RBAC 合同漂移并转换为 502。Kubernetes API 自身的 401/403、TLS 和网络细节也不会透传页面。

两仓库分别定义 JSON DTO，不共享 GORM Model 或 client-go 类型。列表返回的 `continue` 必须原样回传，`resource_version` 用于观察和排障，不是数据库页码。镜像写入超时属于“结果未知”；确认是否生效应重新读取当前 Deployment，而不是直接宣称失败或盲目重复写入。

stage14 只实现单个已配置集群的同步 Runner。多集群凭据工厂、Informer 缓存、持久化 RunStep 和 rollout 观察分别在后续阶段按真实需要演进。
