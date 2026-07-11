# Vblog Stage 2 Project Design

这是第二阶段配套代码：在第一阶段 Book API 上补充启动配置校验、数据库连接池释放和可重复的容器交付。业务接口保持不变，重点练习项目设计与运行边界。

## 容器运行

```bash
docker compose up --build
curl http://127.0.0.1:8081/healthz
```

Compose 内的 API 使用服务名 `mysql:3306` 连接数据库。容器里的 `127.0.0.1` 只代表容器自己，不能用它访问 MySQL 容器。

第六阶段镜像执行的是 Cobra 命令 `vblog server start`。构建时可以注入版本证据：

```bash
docker build \
  --build-arg VERSION=v0.6.0 \
  --build-arg COMMIT="$(git rev-parse --short HEAD)" \
  --build-arg BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  -t vblog:stage06 .
```

## 运行

先准备 MySQL 数据库。可以直接执行项目里的初始化脚本：

```bash
mysql -uroot -p < scripts/mysql/init.sql
```

脚本内容等价于下面这些 SQL：

```sql
CREATE DATABASE IF NOT EXISTS vblog_stage1_book_api
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_unicode_ci;

CREATE USER IF NOT EXISTS 'book_api'@'%' IDENTIFIED BY 'book_api_123456';
CREATE USER IF NOT EXISTS 'book_api'@'127.0.0.1' IDENTIFIED BY 'book_api_123456';
CREATE USER IF NOT EXISTS 'book_api'@'localhost' IDENTIFIED BY 'book_api_123456';
GRANT ALL PRIVILEGES ON vblog_stage1_book_api.* TO 'book_api'@'%';
GRANT ALL PRIVILEGES ON vblog_stage1_book_api.* TO 'book_api'@'127.0.0.1';
GRANT ALL PRIVILEGES ON vblog_stage1_book_api.* TO 'book_api'@'localhost';
FLUSH PRIVILEGES;
```

确认 `configs/config.json` 里的 DSN 与虚拟机 Kubernetes 集群里 MySQL 的 NodePort 一致：

```json
"dsn": "book_api:book_api_123456@tcp(10.168.1.101:30306)/vblog_stage1_book_api?charset=utf8mb4&parseTime=True&loc=Local"
```

也可以用环境变量覆盖：

```bash
export BOOK_API_DB_DSN='book_api:book_api_123456@tcp(10.168.1.101:30306)/vblog_stage1_book_api?charset=utf8mb4&parseTime=True&loc=Local'
```

启动项目：

```bash
go mod tidy
go run ./cmd/server -config configs/config.json
```

## 接口

```bash
curl http://127.0.0.1:8081/healthz
curl http://127.0.0.1:8081/api/v1/books
```

创建书籍：

```bash
curl -X POST http://127.0.0.1:8081/api/v1/books \
  -H 'Content-Type: application/json' \
  -d '{
    "title": "Go Web Project",
    "author": "nanchu",
    "isbn": "978-7-0000-0001-1",
    "price_cent": 9900,
    "stock": 10
  }'
```

更新库存：

```bash
curl -X PATCH http://127.0.0.1:8081/api/v1/books/1 \
  -H 'Content-Type: application/json' \
  -d '{"stock": 20}'
```
