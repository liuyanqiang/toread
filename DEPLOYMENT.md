# 探路后台管理系统部署指南

后端依赖 MySQL 8.0.16+。部署示例使用一个 Go 服务进程、systemd 和 Nginx。API 与 Nginx 都监听回环地址，远程使用 SSH 转发。登录会话保存在进程内，重启后需要重新登录。

从旧版升级前，请先阅读第 4 节。新版本不读取旧 JSON，也不会在数据库连接失败时切换到本地文件。

## 1. 在构建机打包

构建机需要 Go 1.24+、GNU Make、Node.js 20.19+（20.x）或 22.12+、npm 和 tar。在项目根目录安装依赖并打包。

```bash
make install
make package
```

打包版本来自 `package.json`。以 `0.2.0` 为例，产物位于项目根目录的 `release/`。

- `admin-console-frontend-0.2.0.tar.gz` 内有 `index.html` 和 `assets/`。将它解压到 Web 根目录后，由 Nginx 提供页面。
- `admin-console-backend-0.2.0-linux-amd64.tar.gz` 内有 Go 可执行文件 `admin-console`、`database/`、`deploy/` 和本文。后端按目标架构编译，运行二进制所需的代码和依赖已打入发布包。

`make package` 默认生成 Linux amd64 后端。ARM64 目标机使用 `make package GOARCH=arm64`，后端包文件名以 `-linux-arm64.tar.gz` 结尾。只生成一端时可用 `make package-frontend` 或 `make package-backend`。

## 2. 在 Linux 部署发布包

目标机需要 Bash、systemd、Nginx、tar 和可用的 MySQL 8 数据库。生成密钥需 OpenSSL，备份示例使用 MySQL 8 客户端工具。用 `uname -m` 确认后端包架构，`x86_64` 对应 `amd64`，`aarch64` 对应 `arm64`。systemd 用专用账户直接运行 Go 二进制。

### 解压到版本目录

将两个发布包放到目标机的同一目录中，在该目录执行下面的命令。发布新版本时替换 `version`，每个版本使用独立目录。以下命令使用同一个 Bash 会话，升级时解压后转到第 4 节。

```bash
version=0.2.0
arch=amd64  # ARM64 目标机改为 arm64
base=/opt/admin-console
frontend_release="$base/frontend/releases/$version"
backend_release="$base/backend/releases/$version"

sudo install -d -m 0755 "$frontend_release" "$backend_release"
sudo tar --no-same-owner -xzf "admin-console-frontend-$version.tar.gz" -C "$frontend_release"
sudo tar --no-same-owner -xzf "admin-console-backend-$version-linux-$arch.tar.gz" -C "$backend_release"
sudo chmod -R a+rX "$frontend_release" "$backend_release"
test -f "$frontend_release/index.html" && test -x "$backend_release/admin-console"
```

### 首次配置数据库

先创建使用 `utf8mb4` 的独立空库。初始化所需的库内权限为 `CREATE`、`REFERENCES`、`SELECT`、`INSERT`、`UPDATE`、`DELETE`。连接配置放在版本目录外，由服务账号读取。

```bash
getent passwd admin-console >/dev/null ||
  sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin admin-console

sudo install -d -m 0750 -o root -g admin-console /etc/admin-console
sudo test -e /etc/admin-console/mysql.env ||
  sudo install -m 0600 -o admin-console -g admin-console /dev/null /etc/admin-console/mysql.env
sudoedit /etc/admin-console/mysql.env
sudo chown admin-console:admin-console /etc/admin-console/mysql.env
sudo chmod 0600 /etc/admin-console/mysql.env
```

在编辑器中按下列格式填入实际连接参数。使用 Unix 套接字时，可将主机、端口替换为 `MYSQL_SOCKET`。不要在此文件或 systemd 单元中保存后台账号的初始密码。

```dotenv
MYSQL_HOST=127.0.0.1
MYSQL_PORT=3306
MYSQL_DATABASE=数据库名
MYSQL_USER=数据库用户名
MYSQL_PASSWORD=数据库密码
```

### 创建资源凭据密钥

超级管理员可在本机加密保存数据库账号密码、AI 应用 API Key 和安全审核密钥。systemd 单元通过 `ADMIN_CREDENTIAL_KEY_FILE=/etc/admin-console/credential.key` 指定密钥路径。在开发环境未设置此变量时，后端从运行账号的 `~/.config/toread/credential.key` 读取。变量写入服务环境，数据库连接文件仅保存 MySQL 参数。

**仅在新库或已确认没有历史密文时生成一次。** 已有加密数据的部署必须使用原密钥。密钥为 32 字节随机数据的单行标准 Base64 编码。下列命令不会显示内容，也不会覆盖已有文件。

```bash
sudo bash -ec '
  umask 077
  set -C
  key=/etc/admin-console/credential.key
  [[ ! -e "$key" && ! -L "$key" ]] || { echo "密钥文件已存在，未覆盖" >&2; exit 1; }
  openssl rand -base64 32 > "$key"
  chown admin-console:admin-console "$key"
  chmod 0400 "$key"
'
```

密钥须为普通文件，禁止符号链接，文件权限必须为 `0400` 或 `0600`。首次生成后立即按第 4 节单独备份。密钥与发布版本无关，升级时沿用。不要把密钥内容放入环境变量、数据库、源码、Web 根目录或发布包。后端在每次凭据操作时读取文件，普通登录成功不能证明密钥可用。

```bash
sudo -u admin-console test -r /etc/admin-console/credential.key &&
  sudo stat -c '%U %G %a %F' /etc/admin-console/credential.key
```

### 首次初始化和启动

确认配置指向新库。由运行账号执行一次初始化，在终端提示时输入后台账号 `admin` 的初始密码。初始密码只通过临时环境变量传给初始化命令，首次登录时使用相同密码。初始化失败时先排查配置、权限和表结构，成功后再启动服务。

```bash
sudo -u admin-console bash -c '
  set -e
  cd "$1"
  export ADMIN_DB_CONFIG=/etc/admin-console/mysql.env
  IFS= read -rs -p "admin 初始密码：" ADMIN_INITIAL_PASSWORD
  echo
  export ADMIN_INITIAL_PASSWORD
  ./admin-console -init-db -schema ./database/schema.sql
  unset ADMIN_INITIAL_PASSWORD
' bash "$backend_release"
```

初始化会创建 `admin`、超级管理员角色、必要的模块、菜单、权限和字典。其他账号、项目、服务、资源及日志初始为空。日常运行只需要数据库读写权限，可收回建表和创建外键权限。重复初始化不会重置密码。

```bash
sudo ln -sfnT "$backend_release" "$base/backend/current"
sudo install -m 0644 "$backend_release/deploy/admin-console.service" /etc/systemd/system/admin-console.service
sudo systemctl daemon-reload
sudo systemctl enable --now admin-console
sudo systemctl is-active admin-console
```

systemd 单元通过 `ADMIN_DB_CONFIG=/etc/admin-console/mysql.env` 指定配置文件，默认 API 地址为 `127.0.0.1:4010`。更换数据库配置后重启后端。

### 启用前端和反向代理

```bash
sudo ln -sfnT "$frontend_release" "$base/frontend/current"
sudo install -m 0644 "$backend_release/deploy/nginx.conf" /etc/nginx/conf.d/admin-console.conf
sudo nginx -t
sudo systemctl enable --now nginx
sudo systemctl reload nginx
```

此步骤假设 Nginx 的 `http` 块包含 `/etc/nginx/conf.d/*.conf`。若发行版使用其他站点配置目录，把样例放进实际加载的目录。Nginx 保留 `/api/` 请求路径并代理到后端，其他页面路由回退到 `index.html`。浏览器从同一个地址访问前端和 API，登录 Cookie 按同源请求传递。

保持 `listen 127.0.0.1:8080`，向后端转发原始 `Host`（含端口，使用 `$http_host`），通过 `$proxy_add_x_forwarded_for` 追加实际客户端地址。不要将外部来源改写为回环地址，不要记录凭据接口的请求体、响应体或 Cookie。停用旧的公网和局域网反向代理入口，检查同一端口是否还有其他监听。

修改端口时同步更新配置。后端端口对应单元的 `PORT` 和 Nginx 的 `proxy_pass`，前端端口对应 Nginx 的 `listen`。修改单元后执行 `systemctl daemon-reload` 并重启后端，修改 Nginx 配置后先执行 `nginx -t` 再重载。

## 3. 验证部署

在目标机检查页面、路由回退和 API。

```bash
curl -fsS -I http://127.0.0.1:8080/
curl -fsS -I http://127.0.0.1:8080/projects
curl -fsS http://127.0.0.1:8080/api/session
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/api/admins
```

前两条应返回 `200`，第三条应返回 `{"user":null}`，第四条应返回 `401`。在目标机打开 `http://127.0.0.1:8080/`，使用 `admin` 登录后默认进入 `/projects`。首次登录请在侧栏底部的账号菜单中选择「修改密码」，再用新密码登录。

### 通过本机地址管理凭据

部署主机可直接使用 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)。从其他电脑访问时，在管理员电脑建立 SSH 本地转发，保持终端打开，再访问 [http://127.0.0.1:18080/](http://127.0.0.1:18080/)。将 `user@server` 替换为有权访问部署主机的 SSH 账号和主机。操作完成后退出后台，按 Ctrl+C 关闭转发。

```bash
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:18080:127.0.0.1:8080 user@server
```

在「项目管理 → 项目资源」打开已启用的数据库、AI 应用或安全审核资源。超级管理员需再次验证当前后台登录密码，才能保存、查看、清除凭据。项目及所属服务也须启用。请在隔离验收环境使用临时值完成一次保存、查看、清除，确认操作日志只显示操作和目标。避免将真实密钥用于验收。普通角色没有凭据权限，凭据的明文和密文不会随资源列表下发。

凭据接口仅接受本机回环来源，检查 Host、转发链及浏览器的 Origin。出现 `403` 时检查登录密码、超级管理员身份、资源启用状态和访问地址。出现 `503` 时检查服务进程读到的密钥路径、文件属主、权限和编码。已有密文无法解密时停止变更，核对备份中的密钥版本。禁止用新密钥覆盖原文件来排障。

排查 `502` 时检查 API 服务状态、监听端口和 Nginx 代理地址。刷新页面出现 `404` 时检查站点配置是否加载、前端目录和 `try_files`。

```bash
sudo systemctl status admin-console
sudo journalctl -u admin-console -n 50
sudo nginx -t
```

## 4. 备份、升级与回滚

### 先检查版本兼容性

- 旧版 JSON 和早期数字主键表结构与本版不兼容。保留旧服务、配置、数据和备份，按首次部署流程为本版准备独立空库。旧 JSON 不会导入。需要保留旧业务数据时，先在隔离环境完成迁移验证。切换前停止旧服务，保留旧版本目录和原配置，以便回滚。
- 已在使用本版 MySQL 结构时，先核对新版本的结构变更和迁移说明。`-init-db` 无法替换已有表结构。不要通过清库或删除初始化标记升级、重置密码或回滚。

### 单独备份和恢复凭据密钥

将每个实例的密钥交由受控的密钥保管系统保存，或复制到独立加密介质。记录备份版本和对应数据库快照的日期。不要与数据库转储、应用发布包或数据库连接配置放在一起。密钥丢失后，现有凭据无法解密，重置后台密码也无法恢复。轮换需要重新加密所有凭据，直接替换文件会使原密文失效。

下例假设已在 `/mnt/secure-keys` 挂载专用加密介质，并以 root 限制目录访问。执行前确认实际挂载和加密状态，完成后卸载介质。密钥路径如有自定义请同步替换。

```bash
key_backup="/mnt/secure-keys/admin-console-$(date +%Y%m%d-%H%M%S)"
mountpoint -q /mnt/secure-keys &&
  sudo mkdir -m 0700 "$key_backup" &&
  sudo install -o root -g root -m 0400 /etc/admin-console/credential.key "$key_backup/credential.key" &&
  sudo cmp -s /etc/admin-console/credential.key "$key_backup/credential.key"
```

恢复时，先停止服务，确认数据库快照与密钥版本匹配。将 `key_backup` 指向所选备份目录。在新主机上先准备第 2 节的账号和配置目录。以下命令仅在目标路径不存在时恢复，保留现有文件供核对。

```bash
sudo test ! -e /etc/admin-console/credential.key &&
  sudo test ! -L /etc/admin-console/credential.key &&
  sudo install -o admin-console -g admin-console -m 0400 \
    "$key_backup/credential.key" /etc/admin-console/credential.key &&
  sudo cmp -s "$key_backup/credential.key" /etc/admin-console/credential.key
```

在隔离环境恢复副本时，使用与数据库匹配的密钥验证能否打开已有的测试凭据。不要外传、打印或截图明文。

### 备份现有 MySQL 版本

按第 2 节解压新版本。记录当前版本路径，停止所有写入该库的 API 实例。下例使用本机 TCP 连接，请按实际配置替换地址、端口、备份用户和库名。使用套接字时改用 `--socket`。数据库备份包含账号密码哈希、内部资源信息及可能存在的凭据密文，须限制读取权限。若已使用凭据功能，先确认有对应的独立密钥备份。

```bash
previous_frontend=$(readlink -f "$base/frontend/current")
previous_backend=$(readlink -f "$base/backend/current")
backup="/var/backups/admin-console/$(date +%Y%m%d-%H%M%S)"
sudo install -d -m 0700 "$backup"
printf '%s\n' "$previous_frontend" "$previous_backend" | sudo tee "$backup/releases" >/dev/null
sudo install -m 0600 /etc/systemd/system/admin-console.service "$backup/admin-console.service"
sudo install -m 0600 /etc/nginx/conf.d/admin-console.conf "$backup/admin-console.conf"
sudo install -m 0600 /etc/admin-console/mysql.env "$backup/mysql.env"
sudo systemctl stop admin-console &&
sudo mysqldump --host=127.0.0.1 --port=3306 --user=backup_user --password \
  --single-transaction --quick --no-tablespaces --set-gtid-purged=OFF \
  --skip-add-drop-table --result-file="$backup/database.sql" admin_console &&
sudo chmod 0600 "$backup/database.sql"
```

确认备份命令成功，并在独立库验证可恢复性。备份失败时先恢复原服务，不要切换版本。需要迁移表结构时，按对应版本说明完成迁移和核对，再执行下面的命令。

### 升级已有项目资源表

仅对已有 `admin_project_entry` 和初始化标记的 MySQL 库执行。使用具有 `ALTER` 及库内读写权限的迁移账号，将 `admin_console` 换成实际库名。先在已恢复的独立副本演练。全新安装已包含这些变更，可跳过本节。

| 脚本 | 作用 |
| --- | --- |
| 001 | 增加 `application_id`，保留原有记录。 |
| 002 | 增加 `credential_ciphertext`，补齐内置项目资源菜单的凭据操作，保留已有角色授权。 |
| 003 | 增加 `model_names` 和 `connection_command`。 |
| 004 | 补齐缺少的资源类型和数据库引擎，清理未引用且未修改的旧内置开发、预发布环境。 |
| 005 | 补齐早期系统治理预览菜单及查看权限，跳过冲突项。 |
| 006 | 精简系统治理，保留操作日志和登录日志。已执行 005 的库只需追加 006。 |

升级前核对旧环境引用。若列表存在开发、预发布或自定义环境，先确认其用途。004 会保留有引用的环境和自定义项，不会把资源自动改到测试或生产。升级后按实际用途通过后台迁移引用，再停用或删除不需要的选项。最终部署环境仅保留「通用」`shared`、「测试」`test`、「生产」`prod`。

```bash
database_name=admin_console
mysql_args=(--host=127.0.0.1 --port=3306 --user=migration_user --password --default-character-set=utf8mb4)
mysql "${mysql_args[@]}" "$database_name" -e "
  SELECT d.item_value, d.name, d.status, COUNT(e.id) AS refs
  FROM admin_dictionary_item d
  LEFT JOIN admin_project_entry e ON e.environment_id=d.id
  WHERE d.dictionary_id='dict-environment'
  GROUP BY d.id, d.item_value, d.name, d.status;"
```

确认目标库和历史数据后按顺序执行。每次连接都会提示输入迁移账号的密码。中途失败时暂停发布，核对已提交的变更。MySQL 的 DDL 会单独提交。

```bash
(
  set -e
  for migration in 001_project_entry_application_id.sql 002_database_credentials.sql \
                   003_application_resources.sql 004_resource_options.sql 005_governance_menus.sql 006_trim_governance.sql
  do
    mysql "${mysql_args[@]}" "$database_name" < "$backend_release/database/migrations/$migration"
  done
  mysql "${mysql_args[@]}" "$database_name" -e "
    SHOW COLUMNS FROM admin_project_entry WHERE Field IN
      ('application_id','credential_ciphertext','model_names','connection_command');
    SELECT code, status FROM admin_permission WHERE menu_id='menu-entries'
      AND code IN ('entries.credential_view','entries.credential_edit');
    SELECT m.code, m.route_path, p.code AS read_permission
    FROM admin_menu m LEFT JOIN admin_permission p ON p.menu_id=m.id AND p.kind='menu'
    WHERE m.module_id='module-governance' AND m.is_system=1 ORDER BY m.sort_order;
    SELECT d.code, i.item_value, i.name, i.status
    FROM admin_dictionary d JOIN admin_dictionary_item i ON i.dictionary_id=d.id
    WHERE d.code IN ('environment','resource_type','database_engine')
    ORDER BY d.code, i.sort_order;
    SELECT COUNT(*) AS encrypted_records FROM admin_project_entry WHERE credential_ciphertext <> '';"
)
```

确认 4 个字段和 2 个凭据操作齐全。核对 K8s 应用、平台入口、日志、AI 应用、安全审核及数据库引擎选项。若自定义选项与内置名称或值冲突，请先核对业务含义。若 `encrypted_records` 大于零，必须使用对应的原密钥。首次启用且无密钥时按第 2 节创建并单独备份。

系统治理默认只保留操作日志（`audit.read`）和登录日志（`login_logs.read`）。006 会跳过已定制、已授权、有子菜单或额外操作的预览菜单。若仍有多余入口，请先核对其现有用途和授权。升级后刷新页面即可重新加载菜单。

### 切换版本

保留原版本目录，核对新单元中的端口、数据库配置和凭据密钥路径。将已有自定义设置合入部署模板。先切换 Nginx 配置，确保回环监听及客户端地址转发已生效，再启动新 API。

```bash
sudo install -m 0644 "$backend_release/deploy/nginx.conf" /etc/nginx/conf.d/admin-console.conf &&
  sudo nginx -t &&
  sudo systemctl reload nginx &&
  sudo ln -sfnT "$backend_release" "$base/backend/current" &&
  sudo install -m 0644 "$backend_release/deploy/admin-console.service" /etc/systemd/system/admin-console.service &&
  sudo systemctl daemon-reload &&
  sudo systemctl start admin-console &&
  sudo systemctl is-active admin-console &&
  sudo ln -sfnT "$frontend_release" "$base/frontend/current"
```

重复第 3 节的验证，核对项目、服务、环境、资源和权限。

### 回滚

先停止新版本，保留当前数据库的独立备份。若旧版本兼容当前表结构，可继续使用当前库。若不兼容，将升级前的备份恢复到另一个空库，核对数据后将 `/etc/admin-console/mysql.env` 指向恢复库，保持 `admin-console` 所有及 `0600` 权限。恢复库只包含备份时的数据，切换前确认如何处理此后的新增和变更。旧 JSON 版本只能配合它原来的程序、服务单元和数据运行。

若使用凭据功能，先按上文恢复或核对数据库对应的密钥。若旧版不支持凭据，请在恢复的旧版数据库上运行，保留当前库及其独立密钥备份。检查代理配置与目标版本兼容，必要时参考 `$backup/admin-console.conf` 恢复自定义项，保留仅回环监听的限制。

以下命令用于回滚至已备份的 MySQL 版本。若已更换终端，请先恢复 `base`、`backup` 变量，并从 `$backup/releases` 依次取回 `previous_frontend` 和 `previous_backend`。

```bash
sudo test -f "$previous_frontend/index.html" &&
  sudo test -x "$previous_backend/admin-console" &&
  sudo test -f "$backup/admin-console.service" &&
  sudo systemctl stop admin-console &&
  sudo ln -sfnT "$previous_backend" "$base/backend/current" &&
  sudo ln -sfnT "$previous_frontend" "$base/frontend/current" &&
  sudo install -m 0644 "$backup/admin-console.service" /etc/systemd/system/admin-console.service &&
  sudo systemctl daemon-reload &&
  sudo systemctl start admin-console
```

回滚后重复第 3 节的验证。数据关系和并发写入机制见[数据库说明](database/README.md)。
