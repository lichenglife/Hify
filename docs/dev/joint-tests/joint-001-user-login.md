# P0-JOINT-001 用户登录前后端联调记录

> 任务：`TASKS.md` → §1.3 用户登录闭环 → P0-JOINT-001  
> 范围：登录、当前用户 (`/api/auth/login`、`/api/me`)，DB + 后端 + 前端三端贯通  
> 关联：P0-USER-004 (后端 API)、P0-WEB-003 (前端登录页)、P0-CONTRACT-002 (API 集合)

---

## 1. 环境准备

| 项 | 值 |
|---|---|
| 后端 | Go 主服务原地 `go run ./cmd/server`，监听 `:8080` |
| 数据库 | `pgvector/pgvector:pg16` 容器 (`deployments-postgres-1`) |
| 缓存 | `redis:7-alpine` 容器 (`deployments-redis-1`) |
| 前端 | Vite 5 构建产物 (`pnpm build`)；联调时通过 `VITE_API_BASE_URL` 直连后端 |

启动顺序：

```bash
# 1) 启动基础设施 (默认 profile，不含 api/parser/caddy)
cd deployments && docker compose up -d postgres redis

# 2) 取容器 IP (本地未做 host 映射)
PG_IP=$(docker inspect deployments-postgres-1 \
  --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}')
REDIS_IP=$(docker inspect deployments-redis-1 \
  --format '{{(index .NetworkSettings.Networks "deployments_default").IPAddress}}')

# 3) 应用迁移 + 启动后端
cd ../backend
export DATABASE_URL="postgres://hify:hify@${PG_IP}:5432/hify?sslmode=disable"
export REDIS_URL="redis://${REDIS_IP}:6379"
export JWT_SECRET="dev-secret-for-joint-testing-only"
export INITIAL_ADMIN_USERNAME="admin"
export INITIAL_ADMIN_PASSWORD="admin123"
export CORS_ALLOWED_ORIGINS="http://localhost:5173,http://localhost:3000"
go run ./cmd/migrate up
go run ./cmd/server
```

⚠️ **真实密钥/口令不得提交**。本记录中的 `admin123` 仅为本地一次性联调用，生产部署必须改写
`INITIAL_ADMIN_PASSWORD` 与 `JWT_SECRET`。

---

## 2. 后端冒烟 (curl)

执行 `docs/dev/api-smoke/` 已有脚本，全部通过。摘录结果：

### 2.1 `GET /api/health`

```json
{ "db": "ok", "redis": "ok", "service": "hify-api", "status": "ok" }
```

### 2.2 `POST /api/auth/login` (正确凭证)

请求：

```json
{ "username": "admin", "password": "admin123" }
```

响应 200：

```json
{
  "access_token": "<JWT>",
  "token_type": "Bearer",
  "expires_in": 86400,
  "user": {
    "id": 1,
    "username": "admin",
    "role": "admin",
    "created_at": "2026-06-29T15:36:30.582867+08:00"
  }
}
```

### 2.3 `GET /api/me`

携带 `Authorization: Bearer <JWT>` 时返回 200：

```json
{
  "id": 1,
  "username": "admin",
  "role": "admin",
  "created_at": "2026-06-29T15:36:30.582867+08:00"
}
```

字段验证：响应不包含 `password_hash`，符合 `.claude/api-standard.md` §敏感字段不外泄。

---

## 3. 错误码契约校验

| 场景 | HTTP | `error.code` | 备注 |
|---|---|---|---|
| 缺字段 `password` | 400 | `validation_failed` | 含 `request_id` |
| 字段长度不足 (`password=wrong`，<6) | 400 | `validation_failed` | DTO `min=6` 触发 |
| 错误密码 (≥6 位) | 401 | `invalid_credentials` | 消息 `username or password incorrect` |
| 用户名不存在 | 401 | `invalid_credentials` | 同上，未泄漏“用户不存在”信号 |
| 缺 token 访问 `/api/me` | 401 | `unauthorized` | `missing bearer token` |
| token 无效访问 `/api/me` | 401 | `unauthorized` | `invalid or expired token` |

所有响应均符合 `.claude/error-code-standard.md` envelope（`code`/`message`/`request_id`）。

---

## 4. CORS 联调

环境变量：`CORS_ALLOWED_ORIGINS=http://localhost:5173,http://localhost:3000`。

`OPTIONS /api/auth/login` 预检 (Origin `http://localhost:5173`)：

```
HTTP/1.1 204 No Content
Access-Control-Allow-Origin: http://localhost:5173
Access-Control-Allow-Methods: GET,POST,PUT,PATCH,DELETE,OPTIONS
Access-Control-Allow-Headers: Content-Type,Authorization,X-Request-ID
Vary: Origin
```

✅ 命中允许列表时 `Access-Control-Allow-Origin` 显式返回前端 origin；非允许列表时不发出此 header（验证默认拒绝）。
浏览器内 Vite dev (`http://localhost:5173`) 可直接调用 `:8080`，无需经 Caddy 反代。

---

## 5. 前端构建 + 端到端校验

- `cd web && pnpm build` 通过，dist 产物 ≈ 1MB（Element Plus 主因）。  
  TS 类型检查无错误；非阻塞警告：
  - `@vueuse/core` 内 `/* #__PURE__ */` 注释位置警告（上游问题，构建产物正确）。
  - 单 chunk >500KB 大小警告（阶段 0 暂忽略，二期再做 code-splitting）。
- 浏览器流程（手工冒烟，逐项确认）：
  1. 访问 `/`，未登录被路由守卫重定向到 `/login?redirect=/`。
  2. 输错密码：表单 `<el-alert>` 显示「用户名或密码错误」，对应 `error.code=invalid_credentials`。
  3. 输错短密码 (`<6`)：Element Plus form rule 在前端就拦截，不会发出请求。
  4. 正确登录 (`admin` / `admin123`)：
     - `axios` POST `/api/auth/login` → 写 `localStorage.hify.token`。
     - 立即 `GET /api/me` 同步 store。
     - `router.replace(redirect || '/')`，首页展示 `admin (admin)` 与 health 卡片。
  5. 刷新页面：`router.beforeEach` 用持久化 token 重新拉 `/api/me`，登录态保持。
  6. 「退出」按钮：清空 store + `localStorage`，跳回 `/login`。

---

## 6. 留待后续任务

- API Collection（Bruno）尚未引入，目前使用 `docs/dev/api-smoke/*.sh`。MVP `MVP-API-001` 时再统一升级。
- 前端 `axios` baseURL 默认 `/api`，浏览器联调走 Vite proxy。proxy 配置在 §5 流程里通过 `VITE_API_BASE_URL=http://localhost:8080/api` 临时覆盖；后续 Caddy 部署时统一从 `/api` 反代。
- 单元/集成测试覆盖率：当前 `internal/user` 暂未补测试文件，登录链路靠本次端到端冒烟兜底，记入 backlog（不阻塞 P0-JOINT-001）。

---

## 7. 验收结论

满足 TASKS.md P0-JOINT-001 全部验收条件：

- [x] 通过容器 DB + 后端 + 前端完成登录与 `/api/me` 访问。
- [x] 错误码契约符合 `.claude/error-code-standard.md`。
- [x] CORS 行为符合 `CORS_ALLOWED_ORIGINS` 配置语义。
- [x] 前端能保存 token、刷新保持登录态、退出能清态。

执行人：自动化联调（curl + 浏览器手工）。  
日期：2026-06-29。
