# Kakeibo（家计簿）

个人自用的前后端分离记账本 Web 应用，旨在取代传统电子表格记账，提供年度/月度可视化看板、多币种交易流水、专项旅行子账本（含同行分摊与一键结账入主账）以及面向 iOS 快捷指令的高容错 Webhook 记账接口。

## 技术栈

架构与工程规范参考 [subtitle-ui](https://github.com/john5du/subtitle-ui)：

- **后端**：Go（标准库 `net/http` + `github.com/jackc/pgx/v5`）
- **前端**：Svelte 5（Runes）+ Vite + TypeScript + Tailwind CSS v4 + `bits-ui` + `@lucide/svelte`（包管理：Bun）
- **数据库**：PostgreSQL 19
- **部署**：NAS Docker 单容器（Go 单二进制托管 API 与静态 Svelte SPA）

## 文档

- 产品需求与架构规格书：[docs/requirements.md](./docs/requirements.md)
- AI 协作与工程约定：[AGENTS.md](./AGENTS.md)
