# Kakeibo（家计簿）产品需求与架构规格书

> 本文档定义 `kakeibo`（家计簿）的产品边界、业务逻辑、核心功能规格、数据模型、REST API 契约与部署架构。核心记账模型承接并重构自原 Apple Numbers 5 表工作簿（年度记账本、月度记账本、交易流水、辅助数据、旅行）；工程组织与容器交付风格对齐参考仓库 [subtitle-ui](https://github.com/john5du/subtitle-ui)。

---

## 1. 产品定位与边界

| 维度 | 规格说明 |
| :--- | :--- |
| **项目名称** | `kakeibo`（家计簿） |
| **使用模式** | **个人自用单账本**（无多用户注册与多租户；保留多账户维度以区分不同支付渠道/卡种） |
| **核心能力** | 年度/月度收支分析、多币种交易流水、专项旅行账本（AA 分摊与单事务结账）、每月自动记账、iOS 快捷指令记账，以及独立的出金与成本池核算模块（[`docs/offramp.md`](./offramp.md)） |
| **旅行差额逻辑** | **同行分摊（AA 返还/抵扣）**；旅行明细记录全额，结账入主账时扣除同行分摊额 |
| **快捷记账** | **原生支持 iOS 快捷指令 HTTP 记账**，内置只写 API Token、预签名 `.shortcut` 模板与可选独立入账端口 |
| **技术栈** | **Go (`net/http` + `pgx/v5`) + Svelte 5 (Vite + Tailwind 4 + `bits-ui` + `@lucide/svelte` + Bun) + PostgreSQL 19** |
| **部署形态** | **NAS Docker**（单容器 Go 二进制托管 REST API 与静态 Svelte 5 SPA，连接 PostgreSQL 19，支持 PWA 安装与可选双端口隔离） |

### 明确不做清单（Out of Scope）
- 账户实时余额 / 资产负债表 / 信用卡账单日管理
- 分类预算与超支预警规则
- 第三方实时汇率 API 自动换算（保持手工或快捷指令录入 CNY 与原币金额，仅展示隐含汇率）
- 多用户注册、权限角色与多账本切换
- 银行/微信/支付宝账单文件自动解析导入

---

## 2. 业务数据流与设计原则

### 2.1 整体数据流

```mermaid
flowchart LR
    subgraph Input["数据入口"]
        WEB["Web / PWA 录入"]
        AUTO["每月自动记账调度器"]
        SC["iOS 快捷指令 Webhook"]
        MIG["一次性 .numbers 迁移脚本"]
    end

    subgraph Storage["PostgreSQL 19 核心表"]
        TX["transactions\n(主账本流水)"]
        TR["trips + trip_expenses\n(旅行主表 + 旅行明细)"]
        REC["recurring_rules\n(每月自动记账规则)"]
        META["categories + accounts\n+ ledger_settings"]
        SEC["api_tokens + ingest_requests\n+ operation_logs"]
    end

    subgraph Views["前端核心视图 (Svelte 5)"]
        LGR["账本\n(月度 / 年度 / 旅行)"]
        LED["流水\n(按月分组 / 多维筛选 / 记一笔)"]
        OFF["出金\n(独立成本池核算，见 offramp.md)"]
        SET["设置\n(通用 / 分类 / 账户 / 自动记账\n/ 出金设置 / 快捷指令 / 日志 / 导出)"]
    end

    WEB --> TX
    WEB --> TR
    WEB --> REC
    AUTO -->|"按账本时区与自然月防重"| TX
    SC -->|"Bearer Token + 容错清洗 (isTrip=false)"| TX
    SC -->|"isTrip=true / auto 归入唯一激活旅行"| TR
    MIG -->|"清洗空行/零宽字符/异常日期并建关联"| Storage

    TR -->|"结账事务: 净额 = 总花费 - 同行分摊\n写入主账 (source_type=trip_settlement)"| TX
    Storage -->|"SQL 实时聚合 (取代原辅助数据表)"| Views
```

### 2.2 核心设计原则（针对原 Numbers 表格痛点的重构）
1. **严格自然月/年时区边界**：全部交易时间以 PostgreSQL `TIMESTAMPTZ` 存储，聚合严格采用配置时区（默认 `Asia/Shanghai`）下的左闭右开区间 `[月初 00:00, 次月初 00:00)`，彻底避免原表格跨年串账与 12 月边界漏算问题，天然支持任意历史年份切换。
2. **动态分类驱动聚合**：取消手工维护的中间辅助汇总表；所有看板、明细表、占比图与筛选器均由 `categories` 实时 SQL 聚合驱动。
3. **旅行结账强一致**：以 `trip_id` 外键 + 部分唯一索引 + 单个数据库事务保障旅行结账与撤销的原子性，并显式记录同行分摊金额、分摊说明与主账关联流水，取代原表格基于备注文本的脆弱匹配。
4. **入口数据清洗与精度约束**：所有金额统一使用精确十进制 `NUMERIC`（CNY 为 `NUMERIC(12, 2)`，外币原币为 `NUMERIC(12, 4)`），禁止浮点存储；快捷指令与迁移入口自动清洗空行、零宽字符（`\u200b` / `\ufeff`）、文本格式数字及异常日期字符串。

---

## 3. 核心功能规格

桌面顶栏为「账本 / 流水 / 出金 / 设置」四个主入口，移动底栏保留「账本 / 流水 / 出金」三个主入口，其中「账本」内切换月度、年度和旅行视图（默认进入月度，月度与年度共用所选年份，旅行视图独立展示全部行程）。旧书签与 PWA 快捷入口保持使用 `view=yearly`、`view=monthly`、`view=trips` 及快速记账入口 `/?action=quick-add`。桌面端顶栏内置主题切换与退出登录。应用支持浅色 / 深色 / 跟随系统三态主题与 PWA 独立应用安装及离线应用壳缓存。

手机顶栏与页面背景同色，无下分隔线。左侧菜单键打开设置抽屉，旅行明细页左侧为返回键。中间显示当前年月或页面名称，账本和流水可点按日期切换时间。右侧「＋」打开记账表单。底部三个主入口使用悬浮胶囊导航，避开系统安全区。弹窗统一用右上角「×」关闭，底部只保留提交或确认操作。

### 3.1 年度记账本
- **顶部概览区**
  - 账本名称（默认 `我的账本`，可配置）、**年份切换器**（默认当年，自动列出有流水的全部年份）、**记账起始日与已记账天数**（自动取主账流水与旅行明细中最早一笔的本地日期，`当前日期 - 记账起始日`；无记录时展示 `—` 与 `0 天`），以及本年流水总笔数。
  - 年度核心 KPI 三联卡：**本年收入**、**本年支出**、**年度结余**（附结余率；负结余视觉高亮）。
- **支出分类 / 支出账户汇总与图表**
  - 默认按 `categories.sort_order`（或账户 `sort_order`，均支持按金额降序切换）动态展示所有启用支出分类/账户的笔数、占比与年度总额；卡片内支持在**分类**与**账户**维度之间切换（无账户的旅行结账流水归入「旅行结账」桶），点击任意分类或账户跳转「流水」并自动带入对应年份与筛选条件（旅行结账按 `sourceType=trip_settlement` 筛选）。
  - **支出分析图**：分类与账户维度均支持在**矩形树图（默认，Squarified 面积占比图：按金额降序排布、方块面积与支出成正比）**、**玫瑰图（南丁格尔极坐标面积图：按金额降序顺时针排布、扇形面积与支出成正比）**与**柱状图（帕累托柱状图：按金额降序色柱 + 累计占比折线 + 80% 参考线）**之间切换（与月度视图共用偏好），并与汇总表双向高亮联动（桌面端左图右表并排展示），完整适配浅/深色主题。
- **月度账单汇总（1–12 月表 + 趋势联动图）**
  - 1–12 月明细表：`月份`、`收入`、`支出`、`结余`。
  - 月度收支趋势折线图与月度结余柱状图联动，负结余显示在零线下方，同时统计超支月份数；点击某月直接跳转到对应「月度记账本」。

### 3.2 月度记账本
- **月份切换栏**：支持 `上月 / 下月` 快速翻页及 `YYYY 年 MM 月` 选择器，并展示本月记账天数与流水笔数。
- **月度核心 KPI**：当月 `收入`、`支出`、`结余`（标注“结余 = 收入 - 支出，负数表示超支”）。
- **月内分析**：有收入时展示结余率。累计收支折线图与收支日历按日联动，日历可切换支出或收入，颜色越深表示当日金额越高（深色主题下越亮）；点击日期可下钻查看该自然日全部流水。
- **当月支出分类 / 账户汇总**：支持在**分类**与**账户**维度间切换，均支持**矩形树图（默认）**、**玫瑰图（南丁格尔极坐标面积图）**与**柱状图（帕累托柱状图）**并与明细表双向联动（桌面端左图右表并排展示）；点击任意分类或账户可下钻查看当月对应流水。

### 3.3 交易流水（主账本明细）
- **流水展示**
  - 默认按交易时间倒序、**按月份自动分组**（分组头仅展示月份和该月在当前页的流水笔数）。
  - 单条展示：日期时间（`MM-DD HH:mm`）、分类（Emoji + 名称）、备注、账户标签、CNY 金额（收支配色，含手续费时附带 `实际交易价 + 手续费` 明细）和外币原币金额及币种（如 `USD` / `HKD`）。移动端的手续费明细和原币金额与 CNY 金额右对齐。隐含汇率可在新增或编辑流水时查看。
  - 自动记账与旅行结账流水带来源徽标；点击「旅行结账」徽标可直达对应旅行详情页。
- **多维筛选与搜索**
  - 支持时间范围（年 / 月 / 自定义起止日期）、收支类型、流水来源（普通 / 自动记账 / 旅行结账）、分类、账户、币种（全部 / 仅外币 / 指定币种）、备注关键词搜索，并与 URL 查询参数同步。
  - 手机端在「全部 / 支出 / 收入」下方并排显示备注搜索和筛选按钮。筛选弹窗提供分类、账户、币种、来源和时间选择，点击「查看流水」应用更改，关闭时放弃未应用的更改。重置和 CSV 导出也在此处操作。
  - 筛选区实时展示当前查询条件下的总收入、总支出、净额与笔数。
- **记一笔 / 编辑 / 删除**
  - 字段：`交易时间`（自定义日期与 24 小时制时间选择，精确到分钟，默认当前时间）、`收支类型`（支出/收入）、`记入旅行`（默认关闭，开启后锁定支出并自动记入当前唯一激活中的旅行，无激活旅行则记账失败）、`类别`（按收支联动）、`CNY 金额`（正数，最多 2 位小数；启用手续费规则的账户支出时输入实付总额自动反推实际交易价与手续费，并支持手动开关/微调）、`账户`、`备注`（支持历史高频备注联想，如 `🅿️`、`⛽️`、`话费`、`电费` 等）、`对手金额`与`对手币种`（当选外币偏好账户时快捷展开预设币种，选填）。
  - 「旅行结账」生成的流水受保护，禁止直接在流水页删除或修改金额，提示前往对应旅行页执行「同步更新主账金额」或「撤销结账」。

### 3.4 专项旅行账本（含同行分摊与结账流）
核心设计原则：**旅行期间的细项消费完全隔离在旅行子账本中，不污染主账本日常餐饮/交通统计；旅行结束后将扣除同行分摊后的个人净花费以单条汇总流水归入主账本。**

- **行程花费对比**：全部行程花费包含进行中的明细；同行分摊与已入主账金额仅统计已结账行程（待同步时按实际入账金额统计）。支持按总花费或已入账金额排序比较，点击行程进入详情。
- **旅行列表**
  - 状态约束与排序：**同时仅允许一个 `进行中`（`ongoing`）的旅行**（新建旅行或撤销结账前需先结账当前进行中的旅行）；`进行中` 置顶，其次按最近消费日期倒序。
  - 展示指标：旅行名称、状态（`进行中` / `已结束`）、首笔消费时间、最近消费时间、消费笔数、**CNY 总花费**、**各外币消费合计**（动态汇总 `USD`、`HKD` 等）、**同行分摊返还**、**实际入主账净额**。
  - 支持新建旅行、修改旅行名/备注、删除旅行（已结账需先撤销结账或二次确认强制删除）。
- **旅行详情与明细**
  - 顶部看板：总花费（CNY + 各外币合计）、同行分摊、预计/实际净花费；内置**分类花费分布**与**各账户垫付小计**（便于旅行结束后快速核对不同账户垫付总额）。
  - 每日花费图按账本时区汇总有消费的日期，点选某日筛选明细，再次点击或清除筛选后恢复全部明细。
  - 明细管理：增删改查旅行内消费明细（复用主账本支出分类与账户，支持多币种原币金额）。
- **一键结账入主账（含同行分摊）**
  - 结账弹窗展示实时 `明细 CNY 总花费`，支持录入：
    - `同行分摊返还金额（CNY）`（默认 `0`）与 `分摊说明`（选填，例如“2 人同行 AA 返还”）；
    - 内置轻量「按人数均摊试算工具」：输入总人数 `N` 与己方承担份数 `M`，自动试算 `应分摊返还 = 总花费 × (N - M) / N` 并一键填入（填入后仍可手动微调）；
    - 实时计算 `实际入主账金额 = 明细 CNY 总花费 - 同行分摊返还`（须 ≥ 0）；
    - 主账入账参数：`入账时间`（默认最近一笔消费时间）、`入账类别`（默认系统配置的 `⛰️风景`）、`入账备注`（默认旅行名称）。
  - 确认结账后，后端在**单个 PostgreSQL 事务**中原子完成：
    1. 向 `transactions` 写入一条 `direction='expense'`、`source_type='trip_settlement'`、`trip_id=<trip.id>` 的汇总流水；
    2. 更新 `trips` 状态为 `settled`，记录 `split_reimbursement_cny`、`split_note`、`settlement_amount_cny`、`settlement_transaction_id`、`settled_at`。
  - **结账后变更与撤销**
    - 若已结账旅行被补录/修改了明细，详情页自动检测到 `总花费 - 同行分摊 ≠ 已入主账金额` 并给出提示，支持一键「同步更新主账金额」；
    - 支持「撤销结账」（单事务删除主账关联汇总流水，旅行恢复为 `ongoing`）。

### 3.5 每月自动记账
- 在「设置 → 自动记账」分别为每笔固定收入或支出创建规则。每条规则包含每月记账日（1–31）、时间（24 小时制，精确到分钟）、收支类型、分类、人民币金额、账户，以及可选的备注和外币金额与币种。规则只写入主账本。
- 服务启动时及每分钟按账本时区检查规则，无需打开网页。若当月没有指定日期，改在该月最后一天入账（选择 31 日即可实现每月月末记账）。
- 新建、修改或恢复规则从当前分钟起生效。设为当前分钟会立即触发检查；若本月时间已过或本月已入账，则下月开始。每条规则每个自然月最多生成一笔，多条规则可同时入账。
- 服务停机错过的月份按原计划时间逐月补记；手动暂停期间不补记。停用分类或账户会同时暂停关联规则，重新启用分类或账户后需手动恢复规则。
- 列表显示下次记账时间与最近入账月份。编辑或删除规则保留已生成的流水；单独修改或删除一笔流水不会改动规则或触发当月重记。流水可按「自动记账」来源筛选或导出，操作日志可按该来源核对执行情况。

### 3.6 iOS 快捷指令记账
专门针对 iOS 快捷指令（Apple Shortcuts）「获取 URL 内容」场景设计，高容错、免维护，完整导入与配置说明见 [`docs/ios-shortcuts.md`](./ios-shortcuts.md)：

- **鉴权与端口隔离**：请求头使用 `Authorization: Bearer <TOKEN>`。主端口（`:9310`）接受只写 `API Token` 或 `ADMIN_TOKEN`；若启用了独立公网入账端口 `INGEST_ADDR`（默认 `:9311`），则仅暴露 `/api/v1/ingest/*` 三个接口且**只接受未吊销的 `API Token`**（拒绝 `ADMIN_TOKEN`，其他路径返回 404）。
- **预签名模板与动态选项**：前端「设置 → 快捷指令」内置两套预签名 `.shortcut` 下载（自动记账、旅行模式控制）；快捷指令可通过 `GET /api/v1/ingest/options` 动态拉取当前启用中的分类、账户及外币账户默认币种，无需暴露历史流水与金额。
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
    "isTrip": "auto",
    "idempotencyKey": "optional-uuid"
  }
  ```
- **容错与智能化规则**
  1. **脏字符清洗**：自动剥离所有字符串中的零宽字符（`\u200b` / `\ufeff`）及首尾空格，空串转为 `null`。
  2. **宽松类型解析**：`amount`、`foreignAmount` 同时接受数字和数字字符串（如 `"2.84"`）；`isTrip` 默认为 `false`，兼容布尔值、`0/1`、`"是"/"否"/"旅行"/"普通"` 及 `"auto"`（`"自动"`）；`occurredAt` 留空则取服务端当前时间（账本时区），兼容 ISO 8601、`YYYY-MM-DD HH:mm:ss`、`YYYY/M/D H:mm:ss` 及日期与时间缺空格的格式。
  3. **智能名称解析**：`direction` 支持 `"支出"/"expense"`、`"收入"/"income"`（默认 `"支出"`）；`category` 优先精确匹配名称（含 Emoji），失败后按去除 Emoji 与空白后的名称模糊匹配（如 `"餐饮"` 匹配 `"🍽️餐饮"`）；`account` 按账户名匹配。
  4. **旅行归属模式**：`isTrip=true` 时强制归入当前唯一进行中（`ongoing`）的旅行（仅支持支出，无进行中旅行则返回 400）；`isTrip="auto"` 时若为支出且存在进行中的旅行则自动归入该旅行，否则写入主账本（收入始终写入主账本）；`isTrip=false` 时固定写入主账本。
  5. **幂等防重**：同一个调用方在主账和旅行共用 `idempotencyKey`。相同键与规范化请求返回原记录（`200 OK`）；同键不同内容、原记录已删除或旧键无法确认归属时返回 `409 Conflict`。各只写 Token 与管理员分别独立命名空间。
  6. **快捷通知文案**：成功响应附带 `summary` 字段（如 `"已记账：🍽️餐饮 ¥45.50（外币卡 / 6.88 USD）｜本月支出 ¥8,944.89"` 或 `"已记入旅行「京都秋日行」：..."`），供快捷指令直接弹出通知。
- **旅行模式控制** `POST /api/v1/ingest/trip`：支持通过快捷指令一键开始新旅行（`start`）、查询当前旅行状态（`status`）或结账当前旅行入主账（`settle`）。

### 3.7 系统设置、操作日志、迁移与导出
手机端点按左上角菜单键或从屏幕左缘向右滑动，打开设置抽屉。顶部账本名称可返回月度首页，中间直接选择设置分组，底部固定「切换主题」和「退出登录」（仅登录后显示）。点按右侧页面、向左滑动或按关闭键可收起抽屉。选中分组后，手机顶栏显示分组名称。桌面端保留原有分组导航。

设置包含 8 个分组：

- **通用设置**：账本名称、旅行默认结账入主账分类（默认 `⛰️风景`）、记账起始日（只读，由主账与旅行明细中最早一笔自动推导）、外观主题（跟随系统 / 浅色 / 深色）、PWA 安装与更新检测状态，以及版本号、数据库类型、时区与登录控制。
- **分类管理**：维护支出与收入分类的增、改、排序、停用/启用与删除（已被引用的分类提示改用逻辑停用；停用分类自动暂停关联的自动记账规则）。
  - 预置默认支出分类（9 类）：`🍽️餐饮`、`🛍️购物`、`🏠住宿`、`🎮娱乐`、`🚌交通`、`⛰️风景`、`🏥医疗`、`👔服饰`、`📦其他支出`。
  - 预置默认收入分类（5 类）：`💵工资`、`💻兼职副业`、`📊投资理财`、`🧧红包`、`📩其他收入`。
- **账户管理**：维护账户名称、默认外币偏好（如 `CNY` / `USD` / `HKD`）、可选交易手续费配置（开关、手续费比例与 CNY 起收阈值，支出超过阈值时自动按实付总额反推实际交易价与手续费）、排序、停用/启用与删除（停用账户自动暂停关联的自动记账规则）。默认预置 `微信`、`支付宝`、`银行卡`。
- **自动记账**：管理每月自动记账规则（详见 3.5）。
- **出金设置**：维护出金模块的每月汇损额度参数、消费渠道与 Kakeibo 记账账户绑定以及按生效日期分段的返现率规则历史（详见 [`docs/offramp.md`](./offramp.md)）。
- **快捷指令**：管理只写 `API Token`（创建时明文展示一次、支持一键复制、查看最近使用时间、吊销或直接删除），提供预签名 `.shortcut` 模板下载与 `curl` 测试命令。
- **操作日志**：自动记录网页端、自动记账、快捷指令及批量导入的账本变更与 Token 生命周期操作；快捷指令来源记录对应 Token 的名称与前缀快照（即使 Token 后续被删除仍保留历史快照），支持按来源、模块、日期与关键词筛选和分页查阅。
- **数据导出**：支持按年份或全部导出交易流水 CSV（UTF-8 BOM）以及导出完整 JSON 数据备份。
- **历史数据迁移 CLI**：`scripts/import_numbers.py`（通过 `uv run --with numbers-parser` 运行）从命令行读取本地 `.numbers` 路径，完成脏数据清洗、旅行汇总与同行分摊识别，调用 `POST /api/v1/import/bundle` 幂等导入并输出逐月与逐旅行核对报告。

### 3.8 出金与成本池核算（扩展模块）
独立于日常收支核算的资金调拨与持仓成本域，挂载在顶栏「出金」入口，不写入主账本 `transactions` 表；支持绑定 Kakeibo 账户后按自然月或自定义日期范围聚合主账本与旅行明细的外币消费进行半自动同步核对。完整会计规则、数据表与 API 契约见 [`docs/offramp.md`](./offramp.md)（历史表格迁移脚本为 `scripts/import_withdrawal.py`）。

---

## 4. 数据库 Schema 设计（PostgreSQL 19）

原生 SQL 迁移内置于 `backend/internal/store/migrations.go`，服务启动时通过 PostgreSQL advisory lock 自动按版本幂等执行（v1–v7 为核心账本表，v8–v9 为出金模块独立表，详见 [`docs/offramp.md`](./offramp.md)）。

```mermaid
erDiagram
    LEDGER_SETTINGS {
        int id PK "固定单行 id=1"
        text book_name
        date tracking_start_date "回退字段，运行时按最早流水动态推导"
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
        boolean fee_enabled "是否启用交易手续费"
        numeric fee_rate "手续费比例 NUMERIC(8,6)"
        numeric fee_threshold_cny "起收阈值 NUMERIC(12,2)"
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
        smallint day_of_month "1..31"
        text time_of_day "HH:mm"
        text direction "expense | income"
        bigint category_id FK
        numeric amount_cny "NUMERIC(12,2)"
        numeric fee_cny "含手续费明细 NUMERIC(12,2)"
        bigint account_id FK
        text note
        numeric foreign_amount "NUMERIC(12,4)"
        text foreign_currency
        date next_month "下次执行月份首日，暂停时为空"
        date last_month "最近已入账月份首日"
    }

    TRANSACTIONS {
        bigint id PK
        timestamptz occurred_at
        text direction "expense | income"
        bigint category_id FK
        numeric amount_cny "含手续费实付总额 NUMERIC(12,2)"
        numeric fee_cny "手续费 NUMERIC(12,2)"
        bigint account_id FK "旅行结账可空"
        text source_type "normal | recurring | trip_settlement"
        bigint recurring_rule_id FK "删除规则后置空"
        date recurring_month "自动记账原计划月份首日"
        bigint trip_id FK "可空，部分唯一索引"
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
        numeric amount_cny "含手续费实付总额 NUMERIC(12,2)"
        numeric fee_cny "手续费 NUMERIC(12,2)"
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

    OPERATION_LOGS {
        bigint id PK
        timestamptz occurred_at
        text source "web | shortcut | import | recurring"
        text action
        text resource_type
        bigint resource_id
        bigint api_token_id "快捷指令 Token ID 快照"
        text api_token_name
        text api_token_prefix
        text summary
        jsonb detail
        text remote_addr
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

### 核心索引与约束
- `idx_transactions_occurred_at` ON `transactions (occurred_at DESC, id DESC)`
- `idx_transactions_dir_cat_time` ON `transactions (direction, category_id, occurred_at)`
- `uq_trips_single_ongoing` UNIQUE ON `trips ((1)) WHERE status = 'ongoing'`（保证同时最多只有一个激活中的旅行）
- `uq_transactions_trip_id` UNIQUE ON `transactions (trip_id) WHERE trip_id IS NOT NULL`（防止同一次旅行重复结账入主账）
- `uq_transactions_recurring_month` UNIQUE ON `transactions (recurring_rule_id, recurring_month) WHERE recurring_rule_id IS NOT NULL`（同一事务内更新排期月份并写入流水，写入失败时一起回滚并在下一轮重试）
- `uq_transactions_idempotency_key` / `uq_trip_expenses_idempotency_key`（部分唯一索引，保留给历史记录、直接写入与批量导入）
- `idx_trip_expenses_trip_time` ON `trip_expenses (trip_id, occurred_at ASC, id ASC)` 与 `idx_trip_expenses_occurred_at` ON `trip_expenses (occurred_at ASC)`
- `ingest_requests` 主键 `(caller_id, idempotency_key)`：快捷记账在同一事务内写入幂等凭证与账目，防重且区分调用方
- `operation_logs` 索引：`idx_operation_logs_occurred_at`、`idx_operation_logs_source_time`、`idx_operation_logs_action_time`、`idx_operation_logs_resource`

---

## 5. RESTful API 契约

除 `GET /api/health` 与静态前端资源外，主服务端口全部接口均需 `Authorization: Bearer <token>`：
- **管理接口**：要求 `ADMIN_TOKEN`；
- **快捷指令接口（`/api/v1/ingest/*`）**：主端口接受 `ADMIN_TOKEN` 或未吊销的 `api_tokens`；独立入账端口（`INGEST_ADDR`）仅开放此分组且**仅接受未吊销的 `api_tokens`**。

| 分组 | 方法与路径 | 说明 |
| :--- | :--- | :--- |
| **探活与认证** | `GET /api/health` | 公开探活，Ping PostgreSQL（异常返回 503） |
| | `GET /api/v1/auth/verify` | 验证前端 `ADMIN_TOKEN`，返回版本、时区与数据库类型 |
| **看板统计** | `GET /api/v1/analytics/yearly?year=2026` | 年度 KPI、记账起始日与天数、收支分类与支出账户汇总（含 `expenseAccounts`，无账户旅行结账归入「旅行结账」）与占比、1–12 月趋势、可用年份 |
| | `GET /api/v1/analytics/monthly?year=2026&month=11` | 月度 KPI、结余率 `savingsRate`（无收入时为 `null`）、收支分类与支出账户汇总（含 `expenseAccounts`）及按日升序的 `days`（每日含 `day`、`incomeCny`、`expenseCny`、`count`，无流水日期补零） |
| **主账流水** | `GET /api/v1/transactions` | 多维筛选、分页、筛选条件汇总小计（可用 `sourceType` 筛选 `normal` / `recurring` / `trip_settlement`） |
| | `POST /api/v1/transactions` | 统一新增记账（默认普通流水；`isTrip=true` 时写入当前唯一进行中的旅行，无进行中旅行则失败） |
| | `PUT/DELETE /api/v1/transactions/{id}` | 编辑/删除普通或自动记账流水（旅行结账流水受保护） |
| | `GET /api/v1/transactions/note-suggestions?q=` | 高频备注联想 |
| **每月自动记账** | `GET /api/v1/recurring-rules` | 返回 `items`（含启用状态、下次计划时间 `nextRunAt` 及最近已入账月份 `lastRunMonth`） |
| | `POST /api/v1/recurring-rules` | 新建规则，默认启用，成功返回 201 |
| | `PUT /api/v1/recurring-rules/{id}` | 完整更新规则，`isActive` 控制暂停或恢复 |
| | `DELETE /api/v1/recurring-rules/{id}` | 删除规则，保留历史流水与来源 |
| **旅行账本** | `GET/POST /api/v1/trips` | 旅行列表（含动态聚合指标与外币小计）与新建 |
| | `GET/PUT/DELETE /api/v1/trips/{id}` | 旅行详情（含分类分布、各账户垫付小计、金额变动检测）、编辑与删除（`force=true` 可强制删除） |
| | `GET/POST /api/v1/trips/{id}/expenses` | 旅行明细列表与新增 |
| | `PUT/DELETE /api/v1/trips/{id}/expenses/{expenseId}` | 旅行明细编辑与删除 |
| | `POST /api/v1/trips/{id}/settle` | 结账入主账或重算同步主账金额（含同行分摊） |
| | `POST /api/v1/trips/{id}/unsettle` | 撤销结账（删除主账汇总流水，恢复 `ongoing`） |
| **快捷指令** | `GET /api/v1/ingest/options` | 返回启用中的分类、账户及外币账户默认币种映射（供快捷指令动态同步选项，不暴露流水与金额） |
| | `POST /api/v1/ingest/transaction` | 统一 iOS 快捷指令记账（支持 `isTrip`: `false` / `true` / `"auto"`，含高容错清洗与中文通知摘要） |
| | `POST /api/v1/ingest/trip` | 快捷指令旅行模式控制（`start` / `status` / `settle`） |
| **基础配置** | `GET/POST/PUT/DELETE /api/v1/categories` | 分类管理 + `PUT /api/v1/categories/reorder` |
| | `GET/POST/PUT/DELETE /api/v1/accounts` | 账户管理 + `PUT /api/v1/accounts/reorder` |
| | `GET/PUT /api/v1/settings` | 账本名称、默认旅行结账分类（GET 同时返回动态推导的记账起始日和主账可选年份 `availableYears`，含当年，按降序排列） |
| | `GET/POST /api/v1/tokens`、`POST /api/v1/tokens/{id}/revoke`、`DELETE /api/v1/tokens/{id}` | 快捷指令只写 API Token 管理（支持吊销与直接删除） |
| | `GET /api/v1/operation-logs` | 查询操作日志（支持来源、模块、关键词、日期与分页筛选） |
| **导入导出** | `POST /api/v1/import/bundle` | 供 `scripts/import_numbers.py` 一次性幂等导入历史数据 |
| | `GET /api/v1/export/csv` | 按与流水查询一致的筛选条件导出 CSV（UTF-8 BOM，如 `?year=2026`） |
| | `GET /api/v1/export/json` | 导出完整 JSON 数据备份 |
| **出金核算** | `/api/v1/offramp/*` | 成本池、出金批次、HKD/USDT 去向、返现核对、流水同步与导入接口，详见 [`docs/offramp.md`](./offramp.md) |

自动记账规则的创建和更新使用同一请求格式。分类须与收支类型匹配，分类与账户均须启用。下例每月最后一天 09:00 记入房租，实际使用时请替换分类与账户 ID：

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

## 6. 工程结构与部署架构

### 6.1 目录结构
```text
kakeibo/
├── backend/
│   ├── cmd/server/main.go          # 单入口：主服务（REST API + 托管 frontend/out）与可选独立入账端口
│   └── internal/
│       ├── api/                    # net/http 路由、Bearer/Token 鉴权、CORS、日志、SPA 静态资源
│       ├── app/                    # 业务 Service（含旅行结账事务、自动记账调度、快捷指令与出金服务）
│       ├── config/                 # 环境变量解析与安全校验（DATABASE_URL, ADMIN_TOKEN, INGEST_ADDR, TZ 等）
│       ├── domain/                 # 领域模型、精确金额解析、时间解析、出金重算引擎与错误定义
│       ├── store/                  # pgx/v5 PostgreSQL 存储层与版本化 SQL 迁移
│       └── version/                # 版本号（与 frontend/package.json 同步）
├── frontend/
│   ├── package.json                # Bun + Svelte 5 + Vite + Tailwind 4 + bits-ui + @lucide/svelte
│   ├── public/                     # PWA 图标/manifest 与预签名 shortcuts/*.shortcut 模板
│   ├── src/
│   │   ├── tokens.css / base.css / app.css  # Almanac 设计系统令牌（浅/深双主题，见 DESIGN.md）
│   │   ├── lib/                    # API client、金额/日期格式化、PWA/主题状态、视图缓存、出金同步逻辑
│   │   └── components/             # 鉴权页、应用壳与导航、图表、记账/旅行/出金弹窗与各主视图、基础 UI 组件
│   └── out/                        # 静态构建输出（gitignored）
├── docs/
│   ├── requirements.md             # 本文档：核心产品需求与架构规格书
│   ├── offramp.md                  # 出金与成本池核算模块需求与 API 契约
│   ├── ios-shortcuts.md            # iOS 快捷指令一键导入、接口规格与排错
│   └── deployment.md               # NAS Docker 部署、公网隔离、迁移、备份升级与发版指南
├── scripts/
│   ├── .env.example                # 环境变量模板
│   ├── dev-up.sh / dev-down.sh / dev-restart.sh
│   ├── build_shortcuts.py          # 生成并签名预置 .shortcut 文件
│   ├── import_numbers.py           # 一次性 Apple Numbers 历史账本解析清洗导入脚本
│   └── import_withdrawal.py        # 一次性出金台账 Excel 导入与对账脚本
├── DESIGN.md                       # Almanac 视觉设计系统规范
├── Dockerfile                      # 三阶段构建：bun -> golang -> alpine (non-root + tzdata)
├── docker-compose.yml              # 本地开发用 PostgreSQL 19（仅绑定 127.0.0.1）
└── docker-compose.prod.yml         # NAS 生产部署模板（支持直连已有 PG19 或 --profile with-db）
```

### 6.2 容器化与部署架构
- **三阶段 `Dockerfile`**：`oven/bun:*-alpine` 构建 `frontend/out` → `golang:*-alpine` 静态编译 `CGO_ENABLED=0` → `alpine:3.23`（安装 `ca-certificates`、`wget`、`tzdata`，非 root `app` 用户运行）。
- **双端口安全隔离**：默认暴露 `:9310`（主 UI 与管理 API，建议仅限内网或 VPN）与 `:9311`（可选 `INGEST_ADDR`，仅开放快捷指令 `/api/v1/ingest/*` 且只认只写 API Token，适合公网反向代理）。
- **时区与健康检查**：默认 `TZ=Asia/Shanghai`，保障自然月/年统计边界、每月自动记账、记账天数与快捷指令缺省时间一致；`HEALTHCHECK` 探测 `http://127.0.0.1:9310/api/health`。
- **数据库部署**：支持通过 `DATABASE_URL` 直连 NAS 已有 PostgreSQL 19 实例，也支持 `docker-compose.prod.yml` 的 `--profile with-db` 拉起内置 `postgres:19-alpine`（数据卷挂载路径为 `/var/lib/postgresql`）。具体部署、迁移与发版流程详见 [`docs/deployment.md`](./deployment.md)。

---

## 7. 关联文档

| 文档 | 说明 |
| :--- | :--- |
| [`docs/offramp.md`](./offramp.md) | 出金与成本池核算模块需求、会计规则与 REST API 契约 |
| [`docs/ios-shortcuts.md`](./ios-shortcuts.md) | iOS 快捷指令一键导入、接口调用规格与排错 |
| [`docs/deployment.md`](./deployment.md) | NAS Docker 部署、公网入账隔离、历史数据迁移、备份升级与 CI/CD 发版 |
| [`DESIGN.md`](../DESIGN.md) | Almanac 视觉设计系统、字体与色彩令牌规范 |
| [`AGENTS.md`](../AGENTS.md) | 工程技术栈约束、隐私守则与发布约定 |
