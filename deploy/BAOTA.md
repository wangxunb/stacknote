# 宝塔单二进制部署

目标目录只有：

```text
/www/wwwroot/stacknote/
├── stacknote       # 唯一二进制
├── config.env      # 唯一配置文件
└── data/           # 自动创建，媒体文件
```

不需要上传 `dist`、迁移 SQL、Node、Go 或第二个管理工具。

## 1. 上传

把构建产物：

```text
release/stacknote
release/config.env
```

上传到 `/www/wwwroot/stacknote/`，然后：

```bash
cd /www/wwwroot/stacknote
chmod +x stacknote
mkdir -p data
```

## 2. 填 config.env

至少修改：

```ini
APP_PORT=8080
APP_ORIGIN=https://你的域名
DB_HOST=127.0.0.1
DB_PORT=3306
DB_NAME=stacknote
DB_USER=stacknote
DB_PASSWORD=你的数据库密码
DB_AUTO_INIT=true
SEED_DEMO=true
ADMIN_USERNAME=admin
ADMIN_PASSWORD=你的12位以上密码
```

- 改 Go 端口：只改 `APP_PORT`，同时修改 Nginx 的 `proxy_pass`。
- 默认 `APP_BIND=127.0.0.1` 只给 Nginx 反代。如果改成 `0.0.0.0` 直接暴露端口，同时把 `TRUST_PROXY` 改为 `false`。
- `DEV_LOGIN` 必须保持 `false`：它是本地开发专用的免密登录开关，生产环境设成 `true` 会直接启动失败。
- `SEED_DEMO=true` 会写入 6 篇演示教程；不想要演示内容就设为 `false`。
- 生产环境保持 `APP_ENV=production`、`COOKIE_SECURE=true`，必须通过 HTTPS 访问后台。
- `SESSION_SECRET=auto` 每次启动会让旧登录失效；想跨重启保留登录，填一个 32 位以上随机字符串。

## 3. 数据库账号

最简单的方式是在宝塔数据库页面创建：

```sql
CREATE DATABASE stacknote CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER 'stacknote'@'localhost' IDENTIFIED BY '你的数据库密码';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, ALTER, INDEX, REFERENCES
  ON stacknote.* TO 'stacknote'@'localhost';
FLUSH PRIVILEGES;
```

也可以先只创建数据库和用户，把库名、用户、密码填进 `config.env`，由二进制自动建表和写入演示数据。

如果希望二进制连数据库也自动创建，账号需要具备创建该库的权限；否则先在宝塔里点一次“创建数据库”。

## 4. 一键建库

```bash
cd /www/wwwroot/stacknote
./stacknote -init-db
```

输出 `database initialized: stacknote` 即成功。重复执行不会重复插入教程。

首次启动或 `-init-db` 时，如果没有管理员，会按 `ADMIN_USERNAME` 和 `ADMIN_PASSWORD` 创建。

创建成功后可删除配置中的管理员密码行，避免明文长期保留。

## 5. 启动

```bash
./stacknote
```

先在服务器本机验证进程：

```bash
curl http://127.0.0.1:8080/api/health
```

默认 `APP_BIND=127.0.0.1`，只允许 Nginx 本机反代。正式后台使用 HTTPS，请继续配置 Nginx 和证书。

## 6. Nginx 反向代理

在宝塔新建站点、申请 SSL、开启强制 HTTPS，然后把站点配置改成 `deploy/nginx.conf` 的内容。

核心只有一段：

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto https;
    proxy_read_timeout 300s;
}
```

前端、API、图片、附件都由同一个 Go 进程处理，不需要设置网站根目录。

## 7. systemd

```bash
cp deploy/stacknote.service /etc/systemd/system/stacknote.service
systemctl daemon-reload
systemctl enable --now stacknote
systemctl status stacknote
curl http://127.0.0.1:8080/api/health
```

如果宝塔运行用户不是 `www`，同步修改 service 的 `User`、`Group` 和目录所有者：

```bash
chown -R www:www /www/wwwroot/stacknote
chmod 600 /www/wwwroot/stacknote/config.env
```

如果修改了 `STORAGE_DIR`，同时把 service 中的 `ReadWritePaths` 改成该目录。

## 8. 重置管理员密码

```bash
./stacknote -reset-admin -username admin
```

会删除该管理员的所有旧会话，下次必须用新密码登录。

## 9. 备份（可选）

备份脚本不参与网站运行，不需要上传到网站目录。可在本机保留 `deploy/backup.sh`，通过 SSH 执行，或直接把脚本放到服务器 `/www/backup/stacknote-backup.sh`：

```bash
APP_DIR=/www/wwwroot/stacknote /usr/bin/bash /www/backup/stacknote-backup.sh
```

脚本会读取 `config.env`，备份 MySQL 数据和 `data/` 媒体目录，默认保留 14 天。也可以直接使用宝塔的计划任务同时备份数据库和 `data/` 目录。

## 10. 发布与回滚

```bash
cp stacknote stacknote.previous
# 上传新 stacknote
systemctl restart stacknote
curl http://127.0.0.1:8080/api/health
```

异常时把 `stacknote.previous` 改回 `stacknote` 并重启。配置和数据库迁移备份需同时保留。

## 11. 验证清单

- `./stacknote -version` 有输出。
- `./stacknote -init-db` 输出初始化成功。
- `/api/health` 返回 `{"data":{"status":"ok"}}`。
- 首页、详情、后台登录、发布教程、上传图片、评论审核可用。
- 关闭 Nginx 后直接访问 Go 端口，前端资源仍能打开，证明前端已内嵌。
- 未登录访问 `/api/admin/stats` 返回 401。
- 手机端无横向滚动。
