# 部署序控管理后台

## Linux 主机与域名

使用带持久磁盘、Docker Engine 和 Compose 的 Linux 主机。将后台域名的 A 记录（如使用 IPv6，也配置 AAAA）指向主机，让入站 TCP 80、443 到达网关。Compose 启动 Caddy、Go 应用和 MySQL 8.4。只有网关映射公网端口。

在主机的项目根目录运行：

```sh
umask 077
cp -n .env.example .env
chmod 600 .env
```

在主机上编辑 `.env`。填写真实域名、首位管理员用户名、管理员密码和两个独立的数据库密码。用户名使用 2 至 40 位小写字母、数字或点、下划线、短横线，以字母或数字开头。初始密码长度为 16 至 128 位；可用密码管理器生成。数据库凭据建议使用独立的随机十六进制串，避免 Compose 变量插值。

```sh
docker compose up --build -d
docker compose ps
curl -fsS "https://你的域名/healthz" -o /dev/null -w '%{http_code}\n'
```

健康检查应返回 204。用未登录浏览器打开域名，输入首位管理员凭据，创建日常使用的账号并授予相应角色。首次登录后从配置移除两个 `BOOTSTRAP_` 字段，执行 `docker compose up -d app`。账号从现有数据库载入。数据库密码需保留。网关自动申请和续订 HTTPS 证书。

## 数据与备份

数据库卷保存管理配置、账号密码摘要、会话令牌摘要和操作日志。首次启动使用专用空库。旧演示数据不会自动导入。日后升级前执行备份，将备份加密存放在主机以外，并定期在独立数据库演练恢复。

```sh
umask 077
docker compose exec -T db sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" exec mysqldump --single-transaction --no-tablespaces --set-gtid-purged=OFF -u "$MYSQL_USER" "$MYSQL_DATABASE"' > "console-$(date +%Y%m%d-%H%M%S).sql"
```

部署新版本用 `docker compose up --build -d`，保留数据卷。应用的 `/healthz` 检查 MySQL 连接。业务 API 需要有效登录会话，审计页面显示最近 1000 条，数据库保留全部记录。

## 已有 MySQL 或反向代理

镜像也可单独运行。配置 MYSQL_HOST、MYSQL_PORT（默认 3306）、MYSQL_DATABASE、MYSQL_USER、MYSQL_PASSWORD。外部数据库使用 MYSQL_TLS=true 校验证书，专用 Compose 内网使用默认设置。MYSQL_PASSWORD_FILE、BOOTSTRAP_PASSWORD_FILE 可从挂载的密钥文件读取。应用用户需要在专用库内建表以及读写数据。应用镜像提供前端资源和 API，入口通过 HTTPS 网关转发到容器 4010。直接运行二进制时默认监听回环地址，STATIC_DIR 指定前端构建目录。
