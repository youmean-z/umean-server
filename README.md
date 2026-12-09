# umean-server

个人笔记同步服务（单用户）。Gin + SQLite，可编译为单二进制；内嵌 React 管理页（登录 + 创建 API Key）。

## 目录

```text
cmd/server/           入口
internal/
  config/             环境变量配置
  http/               Gin 路由与 handler 骨架
  web/dist/           嵌入的管理页构建产物
  store/              SQLite 打开与迁移
  auth|apikey|…       领域包（稍后实现）
web/                  管理台源码（Vite + React）
data/                 运行时数据库与资源（gitignore）
```

## 开发

需要 Go ≥ 1.22、Node.js（构建管理页）。

```bash
# 仅起 API（使用占位 HTML）
go run ./cmd/server

# 构建管理页并打进二进制
make build
./bin/umean-server
```

管理页开发（Vite 代理到 :8080）：

```bash
go run ./cmd/server
cd web && npm install && npm run dev
```

## 认证设想

- 浏览器：密码登录 → 管理会话 → 创建/吊销 API Key  
- 桌面/手机同步：`Authorization: Bearer <api-key>`

## 环境变量

见 `.env.example`。
