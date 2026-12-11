# 栈引 StackNote

单二进制教程站。Vue 3 前端、Go 后端、MySQL，前端资源和建库 SQL 全部内嵌进一个可执行文件。

## 下载

| 想要什么 | 去哪 |
|---|---|
| **直接用**（Linux 可执行文件） | [Releases](../../releases) → 下载 `stacknote-release.zip` |
| **源码**（本仓库） | `git clone` 后按下面「从源码构建」编译 |

## 技术栈

| 层 | 选型 |
|---|---|
| 前端 | Vue 3 + TypeScript + Vite + Vue Router |
| 后端 | Go 1.27（标准库 `net/http`，无框架） |
| 数据库 | MySQL 5.7 / 8.x，迁移内嵌在二进制 |
| 富文本 | 服务端 `x/net/html` 白名单 + 前端 DOMPurify |
| 图片 | `disintegration/imaging`，上传时重编码并生成多尺寸 |

没有 UI 组件库、Tailwind、ORM、Web 框架。样式手写 CSS，数据库手写参数绑定 SQL。

## 从源码构建

需要 Node.js 20+、Go 1.27+。

```bash
./build-release.sh
```

产物在 `release/`：`stacknote`（Linux amd64）+ `config.env`。

> `server/webembed/dist/` 只有占位文件，真实前端由脚本生成。clone 后必须先跑一次构建，否则只有 API 没有页面。

## 本地开发

```bash
cp deploy/config.env.example server/config.env
# 改 APP_ENV=development、COOKIE_SECURE=false
# 需要后台免密登录再加 DEV_LOGIN=true（仅本机生效）

cd server && go run ./cmd/stacknote   # 后端
npm install && npm run dev            # 前端，另开终端
```

访问 `http://127.0.0.1:5173`。

## 部署

```bash
chmod +x stacknote
./stacknote -init-db   # 建库、建表、建管理员
./stacknote            # 启动
```

默认凭据（**上线前必须改**）：

| 项 | 默认值 |
|---|---|
| 管理员 | `admin` / `tutorial1234` |
| 数据库 | `stacknote1234` |
| 域名 | `https://tutorial.example.com` |

宝塔部署见 [`deploy/BAOTA.md`](deploy/BAOTA.md)，Nginx 见 [`deploy/nginx.conf`](deploy/nginx.conf)。

反代只需一段：

```nginx
location / {
  proxy_pass http://127.0.0.1:8080;
  proxy_set_header Host $host;
  proxy_set_header X-Forwarded-For $remote_addr;   # 覆盖而非追加，防伪造 IP
}
```

## 功能

**访客**：搜索、分类、排序、阅读、左侧目录、阅读进度、点赞、审核制评论、附件下载。

**后台**：内容管理、富文本编辑、封面上传、图片多尺寸、分类标签、评论审核、官方回复、账号安全。

**目录由作者定**：正文标题只是排版，哪行进目录、是父级还是子级，由作者在编辑器里逐个点选。

## 目录高亮

当前章节按滚动位置实时计算（不依赖 `IntersectionObserver`，它在快速滚动时会漏采样）。点击目录跳转时锁定目标项，滚完保留，用户自己滚动才交还。

## 设计规范

- **微对比色阶**：层级靠相邻只差 1%–3% 的背景色，全站不用纯黑和硬边框
  ```css
  --paper: #f3f2ec;  --surface: #f8f7f2;  --white: #fcfbf7;  --line: #e4e3db;
  ```
- **双环聚焦**：输入框聚焦不用亮线，用内环融入背景 + 外环淡描 + 柔和投影
- **水墨入场**：逐字从高斯模糊到清晰，相位错开 32ms，连成波纹
- **排版保护**：`text-wrap: balance`（标题）/ `pretty`（正文），避免孤字掉行
- **动效分性格**：吸附 90ms 干脆，点击 Q 弹，成功对勾 2.5 秒自动恢复
- **边框只套一层**：按钮不画边，悬停才变底色；错误提示预留高度，不顶动下方元素
- **同心圆角**：外圆 = 里圆 + 缝，`calc(var(--radius-inner) + var(--radius-seam))`
- **骨架屏**：加载时占位块 + 扫光，所有异步动作都有加载态

## 安全

- 会话 token 只存 SHA-256，Cookie 为 HttpOnly + SameSite=Strict
- 后台写操作校验 CSRF；非 GET 校验 Origin
- 登录、评论、点赞、阅读、下载各自限流
- 富文本双层清洗，SQL 全参数绑定
- 上传校验扩展名、魔数、尺寸、像素；图片重编码剥离 EXIF
- 生产拒绝空数据库密码、root 账号、占位符密钥

## 测试

```bash
cd server
go vet ./...
go test ./...

# 带库的集成测试（用独立测试库，勿指向生产）
TEST_DB_DSN='user:pass@tcp(127.0.0.1:3306)/stacknote_test?parseTime=true&charset=utf8mb4&loc=Local' \
  go test ./... -count=1
```

## 边界

- 媒体存本机 `data/`，多机部署需共享存储
- 前端用根路径，不支持子目录部署
- 限流在单进程内存中，按单实例设计
- 单管理员模型

## 许可

[MIT](LICENSE)
