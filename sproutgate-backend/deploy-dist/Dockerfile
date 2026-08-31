# 由 build-backend 复制到 dist/。上下文为本 dist 目录。
# 用法: docker compose up -d --build

FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app
ENV PORT=8080
ENV DATA_DIR=/data
ENV TZ=Asia/Shanghai

COPY sproutgate-backend /usr/local/bin/sproutgate-backend
RUN chmod +x /usr/local/bin/sproutgate-backend

EXPOSE 8080
VOLUME ["/data"]

ENTRYPOINT ["sproutgate-backend"]
