# 栈引 StackNote

一个单二进制的教程站。Vue 3 写前端，Go 写后端，MySQL 存内容。

最终交付只有三个东西：

```text
stacknote      # 一个 Linux 可执行文件，前端页面和建库 SQL 全都嵌在里面
config.env     # 一个配置文件
data/          # 首次运行自动创建，放图片和附件
```

没有 Node 运行时，没有第二个服务，没有构建流水线。

---

## 技术栈

| 层 | 选型 |
|---|---|
| 前端 | Vue 3 + TypeScript + Vite + Vue Router |
| 富文本清洗 | 服务端 `x/net/html` 白名单 + 前端 DOMPurify 双重过滤 |
| 后端 | Go 1.27（标准库 `net/http`，无框架） |
| 数据库 | MySQL 5.7 / 8.x，迁移脚本内嵌在二进制里 |
| 图片处理 | `disintegration/imaging`，上传时重新编码并生成多尺寸 |
| 部署 | 单个 Linux amd64 二进制 + Nginx 反向代理 |

**没有引入的东西**：UI 组件库、Tailwind、状态管理库、ORM、Web 框架。样式全部手写 CSS，数据库全部手写 SQL 参数绑定。

---

## 快速开始

### 已经有发布包

解压后会看到三个文件：

```text
stacknote    # Linux amd64 可执行文件
config.env   # 配置模板，已预填演示值
README.md
```

```bash
chmod +x stacknote
./stacknote -init-db    # 建库、建表、写入演示数据、创建管理员
./stacknote             # 启动
```

开箱即用的默认凭据：

| 项 | 默认值 | 上线前必须改 |
|---|---|---|
| 管理员账号 | `admin` | — |
| 管理员密码 | `tutorial1234` | ✅ 改 |
| 数据库密码 | `stacknote1234` | ✅ 改 |
| 域名 | `https://tutorial.example.com` | ✅ 改 |

管理员密码可登录后在后台「账号安全」里修改；数据库密码改完要同步改 MySQL 用户和 `config.env`。

启动时会自动做一次同样的初始化，重复执行是幂等的。

### 从源码构建

```bash
./build-release.sh
```

构建完成后 `release/` 里就是上面那套文件，用法相同。

配置见 `deploy/config.env.example`，最小可用配置：

```ini
APP_PORT=8080
APP_ENV=production
DB_HOST=127.0.0.1
DB_NAME=stacknote
DB_USER=stacknote
DB_PASSWORD=你的数据库密码
ADMIN_USERNAME=admin
ADMIN_PASSWORD=换成你自己的强密码（12-72 位）
SESSION_SECRET=换成 32 位以上随机串，或填 auto
```

改 `APP_PORT` 换端口，Nginx 的 `proxy_pass` 要同步改。

---

## 功能

**访客端**：搜索、分类、排序、教程详情、左侧目录、阅读进度、阅读量、点赞、评论（审核后公开）、附件下载、作者分享。

**后台**：数据概览、教程增删改与发布、富文本编辑、封面上传、多尺寸压缩、分类与标签、评论审核、管理员官方回复、附件管理、账号密码修改。

**目录由作者决定**：正文里的大标题/中标题/小标题只是排版，哪一行进目录、是父级还是子级，由作者在编辑器里逐个点选，不按标签自动猜。

---

## 设计规范

界面上所有细节都遵循同一套规则，不是零散调出来的。

### 一、微对比色阶，不用硬边框

全站避开了纯黑和生硬的黑粗描边。层级靠**相邻只差 1%–3% 的背景色**拉开：

```css
--paper:   #f3f2ec;   /* 页面底 */
--surface: #f8f7f2;   /* 卡片底 */
--white:   #fcfbf7;   /* 内容层 */
--line:      #e4e3db; /* 分隔线，只做暗示 */
```

输入框聚焦时**不出现亮线**，而是用双层同心阴影让容器整体"咬合"加深：

```css
input:focus-visible {
  outline: none;
  border-color: #aab5a9;
  box-shadow: 0 0 0 2px var(--paper),          /* 内环：融进背景 */
              0 0 0 4px rgba(23, 61, 51, .085), /* 外环：淡淡一圈 */
              0 8px 22px rgba(23, 61, 51, .055); /* 柔和投影 */
}
```

### 二、水墨晕染式文字入场

文字不是整体蹦出来，也不是逐字闪烁。每个字从**快速高斯模糊 → 对焦清晰**，相邻字错开一点时间依次晕开，前一个字还没彻底清晰，下一个已经开始，视觉上连成一道柔和的波。

```css
.ink-text .ink-char            { opacity: 0; filter: blur(8px); }
.ink-text.is-visible .ink-char { animation: ink-focus .72s var(--ease) both; }
@keyframes ink-focus {
  0%   { opacity: 0;   filter: blur(8px);   transform: translateY(4px) scale(1.01); }
  58%  { opacity: .82; filter: blur(2.2px); }
  100% { opacity: 1;   filter: blur(0);     transform: none; }
}
```

每个字的 `animation-delay` 按序号递增（`index * 32ms`），形成波浪。开启「减少动态效果」的系统会自动降级为直接显示，不做模糊也不做位移。

### 三、排版保护

```css
h1, h2, h3 { text-wrap: balance; }        /* 标题断行均衡，不留孤行 */
p, li      { text-wrap: pretty;  }        /* 正文避免最后一个词被甩到下一行 */
```

两行规则，解决界面"乱抖"和孤字掉行的强迫症问题。

### 四、动效分性格

同一个站点里，不同交互用不同的节奏，不是一套缓动包打天下：

| 交互 | 性格 | 实现 |
|---|---|---|
| 拖拽吸附 | 雷厉风行 | `--dur-snap: 90ms` + `--ease-snap` |
| 松手吸附 | 零延迟咬死 | 不做过冲，不回弹 |
| 点击反馈 | 欢快 Q 弹 | `--ease-pop: cubic-bezier(.22, 1.35, .36, 1)` |
| 复制成功对勾 | 轻微回弹 | `check-pop` 动画，**2.5 秒后自动恢复成原按钮** |

```js
copyTimer = setTimeout(() => { copied.value = false }, 2500)  // 对勾不赖着占地方
```

### 五、边框只套一层

外层容器画一条边，里面的按钮一律不画边，鼠标悬停才变一下底色。这样新增一行提示、或者按钮选中加粗时，**下方元素纹丝不动**。

登录页的错误提示预留了固定高度（`.login-error { min-height: 20px }`），出错不会把下面的输入框顶下去。

### 六、同心圆角

外圆 = 里圆 + 缝，写进变量里固定下来：

```css
--radius-control: 6px;
--radius-inner:   8px;
--radius-seam:   10px;   /* 缝隙 */
--radius-outer:  18px;   /* 8 + 10 = 18 */
```

嵌套元素的圆角用 `calc(var(--radius-inner) + var(--radius-seam))` 算出来，不手填。

### 七、骨架屏与加载态

页面加载先用占位块过渡，占位块上有一条高光从左侧扫到右侧，明确表示"正在加载"而不是空白：

```css
.skeleton-block::after {
  background: linear-gradient(105deg, transparent 22%,
              rgba(255,255,255,.72) 38%, transparent 62%);
  animation: skeleton-shine 1.35s ease-in-out infinite;
}
```

所有需要等待的动作都有对应的加载态：提交评论、上传图片、发布教程、下载附件、翻页。

---

## 安全

- 管理员会话 token 只存 SHA-256，Cookie 为 HttpOnly + SameSite=Strict，生产强制 Secure
- 所有后台写操作校验 CSRF，常量时间比较；非 GET 请求校验 Origin
- 登录、评论、点赞、阅读、下载各自独立限流，阅读明细定期归档
- 富文本双层清洗：服务端标签/属性/链接白名单，前端 DOMPurify 二次过滤
- SQL 全部参数绑定，排序字段走白名单
- 上传校验扩展名、魔数、尺寸、像素数、文件大小；图片重新编码以剥离 EXIF
- 附件只通过受控接口下载，存储目录不对外暴露
- 生产环境拒绝 `COOKIE_SECURE=false`、空数据库密码、root 账号、占位符密钥

---

## 构建

要求 Node.js 20+、Go 1.27+（`go.mod` 用 toolchain 指令锁定 1.27.4）：

```bash
./build-release.sh
```

脚本做四件事：构建前端 → 把 `dist/` 嵌入 Go 源码 → 交叉编译 Linux amd64 → 准备配置模板。

产物在 `release/`：`stacknote` 和 `config.env`。

> 仓库里 `server/webembed/dist/` 只保留一个占位文件，真实前端由脚本生成。clone 之后要先跑一次构建脚本再启动服务，否则只有 API、没有页面。

## 开发

```bash
# 后端启动时会找「当前工作目录」里的 config.env，所以要把配置放到 server/ 下
cp deploy/config.env.example server/config.env
# 把 APP_ENV 改成 development，COOKIE_SECURE=false
# 需要后台免密登录再加 DEV_LOGIN=true（仅本机回环地址生效）

cd server && go run ./cmd/stacknote
npm install && npm run dev    # 另开终端，访问 127.0.0.1:5173
```

也可以用 `go run ./cmd/stacknote -config ../config.env` 指定任意路径。

## 测试

```bash
cd server
go vet ./...
go test ./...

# 带 MySQL 的集成测试（使用独立测试库，勿指向生产库）
TEST_DB_DSN='user:pass@tcp(127.0.0.1:3306)/stacknote_test?parseTime=true&charset=utf8mb4&loc=Local' \
  go test ./... -count=1

npm run build && npm audit
```

## 部署

宝塔面板的一键部署步骤见 [`deploy/BAOTA.md`](deploy/BAOTA.md)，Nginx 配置见 [`deploy/nginx.conf`](deploy/nginx.conf)。

CentOS 上也可以用自动化脚本一次装好（二进制、配置、systemd 服务）：

```bash
bash deploy/install-centos.sh /tmp/stacknote-upload
```

核心只有一段反代：

```nginx
location / {
  proxy_pass http://127.0.0.1:8080;
  proxy_set_header Host $host;
  proxy_set_header X-Real-IP $remote_addr;
  proxy_set_header X-Forwarded-For $remote_addr;   # 覆盖而非追加，防伪造 IP 绕限流
}
```

---

## 边界

- 媒体文件存本机 `data/`，多机部署需要共享存储或对象存储
- 前端资源用根路径，站点必须部署在域名根目录，不支持子路径
- 限流在单进程内存中，按单实例设计
- 搜索用 `LOCATE`，适合中小型教程站
- 单管理员模型

## 许可

MIT
