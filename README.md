<p align="center">
  <img src="./frontend/public/pwa-512x512.png" alt="Kakeibo 图标" width="120" height="120" />
</p>

# Kakeibo（家计簿）

个人自托管记账本 Web 应用，采用 **Go + Svelte 5 + PostgreSQL 19**，单容器交付。在「账本」中切换月度、年度与旅行视图，支持多币种交易流水、旅行 AA 分摊与一键结账以及开箱即用的 iOS 快捷指令记账。

## 界面预览

截图使用模拟数据，桌面端与移动端均支持浅色 / 深色双主题与响应式适配。

### 桌面端

| 月度记账本（浅色） | 年度记账本（深色） |
| :---: | :---: |
| ![月度记账本浅色模式](./docs/screenshots/desktop-monthly-light.png) | ![年度记账本深色模式](./docs/screenshots/desktop-yearly-dark.png) |

| 专项旅行账本（AA 分摊） | 出金总览与资金流向（深色） |
| :---: | :---: |
| ![专项旅行账本浅色模式](./docs/screenshots/desktop-trip-detail-light.png) | ![出金总览与资金流向深色模式](./docs/screenshots/desktop-offramp-overview-dark.png) |

### 移动端

| 月度账本（浅色） | 交易流水（深色） | 旅行花费对比（浅色） | 出金成本池（深色） |
| :---: | :---: | :---: | :---: |
| ![移动端月度账本浅色模式](./docs/screenshots/mobile-monthly-light.png) | ![移动端交易流水深色模式](./docs/screenshots/mobile-transactions-dark.png) | ![移动端旅行花费对比浅色模式](./docs/screenshots/mobile-trips-light.png) | ![移动端出金成本池深色模式](./docs/screenshots/mobile-offramp-cost-dark.png) |

## 核心特性

- **账本分析** — 年度收支折线与结余柱图联动，点击月份查看月内累计收支和收支日历。点击日期或收支分类可查看对应流水。
- **多币种交易流水** — 按自然月自动分组统计、多维筛选与高频备注联想、外币原币副标与隐含汇率，支持 CSV / JSON 导出。
- **每月自动记账** — 在「设置 → 自动记账 → 添加规则」为工资、房租、订阅费等分别设置每月几日、几点几分和收支内容。服务端按账本时区自动入账，支持暂停、恢复和停机补记。
- **出金与成本池核算** — 管理 USDT 成本池、出金批次、HKD 去向与 USDT 直刷返现核对，支持从账本一键同步并自动校验守恒误差。
- **专项旅行子账本** — 按总花费或已入账金额比较行程，点选消费日筛选明细。支持各币种与各账户垫付小计、按人数均摊试算、一键单事务结账入主账与撤销结账。
- **iOS 快捷指令开箱即用** — 内置独立可吊销只写 API Token 与预签名 `.shortcut` 模板，支持 `isTrip: "auto"` 自动分流主账/旅行及独立公网入账端口（`:9311`）。
- **轻量单容器部署 & PWA** — Go 单二进制托管 REST API 与静态 Svelte 5 SPA，支持浅色 / 深色 / 跟随系统、桌面/移动双端适配，以及 PWA 独立应用安装与离线应用壳缓存。

## 快速部署（Docker Compose）

在根目录创建 `.env`（至少配置高强度 `ADMIN_TOKEN` 与 PostgreSQL 19 的 `DATABASE_URL`），拉取多架构镜像 `ghcr.io/john5du/kakeibo:latest` 启动：

```bash
# 直连已有 PostgreSQL 19（推荐）
docker compose -f docker-compose.prod.yml pull
docker compose -f docker-compose.prod.yml up -d

# 或使用内置 PostgreSQL 19 容器（需在 .env 中配置 POSTGRES_PASSWORD）
docker compose -f docker-compose.prod.yml --profile with-db pull
docker compose -f docker-compose.prod.yml --profile with-db up -d
```

启动后访问 `http://<NAS-IP>:9310` 输入 `ADMIN_TOKEN` 登录。公网快捷指令双端口隔离、历史 Apple Numbers 数据迁移、备份升级与手动 Release 流程详见 [部署指南](./docs/deployment.md)。

## 本地开发

```bash
cp scripts/.env.example scripts/.env   # 可选
./scripts/dev-up.sh                    # 自动拉起 PostgreSQL 19 (:5433)、后端 (:9310)、前端 (:3310)
./scripts/dev-down.sh --kill-by-port   # 停止前后端服务
```

## 文档导航

| 文档 | 说明 |
| :--- | :--- |
| [docs/deployment.md](./docs/deployment.md) | NAS Docker 部署、公网快捷记账隔离、Numbers 迁移、备份升级与 CI/CD 发版 |
| [docs/offramp.md](./docs/offramp.md) | 出金资金池、成本核算引擎与历史 Excel 迁移说明 |
| [docs/ios-shortcuts.md](./docs/ios-shortcuts.md) | iOS 快捷指令一键导入、接口规格与排错 |
| [docs/requirements.md](./docs/requirements.md) | 产品需求、数据模型与 REST API 契约 |
| [DESIGN.md](./DESIGN.md) | Almanac 视觉设计系统与色彩令牌 |
| [AGENTS.md](./AGENTS.md) | 工程约定与开发规范 |

## 开源协议

面向个人/家庭自托管场景设计，采用 [MIT License](./LICENSE) 开源。
