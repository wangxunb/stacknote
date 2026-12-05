-- Optional demo content. Run once on a fresh installation.
SET NAMES utf8mb4;

INSERT IGNORE INTO categories (name, description, sort_order) VALUES
('网站搭建', '域名、面板、证书与上线', 10),
('源码部署', '环境识别、构建与进程守护', 20),
('网站使用', '功能配置与日常使用技巧', 30),
('服务器运维', '代理、备份、安全与优化', 40);

INSERT IGNORE INTO tags (name) VALUES
('宝塔面板'), ('SSL'), ('新手向'), ('Node.js'), ('PM2'), ('部署'),
('Nginx'), ('反向代理'), ('Linux'), ('性能优化'), ('WebP'), ('CDN'),
('MySQL'), ('备份'), ('上线检查'), ('安全'), ('清单');

INSERT IGNORE INTO tutorials
(id, title, summary, content_html, category_id, cover_url, status, is_featured, read_time, views, likes, author_name, published_at)
SELECT 1,
'从零搭建一个网站：宝塔面板、域名与 SSL 一次讲清',
'面向新手的完整建站路径，从服务器初始化到域名解析、证书配置和网站上线，每一步都有检查点。',
'<div class="article-note"><strong>这篇教程适合谁？</strong><p>首次使用宝塔面板搭建网站的读者。所有命令都可以直接复制。</p></div><h2>开始前，先准备这三项</h2><p>搭建网站并不复杂，但开始前最好把需要的东西准备齐全，避免操作到一半才发现缺少权限或信息。</p><ul><li><strong>一台已经安装宝塔面板的 Linux 服务器</strong>，并确认可以正常登录。</li><li><strong>一个已完成实名的域名</strong>，同时拥有解析管理权限。</li><li><strong>准备部署的网站文件</strong>，例如已经构建完成的 dist 目录。</li></ul><blockquote>如果服务器由云服务商提供安全组，请同时放行 80 和 443 端口。宝塔中的放行不能代替云服务商安全组设置。</blockquote><h2>创建网站并确认目录</h2><p>进入宝塔面板的“网站”页面，选择“添加站点”。域名处填写准备使用的域名，其他选项保持默认。创建完成后，先确认站点根目录，再上传文件。</p><img src="/panel-guide.svg" alt="网站管理与上线检查示意图" loading="lazy" decoding="async"><h3>上传文件后应该看到什么</h3><p>打开网站根目录，将构建产物上传到这一层，而不是在根目录里再多套一层 dist 文件夹。正确情况下，根目录可以直接看到 index.html。</p><h2>解析域名，再申请 SSL 证书</h2><p>先在域名服务商处添加 A 记录，将主机记录指向服务器公网 IP。解析生效后，再回到宝塔申请证书。顺序反过来时，证书验证可能失败。</p><ol><li>添加域名 A 记录，等待解析生效。</li><li>在站点设置中选择 SSL 并申请证书。</li><li>开启强制 HTTPS，再次访问域名验证。</li></ol><h2>不要只看“创建成功”</h2><p>真正的完成标准是从访客角度验证网站。建议使用浏览器无痕窗口，分别检查 HTTP 跳转、静态资源和移动端显示。</p><div class="verification-box"><strong>完成标准</strong><p>域名可以正常访问；地址栏显示安全锁；刷新页面不出现 404；浏览器控制台没有明显的资源加载错误。</p></div>',
c.id, '', 1, 1, 12, 12846, 386, '栈引编辑部', CURRENT_TIMESTAMP(3)
FROM categories c WHERE c.name = '网站搭建';

INSERT IGNORE INTO tutorials
(id, title, summary, content_html, category_id, cover_url, status, is_featured, read_time, views, likes, author_name, published_at)
SELECT 2,
'源码拿到手之后：环境识别与标准部署流程',
'通过目录结构与配置文件快速判断项目类型，并完成依赖安装、构建和进程守护。',
'<h2>先判断项目类型</h2><p>拿到源码后不要急着运行安装命令。先查看根目录文件和 package.json、go.mod、composer.json 等依赖描述文件，确认项目实际使用的运行时。</p><ul><li>Node.js 项目通常包含 package.json。</li><li>Go 项目通常包含 go.mod。</li><li>PHP 项目通常包含 composer.json 或 index.php。</li></ul><h2>安装依赖并构建</h2><p>使用项目锁文件安装依赖，避免生产环境解析到不同版本。构建完成后确认产物目录，再将产物放入站点根目录。</p><pre><code>npm ci
npm run build</code></pre><h2>使用进程守护</h2><p>后端服务不要在终端前台长期运行。建议使用 systemd 或宝塔进程守护管理，并设置工作目录、环境变量、日志与自动重启。</p><blockquote>部署完成不等于上线完成。还需要检查端口、反向代理、HTTPS、日志和重启后的自恢复。</blockquote><h2>部署检查</h2><p>用 curl 检查健康接口，再从外部网络访问域名。服务日志中不应出现密钥、数据库密码或完整请求体。</p>',
c.id, '', 1, 0, 9, 8932, 271, '栈引编辑部', DATE_SUB(CURRENT_TIMESTAMP(3), INTERVAL 3 DAY)
FROM categories c WHERE c.name = '源码部署';

INSERT IGNORE INTO tutorials
(id, title, summary, content_html, category_id, cover_url, status, is_featured, read_time, views, likes, author_name, published_at)
SELECT 3,
'Nginx 反向代理：让前端与后端在域名下正确协作',
'用一套可复用配置理解反向代理、静态缓存和常见 502 问题排查。',
'<h2>先明确请求应该去哪里</h2><p>前端静态文件由 Nginx 直接返回，后端接口转发给本地服务。API 和静态资源应使用明确路径边界，避免前端路由与接口地址冲突。</p><pre><code>server {
    listen 443 ssl;
    server_name example.com;
    root /www/wwwroot/stacknote;
    index index.html;

    location /api/ {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}</code></pre><h2>常见 502 的排查顺序</h2><ol><li>检查本地服务是否仍在运行。</li><li>检查 Nginx 配置中的端口是否与服务一致。</li><li>查看后端日志是否有启动失败。</li><li>确认服务器防火墙与安全组没有拦截。</li></ol><h2>静态资源缓存</h2><p>带内容哈希的 JS、CSS 和图片可以长期缓存；index.html 必须使用较短缓存或不缓存，确保发布后立即生效。</p>',
c.id, '', 1, 0, 8, 7601, 198, '栈引编辑部', DATE_SUB(CURRENT_TIMESTAMP(3), INTERVAL 7 DAY)
FROM categories c WHERE c.name = '服务器运维';

INSERT IGNORE INTO tutorials
(id, title, summary, content_html, category_id, cover_url, status, is_featured, read_time, views, likes, author_name, published_at)
SELECT 4,
'网站图片加载慢？从压缩到缓存的完整优化清单',
'从图片尺寸、格式、懒加载、缓存头逐项检查，减少真正的加载瓶颈。',
'<h2>先量再优化</h2><p>打开浏览器开发者工具的网络面板，确认图片的实际体积、尺寸和耗时。很多页面加载慢，不是服务器带宽不足，而是一张截图直接上传了四五兆。</p><h2>按展示尺寸输出图片</h2><p>列表页不需要加载正文大图。上传后生成多种宽度，页面根据容器选择合适资源，并声明宽高避免布局跳动。</p><ul><li>列表缩略图控制在 480px 左右。</li><li>正文图片通常 960px 已足够。</li><li>封面大图最高 1600px，并开启懒加载。</li></ul><h2>设置正确的缓存</h2><p>文件名包含内容哈希或随机标识时，可以设置一年强缓存。服务器还应返回正确的 Content-Type 和 X-Content-Type-Options。</p><h2>不要忽略图片隐私</h2><p>上传前移除不必要的 EXIF 信息。服务端重新编码不仅能压缩图片，也能去掉拍摄设备、定位等元数据。</p>',
c.id, '', 1, 0, 10, 15230, 529, '栈引编辑部', DATE_SUB(CURRENT_TIMESTAMP(3), INTERVAL 12 DAY)
FROM categories c WHERE c.name = '网站使用';

INSERT IGNORE INTO tutorials
(id, title, summary, content_html, category_id, cover_url, status, is_featured, read_time, views, likes, author_name, published_at)
SELECT 5,
'MySQL 数据库备份与恢复：给网站上一条保险',
'完成定时备份、异地保存和恢复演练，避免“有备份却恢复不了”。',
'<h2>备份必须可恢复</h2><p>备份文件存在并不代表灾难发生时能恢复。至少每月进行一次恢复演练，在独立数据库中导入备份并检查关键表行数。</p><h2>每日备份</h2><pre><code>mysqldump --single-transaction --routines --triggers \
  -u backup_user -p stacknote | gzip &gt; stacknote-$(date +%F).sql.gz</code></pre><p>备份账号只需要读取权限。不要使用 root 账号执行定时备份。</p><h2>异地保存</h2><p>将备份同步到另一台机器或对象存储，并设置生命周期。只存在同一块磁盘上的备份无法应对磁盘损坏。</p><h2>恢复检查</h2><p>恢复完成后检查表数量、最新文章、评论数量和附件记录。应用侧还要确认数据库账号权限与连接配置正确。</p>',
c.id, '', 1, 0, 7, 6438, 167, '栈引编辑部', DATE_SUB(CURRENT_TIMESTAMP(3), INTERVAL 18 DAY)
FROM categories c WHERE c.name = '服务器运维';

INSERT IGNORE INTO tutorials
(id, title, summary, content_html, category_id, cover_url, status, is_featured, read_time, views, likes, author_name, published_at)
SELECT 6,
'网站上线前的 18 项检查：安全、性能与可用性',
'覆盖 HTTPS、后台权限、错误页面、日志、备份和移动端体验的上线清单。',
'<h2>上线前必须确认</h2><ul><li>HTTPS 正常，HTTP 会跳转到 HTTPS。</li><li>后台登录必须使用强密码，且没有默认账号。</li><li>数据库账号遵循最小权限。</li><li>上传目录不能执行脚本。</li><li>备份任务已运行并完成一次恢复演练。</li><li>404 与 500 页面可正常展示。</li></ul><h2>性能检查</h2><p>首屏不应加载正文全部大图。检查压缩后的 JS、CSS 体积，确认静态资源缓存和图片尺寸。不要只看本地开发环境，必须从真实网络访问。</p><h2>可用性检查</h2><p>在手机和桌面分别走一遍浏览、搜索、评论、后台登录和发布流程。发布后观察错误日志与访问日志，准备上一版本的回滚包。</p><blockquote>上线不是结束。发布后的 30 分钟内应持续观察错误率、响应时间和关键接口状态。</blockquote>',
c.id, '', 1, 0, 6, 9945, 314, '栈引编辑部', DATE_SUB(CURRENT_TIMESTAMP(3), INTERVAL 24 DAY)
FROM categories c WHERE c.name = '网站使用';

INSERT IGNORE INTO tutorial_tags (tutorial_id, tag_id) SELECT 1, id FROM tags WHERE name IN ('宝塔面板', 'SSL', '新手向');
INSERT IGNORE INTO tutorial_tags (tutorial_id, tag_id) SELECT 2, id FROM tags WHERE name IN ('Node.js', 'PM2', '部署');
INSERT IGNORE INTO tutorial_tags (tutorial_id, tag_id) SELECT 3, id FROM tags WHERE name IN ('Nginx', '反向代理', 'Linux');
INSERT IGNORE INTO tutorial_tags (tutorial_id, tag_id) SELECT 4, id FROM tags WHERE name IN ('性能优化', 'WebP', 'CDN');
INSERT IGNORE INTO tutorial_tags (tutorial_id, tag_id) SELECT 5, id FROM tags WHERE name IN ('MySQL', '备份', '宝塔面板');
INSERT IGNORE INTO tutorial_tags (tutorial_id, tag_id) SELECT 6, id FROM tags WHERE name IN ('上线检查', '安全', '清单');
