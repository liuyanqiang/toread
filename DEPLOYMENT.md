# 序控管理后台部署

当前构建用于本地或隔离环境演示。前端首访会用内置演示超管自动登录，后端使用 Mock JSON 和内存会话。示例让 Nginx 和 API 都监听回环地址，远程体验走 SSH 转发。接入真实账号或数据前，需要替换演示登录和数据存储。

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

`make build` 将前端构建到 `frontend/dist/`，将本机 Go 服务构建到 `build/admin-console`。在项目根目录执行 `./build/admin-console` 可启动 API。使用 `make dev` 启动开发环境，使用 `make preview` 构建并启动页面预览与 API。[本地预览](http://127.0.0.1:4173/)

## 2. 在 Linux 部署发布包

目标机需要 systemd、Nginx 和 tar。用 `uname -m` 确认后端包架构，`x86_64` 对应 `amd64`，`aarch64` 对应 `arm64`。systemd 用专用账户直接运行 Go 二进制。

### 解压到版本目录

将两个发布包放到目标机的同一目录中，在该目录执行下面的命令。发布新版本时替换 `version`，每个版本使用独立目录。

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

### 首次启动后端

```bash
getent passwd admin-console >/dev/null ||
  sudo useradd --system --user-group --no-create-home --shell /usr/sbin/nologin admin-console

sudo ln -sfnT "$backend_release" "$base/backend/current"
sudo install -m 0644 "$backend_release/deploy/admin-console.service" /etc/systemd/system/admin-console.service
sudo systemctl daemon-reload
sudo systemctl enable --now admin-console
sudo systemctl is-active admin-console
```

默认 API 地址为 `127.0.0.1:4010`。单元通过 `StateDirectory=admin-console` 为服务用户准备 `/var/lib/admin-console/`，业务数据保存在其中的 `state.json`，与代码版本目录分开。服务重启后会话会失效，保存到 JSON 的数据会保留。每个 JSON 文件由一个后端实例写入。

### 启用前端和反向代理

```bash
sudo ln -sfnT "$frontend_release" "$base/frontend/current"
sudo install -m 0644 "$backend_release/deploy/nginx.conf" /etc/nginx/conf.d/admin-console.conf
sudo nginx -t
sudo systemctl enable --now nginx
sudo systemctl reload nginx
```

此步骤假设 Nginx 的 `http` 块包含 `/etc/nginx/conf.d/*.conf`。若发行版使用其他站点配置目录，把样例放进实际加载的目录。Nginx 保留 `/api/` 请求路径并代理到后端，其他页面路由回退到 `index.html`。浏览器从同一个地址访问前端和 API，登录 Cookie 按同源请求传递。

修改端口时同步更新配置。后端端口对应单元的 `PORT` 和 Nginx 的 `proxy_pass`，前端端口对应 Nginx 的 `listen`。修改单元后执行 `systemctl daemon-reload` 并重启后端，修改 Nginx 配置后先执行 `nginx -t` 再重载。

## 3. 验证部署

在目标机检查页面、路由回退和 API。

```bash
curl -fsS -I http://127.0.0.1:8080/
curl -fsS -I http://127.0.0.1:8080/roles
curl -fsS http://127.0.0.1:8080/api/session
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/api/admins
```

前两条应返回 `200`，第三条应返回 `{"user":null}`，第四条应返回 `401`。在目标机浏览器打开 `http://127.0.0.1:8080/` 可验证登录、侧栏导航和页面刷新。

从其他电脑访问时，在本机建立 SSH 转发，再打开 [http://127.0.0.1:18080/](http://127.0.0.1:18080/)。

```bash
ssh -N -L 127.0.0.1:18080:127.0.0.1:8080 user@server
```

排查 `502` 时检查 API 服务状态、监听端口和 Nginx 代理地址。刷新页面出现 `404` 时检查站点配置是否加载、前端目录和 `try_files`。

```bash
sudo systemctl status admin-console
sudo journalctl -u admin-console -n 50
sudo nginx -t
```

## 4. 升级、回滚与数据

先按「解压到版本目录」准备两个新包。切换前记录两个 `current` 软链接指向，并在停止后端后备份数据和当前 systemd 单元。旧 Node 服务的 JSON 数据和密码摘要可由 Go 服务读取。将自定义的端口和数据路径写入新单元后再安装。

```bash
readlink "$base/frontend/current"
readlink "$base/backend/current"
sudo systemctl stop admin-console
backup="/var/backups/admin-console/$(date +%Y%m%d-%H%M%S)"
sudo install -d -m 0700 "$backup"
sudo install -m 0600 /var/lib/admin-console/state.json "$backup/state.json"
sudo install -m 0644 /etc/systemd/system/admin-console.service "$backup/admin-console.service"

sudo ln -sfnT "$backend_release" "$base/backend/current"
sudo install -m 0644 "$backend_release/deploy/admin-console.service" /etc/systemd/system/admin-console.service
sudo systemctl daemon-reload
sudo systemctl start admin-console
sudo systemctl is-active admin-console
sudo ln -sfnT "$frontend_release" "$base/frontend/current"
```

切换后重复验证步骤。若发布包更新了 Nginx 样例，按首次部署流程验证配置并重新加载。保留上一版前后端目录。

回滚时将 `previous_version` 改为升级前记录的版本。以下命令检查旧产物，切回两个 `current` 链接，再安装并加载旧单元。若旧单元有自定义配置，将 `previous_unit` 改为升级前保存的副本。回到 `0.1.0` 时，旧单元仍以 Node.js 运行。

```bash
previous_version=0.1.0
base=/opt/admin-console
previous_frontend="$base/frontend/releases/$previous_version"
previous_backend="$base/backend/releases/$previous_version"
previous_unit="$previous_backend/deploy/admin-console.service"

sudo test -f "$previous_frontend/index.html" &&
  { sudo test -x "$previous_backend/admin-console" || sudo test -f "$previous_backend/backend/server.mjs"; } &&
  sudo test -f "$previous_unit" &&
  sudo systemctl stop admin-console &&
  sudo ln -sfnT "$previous_backend" "$base/backend/current" &&
  sudo ln -sfnT "$previous_frontend" "$base/frontend/current" &&
  sudo install -m 0644 "$previous_unit" /etc/systemd/system/admin-console.service &&
  sudo systemctl daemon-reload &&
  sudo systemctl start admin-console
```

版本切换继续使用当前 JSON。只有旧版与当前数据不兼容时才恢复对应备份，恢复后会回到备份时的数据状态。恢复文件应归 `admin-console:admin-console` 所有，权限为 `0600`。回滚完成后重复验证步骤。

`database/schema.sql` 是 MySQL 8 的建表脚本，可在空数据库中导入，用于接入真实数据库前验证设计。当前发布包按 `ADMIN_DATA_FILE` 读取 JSON，导入 DDL 后仍需实现应用的数据存储接入。数据库模型见 [database/README.md](database/README.md)。
