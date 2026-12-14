# MySQL 数据库

运行环境使用 MySQL 8.0.16+、InnoDB 和 `utf8mb4`。将应用部署至独立数据库。测试和生产分别使用独立的数据库、账号和密钥。开发和预览默认使用测试库。

## 连接配置

Go 按 `-env test`（默认）或 `-env prod` 读取 `-config-dir` 目录中的 `test.yml` 或 `prod.yml`。默认目录为工作目录下的 `configs/`。首次使用时，在源码根目录从 `configs/test.example.yml` 或 `configs/prod.example.yml` 创建对应的实际配置并填写参数。`make build` 和 `make test` 都只复制测试配置，`make prod` 只复制生产配置。首次部署时将 `build/configs/prod.yml` 安装到 `/etc/toread/configs/prod.yml`，升级时保留原服务器配置。配置文件由运行后端的账号持有，权限设为 `0600` 或 `0400`。请勿放入前端目录或提交到 Git。

以下示例使用测试库。每个文件仅允许一份 YAML 文档，使用空格缩进。字段重复、名称未知或环境不匹配都会导致启动失败。密码和密钥用引号包裹。单引号内的单引号写成两个连续的单引号，双引号内的反斜杠需写成 `\\`。

```yaml
environment: test
mysql:
  host: "127.0.0.1"
  port: 3306
  socket: ""
  database: "toread"
  user: "toread_app"
  password: ""
credentials:
  key: ""
```

表中的点号表示父子层级。升级前请单独加密备份旧配置，再将旧 `.env` 中各项原值填入对应的 YAML 模板。旧文件仅供回滚使用，改扩展名无法转换格式。

| YAML 字段 | 旧配置项 | 用途 |
| --- | --- | --- |
| `environment` | `ENVIRONMENT` | 必填，须与所选环境 `test` 或 `prod` 一致。 |
| `mysql.database` | `MYSQL_DATABASE` | 已创建的数据库名，必填。 |
| `mysql.user`、`mysql.password` | `MYSQL_USER`、`MYSQL_PASSWORD` | 用户名和密码，用户名必填。 |
| `mysql.host`、`mysql.port` | `MYSQL_HOST`、`MYSQL_PORT` | 测试默认 `127.0.0.1`。生产必须指定主机或套接字。端口默认 `3306`，范围为 1 到 65535。 |
| `mysql.socket` | `MYSQL_SOCKET` | 可选，指定本机 Unix 套接字路径时优先使用该路径。 |
| `credentials.key` | `CREDENTIAL_KEY` | 32 字节随机密钥的单行标准 Base64 编码。务必保留末尾的 `=`。已有密文请沿用对应的原值。留空时可启动，凭据接口返回 `503`。 |

## 初始化和升级

1. 创建空库。初始化账号需要库内的 `CREATE`、`REFERENCES` 和读写权限，日常运行只需 `SELECT`、`INSERT`、`UPDATE`、`DELETE`。
2. 首次初始化时仅向初始化进程提供环境变量 `ADMIN_INITIAL_PASSWORD`。在源码根目录用 `make db-init` 初始化测试库，`make db-init ENV=prod` 初始化生产库。也可以在服务器上用 `-init-db -schema` 初始化新库。此时请从同版源码另取 `database/schema.sql`，按[部署指南](../DEPLOYMENT.md#首次初始化和启动)执行。只需选择一种方式。
3. 初始化命令执行 `schema.sql`，随后在同一事务中写入 `admin`、超级管理员角色、系统菜单和权限、必要字典以及 `admin_store` 中的版本记录。项目、服务、资源和审计表初始为空。单独执行建表脚本无法创建登录账号。

已初始化的库重复执行命令会保留现有账号、密码和业务数据。若已存在业务记录却缺少初始化标记，程序会停止初始化，请先核对连接目标及备份。不要手工补标记或清空表。MySQL 的建表语句会单独提交，`CREATE TABLE IF NOT EXISTS` 不会升级已存在的表结构。旧版 JSON 和旧版数字主键表结构不能直接使用，程序不会导入旧 JSON。升级前先备份数据库并核对版本兼容性。

`build/` 不含 SQL 文件。升级已有 `admin_project_entry` 的 MySQL 库时，按需从同版源码取 `database/migrations/`。停止写入并完成备份后，按下表顺序执行尚未应用的迁移，再启动新 API。使用具备 `ALTER` 及相应读写权限的迁移账号。新库用本版初始化命令即已包含这些变更。详见[部署指南](../DEPLOYMENT.md#升级已有项目资源表)。

| 顺序 | 变更 |
| --- | --- |
| [001](migrations/001_project_entry_application_id.sql) | 补齐应用标识 `application_id`。 |
| [002](migrations/002_database_credentials.sql) | 增加 `credential_ciphertext`，为内置项目资源菜单补充查看和管理凭据的操作，不向普通角色授予权限。 |
| [003](migrations/003_application_resources.sql) | 增加模型名称 `model_names` 和连接命令 `connection_command`。 |
| [004](migrations/004_resource_options.sql) | 补齐资源和数据库类型选项，清理未引用且未修改的旧内置开发、预发布环境。保留有引用和自定义的选项。 |
| [005](migrations/005_governance_menus.sql) | 补齐早期系统治理预览菜单及各自的查看权限。保留操作日志和普通角色原有授权。跳过标识、路径、同级名称或权限编码冲突的菜单。 |
| [006](migrations/006_trim_governance.sql) | 保留操作日志和登录日志。仅撤下 005 引入且未自定义、未授权、无子菜单和额外操作的四个占位菜单。 |
| [007](migrations/007_credential_view_label.sql) | 更新内置的查看凭据操作名称。保留已有角色关联与密文。 |

资源环境字典只需保留通用、测试和生产。该字典不参与 API 启动环境选择。若迁移后还有旧环境，请先逐项核对资源归属并在后台改到实际环境，再停用或删除不需要的选项。脚本不会自动改动资源的环境。

## 数据关系和约束

- `admin_project` 保存项目。项目名称和标识全局唯一。`admin_service` 保存项目下的服务，名称和标识在项目内唯一。创建后项目标识、服务标识和服务所属项目固定。
- `admin_project_entry` 通过 `project_id` 关联项目。`service_id` 为空表示项目共用，否则复合外键保证服务属于该项目。环境值 `shared`、`test`、`prod` 对应通用、测试、生产。数据库连接命令由后端生成，须与密码分开。
- 每个部署应用单独登记为 `k8s` 类型。应用名称写入 `name`，部署平台的应用 ID 写入 `application_id`，控制台地址写入 `url`。`ai_application`、`security_audit` 也支持填写非保密的 `application_id` 和 `model_names`。这些字段均为可检索的普通资料。
- `admin_dictionary` 和 `admin_dictionary_item` 保存字典类型和选项。资源的类型、环境、数据库引擎分别引用 `resource_type`、`environment`、`database_engine` 的选项 ID。停用选项保留历史关联，正在使用的选项不能删除。
- `admin_user` 保存登录账号和加盐密码哈希，`admin_user_role` 关联账号与角色。`admin_role` 中的 `is_super_admin` 标识唯一的超级管理员角色，`admin_role_permission` 记录普通角色的授权。
- `admin_module`、`admin_menu` 和 `admin_permission` 分别保存模块、菜单树和权限。访问页面需要模块访问权和菜单查看权，写入还需对应的操作权限，例如 `projects.access`、`services.read`、`services.update`。停用上级菜单会同时阻止访问其下级页面。
- `admin_audit_log` 记录操作者名称、操作、目标和变更摘要。删除账号后保留审计历史。登录时间和审计时间以 UTC 写入。
- `admin_store.revision` 用于检查并发写入。业务变更、审计追加和版本递增在同一事务内提交。遇到版本冲突时刷新后重试。请通过 API 修改数据，直接改表会绕过权限、审计和缓存刷新。

## 凭据存储和恢复

数据库、AI 应用和安全审核资源各可保存一组凭据。后端用 AES-256-GCM、随机 nonce 和资源 ID 绑定的附加认证数据加密账号及密码或密钥，版本标记为 `v1:`。`credential_ciphertext` 为空表示未保存。资源查询只返回 `hasCredentials` 状态，凭据操作的审计记录不包含明文。不要把密文复制到其他资源或重写已加密资源的 ID。

凭据接口为 `POST /api/entries/{id}/credentials`。本机已登录的超级管理员和启用的 `general_admin` 管理员具备项目资源读取权限时，自动获得 `entries.credential_view`，提交 `{"operation":"reveal"}` 即可查看。只有超级管理员具备 `entries.credential_edit`，保存和清除仍需验证当前登录密码。两项都不允许通过角色权限表单单独转授。升级前应核对 `general_admin` 的成员和访问范围。

后端启动时只从 YAML 配置文件读取 `credentials.key`。密钥非空时，编码、长度或配置文件权限有误会导致启动失败。修改配置后请重启后端。构建目录含真实配置，配置副本权限为 `0600`。请勿将密钥写进 MySQL、提交到 Git 或公开构建目录。恢复时需要数据库快照和包含原密钥的配置备份。具体流程见[部署指南](../DEPLOYMENT.md#单独备份和恢复后端配置)。
