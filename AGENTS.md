# AGENTS.md

`kakeibo`（家计簿）—— 个人自用的前后端分离记账本应用。生产形态：单 Go 二进制在单一端口同时托管 REST API 与静态构建的 Svelte 5 SPA（`frontend/out`），部署于 NAS Docker，持久化到 PostgreSQL 19。

## 必读入口

- 完整需求、数据模型、API 契约与里程碑规划：[`docs/requirements.md`](./docs/requirements.md)
- 工程架构、代码风格、Docker 打包与 UI 设计参考仓库：`/Users/du/code/subtitle-ui`（[`DESIGN.md`](/Users/du/code/subtitle-ui/DESIGN.md)、[`AGENTS.md`](/Users/du/code/subtitle-ui/AGENTS.md)）

## 技术栈与核心约束

- **Backend**: Go 标准库 `net/http` + `github.com/jackc/pgx/v5`（无重型 Web 框架 / 无重型 ORM）；SQL 迁移内置于 `backend/internal/store/migrations.go`；分层沿用 `backend/cmd/server` + `backend/internal/{api,app,config,domain,store,version}`。
- **Frontend**: Svelte 5 runes only（`$props` / `$state` / `$derived` / `$effect` / snippets）+ Vite + TypeScript + Tailwind CSS v4 + `bits-ui` + `@lucide/svelte`；包管理器严格使用 **Bun**（不用 npm/yarn）；静态输出至 `frontend/out`。
- **Database**: PostgreSQL 19（本地开发 `postgres:19-alpine`，注意 PG 18+ 官方镜像卷挂载路径为 `/var/lib/postgresql`；NAS 生产优先支持 `DATABASE_URL` 直连已有实例）；金额统一 `NUMERIC(12, 2)`（外币原币 `NUMERIC(12, 4)`），禁止使用浮点类型存储金额；时间使用 `TIMESTAMPTZ`，按配置时区（默认 `Asia/Shanghai`）做自然月/自然年统计边界。
- **Auth**: 单账本自用，`ADMIN_TOKEN` Bearer 鉴权（仅 `GET /api/health` 与静态资源公开）；快捷指令写入接口（`/api/v1/ingest/*`）支持独立可吊销的只写 `api_tokens`（SHA-256 哈希落库）。
- **Scope Discipline**: 一期严格保持 `docs/requirements.md` 约定的功能边界（不做预算管理、账户实时余额、自动第三方汇率、多用户注册）。
- **Privacy Guard**: 严禁将任何个人真实账本文件（`*.numbers` / `*.xlsx` / `*.csv` / 导出的真实消费记录）提交至 Git；历史 `.numbers` 迁移脚本仅通过命令行参数读取外部路径。
- **Version Sync & Release**: 发布前保持 `backend/internal/version/version.go`（`const Value`）与 `frontend/package.json`（`version`，`frontend/src/lib/app-version.ts` 自动读取）版本号一致。CI（`.github/workflows/ci.yml`）在 PR 与推送 `main` 时运行全量验证；发版仅通过 `.github/workflows/docker-publish.yml` 手动 `workflow_dispatch`（`patch` / `minor` / `major`）触发，先通过测试并推送多架构镜像至 `ghcr.io/john5du/kakeibo`，再自动回写版本提交、打 `vX.Y.Z` 标签并创建 GitHub Release。遵循 Conventional Commits，提交标题会直接生成 Release Notes。
