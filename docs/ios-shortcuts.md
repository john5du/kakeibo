# iOS 快捷指令（Apple Shortcuts）配置与一键导入指南

Kakeibo 原生提供统一的高容错快捷记账与旅行模式控制接口，并在 Web **「设置 → 快捷指令」** 直接内置了已完成 Apple 官方签名的两份 `.shortcut` 模板，开箱即用：

- **快捷指令选项元数据接口**：`GET /api/v1/ingest/options`
  - 返回当前启用中的支出/收入分类、启用账户及外币账户默认币种映射（不含任何流水或金额）；快捷指令每次运行时自动拉取，在 Web「设置」中增删改分类或账户后无需修改快捷指令。
- **统一快捷记账接口**：`POST /api/v1/ingest/transaction`
  - `isTrip` 默认为 `false`（普通记账，写入主账本）；
  - 传入 `"isTrip": "auto"`（或 `"自动"`，**推荐**）：后端自动判定——若当前存在唯一激活中（`ongoing`）的旅行且本次为「支出」，自动写入该旅行；否则（无激活旅行或本次为「收入」）自动写入主账本；
  - 传入 `"isTrip": true`（或 `"是"` / `"旅行"`）：强制写入当前唯一激活中的旅行，若当前没有激活中的旅行则返回 `400` 失败。
- **旅行模式控制接口**：`POST /api/v1/ingest/trip`
  - 通过 `action` 支持 `start`（开始旅行）、`status`（查看当前进行中旅行及累计金额）、`settle`（结束当前旅行并按可选 `splitReimbursementCny` 结账入主账）。

---

## 1. 一键下载与导入（推荐）

无需手工拼装几十个快捷指令动作，直接从 Kakeibo Web 下载预签名模板即可：

1. 登录 Kakeibo Web，进入 **「设置」→「快捷指令」**。
2. 在「快捷指令只写 API Token」中输入备注名称（如 `iPhone 快捷记账`），点击 **「生成只写 Token」**，复制以 `kb_` 开头的明文 Token（**仅创建时展示一次**）。
3. 在下方的 **「Apple 快捷指令一键导入」** 卡片中复制当前服务器地址，然后依次点击下载：
   - **`Kakeibo自动记账.shortcut`**（`/shortcuts/kakeibo-auto-record.shortcut`）：
     - 截屏 OCR 自动识别金额与日期（无识别日期时自动留空，由后端取东八区当前时间）；
     - 每次运行自动调用 `GET /api/v1/ingest/options` 拉取你在 Web「设置」中启用的全部支出/收入分类与账户，增删改分类或账户后立即生效；
     - 选中默认币种为外币（如 `USD` / `HKD` / `JPY`）的账户时，自动弹窗录入对手金额并带入该账户默认币种；
     - 使用 `isTrip: "auto"` 无感分流主账与旅行，记账完成后弹出含累计金额的通知并返回主屏幕。
   - **`Kakeibo旅行模式控制.shortcut`**（`/shortcuts/kakeibo-trip-control.shortcut`）：
     - 菜单三选一：`✈️ 开始旅行`、`📊 查看当前旅行`、`🏁 结束旅行`（可选填同行分摊返还 CNY）；
     - 全部走后端数据库状态，彻底告别旧版 iCloud txt 状态文件。
4. 在 iPhone Safari 下载列表（或 macOS 访达）打开 `.shortcut` 文件，点击 **「添加快捷指令」** 即可导入（无需在导入阶段填表）：
   - **首次运行任一快捷指令**时，会自动弹窗提示输入服务器地址与只写 API Token，并保存至共享配置文件 **`iCloud 云盘 / 快捷指令 / kakeibo-config.json`**（JSON 格式，含 `serverUrl` 与 `token` 字段）；
   - **两个快捷指令共用同一份配置文件**，只需配置一次即可同时用于「自动记账」与「旅行模式控制」，并通过 iCloud 自动同步到同一 Apple ID 下的其他设备；
   - **后续更新快捷指令**：直接下载新版 `.shortcut` 选择「替换」即可，**无需重新输入服务器地址或 Token**；
   - **修改或重置配置**：在「文件」App 中直接编辑 `iCloud 云盘 / 快捷指令 / kakeibo-config.json`，或删除该文件后重新运行任一快捷指令即可重新录入。

> **隐私与安全**：Web 托管的两个 `.shortcut` 模板不含任何个人域名或 Token，可安全随静态资源打包进 Docker 镜像。专用 Token **只能**调用 `/api/v1/ingest/options`、`/api/v1/ingest/transaction` 与 `/api/v1/ingest/trip`，无法读取历史流水、编辑删除账单或导出备份，且随时可在设置页一键吊销。若不希望公网暴露 Web UI，只需将公网反代指向独立快捷指令端口 `:9311`（`INGEST_ADDR=:9311`，仅开放上述 3 个快捷指令接口且拒绝 `ADMIN_TOKEN`），并在首次运行配置弹窗（或 `kakeibo-config.json`）中填写该公网域名即可，详见 [deployment.md](./deployment.md)。

---

## 2. 内置容错与智能解析能力

1. **脏字符清洗**：自动移除零宽字符（`\u200b`、`\ufeff` 等）与首尾空白，空字符串自动按缺省处理。
2. **宽松数字与模式解析**：`amount` 与 `foreignAmount` 同时兼容 JSON 数字与千分位字符串；`isTrip` 兼容 `true`/`false`、`1`/`0`、`"是"`/`"否"`、`"旅行"`/`"普通"`、`"auto"`/`"自动"` 以及留空（默认 `false`）。
3. **智能分类匹配**：优先匹配完整名称（含 Emoji），未命中时自动去除 Emoji 和空白后模糊匹配——传 `"餐饮"` 或 `"🍽️餐饮"` 均可精准命中。
4. **方向默认值**：`direction` 支持 `"支出"` / `"expense"`、`"收入"` / `"income"`；**留空默认为 `"支出"`**。
5. **灵活时间格式**：`occurredAt` **留空自动取服务端当前时间**（默认 `Asia/Shanghai` 东八区）；若显式传入，兼容 ISO 8601、`YYYY-MM-DD HH:mm:ss`、`YYYY/M/D H:mm:ss`、`YYYY年M月D日 H:mm` 以及缺空格格式。
6. **外币默认币种推导与手续费自动反推**：若填写了 `foreignAmount` 且 `foreignCurrency` 留空，且所选账户的默认币种为外币（如 `USD` / `HKD`），后端自动补全该账户默认币种；若所选账户启用了交易手续费且请求未显式传入 `feeCny`，支出金额超过阈值时后端自动按实付总额反推实际交易价与手续费并在 `summary` 中展示明细（显式传 `feeCny: "0"` 可免收本次手续费）。
7. **幂等防重**：传入可选 `idempotencyKey` 时，按调用方 Token 隔离并校验请求指纹，弱网重试返回 `200 OK` 与 `duplicate: true`。
8. **即用通知摘要**：所有成功响应均自带中文 `summary` 字段，直接用于 iOS 通知展示。

---

## 3. 接口规格

### 3.1 获取动态分类与账户选项：`GET /api/v1/ingest/options`

- **请求头**：`Authorization: Bearer <只写 API Token>`
- **返回体（JSON）**：

```json
{
  "baseCurrency": "CNY",
  "expenseCategories": ["🍽️餐饮", "🛍️购物"],
  "incomeCategories": ["💵工资", "💻兼职副业"],
  "accounts": ["微信", "支付宝", "银行卡", "外币卡"],
  "foreignCurrencies": {
    "外币卡": "USD"
  }
}
```

### 3.2 统一快捷记账：`POST /api/v1/ingest/transaction`

- **请求头**：`Authorization: Bearer <只写 API Token>`、`Content-Type: application/json`
- **请求体（JSON）**：

| 字段 | 必填 | 类型 | 说明与示例 |
| :--- | :---: | :--- | :--- |
| `category` | 是 | String | 分类名称，支持含/不含 Emoji，如 `"🍽️餐饮"` 或 `"餐饮"` |
| `amount` | 是 | Number / String | 人民币实付总额（大于 0，最多 2 位小数，支持千分位），如 `45.5` 或 `"908.46"` |
| `feeCny` | 否 | Number / String | 手续费（CNY，选填）；留空时若支出账户启用了手续费规则且超过阈值会自动反推，传入 `"0"` 可关闭本次手续费 |
| `account` | 是 | String | 账户名称（与「设置 → 账户管理」一致），如 `"微信"`、`"支付宝"`、`"银行卡"`、`"外币卡"` |
| `isTrip` | 否 | Boolean / String | `"auto"` / `"自动"`（推荐：有激活旅行且为支出时自动入旅行，否则入主账）；默认 `false`（主账）；`true` / `"旅行"`（强制入激活旅行，无激活旅行返回 400） |
| `direction` | 否 | String | `"支出"` / `"收入"` / `"expense"` / `"income"`，留空默认 `"支出"` |
| `occurredAt` | 否 | String | 消费时间；留空默认服务端东八区当前时间 |
| `note` | 否 | String | 备注，如 `"午餐"`、`"🅿️"` |
| `foreignAmount` | 否 | Number / String | 外币原币金额（最多 4 位小数），如 `"6.88"`；留空或传 `0` 表示跳过外币记录 |
| `foreignCurrency` | 否 | String | 外币代码（如 `"USD"`、`"HKD"`）；留空时若账户有外币偏好会自动补全 |
| `idempotencyKey` | 否 | String | 可选幂等键（建议 UUID） |

### 3.3 旅行模式控制：`POST /api/v1/ingest/trip`

- **请求头**：`Authorization: Bearer <只写 API Token>`、`Content-Type: application/json`
- **请求体（JSON）**：

| 字段 | 必填 | 说明 |
| :--- | :---: | :--- |
| `action` | 是 | `"start"`（开始新旅行）/ `"status"`（查看当前进行中旅行）/ `"settle"`（结束并结账入主账） |
| `name` | `start` 时必填 | 旅行名称，如 `"2026东京"` |
| `note` | 否 | 开始旅行时的旅行备注，或结账时的主账流水备注覆盖 |
| `splitReimbursementCny` | 否 | `settle` 时的同行分摊返还金额（CNY，默认 `0`） |
| `splitNote` | 否 | `settle` 时的分摊说明 |

---

## 4. `curl` 联调测试命令

```bash
# 1. 自动模式记账（推荐：旅行中支出自动进旅行，其余进主账）
curl -X POST "https://kakeibo.example.com/api/v1/ingest/transaction" \
  -H "Authorization: Bearer kb_你的只写Token" \
  -H "Content-Type: application/json" \
  -d '{
    "direction": "支出",
    "category": "🍽️餐饮",
    "amount": "45.5",
    "account": "微信",
    "note": "快捷指令连通测试",
    "isTrip": "auto"
  }'

# 2. 开始旅行 / 查看状态 / 结束结账
curl -X POST "https://kakeibo.example.com/api/v1/ingest/trip" \
  -H "Authorization: Bearer kb_你的只写Token" \
  -H "Content-Type: application/json" \
  -d '{"action": "start", "name": "2026东京"}'

curl -X POST "https://kakeibo.example.com/api/v1/ingest/trip" \
  -H "Authorization: Bearer kb_你的只写Token" \
  -H "Content-Type: application/json" \
  -d '{"action": "status"}'

curl -X POST "https://kakeibo.example.com/api/v1/ingest/trip" \
  -H "Authorization: Bearer kb_你的只写Token" \
  -H "Content-Type: application/json" \
  -d '{"action": "settle", "splitReimbursementCny": "0"}'
```

---

## 5. 自定义后重新生成并签名模板（macOS）

若日后增删了默认分类或账户，可在 macOS 上编辑 [scripts/build_shortcuts.py](../scripts/build_shortcuts.py) 后执行：

```bash
python3 scripts/build_shortcuts.py
python3 -m unittest discover -s scripts -p "test_*.py" -v
```

脚本会调用系统 `/usr/bin/shortcuts sign --mode anyone` 重新签名并输出至 `frontend/public/shortcuts/`，随前端构建自动打入单容器镜像。

---

## 6. 常见错误排查

| HTTP 状态码 | 常见返回 `error` 信息 | 处理方法 |
| :---: | :--- | :--- |
| `401` | `unauthorized` | 检查 `Authorization` 头是否包含 `Bearer ` 前缀、Token 是否复制完整或已被吊销 |
| `400` | `未匹配到分类「xxx」` | 核对分类名称是否与「设置 → 分类管理」中的名称一致，且收支方向匹配 |
| `400` | `未匹配到账户「xxx」` | 核对账户名是否与「设置 → 账户管理」完全一致 |
| `400` | `当前没有进行中的旅行，无法记入旅行账本，请先新建旅行` | 仅在显式传 `isTrip: true` 且无激活旅行时触发；改用 `isTrip: "auto"` 或先开始旅行 |
| `409` | `当前已有进行中的旅行「xxx」…` | 同时仅允许一个进行中的旅行，请先结账后再开启新旅行 |
| 快捷指令报 TLS/证书错误 | 无法连接到服务器 | iOS 快捷指令要求 HTTPS 使用受信任证书（如 Let's Encrypt），或使用局域网 / Tailscale HTTP 地址 |
