# 探路后台管理系统

用项目、服务和环境组织代码仓库、平台入口、K8s 应用、监控、数据库、工单、文档和对接人。前端使用 React、Vite 和 Ant Design 5，后端使用 Go 和 Gin。开发、预览和部署均使用 MySQL 8。后续规划见[开发者工作台规划](ROADMAP.md)。

## 首次启动

准备 Go 1.24+、Node.js 20.19+（20.x）或 22.12+、npm、GNU Make 和 MySQL 8.0.16+。先创建一个独立的空数据库，使用 `utf8mb4` 字符集。数据库账号需要对该库有建表、创建外键和读写权限。

在项目根目录安装依赖，为测试环境准备本机配置。以下命令保留已有配置。

```bash
make install
test -e configs/test.yml || install -m 0600 configs/test.example.yml configs/test.yml
chmod 0600 configs/test.yml
```

编辑 `configs/test.yml`，保留 `environment: test`，在 `mysql` 下填写测试库连接信息，使用空格缩进。密码和密钥用引号包裹。已有本地部署请先备份旧配置，按[数据库说明](database/README.md#连接配置)将原数据库参数和密钥迁入对应环境的 YAML 文件，跳过新库初始化。

首次初始化时，在终端输入为后台账号 `admin` 设置的独立密码。以下命令通过 Bash 隐藏输入，仅在初始化子进程中设置 `ADMIN_INITIAL_PASSWORD`。

```bash
bash -c '
  set -e
  IFS= read -rs -p "admin 初始密码：" ADMIN_INITIAL_PASSWORD
  echo
  export ADMIN_INITIAL_PASSWORD
  make db-init
  unset ADMIN_INITIAL_PASSWORD
'
```

`make db-init` 默认执行 `go run ./api/cmd/toread -env test -init-db`，创建表、唯一的初始账号 `admin`、超级管理员角色、内置模块、菜单、权限和必要的字典。项目、服务、资源和操作日志初始为空。重复初始化不会重置账号或密码。程序不导入旧 JSON，也不会在数据库不可用时回退到文件存储。已有 MySQL 库请先备份，再按[升级说明](DEPLOYMENT.md#升级已有项目资源表)依次执行尚未应用的 001 至 007 迁移。重复初始化无法替代这些迁移。

初始化成功后执行 `make dev`。打开[本地管理后台](http://127.0.0.1:5173/)，用 `admin` 和刚设置的密码登录，默认进入项目列表。请在侧栏底部的账号菜单中选择「修改密码」，设置 8 至 128 个字符的新密码，再重新登录。后续启动直接运行 `make dev`。

## 测试与生产配置

| 运行环境 | 模板 | 实际配置 | 文件内的环境标识 |
| --- | --- | --- | --- |
| 测试（默认） | `configs/test.example.yml` | `configs/test.yml` | `environment: test` |
| 生产 | `configs/prod.example.yml` | `configs/prod.yml` | `environment: prod` |

`make dev` 固定从源码目录的 `configs/test.yml` 启动，不修改 `build/`。`make preview` 和 `make db-init` 默认使用测试库，显式传入 `ENV=prod` 才会读写生产库。YAML 中的 `environment` 必须与所选环境一致。

首次构建生产版本前，在源码根目录执行 `test -e configs/prod.yml || install -m 0600 configs/prod.example.yml configs/prod.yml`。填写生产库和账号，明确指定 `mysql.host` 或 `mysql.socket`。有历史密文时务必保留生产库原有的 `credentials.key`。两套实际配置都由 Git 忽略。

从根目录单独启动 API 可运行 `go run ./api/cmd/toread -env test -config-dir configs`。`-env` 可选 `test` 或 `prod`，`-config-dir` 指向包含配置文件的目录。页面里「通用、测试、生产」是资源分类，切换它们不会改变 API 连接的数据库。

## 从项目查找资源

点击顶部「快速查找」或按 `⌘ K`（Windows、Linux 使用 `Ctrl K`），可按名称、库名、模型或应用 ID 搜索有权访问的内容。用空格分开多个关键词，例如 `Redis 生产`。用方向键选择，按回车打开，按 Esc 关闭。

切换顶部选项卡时会保留列表的筛选条件、页码和阅读位置。关闭选项卡、刷新浏览器或退出登录后会清除这些临时状态。键盘焦点在选项卡上时可按左右方向键切换，按 Delete 关闭。

1. 在[项目列表](http://127.0.0.1:5173/projects)新建项目，填写名称、标识和负责人。点击项目卡片上的「服务」或「资源」查看对应列表，也可在「服务直达」打开服务详情。右上方可切换卡片和列表视图，浏览器会记住选择。
2. 在[服务管理](http://127.0.0.1:5173/services)新建服务，登记对接人和联系方式。也可在项目列表直接搜索服务名。点击服务名打开详情，选择「管理资源」会带上当前环境、资源类型和关键词。新建资源时请核对预填的服务和环境。
3. 在[项目资源](http://127.0.0.1:5173/entries)选择项目、服务、资源类型和环境。选择「项目共用」可让同一项目下的所有服务展示这条资源。选择「通用」可让资源在切换环境后仍然可见。
4. 返回服务详情，按环境筛选并按类型查看资源。服务详情和项目资源列表的「通用」只显示跨环境资源，「测试」和「生产」都包含通用资源。「全部环境」清除筛选。资源类型和数据库类型可在[数据字典](http://127.0.0.1:5173/dictionaries)维护。

一个服务可关联多个部署应用。在「项目资源」为每个应用新增一条「K8s 应用」记录，选定服务和环境，填写应用名称和控制台地址。链接中的 `id` 参数可自动填入应用 ID，也可在没有参数时手填。在资源列表按 ID 搜索，在服务详情复制 ID 或打开 K8s 控制台。后台只保存入口，点击时由浏览器跳转。

数据库资源可登记主机、端口、库名、连接说明、账号别名和密码管理器条目名。支持的引擎会生成不含密码的连接命令。可在详情里复制，核对目标后自行在终端执行。后台不会代连数据库。命令通过终端提示输入账号和密码。Redis 仅使用密码时按回车跳过账号。StarRocks 和 OceanBase 使用 MySQL 客户端，Elasticsearch 和 ClickHouse HTTP 使用 curl，Milvus 使用 Python 3 和 pymilvus。

在「AI 应用」或「安全审核」中按用途和环境分别登记资源。可选填公开的应用标识、管理页面链接和模型名称。多个模型用逗号或换行分隔。资源列表可按应用标识和模型名搜索。若不同模型使用不同密钥，请分别建资源。

## 在本机管理资源凭据

在[本机项目资源](http://127.0.0.1:5173/entries)或服务详情点击查看，已登录的超级管理员和具有项目资源查看权限的「管理员」（角色标识 `general_admin`）可直接查看数据库密码、AI 应用 API Key 和安全审核密钥。项目、资源及所属服务都须启用。其他角色即使有资源读取权限，也不能查看凭据。只有超级管理员能创建、分配和管理 `general_admin` 角色，设置、更新或清除凭据时仍须验证当前后台密码。成功的凭据操作会写入审计日志。远端部署使用[部署指南](DEPLOYMENT.md#通过本机地址管理凭据)中的 SSH 本地转发。

在所选环境的 YAML 文件中，将 32 字节随机密钥的单行标准 Base64 编码填入 `credentials` 下的 `key: ""` 引号内，保留末尾的 `=`。后端只从配置文件读取密钥。配置文件权限设为 `0600` 或 `0400`，修改后重启后端。留空仍可启动，凭据操作会返回 `503`。

**已有加密数据时必须沿用原密钥。** 将旧配置中的 `CREDENTIAL_KEY` 原值或原密钥文件中的单行内容填入 `credentials.key`。新库可按[部署指南](DEPLOYMENT.md#配置资源凭据密钥)生成一次。请将后端配置加密备份，与数据库备份分开保管。丢失密钥后将无法解密已有凭据。

| 资源 | 凭据窗口中的填写方式 |
| --- | --- |
| 数据库 | 填数据库账号和密码。Redis 仅使用密码时账号留空。Elasticsearch 使用 API Key 时账号留空。 |
| AI 应用 | 应用账号可选，API Key 填在下栏。 |
| 安全审核 | 密钥对分别填入 AK 和 SK。只有一个 AK 时，上栏留空，AK 填入下栏。 |

每条资源可保存一组加密凭据。在项目资源或服务详情搜索「未保存凭据」可查找待补充的记录。点击查看后直接显示，可按需隐藏或复制。显示 30 秒后或切换浏览器标签页时窗口会关闭，剪贴板中的内容需自行清理。清除仅移除后台保存的记录，不会撤销原平台密钥。删除资源或改变其归属、环境、类型、链接、应用标识与数据库连接目标前，先确认有可用的原始凭据，再清除保存的凭据。

应用标识、模型名、资源链接、连接说明、别名、外部密码库条目名和字典项都属于普通资料。不要在这些字段填写真实账号、密码、AK、令牌或含凭据的连接串。

## 系统管理和授权

在「角色管理」配置权限，再到「管理员」创建账号并分配角色。普通账号的权限取启用角色的并集。项目、服务、资源可分别授权。**项目和环境筛选只影响展示，拥有资源查看权限的账号可以查看所有项目的资源。**

| 功能 | 查询接口 | 所需查看权限 |
| --- | --- | --- |
| 项目列表 | `GET /api/projects` | `projects.access`、`projects.read` |
| 服务管理 | `GET /api/services` | `projects.access`、`services.read` |
| 项目资源 | `GET /api/entries` | `projects.access`、`entries.read` |
| 字典与选项 | `GET /api/dictionaries`、`GET /api/dictionaries/{code}/options` | `iam.access`、`dictionaries.read` |

写操作按需授予对应菜单的 `create`、`update`、`toggle`、`delete` 权限。字典项使用 `/api/dictionary-items` 和 `dictionaries.item_*` 权限。在「菜单与模块」维护导航和操作权限，在「操作日志」查询变更记录。

## 系统治理

「操作日志」可查询成功登录、授权变更、资源维护和凭据操作等记录。「登录日志」暂为待上线页面。拥有操作日志查看权限的用户可从这里直接筛选成功登录记录。

登录日志默认仅超级管理员可见。普通角色可在「角色管理 → 配置权限 → 系统治理」单独授权，查看占位页不会获得操作日志权限。具体范围见[治理规划](ROADMAP.md#系统治理规划)。

## 代码目录

[Go 服务结构与请求流程](api/README.md)介绍了各包的职责和测试方法。程序入口在 `api/cmd/toread/`。`api/internal/` 下的 `config` 读取配置，`domain` 定义业务模型，`security` 处理密码与加密，`repository/mysql` 负责持久化，`service` 实现业务规则，`httpapi` 注册 Gin 路由和鉴权中间件。前端位于 `frontend/`，配置模板位于根目录 `configs/`，建表及迁移脚本位于 `database/`，部署模板位于 `deploy/`。

## 运行和发布

- `make dev` 启动本地开发服务器和 Go API。API 默认监听 `127.0.0.1:4010`，Vite 默认使用 `5173` 端口并代理 `/api`。本项目已运行时，重复执行会显示可用地址并成功退出。其他程序占用端口时会报错，可用 `make dev PORT=4011 WEB_PORT=5174` 另选端口。服务重启后需要重新登录。
- `make preview` 构建前端并启动[预览页面](http://127.0.0.1:4173/)和 API。预览会读写配置指定的数据库。
- `make check` 运行 Go 自动化测试（`go test ./api/...`）。
- `make build` 按本机系统和架构编译，只复制 `configs/test.yml`。进入 `build/` 后运行 `./toread -env test` 可单独启动 API。
- `make test` 编译测试环境的 Linux amd64 版本，仅将测试配置复制到 `build/configs/test.yml`。ARM64 服务器使用 `make test GOARCH=arm64`。
- `make prod` 编译生产环境的 Linux amd64 版本，仅将生产配置复制到 `build/configs/prod.yml`。ARM64 服务器使用 `make prod GOARCH=arm64`。`make package` 与 `make prod` 等效。在目标机的 `build/` 中运行 `./toread -env prod` 可单独启动生产 API。

每次完整构建都会替换上次产物。`build/` 下仅有 `toread`、`frontend/` 和 `configs/`，配置原样复制，权限为 `0600`。单独构建前端用 `make build-frontend`，单独编译本机 API 用 `make build-api`。

**`build/` 含真实配置，可能包含生产密码和密钥。** 传输前核对目标环境，仅向受信任的主机传送。禁止公开整个目录，Nginx 只提供 `frontend/`。首次部署、升级和按需准备数据库脚本及服务模板的步骤见[部署指南](DEPLOYMENT.md)。
