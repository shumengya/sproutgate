# 推荐：在仓库根目录执行 build-backend.bat / build-backend.sh，
# 将 dist/ 上传后于 dist 内 docker compose up -d --build（dist 内有自包含 Dockerfile）。
#
# 本文件用于在 sproutgate-backend 目录本地调试：
#   1) 先构建: ..\build-backend.bat  或  build-linux-amd64.bat
#   2) docker compose build
#
# 构建上下文为 sproutgate-backend（COPY dist/sproutgate-backend）。

FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
ENV PORT=8080
ENV DATA_DIR=/data
ENV TZ=Asia/Shanghai

COPY dist/sproutgate-backend /usr/local/bin/sproutgate-backend
RUN chmod +x /usr/local/bin/sproutgate-backend

EXPOSE 8080
VOLUME ["/data"]

ENTRYPOINT ["sproutgate-backend"]
