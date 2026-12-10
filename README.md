# umean-server

个人笔记同步服务（单用户）。Gin + SQLite，可编译为单二进制；内嵌 React 管理页。

## 快速用

```bash
make build
./bin/umean-server                 # 前台 HTTP :8080
./bin/umean-server start           # 后台
./bin/umean-server start --port 9000
./bin/umean-server start --https   # 后台 HTTPS :8443（自签证书写入 data/certs）
./bin/umean-server status
./bin/umean-server stop
./bin/umean-server restart
```

默认管理账号：`admin` / `change-me`（首次写入数据库 meta）。

交叉编译 Linux（产物均名为 `umean-server`）：

```bash
make build-linux          # → bin/linux-amd64/umean-server
make build-linux-arm64    # → bin/linux-arm64/umean-server
```

## 开发

```bash
go run ./cmd/server
# 或
go run ./cmd/server --port 8080

cd web && npm install && npm run dev   # Vite 代理到 :8080
```

## 目录

```text
cmd/server/           入口（run/start/stop/restart/status）
internal/             HTTP、auth、daemon、tlsutil、store…
web/                  管理台源码
data/                 运行时数据库、pid/log、证书（gitignore）
```

## 认证

- 浏览器：用户名密码 → session cookie → 管理 API Key  
- 客户端同步：`Authorization: Bearer <api-key>`

有 nginx 做 HTTPS 时，后端保持 HTTP 即可，不必加 `--https`。

## 环境变量

见 `.env.example`。均为可选。
