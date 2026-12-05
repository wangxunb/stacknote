#!/usr/bin/env bash
# 栈引 StackNote —— CentOS 宝塔首次部署脚本（在服务器上以 root 执行）
#
# 前置：
#   1. release/stacknote 与 deploy/production.env.example（改名 config.env 并填好真实值）已上传到 /tmp/stacknote-upload/
#   2. 宝塔已安装 Nginx、MySQL 5.7+
#   3. config.env 中的域名和密码已经改成真实值
#
# 用法：
#   bash deploy/install-centos.sh /tmp/stacknote-upload

set -euo pipefail

SRC="${1:-/tmp/stacknote-upload}"
APP_DIR="/www/wwwroot/stacknote"
SERVICE="/etc/systemd/system/stacknote.service"

die() { echo "错误: $*" >&2; exit 1; }

[[ $EUID -eq 0 ]] || die "请用 root 执行"
[[ -f "$SRC/stacknote" ]] || die "找不到 $SRC/stacknote"
[[ -f "$SRC/config.env" ]] || die "找不到 $SRC/config.env（应是由 production.env.example 改名而来）"
command -v systemctl >/dev/null || die "这不是 systemd 系统"

echo "[1/7] 检查 config.env 占位符"
if grep -q 'REPLACE_WITH_\|tutorial.example.com' "$SRC/config.env"; then
  die "config.env 里还有占位符（域名或密码没改），请先修改"
fi

echo "[2/7] 创建目录：$APP_DIR"
mkdir -p "$APP_DIR/data"

echo "[3/7] 安装二进制和配置"
if [[ -f "$APP_DIR/stacknote" ]]; then
  cp -f "$APP_DIR/stacknote" "$APP_DIR/stacknote.previous"
  echo "  已保留旧版本为 stacknote.previous"
fi
# 如果是从 Windows 上传的，先去掉 CRLF，否则 systemd 和 bash 都会报怪错
sed -i 's/\r$//' "$SRC/config.env"
install -m 0755 "$SRC/stacknote" "$APP_DIR/stacknote"
install -m 0600 "$SRC/config.env" "$APP_DIR/config.env"

# data 目录必须可写（systemd 以 www 身份运行）
if id www >/dev/null 2>&1; then
  chown -R www:www "$APP_DIR"
else
  echo "  警告: 系统里没有 www 用户，请把 service 的 User/Group 改成宝塔实际用户"
fi

echo "[4/7] 检查 SELinux"
if command -v getenforce >/dev/null && [[ "$(getenforce)" == "Enforcing" ]]; then
  echo "  SELinux 处于 Enforcing，给二进制打标签"
  chcon -t bin_t "$APP_DIR/stacknote" || echo "  警告: chcon 失败，可能需要临时 setenforce 0"
fi

echo "[5/7] 建库（依 config.env 自动创建库、表、演示数据和管理员）"
cd "$APP_DIR"
./stacknote -init-db

echo "[6/7] 安装 systemd 服务"
cat > "$SERVICE" <<'EOF'
[Unit]
Description=StackNote single-binary tutorial site
After=network.target mysqld.service

[Service]
Type=simple
User=www
Group=www
WorkingDirectory=/www/wwwroot/stacknote
ExecStart=/www/wwwroot/stacknote/stacknote
Restart=always
RestartSec=5
TimeoutStopSec=20
KillSignal=SIGTERM
NoNewPrivileges=true
PrivateTmp=true
ProtectHome=true
ProtectSystem=full
ReadWritePaths=/www/wwwroot/stacknote/data
UMask=0027

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable stacknote >/dev/null
systemctl restart stacknote

echo "[7/7] 健康检查"
sleep 2
APP_PORT="$(grep -E '^APP_PORT=' "$APP_DIR/config.env" | cut -d= -f2 | tr -d ' ')"
if curl -fsS "http://127.0.0.1:${APP_PORT}/api/health" >/dev/null; then
  echo "  Go 服务正常：http://127.0.0.1:${APP_PORT}/api/health"
else
  echo "  健康检查失败，最近日志："
  journalctl -u stacknote -n 30 --no-pager
  exit 1
fi

cat <<'EOF'

部署完成。还剩两件事要在宝塔面板里做：
  1. 网站 → 添加站点（纯静态，不要 PHP），填 config.env 中的 APP_ORIGIN 域名
  2. 站点 → SSL → Let's Encrypt 申请证书 → 开启强制 HTTPS
     然后「配置文件」里把 location / 换成反代块（见 deploy/nginx.conf）

验证：
  systemctl status stacknote
  curl -I https://你的域名/
EOF
