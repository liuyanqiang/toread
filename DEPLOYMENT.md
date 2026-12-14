# 探路后台管理系统部署指南

后端依赖 MySQL 8.0.16+。部署示例使用一个 Go 服务进程、systemd 和 Nginx。API 与 Nginx 都监听回环地址，远程使用 SSH 转发。登录会话保存在进程内，重启后需要重新登录。

从旧版升级前，请先阅读第 4 节。新版本不读取旧 JSON，也不会在数据库连接失败时切换到本地文件。

## 1. 构建发布目录

构建机需要 Go 1.24+、GNU Make、Node.js 20.19+（20.x）或 22.12+ 和 npm。在源码根目录先准备目标环境的配置。首次构建生产版本时，以下命令保留已有文件。

```bash
test -e configs/prod.yml || install -m 0600 configs/prod.example.yml configs/prod.yml
chmod 0600 configs/prod.yml
```

编辑 `configs/prod.yml`，保留 `environment: prod`。在 `mysql` 下填写 `database`、`user`、`password`，并明确填写 `host` 或 `socket`。密码和密钥用引号包裹，注意 YAML 转义。旧库请先备份原配置，按[配置字段表](database/README.md#连接配置)迁入数据库参数和原密钥。不要在此保存后台账号的初始密码。

### 配置资源凭据密钥

在 `credentials` 下的 `key: ""` 引号内填写 32 字节随机密钥的单行标准 Base64 编码，保留末尾的 `=`。使用同一数据库的实例须使用相同密钥。暂不使用凭据功能时可留空。

**已有密文必须沿用原密钥。** 仅限没有历史密文的新库，可保留模板中的空值，使用 Python 3.8+ 标准库生成一次。脚本只替换模板中的空密钥行，不回显密钥。生成本机测试库密钥时，将首行的配置路径改为 `configs/test.yml`。

```bash
python3 -I - configs/prod.yml <<'PY'
import base64, os, pathlib, re, secrets, stat, sys, tempfile

cfg = pathlib.Path(sys.argv[1])
info = cfg.lstat()
if not stat.S_ISREG(info.st_mode) or stat.S_IMODE(info.st_mode) not in (0o400, 0o600):
    sys.exit("请检查配置文件类型及权限")
data = cfg.read_bytes()
if re.findall(rb"(?m)^ *key:.*$", data) != [b'  key: ""']:
    sys.exit("未找到唯一的空密钥项，请核对配置")
updated = re.sub(rb'(?m)^  key: ""$', b'  key: "' + base64.b64encode(secrets.token_bytes(32)) + b'"', data)
tmp = tempfile.NamedTemporaryFile(dir=cfg.parent, delete=False)
try:
    with tmp:
        tmp.write(updated)
        tmp.flush()
        if os.geteuid() == 0:
            os.fchown(tmp.fileno(), info.st_uid, info.st_gid)
        os.fchmod(tmp.fileno(), stat.S_IMODE(info.st_mode))
        os.fsync(tmp.fileno())
    if not os.path.samestat(info, cfg.lstat()) or cfg.read_bytes() != data:
        sys.exit("配置已变化，请重新核对")
    os.replace(tmp.name, cfg)
finally:
    pathlib.Path(tmp.name).unlink(missing_ok=True)
PY
```

### 编译

在构建机执行以下命令，先用 `make check` 运行 Go 自动化测试，再编译生产版本。发布到测试环境时，最后一行改用 `make test`。两种 Linux 构建默认面向 amd64。若目标机 `uname -m` 输出 `aarch64`，使用 `make prod GOARCH=arm64` 或 `make test GOARCH=arm64`。

```bash
make install
make check
make prod
```

| 命令 | 目标平台 | 原样复制的配置 | 在目标机 `build/` 目录手动启动 API |
| --- | --- | --- | --- |
| `make prod` 或 `make package` | Linux，默认 amd64 | `configs/prod.yml` | `./toread -env prod` |
| `make test` | Linux，默认 amd64 | `configs/test.yml` | `./toread -env test` |
| `make build` | 本机系统和架构 | `configs/test.yml` | `./toread -env test` |

完整构建前，对应的实际配置文件必须存在。测试配置从 `configs/test.example.yml` 创建。`make dev` 直接读取源码中的测试配置，不修改构建目录。由 systemd 管理的服务无需另行手动启动。

```text
build/
├── toread
├── frontend/       index.html、assets/
└── configs/        prod.yml 或 test.yml，仅一份，权限 0600
```

**构建目录含真实配置。** 每次完整构建都会替换上次产物。传输前核对环境和架构，使用受保护的通道发送到目标主机的私有目录。请勿公开上传、提交到 Git 或直接用 Nginx 提供整个目录。

## 2. 在 Linux 部署

目标机需要 Bash、systemd、Nginx 和可用的 MySQL 8 数据库。备份和迁移示例使用 MySQL 8 客户端工具。每次部署使用独立的临时工作目录，权限设为 `0700`。以下命令在该目录内的同一 Bash 会话中运行。

| 场景 | 准备的文件 |
| --- | --- |
| 日常发布 | 生产构建的 `build/`。服务继续使用 `/etc/toread/configs/prod.yml`。 |
| 首次安装 | 另从同版源码复制 `deploy/toread.service` 和 `deploy/nginx.conf`。在服务器初始化新库时还需 `database/schema.sql`。 |
| 升级 | 有数据库迁移时另取 `database/migrations/`，部署模板有改动时另取 `deploy/`。 |

另取的文件保留源码中的相对路径，`database/` 和 `deploy/` 与 `build/` 平级。**Nginx 只提供前端静态文件。**

### 安装到独立版本目录

```bash
stage="$PWD"
base=/opt/toread
version_id=$(date +%Y%m%d-%H%M%S)
frontend_dir="$base/frontend/versions/$version_id"
api_dir="$base/api/versions/$version_id"

test -f build/configs/prod.yml && test ! -L build/configs/prod.yml && test ! -e build/configs/test.yml &&
  chmod 0600 build/configs/prod.yml &&
  sudo install -d -m 0755 "$base/frontend/versions" "$base/api/versions" &&
  sudo mkdir -m 0755 "$frontend_dir" "$api_dir" &&
  sudo cp -R build/frontend/index.html build/frontend/assets "$frontend_dir/" &&
  sudo chmod -R u=rwX,go=rX "$frontend_dir" &&
  sudo install -m 0755 build/toread "$api_dir/toread"
```

确认执行成功后，新安装继续准备生产配置。日常发布和升级转到第 4 节，先备份再切换。若命令失败，请先核对目标环境和文件。

### 准备生产配置

首次安装时创建服务账号，将构建中的生产配置安装到固定位置。若目标文件已存在，保留原文件。核对数据库和密钥后按第 4 节单独备份。后续发布需要更新配置时，先备份再合并变更，保留数据库对应的密钥。

```bash
getent passwd toread >/dev/null ||
  sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin toread

cfg=/etc/toread/configs/prod.yml
sudo install -d -m 0750 -o root -g toread /etc/toread /etc/toread/configs &&
  sudo test ! -L "$cfg" &&
  (sudo test -f "$cfg" || sudo install -m 0600 -o toread -g toread "$stage/build/configs/prod.yml" "$cfg")
```

### 首次初始化和启动

已初始化的数据库跳过下面的初始化命令。新库使用 `utf8mb4`，初次建表需 `CREATE`、`REFERENCES` 和读写权限。可在源码根目录通过 `make db-init ENV=prod` 初始化，或在服务器使用下列命令。后者会把单独准备的建表脚本临时放到服务账号可读的位置。密码通过终端隐藏输入，仅在初始化子进程中生效。

```bash
(
  set -e
  schema=$(sudo mktemp /run/toread-init.XXXXXXXX)
  trap 'sudo rm -f -- "$schema"' EXIT
  sudo install -m 0640 -o root -g toread "$stage/database/schema.sql" "$schema"
  sudo -u toread bash -ec '
    IFS= read -rs -p "admin 初始密码：" ADMIN_INITIAL_PASSWORD
    echo
    export ADMIN_INITIAL_PASSWORD
    "$1" -env prod -config-dir /etc/toread/configs -init-db -schema "$2"
  ' bash "$api_dir/toread" "$schema"
)
```

初始化会创建 `admin`、超级管理员角色、必要的模块、菜单、权限和字典。其他账号、项目、服务、资源及日志初始为空。日常运行只需要数据库读写权限，可收回建表和创建外键权限。重复初始化不会重置密码。

```bash
sudo ln -sfnT "$api_dir" "$base/api/current"
sudo install -m 0644 "$stage/deploy/toread.service" /etc/systemd/system/toread.service
sudo systemctl daemon-reload
sudo systemctl enable --now toread
sudo systemctl is-active toread
```

systemd 单元为 `toread.service`，运行账号和组均为 `toread`。服务执行 `/opt/toread/api/current/toread -env prod -config-dir /etc/toread/configs`，默认 API 地址为 `127.0.0.1:4010`。更换数据库配置后重启后端。

### 启用前端和反向代理

```bash
sudo ln -sfnT "$frontend_dir" "$base/frontend/current"
sudo install -m 0644 "$stage/deploy/nginx.conf" /etc/nginx/conf.d/toread.conf
sudo nginx -t
sudo systemctl enable --now nginx
sudo systemctl reload nginx
```

Nginx 从 `/opt/toread/frontend/current` 提供静态页面。此步骤假设 Nginx 的 `http` 块包含 `/etc/nginx/conf.d/*.conf`。若发行版使用其他站点配置目录，把样例放进实际加载的目录。Nginx 保留 `/api/` 请求路径并代理到后端，其他页面路由回退到 `index.html`。浏览器从同一个地址访问前端和 API，登录 Cookie 按同源请求传递。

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

在「项目管理 → 项目资源」打开已启用的数据库、AI 应用或安全审核资源。项目和所属服务也须启用。超级管理员和有项目资源读取权限的管理员（`general_admin`）可直接查看凭据，30 秒后或切换标签页时自动关闭。其他角色不能查看凭据。仅超级管理员可在验证当前后台密码后保存或清除凭据。请在隔离验收环境用临时值验证上述操作，确认操作日志只显示操作和目标，资源列表不下发明文和密文。

凭据接口仅接受本机回环来源，检查 Host、转发链及浏览器的 Origin。出现 `403` 时检查管理员角色、资源查看权限、资源启用状态和访问地址。保存或清除时还需检查超级管理员身份与登录密码。出现 `503` 时检查服务读取的配置是否已填写 `credentials.key`，修改后重启服务。密钥非空时，编码、长度或文件权限有误会导致启动失败。已有密文无法解密时停止变更，核对备份中的密钥版本，切勿重新生成密钥。

排查 `502` 时检查 API 服务状态、监听端口和 Nginx 代理地址。刷新页面出现 `404` 时检查站点配置是否加载、前端目录和 `try_files`。

```bash
sudo systemctl status toread
sudo journalctl -u toread -n 50
sudo nginx -t
```

## 4. 备份、升级与回滚

### 先检查版本兼容性

- 旧版 JSON 和早期数字主键表结构与本版不兼容。保留旧服务、配置、数据和备份，按首次部署流程为本版准备独立空库。旧 JSON 不会导入。需要保留旧业务数据时，先在隔离环境完成迁移验证。切换前停止旧服务，保留旧版本目录和原配置，以便回滚。
- 已在使用本版 MySQL 结构时，先核对新版本的结构变更和迁移说明。`-init-db` 无法替换已有表结构。不要通过清库或删除初始化标记升级、重置密码或回滚。
- 旧版使用 `.env` 时，先加密备份原文件。构建前对照[配置字段表](database/README.md#连接配置)把原数据库参数和原密钥迁入 `configs/prod.yml`，再按第 2 节[准备生产配置](#准备生产配置)。不要覆盖原文件。新版不回退读取 `.env`，已有库跳过首次初始化。
- 从使用其他名称的旧服务迁入时，保留原安装目录及链接，记录旧服务名、启动状态、站点配置路径和运行账号。单独备份原配置和密钥，按第 2 节[准备生产配置](#准备生产配置)创建 `toread` 账号及配置目录，将已核对的生产配置安装到 `/etc/toread/configs/prod.yml`。核对 `environment: prod`，跳过首次初始化。原数据库无需改名。
- 核对 `general_admin` 的角色成员，升级后他们可直接查看有权访问的全部项目和环境的凭据。

### 单独备份和恢复后端配置

`prod.yml` 同时包含数据库连接密码和凭据加密密钥。请在受控的密钥保管系统或独立加密介质中保存配置备份，记录对应的数据库快照日期。不要把配置和 SQL 转储放在一起。密钥丢失后无法解密旧凭据，重置后台密码也无法恢复。轮换密钥需要重新加密已有凭据。

下例假设 `/mnt/secure-keys` 已挂载专用加密介质，并由 root 限制目录访问。执行前确认实际挂载和加密状态，完成后卸载介质。

```bash
config_backup="/mnt/secure-keys/toread-$(date +%Y%m%d-%H%M%S)"
mountpoint -q /mnt/secure-keys &&
  sudo mkdir -m 0700 "$config_backup" &&
  sudo install -o root -g root -m 0400 /etc/toread/configs/prod.yml "$config_backup/prod.yml" &&
  sudo cmp -s /etc/toread/configs/prod.yml "$config_backup/prod.yml"
```

恢复时先停止服务，核对数据库快照对应的配置版本。将 `config_backup` 指向所选备份目录。新主机先准备第 2 节的账号和配置目录。以下命令仅在目标路径不存在时恢复。

```bash
sudo test ! -e /etc/toread/configs/prod.yml &&
  sudo test ! -L /etc/toread/configs/prod.yml &&
  sudo install -o toread -g toread -m 0600 \
    "$config_backup/prod.yml" /etc/toread/configs/prod.yml &&
  sudo cmp -s "$config_backup/prod.yml" /etc/toread/configs/prod.yml
```

启动前核对恢复库的连接参数，保留原密钥。旧版的 `.env` 备份请按第 1 节迁入新模板，沿用配置中的原密钥或从旧密钥备份取回原值。在隔离环境验证可否打开已有测试凭据，勿打印或截图明文。

### 备份现有 MySQL 版本

按第 2 节将新版本安装到独立目录后，先按当前部署方式备份应用，再停止对数据库的写入。

- 若**旧服务仍使用原名称**，请先备份原 systemd 单元和 Nginx 站点文件，记录开机启动设置并按原名称停止服务。保留原目录、账号和链接。跳过下方命令，直接备份数据库。
- 若**现有服务是 `toread`**，请用以下命令备份版本路径、服务单元和站点配置，供回滚时使用。

```bash
backup="/var/backups/toread/$(date +%Y%m%d-%H%M%S)"
previous_frontend=$(readlink -e "$base/frontend/current") &&
  previous_api=$(readlink -e "$base/api/current") &&
  sudo install -d -m 0700 "$backup" &&
  printf '%s\n' "$previous_frontend" "$previous_api" | sudo tee "$backup/versions" >/dev/null &&
  sudo install -m 0600 /etc/systemd/system/toread.service "$backup/toread.service" &&
  sudo install -m 0600 /etc/nginx/conf.d/toread.conf "$backup/toread.conf" &&
  sudo systemctl stop toread
```

**两种部署都需备份数据库。** 停止所有写入实例，按实际情况替换地址、端口、备份用户和库名。使用套接字时改用 `--socket`。转储包含账号密码哈希、内部资源信息和凭据密文，请与配置备份分开保管。

```bash
database_name=toread
dump_dir="/var/backups/toread/db-$(date +%Y%m%d-%H%M%S)"
sudo install -d -m 0700 "$dump_dir" &&
  sudo mysqldump --host=127.0.0.1 --port=3306 --user=backup_user --password \
    --single-transaction --quick --no-tablespaces --set-gtid-purged=OFF \
    --skip-add-drop-table --result-file="$dump_dir/database.sql" "$database_name" &&
  sudo chmod 0600 "$dump_dir/database.sql"
```

确认转储成功，并在独立库验证可恢复性。备份失败时先恢复原服务，不要切换版本。

### 升级已有项目资源表

没有待执行迁移时跳到[切换版本](#切换版本)。迁移脚本单独放在 `$stage/database/migrations/`。以下步骤仅对已有 `admin_project_entry` 和初始化标记的 MySQL 库执行。使用具有 `ALTER` 及库内读写权限的迁移账号，确认 `database_name` 仍指向已备份的实际库。先在已恢复的独立副本演练。全新安装已包含这些变更，可跳过本节。

| 脚本 | 作用 |
| --- | --- |
| 001 | 增加 `application_id`，保留原有记录。 |
| 002 | 增加 `credential_ciphertext`，补齐内置项目资源菜单的凭据操作，保留已有角色授权。 |
| 003 | 增加 `model_names` 和 `connection_command`。 |
| 004 | 补齐缺少的资源类型和数据库引擎，清理未引用且未修改的旧内置开发、预发布环境。 |
| 005 | 补齐早期系统治理预览菜单及查看权限，跳过冲突项。 |
| 006 | 精简系统治理，保留操作日志和登录日志。|
| 007 | 更新内置查看凭据权限的名称，保留授权记录和已有密文。 |

升级前核对旧环境引用。若列表存在开发、预发布或自定义环境，先确认其用途。004 会保留有引用的环境和自定义项，不会把资源自动改到测试或生产。升级后按实际用途通过后台迁移引用，再停用或删除不需要的选项。资源字典最终只保留「通用」`shared`、「测试」`test`、「生产」`prod`。

```bash
mysql_args=(--host=127.0.0.1 --port=3306 --user=migration_user --password --default-character-set=utf8mb4)
mysql "${mysql_args[@]}" "$database_name" -e "
  SELECT d.item_value, d.name, d.status, COUNT(e.id) AS refs
  FROM admin_dictionary_item d
  LEFT JOIN admin_project_entry e ON e.environment_id=d.id
  WHERE d.dictionary_id='dict-environment'
  GROUP BY d.id, d.item_value, d.name, d.status;"
```

确认目标库和历史数据后按顺序执行尚未应用的脚本。请先从下面的列表移除已完成的迁移。每次连接都会提示输入迁移账号的密码。中途失败时暂停发布，核对已提交的变更。MySQL 的 DDL 会单独提交。

```bash
(
  set -e
  for migration in 001_project_entry_application_id.sql 002_database_credentials.sql \
                   003_application_resources.sql 004_resource_options.sql 005_governance_menus.sql 006_trim_governance.sql 007_credential_view_label.sql
  do
    mysql "${mysql_args[@]}" "$database_name" < "$stage/database/migrations/$migration"
  done
  mysql "${mysql_args[@]}" "$database_name" -e "
    SHOW COLUMNS FROM admin_project_entry WHERE Field IN
      ('application_id','credential_ciphertext','model_names','connection_command');
    SELECT code, name, status FROM admin_permission WHERE menu_id='menu-entries'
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

确认 4 个字段和 2 个凭据操作齐全。核对 K8s 应用、平台入口、日志、AI 应用、安全审核及数据库引擎选项。若自定义选项与内置名称或值冲突，请先核对业务含义。若 `encrypted_records` 大于零，必须使用对应的原密钥。首次启用且无密钥时按第 1 节生成一次，更新服务器配置并单独备份。

系统治理默认只保留操作日志（`audit.read`）和登录日志（`login_logs.read`）。006 会跳过已定制、已授权、有子菜单或额外操作的预览菜单。若仍有多余入口，请先核对其现有用途和授权。升级后刷新页面即可重新加载菜单。

### 切换版本

日常发布沿用已有服务单元、Nginx 站点和 `/etc/toread/configs/prod.yml`。确认旧服务已停止，生产配置指向目标库。修改配置时先备份并核对密钥，使用 `sudoedit /etc/toread/configs/prod.yml` 合并变更，保持原文件属主和 `0600` 权限。

**仅在部署模板变更或从其他服务名称迁入时**，从同版源码单独准备 `deploy/`，核对端口等自定义设置后安装下列模板。若站点文件名改变，先将原站点移出 Nginx 加载目录。

```bash
sudo install -m 0644 "$stage/deploy/toread.service" /etc/systemd/system/toread.service &&
  sudo install -m 0644 "$stage/deploy/nginx.conf" /etc/nginx/conf.d/toread.conf &&
  sudo nginx -t &&
  sudo systemctl daemon-reload &&
  sudo systemctl reload nginx
```

日常发布和升级都执行下面的切换命令。

```bash
sudo ln -sfnT "$api_dir" "$base/api/current" &&
  sudo ln -sfnT "$frontend_dir" "$base/frontend/current" &&
  sudo systemctl enable --now toread &&
  sudo systemctl is-active toread
```

重复第 3 节的验证，核对项目、服务、环境、资源和权限。确认已备份生产配置后，妥善清理临时工作目录中的敏感副本。若从其他服务名称迁入，验收后按原名称关闭旧服务的开机启动，保留原文件便于回滚。

### 回滚

先停止 `toread`，单独备份当前数据库。旧版兼容当前表结构时可沿用当前库。若不兼容，将升级前的转储恢复到另一个空库，核对数据并把目标版本的配置指向恢复库。确认已处理备份后的新增与变更，密钥与目标库匹配，文件属主与运行账号一致。回滚到使用 `.env` 的程序时恢复原格式配置。旧 JSON 版本仅能配合原程序、配置和数据运行。

**回到更名前的旧服务**时，关闭 `toread` 的开机启动，将 `/etc/nginx/conf.d/toread.conf` 移出 Nginx 的加载目录。恢复原站点配置、原服务单元及其所需的配置和密钥。执行 `sudo systemctl daemon-reload`，按原名称启动旧服务并恢复原开机启动设置。执行 `sudo nginx -t && sudo systemctl reload nginx`。保留仅回环监听的限制，跳过以下同名服务的命令。

**回到上一个 `toread` 版本**时，将 `backup` 指向升级前的应用备份目录。若已更换终端，请重新设置 `base=/opt/toread`。确认数据库配置已恢复后执行以下命令。

```bash
{
  IFS= read -r previous_frontend
  IFS= read -r previous_api
} < <(sudo cat "$backup/versions")
sudo test -f "$previous_frontend/index.html" &&
  sudo test -x "$previous_api/toread" &&
  sudo test -f "$backup/toread.service" &&
  sudo test -f "$backup/toread.conf" &&
  sudo systemctl stop toread &&
  sudo ln -sfnT "$previous_api" "$base/api/current" &&
  sudo ln -sfnT "$previous_frontend" "$base/frontend/current" &&
  sudo install -m 0644 "$backup/toread.service" /etc/systemd/system/toread.service &&
  sudo install -m 0644 "$backup/toread.conf" /etc/nginx/conf.d/toread.conf &&
  sudo nginx -t &&
  sudo systemctl daemon-reload &&
  sudo systemctl start toread &&
  sudo systemctl reload nginx
```

回滚后重复第 3 节的验证。数据关系和并发写入机制见[数据库说明](database/README.md)。
