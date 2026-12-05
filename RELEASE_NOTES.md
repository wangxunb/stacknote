## 栈引 StackNote v1.0.0

单二进制的教程站。Vue 3 前端、Go 后端、MySQL 存内容，全部打包成一个 Linux 可执行文件。

### 下载

| 文件 | 说明 |
|---|---|
| `stacknote-release.zip` | 4.0 MB，内含 `stacknote`(Linux amd64) + `config.env` + `README.md` |

### 快速开始

```bash
unzip stacknote-release.zip
cd stacknote-release
chmod +x stacknote
./stacknote -init-db   # 建库、建表、写入演示数据、创建管理员
./stacknote            # 启动
```

启动时会自动做一次同样的初始化，重复执行是幂等的。

### 默认凭据

| 项 | 默认值 | 上线前必须改 |
|---|---|---|
| 管理员账号 | `admin` | — |
| 管理员密码 | `tutorial1234` | ✅ |
| 数据库密码 | `stacknote1234` | ✅ |
| 域名 | `https://tutorial.example.com` | ✅ |

管理员密码可登录后在后台「账号安全」里修改。

### 环境要求

- Linux amd64
- MySQL 5.7 或 8.x
- 对外访问建议用 Nginx 反向代理到 `127.0.0.1:8080`

### 主要功能

访客端搜索、分类、排序、教程阅读、左侧目录、阅读进度、点赞、审核制评论、附件下载。
后台内容管理、富文本编辑、图片多尺寸压缩、分类标签、评论审核、管理员官方回复、账号安全。

### 设计特点

- 微对比色阶分层，不用硬边框和纯黑
- 双环同心聚焦阴影
- 水墨晕染式文字入场（逐字模糊到清晰，相位错开）
- 排版保护（`text-wrap: balance/pretty`）
- 动效分性格：吸附干脆、点击 Q 弹、成功对勾 2.5 秒自动恢复
- 同心圆角（外圆 = 里圆 + 缝）
- 骨架屏 + 全面加载态

### 校验

```
b68973e38fb38c849bc8127d1d846524d87245e44d089c6edd3c1b55c2ae1e49  stacknote-release.zip
```

详见包内 README.md。
