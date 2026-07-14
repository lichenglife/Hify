# Hify 后端 Dockerfile(多阶段构建,CLAUDE.md §5.1)
# Go 1.25 + alpine 运行时;镜像 ~30MB。
#
# 构建:docker build -t hify-api ./backend
# 或经 docker compose build api(deployments/docker-compose.yml)

# ---- Build stage ----
FROM golang:1.25-alpine AS builder
WORKDIR /app

# 先拷依赖(利用层缓存)。
COPY go.mod go.sum ./
RUN export GOPROXY=https://goproxy.cn,direct && \
    go mod download

# 拷源码 + 构建(静态二进制,CGO 禁用)。
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o hify ./cmd/server
# migrate 二进制(供容器启动时跑迁移,可选)。
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o migrate ./cmd/migrate

# ---- Runtime stage ----
FROM alpine:3.19
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app

# 拷二进制 + 迁移文件。
COPY --from=builder /app/hify .
COPY --from=builder /app/migrate ./migrate
COPY --from=builder /app/migrations ./migrations

EXPOSE 8080
# 启动:先跑迁移,再起服务(迁移幂等,已执行则 no change)。
CMD ["sh", "-c", "./migrate up && ./hify"]
