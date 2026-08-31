# SproutGate 后端 Docker 部署包

本目录由仓库根目录 `build-backend.bat` / `build-backend.sh` 生成。

## 内容

| 文件 | 说明 |
|------|------|
| `sproutgate-backend` | Linux amd64 二进制 |
| `Dockerfile` | Alpine 镜像，仅复制二进制 |
| `docker-compose.yml` | 默认主机 `28080` → 容器 `8080` |

## 部署步骤

```bash
# 1. 上传整个 dist 到服务器

# 2. 配置环境变量（示例）
cat > .env <<'EOF'
DB_HOST=127.0.0.1
DB_PORT=3306
DB_USER=sproutgate
DB_PASSWORD=your_password
DB_NAME=sproutgate
AUTH_API_PORT=28080
PUBLIC_API_BASE=https://auth.example.com
PUBLIC_WEB_BASE=https://auth.example.com
EOF

# 3. 构建并启动
docker compose up -d --build

# 4. 日志
docker compose logs -f
```

## 仅构建镜像

```bash
docker build -t sproutgate-backend:latest .
```
