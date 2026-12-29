# iOS 快捷指令（Apple Shortcuts）记账配置指南

Kakeibo 原生提供统一的高容错、免维护快捷记账接口，可直接替代此前「快捷指令 → 写入 Apple Numbers」的工作流：

- **统一快捷记账接口**：`POST /api/v1/ingest/transaction`
  - `isTrip` 默认为 `false`（普通记账，写入主账本）；
  - 传入 `"isTrip": true`（或 `"是"` / `"旅行"`）时写入**当前唯一激活中（`ongoing`）的旅行**；若当前没有激活中的旅行，则返回 `400` 记账失败。

---

## 1. 前置准备：生成专用只写 API Token

建议为每台设备创建独立的只写 API Token，避免在快捷指令中直接保存拥有完整权限的 `ADMIN_TOKEN`：

1. 登录 Kakeibo Web，进入 **「设置」→「快捷指令」**。
2. 在「快捷指令只写 API Token」卡片中输入备注名称（如 `iPhone 快捷记账`），点击 **「生成只写 Token」**。
3. 立即复制以 `kb_` 开头的明文 Token（**仅创建时展示一次**，服务端数据库仅存储其 SHA-256 哈希）。

**安全边界**：
- 专用 Token **只能**调用统一记账写入接口 `POST /api/v1/ingest/transaction`，无法读取、编辑、删除或导出账本数据（访问其他接口均返回 `401`）。
- 手机丢失或更换设备时，可在「设置 → 快捷指令」随时一键 **吊销**，即刻失效。

---

## 2. 内置容错与智能解析能力

快捷指令传参时无需担心 Numbers 时代的格式问题，后端自动处理：

1. **脏字符清洗**：自动移除零宽字符（`\u200b`、`\ufeff` 等）与首尾空白，空字符串自动按缺省处理。
2. **宽松数字与布尔解析**：`amount` 与 `foreignAmount` 同时兼容 JSON 数字与字符串；`isTrip` 兼容 `true`/`false`、`1`/`0`、`"是"`/`"否"`、`"旅行"`/`"普通"` 以及留空（默认 `false`）。
3. **智能分类匹配**：优先匹配完整名称（含 Emoji），未命中时自动去除 Emoji 和空白后模糊匹配——快捷指令里直接传 `"餐饮"` 即可自动命中 `"🍽️餐饮"`，传 `"工资"` 自动命中 `"💵工资"`。
4. **方向默认值**：`direction` 支持 `"支出"` / `"expense"`、`"收入"` / `"income"`；**留空默认为 `"支出"`**（当 `isTrip=true` 时仅支持支出）。
5. **灵活时间格式**：`occurredAt` **留空自动取服务端当前时间**（默认 `Asia/Shanghai` 东八区）；若显式传入，兼容 ISO 8601、`YYYY-MM-DD HH:mm:ss`、`YYYY/M/D H:mm:ss`、`YYYY年M月D日 H:mm` 以及日期与时间缺少空格的格式。
6. **外币默认币种推导**：若填写了 `foreignAmount` 且 `foreignCurrency` 留空，且所选账户的默认币种为外币（如 `USD` / `HKD`），后端会自动补全该账户默认币种。
7. **唯一激活旅行自动归属**：系统同时只允许存在一个进行中（`ongoing`）的旅行。当 `isTrip=true` 时自动归入该进行中的旅行；若当前没有任何激活中的旅行，接口直接返回 `400` 报错，防止误入旧行程或错账。
8. **幂等防重**。每笔新账生成一个 UUID 作为 `idempotencyKey`。网络重试时沿用同一个 Token、键和请求内容，服务会返回 `200 OK` 与 `duplicate: true`，旅行结账后依旧有效。不同 Token 独立记账，换 Token 重发前请先核对账本。
9. **即用通知摘要**：成功响应自带中文 `summary` 字段（含本月累计支出/收入或本次旅行累计花费），可直接用于 iOS 系统通知展示。

---

## 3. 统一接口规格

- **URL**：`https://<你的域名或NAS地址>/api/v1/ingest/transaction`
- **方法**：`POST`
- **请求头**：
  - `Authorization`: `Bearer <你的只写API Token>`
  - `Content-Type`: `application/json`
- **请求体（JSON）**：

| 字段 | 必填 | 类型 | 说明与示例 |
| :--- | :---: | :--- | :--- |
| `category` | 是 | String | 分类名称，支持不含 Emoji 的简称，如 `"餐饮"`、`"交通"`、`"工资"` |
| `amount` | 是 | Number / String | 人民币金额（大于 0，最多 2 位小数），如 `45.5` 或 `"45.5"` |
| `account` | 是 | String | 账户名称（与「设置 → 账户管理」一致），如 `"微信"`、`"支付宝"`、`"U"` |
| `isTrip` | 否 | Boolean / String | 是否记入旅行；**默认 `false`（普通记账，写入主账本）**；传 `true` / `"是"` / `"旅行"` 则写入当前唯一激活中的旅行 |
| `direction` | 否 | String | `"支出"` / `"收入"` / `"expense"` / `"income"`，留空默认 `"支出"`（`isTrip=true` 时仅支持支出） |
| `occurredAt` | 否 | String | 消费时间；留空默认服务端当前时间（推荐平时记账留空） |
| `note` | 否 | String | 备注，如 `"午餐"`、`"🅿️"`、`"怀石料理"` |
| `foreignAmount` | 否 | Number / String | 外币原币金额（最多 4 位小数），如 `"6.88"` |
| `foreignCurrency` | 否 | String | 外币代码（如 `"USD"`、`"HKD"`、`"JPY"`）；留空时若账户有外币偏好会自动补全 |
| `idempotencyKey` | 否 | String | 幂等键（建议用 UUID 防止重复提交） |

### 成功响应示例（`201 Created`；幂等重复时为 `200 OK`）

**普通记账（`isTrip: false`）**：

```json
{
  "isTrip": false,
  "transaction": {
    "id": 42,
    "occurredAt": "2026-12-29T12:30:00+08:00",
    "direction": "expense",
    "categoryName": "餐饮",
    "categoryEmoji": "🍽️",
    "amountCny": "45.50",
    "accountName": "微信",
    "note": "午餐"
  },
  "duplicate": false,
  "summary": "已记账：🍽️餐饮 ¥45.50（微信 / 6.88 USD）｜本月支出 ¥8,944.89"
}
```

**旅行记账（`isTrip: true`）**：

```json
{
  "isTrip": true,
  "trip": {
    "id": 3,
    "name": "京都秋日行",
    "status": "ongoing",
    "totalCny": "1000.00"
  },
  "expense": {
    "id": 15,
    "categoryName": "餐饮",
    "categoryEmoji": "🍽️",
    "amountCny": "360.00",
    "accountName": "微信",
    "note": "怀石料理",
    "foreignAmount": "7800.00",
    "foreignCurrency": "JPY"
  },
  "duplicate": false,
  "summary": "已记入旅行「京都秋日行」：🍽️餐饮 ¥360.00（微信 / 7800.00 JPY）｜本次旅行累计 ¥1,000.00"
}
```

---

## 4. Apple Shortcuts 编排步骤（单条快捷指令覆盖普通与旅行）

在 iPhone「快捷指令」App 中点击右上角 **「+」** 新建快捷指令（可命名为「记一笔」）：

1. **配置地址与 Token**
   - 添加「文本」操作保存服务器地址，如 `https://kakeibo.example.com`。
   - 添加「文本」操作保存只写 Token，如 `kb_xxxxxxxx...`。
2. **选择是否旅行记账（可选步骤，平时可默认传 `false`）**
   - 添加「列表」：`普通`、`旅行` →「从列表中选取」（或仅在出行期间将变量设为 `旅行`；后端自动把 `"普通"` 解析为 `false`、`"旅行"` 解析为 `true`）。
3. **选择收支类型**（若选择了 `旅行` 或平时仅记支出可跳过，默认 `"支出"`）
   - 添加「列表」：`支出`、`收入` →「从列表中选取」。
4. **选择分类**
   - 根据收支类型添加「列表」（支出：`餐饮`、`购物`、`交通`、`住宿`、`娱乐`、`风景`、`医疗`、`服饰`、`其他支出`）→「从列表中选取」。
5. **输入金额**
   - 添加「请求输入」：类型选 **数字**，提示语填 `金额（CNY）`。
6. **选择账户**
   - 添加「列表」填入常用账户名（需与「设置 → 账户管理」一致，如 `微信`、`支付宝`、`银行卡`）→「从列表中选取」。
7. **输入备注（选填）**
   - 添加「请求输入」：类型选 **文本**，提示语填 `备注（可留空）`。
8. **调用 Kakeibo 统一 API**
   - 添加 **「获取 URL 内容」**（Get Contents of URL）：
     - **URL**：`<服务器地址>/api/v1/ingest/transaction`
     - **方法**：`POST`
     - **头部（Headers）**：
       - `Authorization`: `Bearer <你的只写Token>`
       - `Content-Type`: `application/json`
     - **请求体（Request Body）**：选择 **JSON**，添加以下键：
       - `isTrip`（布尔值或文本）：步骤 2 选中的 `普通` / `旅行`（或直接填 `false` / `true`）
       - `direction`（文本）：步骤 3 选中的收支类型（留空默认 `支出`）
       - `category`（文本）：步骤 4 选中的分类
       - `amount`（数字或文本）：步骤 5 输入的金额
       - `account`（文本）：步骤 6 选中的账户
       - `note`（文本）：步骤 7 输入的备注
       - `foreignAmount` / `foreignCurrency`（可选）：外币金额与币种代码
9. **解析返回并弹出通知**
   - 添加「获取词典值」：从步骤 8 结果中读取键 `summary`。
   - 添加「如果」判断：`summary` **有值**：
     - 满足时：**「显示通知」**，标题填 `Kakeibo 记账成功`，正文填 `summary`。
     - 否则：读取键 `error` → **「显示通知」**，标题填 `Kakeibo 记账失败`，正文填 `error`。

---

## 5. `curl` 联调测试命令

配置快捷指令前，可先在终端或 Web「设置 → 快捷指令」直接复制 `curl` 命令验证连通性与 Token 有效性：

```bash
# 1. 测试普通记账（isTrip 默认 false，写入主账本）
curl -X POST "https://kakeibo.example.com/api/v1/ingest/transaction" \
  -H "Authorization: Bearer kb_你的只写Token" \
  -H "Content-Type: application/json" \
  -d '{
    "direction": "支出",
    "category": "餐饮",
    "amount": "45.5",
    "account": "微信",
    "note": "快捷指令连通测试",
    "isTrip": false,
    "idempotencyKey": "test-shortcut-001"
  }'

# 2. 测试旅行记账（isTrip=true，写入当前唯一激活中的旅行；无进行中旅行则返回 400）
curl -X POST "https://kakeibo.example.com/api/v1/ingest/transaction" \
  -H "Authorization: Bearer kb_你的只写Token" \
  -H "Content-Type: application/json" \
  -d '{
    "category": "餐饮",
    "amount": "128",
    "account": "微信",
    "note": "特色晚餐",
    "foreignAmount": "2600",
    "foreignCurrency": "JPY",
    "isTrip": true,
    "idempotencyKey": "test-trip-shortcut-001"
  }'
```

---

## 6. 常见错误排查

| HTTP 状态码 | 常见返回 `error` 信息 | 处理方法 |
| :---: | :--- | :--- |
| `401` | `unauthorized` | 检查 `Authorization` 头是否包含 `Bearer ` 前缀（注意空格）、Token 是否复制完整或已被吊销 |
| `400` | `未匹配到分类「xxx」` | 核对分类名称是否与「设置 → 分类管理」中的名称一致，且收支方向匹配 |
| `400` | `未匹配到账户「xxx」` | 核对账户名是否与「设置 → 账户管理」完全一致 |
| `400` | `当前没有进行中的旅行，无法记入旅行账本，请先新建旅行` | 前往 Web「旅行」页新建一个进行中的旅行（同时只允许存在一个进行中的旅行） |
| `400` | `旅行记账仅支持支出，不支持收入` | 当 `isTrip=true` 时不要传 `direction: "收入"` |
| `400` | 金额格式无效 | 人民币最多 2 位小数，原币最多 4 位。用小数点分隔小数，例如 `12.50`。可以输入 `1,234.56`，不能输入 `12,50` |
| `409` | 幂等键冲突 | 同一 Token 下主账和旅行共用键。改变金额、备注或 `isTrip`，重试已删除的记录，或命中无法确认归属的旧键时，先核对账本。仅在确认是新账时生成新 UUID |
| 快捷指令报 TLS/证书错误 | 无法连接到服务器 | iOS 快捷指令要求 HTTPS 使用受信任证书（如 Let's Encrypt），或使用 Tailscale 内网 HTTP 地址 |
