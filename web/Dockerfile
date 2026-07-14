# Hify 前端 Dockerfile(构建 dist 产物,供 Caddy 托管)
# 多阶段:node 构建 -> 空镜像只留 dist(由 compose 挂载到 caddy)。
#
# 构建:docker build -t hify-web ./web
# docker compose:web 服务 build 后,dist 挂载到 caddy /srv(CLAUDE.md §5.4)

# ---- Build stage ----
FROM node:23-alpine AS builder
WORKDIR /app

# 国内 npm 源加速(淘宝 npmmirror);生产国外可去掉。
ENV NPM_CONFIG_REGISTRY=https://registry.npmmirror.com

# pnpm(原生自带 corepack)
RUN corepack enable

# 先拷依赖(利用层缓存)。
COPY package.json pnpm-lock.yaml ./
#RUN pnpm install --frozen-lockfile

# 拷源码 + 构建(VITE_USE_MOCK 关闭,打真后端)。
COPY . .
RUN VITE_USE_MOCK=false pnpm build

# ---- 产物阶段(只留 dist,供 caddy 挂载)----
FROM alpine:3.19
RUN mkdir -p /dist
COPY --from=builder /app/dist /dist
# 用一个占位长驻进程(实际 dist 由 compose volumes 挂载给 caddy)。
CMD ["sh", "-c", "cp -r /dist/* /shared/ && tail -f /dev/null"]
