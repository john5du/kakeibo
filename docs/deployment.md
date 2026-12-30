# NAS Docker 部署与运维指南

Kakeibo 生产形态为单个轻量级 Alpine 容器（约 25 MB，非 root `app` 用户运行）：单一 Go 二进制在 `:9310` 端口同时托管 REST API 与静态构建的 Svelte 5 SPA（`frontend/out`），数据持久化到 PostgreSQL 19。服务启动时自动执行内置数据库迁移与默认分类/账户初始化，无需手工导入 SQL。

---

## 1. 环境要求

- **Docker Engine**（含 BuildKit）与 **Docker Compose v2**（群晖 Container Manager、威联通、绿联 UGOS、飞牛 fnOS、TrueNAS、Unraid 或任意 Linux NAS 均适用）
- **PostgreSQL 19**（可直连 NAS 已有实例，或使用 Compose 自带容器）
- 宿主机可用端口（默认 `9310`，可通过 `KAKEIBO_PORT` 调整）

---

## 2. 环境变量说明

在 NAS 上与 `docker-compose.prod.yml` 同级目录创建 `.env` 文件（切勿提交至 Git）：

| 变量名 | 必填 | 默认值 | 说明 |
| :--- | :---: | :--- | :--- |
| `ADMIN_TOKEN` | 是 | 无 | 管理员登录与管理 API 鉴权密钥。**生产环境严格禁止默认值 `change-me`**，建议使用 `openssl rand -hex 32` 生成高强度随机串 |
| `DATABASE_URL` | 是 | 无 | PostgreSQL 19 连接串，例如 `postgres://kakeibo:密码@主机:5432/kakeibo?sslmode=disable` |
| `TZ` | 否 | `Asia/Shanghai` | 决定每月自动记账时间、自然月和自然年统计边界、记账天数，以及快捷指令省略时间时的默认时区 |
| `KAKEIBO_PORT` | 否 | `9310` | 主服务宿主机端口（UI + 管理 API，建议仅限内网或 VPN 访问） |
| `KAKEIBO_INGEST_PORT` | 否 | `9311` | 独立快捷指令专用宿主机端口（仅开放 `/api/v1/ingest/*`，适合公网反代转发） |
| `INGEST_ADDR` | 否 | `:9311`（Compose 默认） | 容器内独立快捷指令监听地址；留空则关闭双端口仅使用主端口 |
| `KAKEIBO_IMAGE` | 否 | `ghcr.io/john5du/kakeibo:latest` | 镜像名称与标签（默认拉取 GHCR 多架构镜像，也可指定 `vX.Y.Z`、本地构建 `kakeibo:local` 或私有镜像仓库） |
| `TRUST_FORWARDED_HEADERS` | 否 | `false` | 经 Nginx / Caddy / 群晖反向代理部署时可设为 `true`，便于访问日志记录真实客户端 IP |
| `CORS_ALLOWED_ORIGINS` | 否 | 空 | 同源单容器部署无需配置；仅前后端分离跨域访问时以逗号分隔填写允许的 Origin |
| `POSTGRES_USER` | 仅方案 B | `kakeibo` | 使用 `--profile with-db` 时的数据库用户名 |
| `POSTGRES_PASSWORD` | 仅方案 B | 空 | 使用 `--profile with-db` 时的数据库密码（必填，不能为空） |
| `POSTGRES_DB` | 仅方案 B | `kakeibo` | 使用 `--profile with-db` 时的数据库名称 |

生成强随机密钥：

```bash
openssl rand -hex 32
```

---

## 3. 部署方式

### 方案 A（推荐）：直连 NAS 已有 PostgreSQL 19 实例

1. 在 NAS 已有的 PostgreSQL 19 中为 Kakeibo 创建专用账号与数据库：

```sql
CREATE ROLE kakeibo WITH LOGIN PASSWORD '替换为强密码';
CREATE DATABASE kakeibo OWNER kakeibo ENCODING 'UTF8';
```

2. 在项目根目录创建 `.env`：

```dotenv
ADMIN_TOKEN=替换为_openssl_rand_生成的管理员密钥
DATABASE_URL=postgres://kakeibo:替换为强密码@192.168.1.10:5432/kakeibo?sslmode=disable
KAKEIBO_PORT=9310
TZ=Asia/Shanghai
TRUST_FORWARDED_HEADERS=false
```

> 若 PostgreSQL 与 Kakeibo 同在 NAS Docker 中运行，建议加入同一用户自定义 Docker 网络，并将 `DATABASE_URL` 中的主机名设为 Postgres 容器名（例如 `@postgres:5432`）。

3. 拉取镜像并启动容器（如需直接从本地源码构建，将下方命令换为 `up -d --build`）：

```bash
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d
```

### 方案 B：同时拉起内置 PostgreSQL 19 容器

如果 NAS 上尚未运行 PostgreSQL 19，可通过 Compose Profile 一并启动：

1. 在项目根目录创建 `.env`：

```dotenv
ADMIN_TOKEN=替换为_openssl_rand_生成的管理员密钥
POSTGRES_USER=kakeibo
POSTGRES_PASSWORD=替换为强数据库密码
POSTGRES_DB=kakeibo
DATABASE_URL=postgres://kakeibo:替换为强数据库密码@postgres:5432/kakeibo?sslmode=disable
KAKEIBO_PORT=9310
TZ=Asia/Shanghai
TRUST_FORWARDED_HEADERS=false
```

2. 使用 `--profile with-db` 拉取并启动：

```bash
docker compose -f docker-compose.prod.yml --profile with-db pull
docker compose -f docker-compose.prod.yml --profile with-db up -d
```

> **说明**：
> - PostgreSQL 18/19 官方 Docker 镜像的数据卷挂载路径为 `/var/lib/postgresql`（`docker-compose.prod.yml` 已按新规范配置为 `kakeibo-pg19-prod:/var/lib/postgresql`）。
> - 首次冷启动时若 `kakeibo` 早于 `postgres` 初始化完成，应用容器会退出并由 `restart: unless-stopped` 自动重试，数秒内即可连接成功并进入 `healthy` 状态。

### 方案 C：在 macOS（Apple Silicon）跨架构构建后导入 NAS

`Dockerfile` 已采用 `FROM --platform=$BUILDPLATFORM` 与标准 `TARGETOS` / `TARGETARCH` 参数，可在 Apple Silicon Mac 上以原生速度快速交叉编译 `linux/amd64`（x86_64 NAS）或 `linux/arm64`（ARM NAS）镜像，无需在 NAS 上执行前端和 Go 编译：

```bash
# 1. 在开发机为 x86_64 NAS 交叉构建镜像（ARM64 NAS 请将平台改为 linux/arm64）
docker buildx build --platform linux/amd64 -t kakeibo:local --load .

# 2. 导出镜像包并传输到 NAS
docker save kakeibo:local | gzip > kakeibo-amd64.tar.gz
scp kakeibo-amd64.tar.gz docker-compose.prod.yml user@nas-ip:/path/to/kakeibo/

# 3. 在 NAS 上加载镜像并启动（无需 --build）
ssh user@nas-ip
cd /path/to/kakeibo
gunzip -c kakeibo-amd64.tar.gz | docker load
# 准备 .env 后启动（方案 B 请追加 --profile with-db）
docker compose -f docker-compose.prod.yml up -d --no-build
```

---

## 4. 启动验收

容器启动后执行以下检查：

```bash
# 1. 确认容器状态变为 healthy
docker compose -f docker-compose.prod.yml ps

# 2. 检查启动日志（确认时区、版本与数据库脱敏日志正常）
docker logs --tail 50 kakeibo

# 3. 探活接口（公开免鉴权，返回 200 且 db=ok）
curl -fsS http://127.0.0.1:9310/api/health

# 4. 鉴权接口（携带 ADMIN_TOKEN 返回版本与时区信息）
curl -fsS -H "Authorization: Bearer $ADMIN_TOKEN" http://127.0.0.1:9310/api/v1/auth/verify
```

随后在浏览器打开 `http://<NAS-IP>:9310`，输入 `ADMIN_TOKEN` 即可进入月度记账本。

---

## 5. 公网快捷记账隔离与反向代理（推荐）

默认 `docker-compose.prod.yml` 已启用**双端口物理隔离**，无需暴露 Web UI 到公网即可在外网正常使用 iOS 快捷指令：

- **`:9310`（主端口，仅限内网 / Tailscale / WireGuard）**：提供完整 Web UI、管理 API 与快捷指令模板下载。
- **`:9311`（独立快捷指令端口，`INGEST_ADDR=:9311`，供公网反代转发）**：
  - **仅挂载** `GET /api/v1/ingest/options`、`POST /api/v1/ingest/transaction` 与 `POST /api/v1/ingest/trip`（仅返回启用分类/账户元数据或写入记账，不暴露流水与金额）；
  - Web UI、静态资源、`/api/health` 及所有管理接口一律直接返回 **`404`**；
  - **仅接受**「设置 → 快捷指令」生成的专用只写 `api_tokens`（`kb_...`），直接拒绝 `ADMIN_TOKEN`（返回 `401`），防止公网爆破管理员密钥。

在群晖、飞牛、Lucky、Caddy、Nginx 或 Cloudflare Tunnel 中，只需将你的公网 HTTPS 域名指向 **`127.0.0.1:9311`**（并在 `.env` 中设置 `TRUST_FORWARDED_HEADERS=true`）；同时不要把 `:9310` 映射到公网即可。

**Caddy 示例（仅转发快捷指令端口）**：

```caddyfile
ingest.example.com {
    reverse_proxy 127.0.0.1:9311
}
```

**Nginx 示例（仅转发快捷指令端口 + 限流）**：

```nginx
limit_req_zone $binary_remote_addr zone=kakeibo_ingest:10m rate=5r/s;

server {
    listen 443 ssl http2;
    server_name ingest.example.com;

    # ssl_certificate / ssl_certificate_key 按实际证书路径配置

    location / {
        limit_req zone=kakeibo_ingest burst=10 nodelay;
        proxy_pass http://127.0.0.1:9311;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

> 若希望内网 Web 也能通过 HTTPS 访问，推荐配合 Tailscale / WireGuard（或仅在内网反代 `:9310`）；导入 `.numbers` 时若经由反代访问 `:9310`，请确保设置 `client_max_body_size 25m`。

---

## 6. 历史 Apple Numbers 数据一次性迁移

上线后可在本地电脑运行 `scripts/import_numbers.py` 将历史 `.numbers` 账本（支持传入单个或多个年度工作簿）幂等导入至 NAS：

```bash
# 1. 先干跑核对解析结果、逐月汇总与旅行分摊差额（不写入数据库）
uv run --with numbers-parser scripts/import_numbers.py \
  /path/to/2025.numbers /path/to/2026.numbers \
  --dry-run

# 2. 核对无误后执行幂等导入（重复执行不会产生重复流水）
uv run --with numbers-parser scripts/import_numbers.py \
  /path/to/2025.numbers /path/to/2026.numbers \
  --api-base https://kakeibo.example.com \
  --token "$ADMIN_TOKEN"
```

脚本会排除旅行明细表。若有多个符合条件的主账表，脚本会停止并列出候选。可先用 `--inspect` 查看表头，再用 `--tx-sheet "交易流水" --tx-table "主账"` 指定表格。金额中的逗号只允许用于千分位。遇到 `12,50` 之类的歧义金额时，脚本会在上传前停止，核对原值后再导入。

> **隐私安全提醒**：切勿将个人 `.numbers` 文件、导出 CSV 或全量 JSON 备份放入 Git 仓库目录内提交。

如需迁移历史出金汇总工作簿（`withdrawal_summary.xlsx`），可使用 `scripts/import_withdrawal.py`（支持 `--dry-run` 本地校验与 `--server-dry-run` 服务端试运行回滚）：

```bash
# 1. 本地解析并校验所有公式缓存值与汇总指标
uv run --with openpyxl scripts/import_withdrawal.py \
  /path/to/withdrawal_summary.xlsx --dry-run

# 2. 服务端试运行或原子替换导入（自动与 Excel 汇总指标逐项对账）
uv run --with openpyxl scripts/import_withdrawal.py \
  /path/to/withdrawal_summary.xlsx \
  --api-base https://kakeibo.example.com \
  --token "$ADMIN_TOKEN" --replace
```

详见 [出金与成本池核算文档](./offramp.md)。

---

## 7. 备份、恢复与升级

### 数据备份

- **应用内导出**：登录 Web →「设置」→「数据导出」，可按年或全部历史导出 UTF-8 BOM CSV（兼容 Apple Numbers / Excel），或下载包含设置、分类、账户、自动记账规则、旅行、全部流水与出金数据的全量 JSON 备份。
- **PostgreSQL 定时备份（推荐）**：

```bash
# 方案 B（容器内 Postgres）示例
docker exec kakeibo-postgres pg_dump -U kakeibo -Fc kakeibo \
  > "kakeibo-$(date +%Y%m%d).dump"

# 恢复示例（恢复到空库）
docker exec -i kakeibo-postgres pg_restore -U kakeibo -d kakeibo --clean --if-exists \
  < kakeibo-20261229.dump
```

### 版本升级

数据库迁移 v11 为出金 HKD 去向与 USDT 直刷表增加可选支付手续费字段（`fee_cny`，默认 `0`），用于保存消费同步带来的支付手续费并在「资金去向」与「总览看板」对照展示不含手续费的汇率、成本差与累计手续费，历史记录原样保留。

数据库迁移 v10 为账户增加可选交易手续费规则（`fee_enabled`、`fee_rate`、`fee_threshold_cny`），升级后已有账户默认不启用手续费，历史流水不受影响。

数据库迁移 v9 为出金导入记录增加来源与幂等键字段（`import_source`、`import_key`），用于支持重复导入时的来源溯源与幂等校验，已有出金记录原样保留。

数据库迁移 v8 增加出金与成本池核算相关表（渠道、返现规则、成本期次、出金批次、HKD 去向、USDT 去向与返现核对）。升级后默认为空，已有主账与旅行数据不受影响。

数据库迁移 v7 增加每月自动记账。升级后默认没有规则，已有流水保持原样。进入「设置 → 自动记账」添加规则即可，调度器随 Go 服务启动，无需额外配置 cron。服务离线时错过的账目会在下次启动时按原计划时间逐月补记。若希望某个时段不记账，请提前暂停对应规则。

数据库迁移 v4 新增快捷记账防重表，保留已有流水。升级前的幂等键没有记录所属 Token，重试命中这类旧键会返回 HTTP 409。请先核对原账目，避免更换键后重复入账。需要保留 Token 和防重信息时，请使用 PostgreSQL 备份。

Kakeibo 的 SQL 迁移内置在 Go 二进制中，升级只需替换镜像并重启容器，启动时会自动执行新增迁移：

```bash
# 拉取 GHCR 最新镜像升级（推荐）
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d

# 或在 NAS 从源码重新构建升级
git pull
docker compose -f docker-compose.prod.yml up -d --build
```

---

## 8. CI/CD 与版本发布（Release）

项目通过 GitHub Actions 提供与 `subtitle-ui` 一致的 CI 与手动发布流水线：

- **持续集成（`.github/workflows/ci.yml`）**：在 `push` 到 `main` 与所有 `pull_request` 自动调用可复用工作流 `.github/workflows/verify.yml`，连接 `postgres:19-alpine` 服务容器依次校验版本号一致性、`go vet`、`go test -race ./backend/...`、Python 脚本单测与 `ruff` 检查，以及前端 `bun ci` / `bun test` / `bun run lint` / `bun run typecheck` / `bun run build`。
- **手动发布与镜像推送（`.github/workflows/docker-publish.yml`）**：仅通过 GitHub Actions 手动 `workflow_dispatch` 触发（推送到 `main` 不会自动发布）：
  1. 在 `main` 分支按 Conventional Commits 提交改动（提交标题会按时间正序自动汇编为 Release Notes）。
  2. 在 GitHub Actions 运行 **Release Container Image**，选择版本号递增级别 `level`：`patch`（默认）、`minor` 或 `major`。
  3. 流水线先通过 `verify` 任务调用 `.github/workflows/verify.yml` 运行全量后端、脚本与前端检查，确认通过后在 `release` 任务中基于 `backend/internal/version/version.go` 与 `frontend/package.json` 计算新版本 `X.Y.Z` 并检查 `vX.Y.Z` 标签未冲突。
  4. 同步写入版本文件后，使用 Docker Buildx + QEMU 构建并推送多架构镜像（`linux/amd64` + `linux/arm64`）至 `ghcr.io/john5du/kakeibo`，同时打标 `vX.Y.Z`、`X.Y.Z`、`latest`、`sha-<short>`。
  5. 镜像推送成功后，自动提交 `chore: sync version files for vX.Y.Z` 回 `main`、推送标签 `vX.Y.Z` 并创建对应的 GitHub Release（避免镜像构建失败留下孤立标签）。

---

## 9. 常见问题排查

| 现象 | 可能原因与处理 |
| :--- | :--- |
| 启动报错 `ADMIN_TOKEN must be set to a strong secret in production` | `.env` 中未设置 `ADMIN_TOKEN` 或仍为 `change-me`；请改为随机高强度密钥 |
| `GET /api/health` 返回 `503` | PostgreSQL 未就绪、主机/端口不通或密码错误；查看 `docker logs kakeibo` 定位连接错误 |
| 容器启动立即报 `exec format error` | 镜像架构与 NAS CPU 架构不一致；确认 NAS 架构（`uname -m`）并使用对应 `--platform linux/amd64` 或 `linux/arm64` 重新构建 |
| 月末跨零点账单归属月份偏差 | 检查容器 `TZ` 是否为 `Asia/Shanghai`（可通过已鉴权的 `GET /api/health` 查看返回中的 `timezone` 字段） |
| 快捷指令报 `401 Unauthorized` | 检查请求头是否为 `Authorization: Bearer <token>`、Token 是否被吊销，或专用 Token 是否误请求了非 `/api/v1/ingest/*` 路径 |
