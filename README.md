# Kakeibo（家计簿）

个人自用的前后端分离记账本 Web 应用，旨在取代传统电子表格记账，提供年度/月度可视化看板、多币种交易流水、专项旅行子账本（含同行分摊与一键结账入主账）以及面向 iOS 快捷指令的高容错 Webhook 记账接口。

## 核心能力

- **年度 & 月度记账本**：多年份切换、已记账天数、收支结余 KPI、支出/收入分类占比双环形图、1–12 月趋势折线图与分类柱状图，支持任意分类或月份一键下钻。
- **交易流水（多币种）**：按月自动分组并展示月度小计、多维筛选与关键词搜索、历史高频备注联想、外币原币副标与隐含汇率展示，保护旅行结账流水避免误删改。
- **专项旅行账本**：同时仅允许一个激活中（进行中）的旅行，旅行明细与主账隔离统计，内置分类分布与各账户垫付小计、按人数均摊试算工具、同行分摊（AA 返还）一键单事务结账入主账、结账后明细变更自动检测同步及撤销结账。
- **iOS 快捷指令记账与一键导入**：独立可吊销只写 API Token（SHA-256 哈希落库），统一接口 `POST /api/v1/ingest/transaction`（支持 `isTrip: "auto"` 自动按激活旅行分流、脏字符清洗、分类模糊匹配、幂等防重与中文通知摘要）及旅行模式控制接口 `POST /api/v1/ingest/trip`（`start` / `status` / `settle`）；Web「设置 → 快捷指令」直接提供已由 Apple 签名的 `Kakeibo自动记账.shortcut` 与 `Kakeibo旅行模式控制.shortcut` 一键下载与弹窗导入。
- **迁移与备份**：一次性 `.numbers` 多文件清洗导入与逐月/逐旅行对账脚本，以及 UTF-8 BOM CSV 与全量 JSON 备份导出。
- **桌面与移动双端适配**：浅色/深色/跟随系统三态主题切换，桌面顶栏 + 移动端底部导航栏。

## 技术栈

架构与工程规范参考 [subtitle-ui](https://github.com/john5du/subtitle-ui)：

- **后端**：Go（标准库 `net/http` + `github.com/jackc/pgx/v5`）
- **前端**：Svelte 5（Runes）+ Vite + TypeScript + Tailwind CSS v4 + `bits-ui` + `@lucide/svelte`（包管理：Bun）
- **数据库**：PostgreSQL 19（金额统一 `NUMERIC(12,2)` / 外币 `NUMERIC(12,4)`，按配置时区 `Asia/Shanghai` 划分月/年边界）
- **部署**：NAS Docker 单容器（Go 单二进制在单一端口托管 API 与静态 Svelte SPA）

## 文档导航

| 文档 | 内容 |
| :--- | :--- |
| [docs/deployment.md](./docs/deployment.md) | NAS Docker 部署指南（直连已有 PG 19 / 内置 PG 19 / macOS 跨架构构建 / 反代 HTTPS / 备份升级） |
| [docs/ios-shortcuts.md](./docs/ios-shortcuts.md) | iOS 快捷指令（Apple Shortcuts）配置教程、字段说明、`curl` 联调与排错 |
| [docs/requirements.md](./docs/requirements.md) | 产品需求、数据模型、API 契约与里程碑规格书 |
| [DESIGN.md](./DESIGN.md) | UI 设计系统与视觉令牌 |
| [AGENTS.md](./AGENTS.md) | 工程约定与 AI 协作规范 |

## NAS 快速部署（Docker Compose）

在项目根目录创建 `.env`（至少配置高强度 `ADMIN_TOKEN` 与 PostgreSQL 19 的 `DATABASE_URL`），参考 [docs/deployment.md](./docs/deployment.md)：

```bash
# 方案 A（推荐）：直连 NAS 已有 PostgreSQL 19（拉取 GHCR 多架构镜像，或加 --build 从本地源码构建）
docker compose -f docker-compose.prod.yml pull && docker compose -f docker-compose.prod.yml up -d

# 方案 B：同时拉起自带 PostgreSQL 19 容器（需在 .env 中设置 POSTGRES_PASSWORD）
docker compose -f docker-compose.prod.yml --profile with-db pull
docker compose -f docker-compose.prod.yml --profile with-db up -d
```

启动后访问 `http://<NAS-IP>:9310`，输入 `ADMIN_TOKEN` 即可使用。

## CI/CD 与版本发布

- **CI（`.github/workflows/ci.yml`）**：每次 PR 及推送至 `main` 自动执行版本一致性检查、Go 静态检查与 `-race` 测试（连 `postgres:19-alpine`）、Python 脚本单测以及前端测试/Lint/类型检查/生产构建。
- **发布（`.github/workflows/docker-publish.yml`）**：仅手动 `workflow_dispatch` 触发（选择 `patch` / `minor` / `major`），全量测试通过后自动构建推送 `ghcr.io/john5du/kakeibo` 多架构镜像（`linux/amd64` + `linux/arm64`），再回写版本号提交、打 `vX.Y.Z` 标签并生成 GitHub Release。详见 [docs/deployment.md](./docs/deployment.md)。

## 历史 Apple Numbers 数据迁移

```bash
# 1. 干跑核对解析与逐月/逐旅行汇总（支持传入单个或多个年度 .numbers 文件）
uv run --with numbers-parser scripts/import_numbers.py /path/to/2025.numbers /path/to/2026.numbers --dry-run

# 2. 幂等导入至后端
uv run --with numbers-parser scripts/import_numbers.py /path/to/2025.numbers /path/to/2026.numbers \
  --api-base http://127.0.0.1:9310 --token "$ADMIN_TOKEN"
```

> 严禁将任何个人 `.numbers` / `.xlsx` / `.csv` 真实账本文件或导出备份提交至 Git。

## 本地开发

开发后端默认监听 `127.0.0.1:9310`。开发脚本允许在回环 IP 上使用默认密钥 `change-me`。如需通过局域网访问，请先配置高强度 `ADMIN_TOKEN`，再设置 `SERVER_ADDR=:9310`。

```bash
cp scripts/.env.example scripts/.env   # 可选，按需自定义环境变量
./scripts/dev-up.sh                    # 自动拉起本地 PostgreSQL 19 (:5433)、后端 (:9310)、前端 (:3310)
./scripts/dev-restart.sh               # 重启并重载 scripts/.env
./scripts/dev-down.sh --kill-by-port   # 停止前后端进程
```

## 全量验证命令

```bash
# 后端静态检查 + 竞态检测单测与集成测试（隔离 Schema，不污染主数据）
go vet ./backend/...
TEST_POSTGRES_DSN="postgres://kakeibo:kakeibo@127.0.0.1:5433/kakeibo?sslmode=disable" go test -race ./backend/...

# Numbers 迁移脚本单测
python3 -m unittest discover -s scripts -p "test_*.py" -v

# 前端 Lint / Typecheck / 单测 / 生产构建
cd frontend && bun run lint && bun run typecheck && bun test && bun run build

# 生产 Docker 镜像构建验证
docker build -t kakeibo:local .
```

## 开源协议与说明

- 本项目面向个人/家庭自托管场景设计，默认采用单账本自用架构。
- 采用 [MIT License](./LICENSE) 开源。
