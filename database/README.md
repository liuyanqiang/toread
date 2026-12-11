# MySQL 数据

服务启动时由 backend/mysql.go 在专用数据库中初始化三张 InnoDB 表。console_config 保存账号、角色和菜单配置，应用在事务内锁定配置行，完成权限校验和修改。console_audit 逐条追加操作日志。console_session 保存令牌摘要、用户 ID 和到期时间。账号停用、密码重置和主动退出会撤销对应会话。

schema.sql 是早期的关系模型设计稿，当前版本无需手动导入该文件。生产备份与恢复覆盖实际使用的三张 console_ 表。请参阅项目根目录的 DEPLOYMENT.md。
