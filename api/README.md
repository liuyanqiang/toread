# 探路 API

在项目根目录运行 `make dev`，固定读取 `configs/test.yml`，不会改动 `build/`。环境选择、数据库初始化与生产配置见[项目说明](../README.md#测试与生产配置)和[部署指南](../DEPLOYMENT.md)。

本地浏览器访问 [会话接口](http://127.0.0.1:5173/api/session) 时，Vite 把请求转发到 [Gin API](http://127.0.0.1:4010/api/session)。未登录时应返回 HTTP 200 和 `{"user":null}`。修改 Go 代码后，在原终端按 Ctrl+C 停止服务，再执行 `make dev` 重新编译并启动。

## 代码入口

| 包 | 职责 | 从哪里读起 |
| --- | --- | --- |
| `cmd/toread` | 解析参数，组装数据库、HTTP 服务，处理退出信号 | [main.go](cmd/toread/main.go) |
| `internal/config` | 选择环境，校验配置，读取 MySQL 参数和加密密钥 | [config.go](internal/config/config.go) |
| `internal/httpapi` | Gin 路由、鉴权中间件、会话、请求来源检查、事务调用、错误与响应映射 | [路由](internal/httpapi/routes.go) · [中间件](internal/httpapi/middleware.go) · [响应](internal/httpapi/handler.go) |
| `internal/service` | 权限、角色、菜单、项目、资源和凭据的业务规则 | [权限](internal/service/permissions.go) · [查询](internal/service/queries.go) · [写入](internal/service/mutations.go) |
| `internal/domain` | 业务实体、权限标识和可复制的数据快照 | [state.go](internal/domain/state.go) |
| `internal/repository/mysql` | 加载快照、增量写入、版本冲突检测 | [store.go](internal/repository/mysql/store.go) |
| `internal/security` | 密码哈希、会话随机令牌、凭据加解密 | [password.go](internal/security/password.go) · [credentials.go](internal/security/credentials.go) |

## Gin 路由与权限

入口程序把 `*gin.Engine` 交给 `http.Server`，由后者管理回环监听、读写超时和优雅停机。Gin 只在 HTTP 层使用。

- 公开接口为 `GET /api/session`、`POST /api/login` 和 `POST /api/logout`。其余接口均使用 `requireSession` 校验登录状态。
- 仪表盘和审计日志通过 `requireKey` 检查指定权限。资源列表和写操作通过 `requireResource` 检查菜单和操作权限。新增资源操作时，在 `registerResource` 中用同一个操作名关联权限检查和业务处理。
- JSON 写请求最多 64 KiB，只接受单个对象。退出登录无需请求体。未登录访问受保护接口返回 401，缺少操作权限返回 403，登录后访问未知路径返回 404。

## 一次请求怎么处理

以查看凭据为例，浏览器请求 `POST /api/entries/{id}/credentials`。

1. [中间件](internal/httpapi/middleware.go)读取当前已提交的快照，按会话和最新角色计算权限。[来源检查](internal/httpapi/credentials.go)校验回环地址、Host、转发链及浏览器的 Origin。
2. [凭据逻辑](internal/service/credentials.go)在快照副本上检查角色、资源权限和启用状态，解密后记录审计操作。
3. [MySQL 仓储](internal/repository/mysql/store.go)在同一个事务中检查版本并保存变更。提交成功后替换缓存，HTTP 层才返回明文。版本冲突返回 409，失败时保留上一次已提交的状态。

当前实现用进程内锁串行执行快照读取、鉴权和事务。读取请求体和写回响应都在锁外完成。不同进程通过数据库的 `admin_store.revision` 检测并发写入。会话保存在进程内，重启后需要重新登录。

## 修改业务功能

- 新增菜单操作时，在 [seed.go](internal/service/seed.go) 更新新库默认权限，并为已有库补充[迁移脚本](../database/migrations/)。在路由和业务层校验授权，前端根据同一权限标识显示入口。
- 变更数据库字段时，同步修改领域实体、[建表脚本](../database/schema.sql)、迁移文件、MySQL 的读取和写入。密码哈希、密文与加密密钥不进入普通 JSON 响应。
- 在各包内维护测试。运行 `make check`、`go test -race ./api/...` 和 `go vet ./api/...`。HTTP 测试通过 [Repository 接口](internal/httpapi/handler.go) 使用测试数据，运行测试无需连接业务数据库。
