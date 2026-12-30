# 出金与成本池核算模块需求设计

本模块集成于 `kakeibo`（家计簿）顶栏「出金」入口，用于统一管理 **USDT/USDC 购入持仓成本、多渠道出金批次（Kraken/Wise 等）、HKD 资金池 FIFO 核销、加密卡（ether.fi）直刷结转、汇损额度跟踪以及与主账本/旅行账本外币消费流水的半自动同步核对**。

## 1. 核心定位与账务边界

- **与日常记账隔离**：买入 USDT、出金换汇、资金池流转与汇损差额属于资金调拨与持仓成本核算域，**不写入 `transactions` 表**，不影响主账本「年度 / 月度 / 流水」收支统计。
- **与消费流水单向联动**：外币刷卡消费（如 HSBC / ZA / BOCHK / ether.fi）保留独立去向记录，支持绑定 Kakeibo `accounts` 后按自然月或自定义日期范围一键从 **`transactions`（非旅行结账支出）+ `trip_expenses`（旅行明细支出）** 聚合消费 CNY、外币原额与笔数，填入表单并允许手工微调（应对退款、跨月入账差或历史未录入月份）。若原流水记录了支付手续费（`fee_cny`），出金流水同步自动按**实际交易价（`amount_cny - fee_cny`）**汇总消费 CNY，使支付手续费归入走 U 出金的摩擦/汇损核算；同时将聚合的 `fee_cny` 持久化至去向记录（可手工微调），用于在「资金去向」中按行对照展示**不含手续费的含费实付总额、有效汇率与成本差**（支持一键开关切换），并在「总览看板」统计累计支付手续费及不含手续费成本差（不影响主口径与成本守恒）。
- **精确算术与确定性重算**：数据库全量采用 `NUMERIC` 精确十进制类型；后端重算引擎采用 Go `math/big.Rat` 精确有理数核算，消除浮点漂移，确保全局成本守恒恒等式差额严格为 `0.00`。
- **隐私守则**：严禁将任何个人真实表格（`*.xlsx` / `*.csv`）或导出数据提交至 Git；历史数据迁移脚本仅通过命令行参数读取外部路径。

---

## 2. 核算模型与会计规则

### 2.1 USDT 统一原池（成本池 `offramp_cost_periods`）
- 按自然月建期次 `COST-YYYYMM`，按时间递增排列；无买入但发生直刷消费的月份允许录入 `投入CNY=0, 入池USDT=0` 的空月。
- **当期自动均价**（移动加权平均，在扣减当期转出前计算）：
  - `availUSDT = 上月末结余USDT + 本月入池USDT`
  - `availCost = 上月末结余成本 + 本月投入CNY`
  - `periodAutoAvg = availCost / availUSDT`（当 `availUSDT > 0`）
- **两类转出定价基准**：
  1. **出金批次转出**：按出金批次指定的 `cost_period_code` 取该期 `periodAutoAvg`；若该期设置了 `manual_out_cost`（手动转出成本），仅覆盖当期出金批次（清空库存时禁止留下残余成本）。
  2. **直刷消费转出**：按消费月份的**上一自然月期末持仓均价**在消费当月扣减库存与成本；不受手动转出成本影响；要求上一自然月成本期次存在且正常。
- **池内划转口径**：向 `ether.fi` 充值 USDT/USDC 属于池内划转，不记为出金批次，仍在统一原池内（1 USDC 等价 1 USDT），直到在「USDT 去向」实际消费时扣减。

### 2.2 出金批次（`offramp_batches`）
- **路线类型**：
  - `to_hkd`（先到HKD）：记录 Kraken 成交/交易费/提现费、Wise 入金/出金到账/手续费；净到账 `hkdArrival = wise_arrival_amount - wise_fee` 入 HKD 池，单位成本 `poolUnitCost = batchTotalCostCNY / hkdArrival`。
  - `direct_cny`（直出CNY）：`directCnyArrival = wise_arrival_amount - wise_fee`，到账即闭环。
  - `direct_card_cny`（直刷CNY）：历史兼容枚举（新口径仅允许作废留档，非作废状态提示改填 USDT 去向）。
- **记录状态**：`in_transit`（在途，已扣 USDT 原池但未入 HKD 池）、`hkd_only`（只到HKD）、`completed`（已完成）、`void`（作废，从池子与盈亏剔除）。
- **实际入池日**：可选 `effective_pool_date`（默认同 `withdrawal_date`），决定 HKD 池 FIFO 排序键 `(effective_pool_date ASC, batch_code ASC)`。
- **闭环汇率**：`actualCombinedRate = realizedCNY / start_usdt` 仅在批次完全 `已闭环` 时计算。

### 2.3 HKD 去向与 FIFO 资金分摊（`offramp_hkd_usages` + `offramp_hkd_pinned_splits`）
- **去向类型**：`card_spend`（刷卡消费，同月同渠道防重复）、`fx_to_cny`（换成CNY，返现为 0）、`planned_fx`（计划换汇，不扣池不计盈亏）。
- **结算日规则**：输入 `YYYY-MM` 时结算日取该月最后一天；输入 `YYYY-MM-DD` 时取该自然日。
- **返现与净用量**：
  - `cashbackHKD = TRUNC(used_hkd × cashbackRate, 2)`（向下截断至 2 位小数）
  - `netUsedHKD = ROUND(used_hkd - cashbackHKD, 2)`
  - 支持每条记录可选 `locked_cashback_rate` 锁定历史返现率，修改后续返现参数不影响历史。
- **分配模式**：
  - `pinned`（原批次）：锚定到指定批次（支持单批次 `pinned_batch_code` 或多批次显式拆分表 `offramp_hkd_pinned_splits`，完整兼容历史跨批特例）。所有 `pinned` 金额优先从对应批次入池量中预留扣除。
  - `auto`（自动 FIFO）：各 HKD 批次扣除 `pinned` 预留后剩余进入 FIFO 队列，按 `(effective_pool_date ASC, batch_code ASC)` 分配；仅消费 `effective_pool_date <= settlement_date` 的已入池资金，按 `(settlement_date ASC, seq_no ASC)` 顺序消化。
  - `pending_audit`（待核）与 `excluded`（不计入）：不扣池、不计盈亏；`pending_audit` 在总览与待核区提示。

### 2.4 USDT 直刷消费与返现兑换核对（`offramp_usdt_usages` + `offramp_cashback_reconciliations`）
- 面向 `ether.fi` 等加密卡直刷，支持 `YYYY-MM` 或 `YYYY-MM-DD` 录入 `spend_cny` 与 `gross_usdc`（最多 3 位小数）。
- **生效日期分段返现率**：`offramp_cashback_rules` 按生效日期递增管理历史返现率；若某自然月存在月中返现率调整且未锁定返现率，整月录入将触发「月中变更，请按日期分段」提醒。
- `cashbackUSDC = TRUNC(gross_usdc × rate, 2)`，`netUSDC = ROUND(gross_usdc - cashbackUSDC, 3)`。
- **返现代币独立核对表**：记录 `app_total_cashback_usd`、`redeemed_usdc`、`unredeemed_usd`、`redeemed_token_qty`，计算差额、较基准变化与平均兑换价，纯核对不反写库存。

### 2.5 统一汇损口径与全局成本守恒
- **统一负数亏损口径**：全模块所有环节（出金批次、HKD 去向、USDT 去向、用途拆解）统一采用：
  - `costDiffCNY = realizedCNY - realizedCostCNY`
  - `costDiffRatio = costDiffCNY / realizedCostCNY`（**负值表示汇损/亏损，正值表示汇兑收益**）。
  - 对含支付手续费（`fee_cny > 0`）的刷卡消费去向，额外派生不含手续费对照指标：`grossSpendCNY = spend_cny + fee_cny`、`exFeeEffectiveRate = grossSpendCNY / netQty`、`exFeeCostDiffCNY = grossSpendCNY - realizedCostCNY`（总览同步汇总 `totalPaymentFeeCNY` 与 `exFeeRealizedCostDiffCNY`）。
- **成本守恒恒等式**（任意时刻差额应为 `0.00`）：
  - `累计投入CNY = USDT原池期末成本 + HKD池剩余成本 + 在途出金成本 + 累计已结转成本`
- **汇损额度管理**：`累计汇损额度 = 有效买入月数（投入与入池均 > 0）× 每月额度`（默认 200 元），`剩余汇损额度 = 累计汇损额度 + MIN(0, 已实现成本差CNY)`。

---

## 3. REST API 契约（`/api/v1/offramp/*`）

全部受 `ADMIN_TOKEN` Bearer 鉴权保护：

- `GET /api/v1/offramp/workspace`：返回完整重算后的工作区快照（总览、参数、渠道、返现历史、成本池、出金批次、HKD 去向、FIFO 分摊明细、USDT 去向、返现兑换核对）。
- `GET /api/v1/offramp/ledger-sync`：按 `channelCode`（或 `accountId`）与 `period`（`YYYY-MM`）或 `startDate`+`endDate` 聚合 `transactions` + `trip_expenses` 外币支出明细，返回匹配汇总与未匹配提醒列表。
- `PUT /api/v1/offramp/settings`：更新全局参数（每月汇损额度）。
- `POST/PUT/DELETE /api/v1/offramp/channels[/{id}]`：管理渠道与绑定 Kakeibo 账户。
- `POST/PUT/DELETE /api/v1/offramp/cashback-rules[/{id}]`：管理生效日期返现率历史。
- `POST/PUT/DELETE /api/v1/offramp/cost-periods[/{id}]`：管理成本池月度期次。
- `POST/PUT/DELETE /api/v1/offramp/batches[/{id}]`：管理出金批次。
- `POST/PUT/DELETE /api/v1/offramp/hkd-usages[/{id}]`：管理 HKD 去向（含原批次拆分与待核状态）。
- `POST/PUT/DELETE /api/v1/offramp/usdt-usages[/{id}]`：管理 USDT 直刷去向。
- `POST/PUT/DELETE /api/v1/offramp/reconciliations[/{id}]`：管理返现代币独立核对记录。
- `POST /api/v1/offramp/import`：原子导入整套历史出金台账并返回重算后的总览用于脚本对账。
