# Kakeibo（家计簿）需求与架构规格书（PRD v2.0）

> 本文档整理自原有 Apple Numbers 记账工作簿（5 表架构：年度记账本、月度记账本、交易流水、辅助数据、旅行）的完整业务逻辑，并结合已确认的产品范围与技术选型定稿。  
> 工程结构、编码风格与容器交付模式对齐参考仓库：[subtitle-ui](https://github.com/john5du/subtitle-ui)。

---

## 1. 产品定位与边界

| 维度 | 确定结论 |
| :--- | :--- |
| **项目名称** | `kakeibo`（家计簿） |
| **使用模式** | **个人自用单账本**（无需多用户注册与多租户；保留多账户维度以区分不同支付渠道/卡种） |
| **核心范围** | 忠实承接并优化原 Numbers 账本的全部功能，保持轻量纯粹 |
| **旅行差额逻辑** | **同行分摊（AA 返还/抵扣）**；旅行明细记录全额，结账入主账时扣除同行分摊额 |
| **快捷记账（P0）** | **原生支持 iOS 快捷指令 HTTP 记账**，无缝替代原有快捷指令写入 Numbers 的工作流 |
| **技术栈** | **Go (`net/http` + `pgx/v5`) + Svelte 5 (Vite + Tailwind 4 + `bits-ui` + Bun) + PostgreSQL 19** |
| **部署形态** | **NAS Docker**（单容器 Go 二进制托管 API + 静态 Svelte SPA，连接 PostgreSQL 19） |

### 一期明确不做清单（Out of Scope for v1）
- 账户实时余额 / 资产负债表 / 信用卡账单日管理
- 分类预算与超支预警规则
- 第三方实时汇率 API 自动换算（保持手工或快捷指令录入 CNY 与原币金额，仅可展示隐含汇率）
- 多用户注册、权限角色与多账本切换
- 银行/微信/支付宝账单文件自动解析导入

---

## 2. 业务数据流与原表痛点重构

### 2.1 整体数据流

```mermaid
flowchart LR
    subgraph Input["数据入口"]
        WEB["Web / 移动端浏览器录入"]
        AUTO["每月自动记账"]
        SC["iOS 快捷指令 Webhook"]
        MIG["一次性 .numbers 迁移脚本"]
    end

    subgraph Storage["PostgreSQL 19 核心表"]
        TX["transactions\n(主账本流水)"]
        TR["trips + trip_expenses\n(旅行主表 + 旅行明细)"]
        META["categories + accounts\n+ ledger_settings"]
    end

    subgraph Views["前端核心视图 (Svelte 5)"]
        Y["年度记账本看板\n(多年切换 / 分类占比 / 月度趋势)"]
        M["月度记账本看板\n(年月切换 / 收支分类柱状图)"]
        L["交易流水\n(按月分组 / 多维筛选 / 记一笔)"]
        T["旅行账本\n(明细 / 分摊试算 / 一键结账入主账)"]
        S["系统设置\n(分类 / 账户 / 快捷指令Token / 导出)"]
    end

    WEB --> TX
    AUTO -->|"按规则和自然月防重"| TX
    WEB --> TR
    SC -->|"Bearer Token + 容错清洗 (isTrip=false)"| TX
    SC -->|"isTrip=true 归入唯一激活旅行"| TR
    MIG -->|"清洗空行/零宽字符/异常日期并建关联"| Storage

    TR -->|"结账事务: 净额 = 总花费 - 同行分摊\n写入主账 (source_type=trip_settlement)"| TX
    Storage -->|"SQL 实时聚合 (取代原辅助数据表)"| Views
```

### 2.2 系统化解决的原 Numbers 表格 4 大痛点
1. **跨年串账与边界漏算**：原 `辅助数据` 表头日期为旧年份并通过 `"<"&C$1` 文本拼接隐式按当年解析，且 12 月公式使用严格大于 `>` 而非 `>=`，跨年或多年度并存时会串账。新系统全部采用 PostgreSQL `TIMESTAMPTZ` 按严格 `[月初 00:00, 次月初 00:00)`（按配置时区 `Asia/Shanghai`）聚合，天然支持任意历史年份切换。
2. **取消手工维护的中间辅助表**：原表新增或删除分类时需手工调整多张汇总表和图表范围；新系统由分类表动态驱动所有看板、表格与图表。
3. **旅行结账强一致**：原表通过 `COUNTIFS(交易::账户, "旅行汇总", 交易::备注, 旅行名称)` 脆弱匹配状态，且无法结构化记录同行分摊差额；新系统以 `trip_id` 外键 + 唯一索引 + 数据库事务保障强一致，并显式记录分摊金额与说明。
4. **根治脏数据**：彻底消除用于分隔月份的纯空行、快捷指令占位用的 `\u200b` 零宽字符、文本格式外币金额（如 `"2.84"`）以及缺失空格的异常日期字符串（如 `"2026/9/516:10:00"`）。

---

## 3. 核心功能需求

桌面顶栏和移动底栏统一为「账本 / 流水 / 出金 / 设置」。在「账本」内切换年度、月度和旅行视图，默认进入年度。年度和月度共用所选年份。旅行视图独立展示所有行程。旧链接和 PWA 快捷入口继续使用 `view=yearly`、`view=monthly` 和 `view=trips`。

### 3.1 年度记账本（首页 / 年度看板）
- **顶部概览区**
  - 账本名称（默认 `我的账本`，可配置）、**年份切换器**（默认当年，自动列出有流水的全部年份）、**记账起始日与已记账天数**（自动取主账流水与旅行明细中最早一笔的本地日期，`当前日期 - 记账起始日`；无记录时展示 `—` 与 `0 天`）。
  - 年度核心 KPI 三联卡：**本年收入**、**本年支出**、**年度结余**（附结余率；负结余视觉高亮）。
- **支出分类汇总 & 收入分类汇总**
  - 按 `categories.sort_order` 动态展示所有启用分类（Emoji/图标 + 分类名称 + 年度总额）。
  - 点击任意分类卡片跳转「交易流水」并自动带入该年份与该分类筛选。
- **收支分类占比（双环形图）**
  - 左侧：支出分类占比环形图；右侧：收入分类占比环形图。
  - Tooltip 展示精确金额（2 位小数）及占比百分比，完整适配浅/深色主题。
- **月度账单汇总（1–12 月表 + 趋势折线图）**
  - 1–12 月明细表：`月份`、`收入`、`支出`、`结余`。
  - 月度收支趋势折线图与月度结余柱状图联动，负结余显示在零线下方，同时统计超支月份数。点击某月可直接跳转到对应「月度记账本」。

### 3.2 月度记账本（月度看板）
- **月份切换栏**：支持 `上月 / 下月` 快速翻页及 `YYYY 年 MM 月` 选择器。
- **月度核心 KPI**：当月 `收入`、`支出`、`结余`（标注“结余 = 收入 - 支出，负数表示超支”）。
- **月内分析**：有收入时展示结余率。累计收支折线图与收支日历按日联动，日历可切换支出或收入，颜色越深表示当日金额越高（深色主题下越亮）。点击日期可查看该自然日全部流水。
- **当月支出分类汇总表 + 柱状图**：按分类展示当月支出金额与柱状对比，支持点击下钻当月对应流水。
- **当月收入分类汇总表 + 柱状图**：按分类展示当月收入金额与柱状对比。

### 3.3 交易流水（主账本明细）
- **流水展示**
  - 默认按交易时间倒序、**按月份自动分组**（分组头展示该月收入、支出、结余小计与笔数）。
  - 单条展示：日期时间（`MM-DD HH:mm`）、分类（Emoji + 名称）、备注、账户标签、外币原币副标（如有 `USD` / `HKD` 等）、CNY 金额（收支配色）。
  - 旅行结账产生的汇总流水带「旅行结账」徽标，点击可直达对应旅行详情页。
- **多维筛选与搜索**
  - 时间范围（年/月/自定义起止日期）、收支类型、分类、账户、币种（全部/仅外币/指定币种）、备注关键词搜索。
  - 筛选区实时展示当前查询条件下的总收入、总支出、净额与笔数。
- **记一笔 / 编辑 / 删除**
  - 字段：`交易时间`（精确到分钟，默认当前时间）、`收支类型`（支出/收入）、`记入旅行`（默认关闭，开启后锁定支出并自动记入当前唯一激活中的旅行，无激活旅行则记账失败）、`类别`（按收支联动）、`CNY 金额`（正数，最多 2 位小数）、`账户`、`备注`（支持历史高频备注联想，如 `🅿️`、`⛽️`、`话费`、`电费` 等）、`对手金额`与`对手币种`（当选外币偏好账户时快捷展开预设币种，选填）。
  - 「旅行结账」生成的流水禁止直接在流水页随意删除或改金额，提示前往对应旅行页执行「重新结账」或「撤销结账」。

### 3.4 专项旅行账本（含同行分摊与结账流）
核心设计原则：**旅行期间的细项消费完全隔离在旅行子账本中，不污染主账本日常餐饮/交通统计；旅行结束后将扣除同行分摊后的个人净花费以单条汇总流水归入主账本。**

- **行程花费对比**：全部行程花费包含进行中的明细。同行分摊与已入主账金额只统计已结账行程，待同步时按实际入账金额统计。可按总花费或已入账金额排序比较，点击行程进入详情。
- **旅行列表（`旅行汇总`）**
  - 状态约束与排序：**同时仅允许一个 `进行中`（激活中）的旅行**（新建旅行或撤销结账前需先结账当前进行中的旅行）；`进行中` 置顶，其次按最近消费日期倒序。
  - 展示指标：旅行名称、状态（`进行中` / `已结束`）、首笔消费时间、最近消费时间、消费笔数、**CNY 总花费**、**各外币消费合计**（动态汇总 `USD`、`HKD` 等）、**同行分摊返还**、**实际入主账净额**。
  - 支持新建旅行、修改旅行名/备注、删除旅行（已结账需先撤销结账或二次确认）。
- **旅行详情与明细（`旅行明细`）**
  - 顶部看板：总花费（CNY + 各外币合计）、同行分摊、预计/实际净花费；内置**分类花费分布**与**各账户垫付小计**（方便旅行结束后快速核对不同账户垫付总额）。
  - 每日花费图按账本时区汇总有消费的日期，点选某日筛选明细，再次点击或清除筛选后恢复全部明细。
  - 明细管理：增删改查旅行内消费明细（复用主账本支出分类与账户，支持多币种原币金额）。
- **一键结账入主账（含同行分摊）**
  - 结账弹窗展示实时 `明细 CNY 总花费`，支持录入：
    - `同行分摊返还金额（CNY）`（默认 `0`）与 `分摊说明`（选填，例如“2 人同行 AA 返还”）；
    - 内置轻量「按人数均摊试算工具」：输入总人数 `N` 与己方承担份数 `M`，自动试算 `应分摊返还 = 总花费 × (N - M) / N` 并一键填入（填入后仍可手动取整微调）；
    - 实时计算 `实际入主账金额 = 明细 CNY 总花费 - 同行分摊返还`（须 ≥ 0）。
    - 主账入账参数：`入账时间`（默认最近一笔消费时间）、`入账类别`（默认系统配置的 `⛰️风景`）、`入账备注`（默认旅行名称）。
  - 确认结账后，后端在**单个 PostgreSQL 事务**中原子完成：
    1. 向 `transactions` 写入一条 `direction='expense'`、`source_type='trip_settlement'`、`trip_id=<trip.id>` 的汇总流水；
    2. 更新 `trips` 状态为 `settled`，记录 `split_reimbursement_cny`、`split_note`、`settlement_amount_cny`、`settlement_transaction_id`、`settled_at`。
  - **结账后变更与撤销**
    - 若已结账旅行被补录/修改了明细，详情页自动检测到 `总花费 - 同行分摊 ≠ 已入主账金额` 并给出提示，支持一键「同步更新主账金额」；
    - 支持「撤销结账」（单事务删除主账关联汇总流水，旅行恢复为 `ongoing`）。

### 3.5 iOS 快捷指令记账接口（P0 核心功能）
专门针对 iOS 快捷指令（Apple Shortcuts）「获取 URL 内容（POST JSON）」场景优化，高容错、免维护：

- **认证**：请求头 `Authorization: Bearer <TOKEN>`，支持在「设置」页生成的专用只写 `API Token`（也可兼容 `ADMIN_TOKEN`）。
- **统一快捷记账接口** `POST /api/v1/ingest/transaction`
  ```json
  {
    "occurredAt": "2026-12-29 12:30:00",
    "direction": "支出",
    "category": "餐饮",
    "amount": "45.5",
    "account": "外币卡",
    "note": "午餐",
    "foreignAmount": "6.88",
    "foreignCurrency": "USD",
    "isTrip": false,
    "idempotencyKey": "optional-uuid"
  }
  ```
- **容错与智能化规则**
  1. **脏字符清洗**：自动剥离所有字符串中的零宽字符（`\u200b` / `\ufeff`）及首尾空格，空串转为 `null`。
  2. **宽松类型解析**：`amount`、`foreignAmount` 同时接受数字和数字字符串（如 `"2.84"`）；`isTrip` 默认为 `false`，兼容布尔值、`0/1` 及 `"是"/"否"/"旅行"/"普通"`；`occurredAt` 留空则取服务端当前时间（东八区），兼容 ISO 8601、`YYYY-MM-DD HH:mm:ss`、`YYYY/M/D H:mm:ss` 及日期与时间缺空格的格式。
  3. **智能名称解析**：`direction` 支持 `"支出"/"expense"`、`"收入"/"income"`（默认 `"支出"`）；`category` 优先精确匹配名称（含 Emoji），失败后按去除 Emoji 与空白后的名称模糊匹配（如 `"餐饮"` 匹配 `"🍽️餐饮"`）；`account` 按账户名匹配。
  4. **旅行归属唯一激活行程**：当 `isTrip=true` 时自动归入当前唯一进行中（`ongoing`）的旅行（且仅支持支出）；若当前没有激活中的旅行，返回 400 明确提示记账失败。
  5. **幂等防重**。同一个调用方在主账和旅行共用 `idempotencyKey`。相同键与规范化请求返回原记录（200 OK）。同键不同内容、原记录已删除或旧键无法确认归属时返回 409。各只写 Token 和管理员分别独立记账。
  6. **快捷通知文案**：成功响应附带 `summary` 字段（如 `"已记账：🍽️餐饮 ¥45.50（外币卡 / 6.88 USD）｜本月支出 ¥8,944.89"` 或 `"已记入旅行「京都秋日行」：..."`），供 iOS 快捷指令直接弹出通知展示。

### 3.6 系统设置、迁移与导出
- **分类管理**：维护支出与收入分类的增、改、排序、停用/启用（逻辑停用保证历史数据不丢失）。
  - 预置默认支出分类（9 类）：`🍽️餐饮`、`🛍️购物`、`🏠住宿`、`🎮娱乐`、`🚌交通`、`⛰️风景`、`🏥医疗`、`👔服饰`、`📦其他支出`。
  - 预置默认收入分类（5 类）：`💵工资`、`💻兼职副业`、`📊投资理财`、`🧧红包`、`📩其他收入`。
- **账户管理**：维护账户名称、默认外币偏好（如 CNY / USD / HKD）、排序、停用/启用。
- **账本配置**：账本名称、旅行默认结账入主账分类（默认 `⛰️风景`）；记账起始日期由最早一笔账单（含主账与旅行明细）自动推导。
- **快捷指令 Token 管理**：创建（仅创建时明文展示一次，支持一键复制）、查看最近使用时间、随时吊销或直接删除；页面附带快捷指令配置参数模板与 `curl` 测试命令。
- **操作日志**：自动记录网页端、自动记账、快捷指令及批量导入的账本变更与 Key 生命周期操作；若来源为快捷指令，自动记录对应 Key 的备注（即使 Key 后续被删除，历史日志仍保留备注快照），支持按来源、模块、关键词筛选与分页查阅。
- **历史 `.numbers` 迁移脚本（一次性 CLI）**：提供 `scripts/import_numbers.py`（通过 `uv run --with numbers-parser` 运行），命令行传入本地 `.numbers` 文件路径，自动清洗空行、`\u200b`、文本数字、缺空格日期，识别旅行汇总与同行分摊差额，调用后端 `POST /api/v1/import/bundle` 完成幂等全量导入，并输出逐月与逐旅行核对报告。
- **数据导出**：支持按年份或当前筛选条件导出 CSV（UTF-8 BOM）及全量 JSON 备份。

### 3.7 每月自动记账

- 在「设置 → 自动记账」分别为每笔固定收入或支出创建规则。每条规则包含每月记账日（1–31）、时间（24 小时制，精确到分钟）、收支类型、分类、人民币金额、账户，以及可选的备注和外币金额与币种。规则只写入主账本。
- 服务启动时及每分钟按账本时区检查规则，无需打开网页。若当月没有指定日期，改在该月最后一天入账。选择 31 日即可实现每月月末记账。
- 新建、修改或恢复规则从当前分钟起生效。设为当前分钟会立即触发检查，若本月时间已过或本月已入账，则下月开始。每条规则每个自然月最多生成一笔，多条规则可以同时入账。
- 服务停机错过的月份按原计划时间逐月补记。手动暂停期间不补记。停用分类或账户会同时暂停关联规则，重新启用分类或账户后需手动恢复规则。
- 列表显示下次记账时间。编辑或删除规则保留已生成的流水。单独修改或删除一笔流水不会改动规则或触发当月重记。流水可按「自动记账」来源筛选或导出，操作日志可按该来源核对执行情况。

---

## 4. 数据库 Schema 设计（PostgreSQL 19）

原生 SQL 迁移内置于 `backend/internal/store/migrations.go`，服务启动时自动执行。

```mermaid
erDiagram
    LEDGER_SETTINGS {
        int id PK "固定单行 id=1"
        text book_name
        date tracking_start_date
        text base_currency "CNY"
        bigint default_trip_category_id FK
        timestamptz updated_at
    }

    CATEGORIES {
        bigint id PK
        text direction "expense | income"
        text name
        text emoji
        text color
        int sort_order
        boolean is_active
        timestamptz created_at
    }

    ACCOUNTS {
        bigint id PK
        text name UK
        text default_currency "CNY | USD | HKD"
        int sort_order
        boolean is_active
        timestamptz created_at
    }

    TRIPS {
        bigint id PK
        text name UK
        text status "ongoing | settled"
        text note
        numeric split_reimbursement_cny "同行分摊返还 NUMERIC(12,2)"
        text split_note
        numeric settlement_amount_cny "实际入主账净额 NUMERIC(12,2)"
        bigint settlement_transaction_id FK
        timestamptz settled_at
        timestamptz created_at
    }

    RECURRING_RULES {
        bigint id PK
        smallint day_of_month
        text time_of_day "HH:mm"
        text direction
        bigint category_id FK
        numeric amount_cny "NUMERIC(12,2)"
        bigint account_id FK
        text note
        numeric foreign_amount "NUMERIC(12,4)"
        text foreign_currency
        date next_month "下次执行月份的首日，暂停时为空"
        date last_month "最近已入账月份的首日"
    }

    TRANSACTIONS {
        bigint id PK
        timestamptz occurred_at
        text direction "expense | income"
        bigint category_id FK
        numeric amount_cny "NUMERIC(12,2)"
        bigint account_id FK "旅行结账可空"
        text source_type "normal | recurring | trip_settlement"
        bigint recurring_rule_id FK "删除规则后置空"
        date recurring_month "自动记账原计划月份"
        bigint trip_id FK "可空, 部分唯一索引"
        text note
        numeric foreign_amount "NUMERIC(12,4)"
        text foreign_currency
        text idempotency_key UK "可空"
        timestamptz created_at
        timestamptz updated_at
    }

    TRIP_EXPENSES {
        bigint id PK
        bigint trip_id FK
        timestamptz occurred_at
        bigint category_id FK
        numeric amount_cny "NUMERIC(12,2)"
        bigint account_id FK
        text note
        numeric foreign_amount "NUMERIC(12,4)"
        text foreign_currency
        text idempotency_key UK "可空"
        timestamptz created_at
        timestamptz updated_at
    }

    INGEST_REQUESTS {
        bigint caller_id PK "只写 Token ID，管理员为 0"
        text idempotency_key PK
        bytea request_hash "规范化请求的 SHA-256"
        bigint transaction_id FK "主账记录"
        bigint trip_expense_id FK "旅行明细"
    }

    API_TOKENS {
        bigint id PK
        text name
        text token_prefix
        text token_hash UK "SHA-256"
        timestamptz last_used_at
        boolean is_active
        timestamptz created_at
    }

    CATEGORIES ||--o{ TRANSACTIONS : "category_id"
    CATEGORIES ||--o{ RECURRING_RULES : "category_id"
    ACCOUNTS ||--o{ RECURRING_RULES : "account_id"
    RECURRING_RULES |o--o{ TRANSACTIONS : "recurring_rule_id"
    CATEGORIES ||--o{ TRIP_EXPENSES : "category_id"
    ACCOUNTS ||--o{ TRANSACTIONS : "account_id"
    ACCOUNTS ||--o{ TRIP_EXPENSES : "account_id"
    TRIPS ||--o{ TRIP_EXPENSES : "trip_id"
    TRIPS ||--o| TRANSACTIONS : "settlement"
    INGEST_REQUESTS |o--o| TRANSACTIONS : "transaction_id"
    INGEST_REQUESTS |o--o| TRIP_EXPENSES : "trip_expense_id"
```

### 核心索引约束
- `idx_transactions_occurred_at` ON `transactions (occurred_at DESC, id DESC)`
- `idx_transactions_dir_cat_time` ON `transactions (direction, category_id, occurred_at)`
- `uq_trips_single_ongoing` UNIQUE ON `trips ((1)) WHERE status = 'ongoing'`（保证同时最多只有一个激活中的旅行）
- `uq_transactions_trip_id` UNIQUE ON `transactions (trip_id) WHERE trip_id IS NOT NULL`（防止同一次旅行重复结账入主账）
- `uq_transactions_recurring_month` UNIQUE ON `transactions (recurring_rule_id, recurring_month) WHERE recurring_rule_id IS NOT NULL`。同一事务内按规则、月份及排期条件更新执行月份并写入流水，写入失败时一起回滚，下一轮重试。
- `uq_transactions_idempotency_key` UNIQUE ON `transactions (idempotency_key) WHERE idempotency_key IS NOT NULL`
- `idx_trip_expenses_trip_time` ON `trip_expenses (trip_id, occurred_at ASC)`
- `uq_trip_expenses_idempotency_key` UNIQUE ON `trip_expenses (idempotency_key) WHERE idempotency_key IS NOT NULL`
- 快捷记账在同一事务内写入 `ingest_requests` 和账目，由 `(caller_id, idempotency_key)` 联合主键防重。原有两张表的独立幂等键保留给历史记录、直接写入与导入。

---

## 5. RESTful API 契约

除 `GET /api/health` 与静态前端页面外，全部接口均需 `Authorization: Bearer <token>`：
- 管理接口：要求 `ADMIN_TOKEN`；
- 快捷指令接口（`/api/v1/ingest/*`）：接受 `ADMIN_TOKEN` 或未吊销的 `api_tokens`。

| 分组 | 方法与路径 | 说明 |
| :--- | :--- | :--- |
| **探活与认证** | `GET /api/health` | 公开探活，Ping PostgreSQL（异常返回 503） |
| | `GET /api/v1/auth/verify` | 验证前端 `ADMIN_TOKEN` |
| **看板统计** | `GET /api/v1/analytics/yearly?year=2026` | 年度 KPI、记账天数、收支分类汇总与占比、1–12 月趋势、可用年份 |
| | `GET /api/v1/analytics/monthly?year=2026&month=11` | 月度 KPI、结余率 `savingsRate`（无收入时为 `null`）、收支分类汇总及按日升序的 `days`。每日含 `day`、`incomeCny`、`expenseCny`、`count`，无流水日期补零 |
| **主账流水** | `GET /api/v1/transactions` | 多维筛选、分页、筛选条件汇总小计。可用 `sourceType=recurring` 筛选自动记账 |
| | `POST /api/v1/transactions` | 统一新增记账（默认普通流水；`isTrip=true` 时写入当前唯一进行中的旅行，无进行中旅行则失败） |
| | `PUT/DELETE /api/v1/transactions/{id}` | 编辑/删除普通或自动记账流水（旅行结账流水受保护） |
| | `GET /api/v1/transactions/note-suggestions?q=` | 高频备注联想 |
| **每月自动记账** | `GET /api/v1/recurring-rules` | 返回 `items`。规则包含启用状态、下次计划时间 `nextRunAt`（暂停时省略）和最近已入账月份 `lastRunMonth`（如有） |
| | `POST /api/v1/recurring-rules` | 新建规则，默认启用，成功返回 201 |
| | `PUT /api/v1/recurring-rules/{id}` | 完整更新规则，`isActive` 控制暂停或恢复 |
| | `DELETE /api/v1/recurring-rules/{id}` | 删除规则，保留历史流水与来源 |
| **旅行账本** | `GET/POST /api/v1/trips` | 旅行列表（含动态聚合指标与外币小计）与新建 |
| | `GET/PUT/DELETE /api/v1/trips/{id}` | 旅行详情（含分类分布、各账户垫付小计、金额变动检测） |
| | `GET/POST /api/v1/trips/{id}/expenses` | 旅行明细列表与新增 |
| | `PUT/DELETE /api/v1/trips/{id}/expenses/{expenseId}` | 旅行明细编辑与删除 |
| | `POST /api/v1/trips/{id}/settle` | 结账入主账或重算同步主账金额（含同行分摊） |
| | `POST /api/v1/trips/{id}/unsettle` | 撤销结账（删除主账汇总流水，恢复 `ongoing`） |
| **快捷指令** | `GET /api/v1/ingest/options` | 返回启用中的分类、账户及外币账户默认币种映射（供快捷指令动态同步选项，不暴露流水与金额） |
| | `POST /api/v1/ingest/transaction` | 统一 iOS 快捷指令记账（默认主账；`isTrip=true`/`"auto"` 归入当前唯一进行中的旅行，含高容错 + 中文通知摘要） |
| | `POST /api/v1/ingest/trip` | 快捷指令旅行模式控制（`start` / `status` / `settle`） |
| **基础配置** | `GET/POST/PUT/DELETE /api/v1/categories` | 分类管理 + `PUT /api/v1/categories/reorder` |
| | `GET/POST/PUT/DELETE /api/v1/accounts` | 账户管理 + `PUT /api/v1/accounts/reorder` |
| | `GET/PUT /api/v1/settings` | 账本名称、默认旅行结账分类（GET 同时返回动态推导的记账起始日） |
| | `GET/POST /api/v1/tokens`、`POST /api/v1/tokens/{id}/revoke`、`DELETE /api/v1/tokens/{id}` | 快捷指令只写 API Token 管理（支持吊销与直接删除） |
| | `GET /api/v1/operation-logs` | 查询操作日志（支持来源、模块、关键词、日期与分页筛选；快捷指令来源记录 Key 备注） |
| **导入导出** | `POST /api/v1/import/bundle` | 供 `scripts/import_numbers.py` 一次性幂等导入历史数据 |
| | `GET /api/v1/export/csv?year=2026` | 导出年度/筛选流水 CSV（UTF-8 BOM） |
| | `GET /api/v1/export/json` | 导出完整 JSON 数据备份 |

自动记账规则的创建和更新使用同一请求格式。分类须与收支类型匹配，分类与账户均须启用。下例每月最后一天 09:00 记入房租，实际使用时请替换分类与账户 ID。

```json
{
  "dayOfMonth": 31,
  "timeOfDay": "09:00",
  "direction": "expense",
  "categoryId": 3,
  "amountCny": "2500.00",
  "accountId": 1,
  "note": "房租",
  "isActive": true
}
```

---

## 6. 工程结构与 NAS Docker 部署规范

### 6.1 目标目录结构
```text
kakeibo/
├── backend/
│   ├── cmd/server/main.go          # 单入口：REST API + 托管 frontend/out
│   └── internal/
│       ├── api/                    # net/http 路由、Bearer 鉴权、CORS、SPA 静态资源
│       ├── app/                    # 业务 Service（含旅行结账事务、快捷指令匹配）
│       ├── config/                 # 环境变量解析（DATABASE_URL, ADMIN_TOKEN, TZ 等）
│       ├── domain/                 # 领域模型与错误定义
│       ├── store/                  # pgx/v5 PostgreSQL 存储层与版本化 SQL 迁移
│       └── version/                # 版本号（与 frontend/package.json 同步）
├── frontend/
│   ├── package.json                # bun + Svelte 5 + Vite + Tailwind 4 + bits-ui + @lucide/svelte
│   ├── src/
│   │   ├── tokens.css / base.css / app.css  # Hallmark 极简现代设计令牌（浅/深双主题）
│   │   ├── lib/                    # API client、金额/日期格式化、图表封装
│   │   ├── hooks/                  # Svelte 5 runes 状态与控制器
│   │   └── components/             # 桌面顶栏 + 移动底栏、看板/图表、流水表、旅行结账弹窗
│   └── out/                        # 静态构建输出（gitignored）
├── docs/
│   └── requirements.md             # 本文档
├── scripts/
│   ├── .env.example                # 环境变量模板
│   ├── dev-up.sh / dev-down.sh / dev-restart.sh
│   └── import_numbers.py           # 一次性 .numbers 解析清洗导入脚本
├── Dockerfile                      # 三阶段构建：bun -> golang -> alpine (non-root + tzdata)
├── docker-compose.yml              # 本地开发用 Postgres 19 (仅绑定 127.0.0.1)
└── docker-compose.prod.yml         # NAS 生产部署模板
```

### 6.2 NAS Docker 部署关键点
- **三阶段 `Dockerfile`**：`oven/bun:*-alpine` 构建 `frontend/out` → `golang:*-alpine` 静态编译 `CGO_ENABLED=0` → `alpine:3.23`（安装 `ca-certificates`、`wget`、`tzdata`，非 root `app` 用户运行）。
- **时区保障**：默认 `TZ=Asia/Shanghai`，确保按月/按年边界统计、记账天数以及快捷指令省略时间均按东八区自然日处理。
- **健康检查**：`HEALTHCHECK` 探测 `http://127.0.0.1:<PORT>/api/health`。
- **生产配置**：支持通过 `DATABASE_URL` 直连 NAS 已有 PostgreSQL 19 实例，也提供自带 `postgres:19-alpine` 的 `docker-compose.prod.yml` 示例（注意 PostgreSQL 18+ 官方镜像数据卷挂载路径为 `/var/lib/postgresql`）。

---

## 7. 实施里程碑

1. **阶段一：脚手架与基础设施**
   - 初始化 Go 模块、Svelte 5 + Tailwind 4 + `bits-ui` 前端、本地开发 `docker-compose.yml` 与 `scripts/dev-*.sh`、三阶段 `Dockerfile`、`ADMIN_TOKEN` 鉴权及 PostgreSQL 19 迁移与初始种子数据。
2. **阶段二：后端核心能力与历史数据迁移**
   - 实现分类/账户/设置 CRUD、主流水 CRUD 与多维筛选、年度/月度实时 SQL 聚合、旅行账本与同行分摊结账事务、快捷指令 `/api/v1/ingest/*` 及完整 Go 单元测试。
   - 编写并验证 `scripts/import_numbers.py`，完成历史 `.numbers` 数据清洗、无损导入与逐月/逐旅行对账校验。
3. **阶段三：Svelte 5 前端页面（桌面端 + 移动端适配）**
   - 沿用 Hallmark 极简现代设计系统（浅/深双主题、桌面顶栏 + 移动底栏），完成账本（年度、月度、旅行，含分摊试算与结账流）、交易流水、系统设置（含快捷指令 Token 与配置示例）三个主入口。
4. **阶段四：全链路验证与 NAS 上线**
   - 执行 Go 测试、前端 `lint` / `typecheck` / `test` / `build`、浏览器端到端验证及 Docker 镜像构建验证；补充 NAS Docker 部署指南与 iOS 快捷指令配置步骤。

---

## 8. 扩展模块

- **出金与成本池核算模块**：独立于日常记账收支的 USDT 购入成本池、多渠道出金批次、HKD FIFO 资金分摊、加密卡直刷结转及与外币消费流水半自动同步，完整需求见 [`docs/offramp.md`](./offramp.md)。
