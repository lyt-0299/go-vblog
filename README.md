# Vblog 课程阶段快照

本仓库保存 Vblog 管理面的阶段分支。运行、测试或阅读代码前，先用
`git branch --show-current` 确认分支，并配套阅读同阶段课件；不同阶段的文件、
配置和能力不能混用。

## 运行合同

- Go Module：`vblog-stage1-book-api`
- 后端入口：`cmd/vblog`
- 默认配置：`configs/config.json`
- 默认 HTTP 地址：`http://127.0.0.1:8081`
- 管理前端：`frontend/`，开发代理把 `/api` 转发到上述后端地址

配置文件中的数据库地址和凭据只是课程环境示例。运行前应改为本机测试数据库，
或通过 `BOOK_API_DB_DSN` 注入；生产凭据应来自 Secret 管理系统，不能提交到仓库。

## 后端启动与验证

```bash
# 先检查当前阶段，避免拿后期命令验证早期分支。
git branch --show-current

# 准备与 configs/config.json/环境变量一致的 MySQL 后，再启动服务。
make run

# 另一个终端验证进程和实际监听端口。
curl -i http://127.0.0.1:8081/healthz
```

`make run` 实际执行：

```bash
go run ./cmd/vblog server start --config configs/config.json
```

若启动失败，先检查结构化日志和以下边界：配置文件是否存在、DSN 是否被环境变量
覆盖、数据库是否可连接、迁移是否匹配，以及 `8081` 是否已被占用。不要把数据库
连接失败误判成前端代理故障。

## 前端联调

```bash
cd frontend
npm ci
npm run dev
```

浏览器请求 `/api/...` 时由 Vite 转发到 `127.0.0.1:8081`。若页面出现 502，依次检查：

1. 后端是否真的监听 `8081`；
2. `frontend/vite.config.js` 的 `/api` target 是否一致；
3. 直接 `curl` 后端接口是否有业务状态码；
4. Vite 终端中的 `ECONNREFUSED` 等代理证据。

## 可重复验证

```bash
gofmt -w $(find . -name '*.go' -not -path './vendor/*')
go test ./...
go test -race ./...
go vet ./...

cd frontend
npm test
npm run build
```

若当前阶段的 `package.json` 提供 `typecheck`，还要执行 `npm run typecheck`。外部身份
提供商、MySQL、Prometheus、Kubernetes 等集成是否属于当前阶段，以该阶段课件开头
的“实际代码/文件地图”为准。单元测试中的 fake、`httptest` 或临时资源只证明进程
内合同，不等于真实外部环境已经通过。
