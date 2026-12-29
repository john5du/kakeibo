#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = [
#   "numbers-parser>=4.12",
# ]
# ///
"""One-time Apple Numbers -> Kakeibo migration & reconciliation CLI.

Usage:
  # Single or multiple .numbers files (e.g. 2025 + 2026)
  uv run --with numbers-parser scripts/import_numbers.py /path/to/2025.numbers /path/to/2026.numbers --dry-run
  uv run --with numbers-parser scripts/import_numbers.py /path/to/2025.numbers /path/to/2026.numbers \
    --api-base http://127.0.0.1:9310 --token "$ADMIN_TOKEN"

Privacy notice:
  Never commit personal .numbers files or dumped JSON backups to Git.
"""

from __future__ import annotations

import argparse
import calendar
import datetime as dt
import hashlib
import json
import os
import re
import sys
import urllib.error
import urllib.request
from collections import defaultdict
from dataclasses import dataclass, field
from decimal import Decimal, InvalidOperation, ROUND_HALF_UP
from pathlib import Path
from typing import Any, Iterable

ZERO_WIDTH_RE = re.compile(r"[\u200b\u200c\u200d\u2060\ufeff]")
SPACED_DT_RE = re.compile(
    r"^(\d{4})[-/](\d{1,2})[-/](\d{1,2})[T\s]+(\d{1,2}):(\d{2})(?::(\d{2}))?$"
)
DATE_ONLY_RE = re.compile(r"^(\d{4})[-/](\d{1,2})[-/](\d{1,2})$")
FUSED_DT_RE = re.compile(
    r"^(\d{4})[-/](\d{1,2})[-/](\d{2,4}):(\d{2})(?::(\d{2}))?$"
)

SUMMARY_ROW_MARKERS = {"合计", "总计", "小计", "汇总", "total", "sum"}

TX_HEADER_ALIASES: dict[str, set[str]] = {
    "occurred_at": {
        "日期", "时间", "交易时间", "消费时间", "日期时间", "日期/时间",
        "消费日期", "交易日期", "发生时间", "记账时间", "date", "time",
        "datetime", "timestamp", "occurredat",
    },
    "direction": {"类型", "收支", "收支类型", "方向", "type", "direction"},
    "category": {"类别", "分类", "支出类别", "收入类别", "消费类别", "消费分类", "科目", "category"},
    "amount": {
        "金额", "金额(cny)", "金额(元)", "金额(人民币)", "cny", "cny金额",
        "人民币", "人民币金额", "花费", "消费金额", "支出金额", "rmb",
        "amount", "amountcny", "amount_cny",
    },
    "account": {"账户", "支付方式", "支付账户", "付款账户", "付款方式", "支付渠道", "卡种", "渠道", "account"},
    "note": {"备注", "说明", "描述", "摘要", "事由", "项目", "note", "memo"},
    "foreign_amount": {
        "对手金额", "外币金额", "原币金额", "外币", "原币", "对手方金额",
        "foreignamount", "foreign_amount",
    },
    "foreign_currency": {
        "对手币种", "外币币种", "原币币种", "币种", "外币种", "原币种", "货币",
        "foreigncurrency", "foreign_currency", "currency",
    },
}

TRIP_EXPENSE_HEADER_ALIASES: dict[str, set[str]] = {
    "trip_name": {
        "旅行", "旅行名称", "旅行名", "所属旅行", "旅行项目", "行程", "行程名称",
        "目的地", "名称", "trip", "tripname", "trip_name",
    },
    **TX_HEADER_ALIASES,
}

TRIP_SUMMARY_HEADER_ALIASES: dict[str, set[str]] = {
    "trip_name": {
        "旅行", "旅行名称", "旅行名", "所属旅行", "旅行项目", "行程", "行程名称",
        "目的地", "名称", "trip", "tripname", "trip_name",
    },
    "status": {"状态", "结账状态", "是否结账", "status"},
    "note": {"备注", "说明", "note"},
}

GENERIC_TABLE_NAMES = {
    "旅行明细", "明细", "旅行消费", "消费明细", "旅行支出", "表格1", "table1", "sheet1",
}


def clean_text(value: Any) -> str:
    if value is None:
        return ""
    text = str(value)
    text = ZERO_WIDTH_RE.sub("", text)
    return text.strip()


def normalize_header(value: Any) -> str:
    cleaned = clean_text(value).lower()
    cleaned = cleaned.replace("（", "(").replace("）", ")")
    return re.sub(r"\s+", "", cleaned)


def parse_decimal_exact(value: Any, scale: int = 2) -> Decimal | None:
    if value is None:
        return None
    if isinstance(value, bool):
        return None
    if isinstance(value, Decimal):
        dec = value
    elif isinstance(value, (int, float)):
        dec = Decimal(str(value))
    else:
        raw = clean_text(value)
        if not raw:
            return None
        raw = raw.lstrip("¥￥").replace(",", "").strip()
        if not raw:
            return None
        try:
            dec = Decimal(raw)
        except InvalidOperation:
            return None
    if not dec.is_finite():
        return None
    quant = Decimal("1").scaleb(-scale)
    return dec.quantize(quant, rounding=ROUND_HALF_UP)


def format_cny(dec: Decimal) -> str:
    return f"{dec.quantize(Decimal('0.01'), rounding=ROUND_HALF_UP):.2f}"


def format_foreign(dec: Decimal) -> str:
    q = dec.quantize(Decimal("0.0001"), rounding=ROUND_HALF_UP)
    s = f"{q:.4f}".rstrip("0")
    int_part, _, frac_part = s.partition(".")
    if len(frac_part) < 2:
        frac_part = frac_part.ljust(2, "0")
    return f"{int_part}.{frac_part}"


def split_fused_day_hour(year: int, month: int, digits: str) -> tuple[int, int] | None:
    if month < 1 or month > 12:
        return None
    max_day = calendar.monthrange(year, month)[1]
    if len(digits) == 4:
        d, h = int(digits[:2]), int(digits[2:])
        return (d, h) if 1 <= d <= max_day and 0 <= h <= 23 else None
    if len(digits) == 3:
        d1, h1 = int(digits[:1]), int(digits[1:])
        c1 = 1 <= d1 <= max_day and 0 <= h1 <= 23
        d2, h2 = int(digits[:2]), int(digits[2:])
        c2 = 1 <= d2 <= max_day and 0 <= h2 <= 23
        if c1 and not c2:
            return (d1, h1)
        if c2 and not c1:
            return (d2, h2)
        if c1 and c2:
            return (d1, h1)
        return None
    if len(digits) == 2:
        d, h = int(digits[:1]), int(digits[1:])
        return (d, h) if 1 <= d <= max_day and 0 <= h <= 23 else None
    return None


def parse_occurred_at(value: Any, tz: dt.tzinfo) -> dt.datetime | None:
    if value is None:
        return None
    if isinstance(value, dt.datetime):
        if value.tzinfo is None:
            return value.replace(tzinfo=tz)
        return value.astimezone(tz)
    if isinstance(value, dt.date):
        return dt.datetime(value.year, value.month, value.day, 0, 0, 0, tzinfo=tz)

    cleaned = clean_text(value)
    if not cleaned:
        return None

    # ISO 8601 / RFC 3339
    try:
        iso = cleaned.replace("Z", "+00:00")
        parsed = dt.datetime.fromisoformat(iso)
        if parsed.tzinfo is None:
            return parsed.replace(tzinfo=tz)
        return parsed.astimezone(tz)
    except ValueError:
        pass

    normalized = (
        cleaned.replace("年", "-").replace("月", "-").replace("日", " ").strip()
    )

    m = SPACED_DT_RE.match(normalized)
    if m:
        y, mo, d, h, mi, sec = (
            int(m.group(1)),
            int(m.group(2)),
            int(m.group(3)),
            int(m.group(4)),
            int(m.group(5)),
            int(m.group(6) or 0),
        )
        return dt.datetime(y, mo, d, h, mi, sec, tzinfo=tz)

    m = DATE_ONLY_RE.match(normalized)
    if m:
        y, mo, d = int(m.group(1)), int(m.group(2)), int(m.group(3))
        return dt.datetime(y, mo, d, 0, 0, 0, tzinfo=tz)

    m = FUSED_DT_RE.match(normalized)
    if m:
        y, mo = int(m.group(1)), int(m.group(2))
        dh = split_fused_day_hour(y, mo, m.group(3))
        if dh is None:
            return None
        d, h = dh
        mi, sec = int(m.group(4)), int(m.group(5) or 0)
        return dt.datetime(y, mo, d, h, mi, sec, tzinfo=tz)

    return None


def parse_direction(raw: Any) -> str:
    text = clean_text(raw).lower()
    if text in ("收入", "income", "in", "+"):
        return "income"
    return "expense"


def map_headers(row: Iterable[Any], aliases: dict[str, set[str]]) -> dict[str, int]:
    mapping: dict[str, int] = {}
    for idx, cell in enumerate(row):
        norm = normalize_header(cell)
        if not norm:
            continue
        for field_name, alias_set in aliases.items():
            if field_name not in mapping and norm in alias_set:
                mapping[field_name] = idx
                break
    return mapping


def cell_at(row: list[Any], idx: int | None) -> Any:
    if idx is None or idx < 0 or idx >= len(row):
        return None
    return row[idx]


def is_summary_or_empty_row(row: list[Any], required_indices: list[int | None]) -> bool:
    texts = [clean_text(c) for c in row]
    if all(t == "" for t in texts):
        return True
    first_non_empty = next((t.lower() for t in texts if t), "")
    if first_non_empty in SUMMARY_ROW_MARKERS:
        return True
    if all(clean_text(cell_at(row, idx)) == "" for idx in required_indices):
        return True
    return False


def make_idempotency_key(prefix: str, canonical_parts: list[str], seen_counts: dict[str, int]) -> str:
    base = "|".join(canonical_parts)
    seen_counts[base] += 1
    occurrence = seen_counts[base]
    digest = hashlib.sha256(f"{prefix}|{base}|#{occurrence}".encode("utf-8")).hexdigest()[:24]
    return f"{prefix}_{digest}"


@dataclass
class ParseStats:
    empty_rows_skipped: int = 0
    warnings: list[str] = field(default_factory=list)


@dataclass
class ParsedLedger:
    bundle: dict[str, Any]
    local_monthly: dict[tuple[int, int], dict[str, Any]]
    local_trips: dict[str, dict[str, Any]]
    stats: ParseStats


def parse_tabular_ledger(
    tx_rows: list[list[Any]],
    trip_expense_rows: list[list[Any]] | None = None,
    trip_summary_rows: list[list[Any]] | None = None,
    *,
    tz: dt.tzinfo = dt.timezone(dt.timedelta(hours=8)),
    trip_summary_account: str = "旅行汇总",
    book_name: str = "",
    tracking_start_date: str = "",
) -> ParsedLedger:
    """Clean and convert raw table matrices into a Kakeibo ImportBundle payload."""
    stats = ParseStats()
    tx_seen: dict[str, int] = defaultdict(int)
    trip_exp_seen: dict[str, int] = defaultdict(int)

    # 1. Parse main transactions table
    normal_transactions: list[dict[str, Any]] = []
    settlements_by_trip: dict[str, dict[str, Any]] = {}
    accounts_currency: dict[str, str] = {}

    if tx_rows:
        header_idx = find_header_row(tx_rows, TX_HEADER_ALIASES, required={"occurred_at", "amount"})
        if header_idx is None:
            raise ValueError("未能识别交易流水表头（至少需包含日期/时间与金额列）")
        cols = map_headers(tx_rows[header_idx], TX_HEADER_ALIASES)

        for row_num, row in enumerate(tx_rows[header_idx + 1 :], start=header_idx + 2):
            if is_summary_or_empty_row(row, [cols.get("occurred_at"), cols.get("amount")]):
                stats.empty_rows_skipped += 1
                continue

            occurred = parse_occurred_at(cell_at(row, cols.get("occurred_at")), tz)
            amount = parse_decimal_exact(cell_at(row, cols.get("amount")), scale=2)
            if occurred is None or amount is None:
                stats.warnings.append(f"交易流水第 {row_num} 行日期或金额无效，已跳过: {row[:6]}")
                continue

            direction = parse_direction(cell_at(row, cols.get("direction")))
            if amount < 0:
                amount = abs(amount)
            if amount == 0:
                stats.warnings.append(f"交易流水第 {row_num} 行金额为 0，已跳过")
                continue

            category = clean_text(cell_at(row, cols.get("category")))
            account = clean_text(cell_at(row, cols.get("account")))
            note = clean_text(cell_at(row, cols.get("note")))
            f_amt = parse_decimal_exact(cell_at(row, cols.get("foreign_amount")), scale=4)
            f_cur = clean_text(cell_at(row, cols.get("foreign_currency"))).upper()

            if f_amt is not None and f_amt <= 0:
                f_amt = None
                f_cur = ""
            if f_amt is None:
                f_cur = ""
            if f_amt is not None and not f_cur:
                stats.warnings.append(
                    f"交易流水第 {row_num} 行存在外币金额 {f_amt} 但缺少外币币种，已忽略原币字段"
                )
                f_amt = None

            if account and account != trip_summary_account:
                if f_cur and account not in accounts_currency:
                    accounts_currency[account] = f_cur
                elif account not in accounts_currency:
                    accounts_currency[account] = "CNY"

            # Trip settlement summary row inside main transactions
            if account == trip_summary_account and note:
                if note in settlements_by_trip:
                    stats.warnings.append(
                        f"发现重复的旅行汇总入账行「{note}」（第 {row_num} 行），将累加到同一次旅行结账额"
                    )
                    prev = settlements_by_trip[note]
                    prev_amt = Decimal(prev["settlementAmountCny"])
                    prev["settlementAmountCny"] = format_cny(prev_amt + amount)
                    if occurred > prev["_dt"]:
                        prev["_dt"] = occurred
                        prev["occurredAt"] = occurred.isoformat()
                else:
                    settlements_by_trip[note] = {
                        "_dt": occurred,
                        "occurredAt": occurred.isoformat(),
                        "category": category or "⛰️风景",
                        "note": note,
                        "settlementAmountCny": format_cny(amount),
                    }
                continue

            if not account:
                account = "默认账户"
                accounts_currency.setdefault(account, "CNY")
            if not category:
                category = "📦其他支出" if direction == "expense" else "📩其他收入"

            amount_str = format_cny(amount)
            foreign_amt_str = format_foreign(f_amt) if f_amt is not None else ""
            occurred_iso = occurred.isoformat()

            key = make_idempotency_key(
                "num_tx",
                [occurred_iso, direction, category, amount_str, account, note, foreign_amt_str, f_cur],
                tx_seen,
            )
            entry: dict[str, Any] = {
                "occurredAt": occurred_iso,
                "direction": direction,
                "category": category,
                "amountCny": amount_str,
                "account": account,
                "note": note,
                "idempotencyKey": key,
            }
            if foreign_amt_str and f_cur:
                entry["foreignAmount"] = foreign_amt_str
                entry["foreignCurrency"] = f_cur
            normal_transactions.append(entry)

    # 2. Parse optional trip summary metadata (captures trips with 0 expenses)
    trip_meta: dict[str, dict[str, str]] = {}
    if trip_summary_rows:
        hdr = find_header_row(trip_summary_rows, TRIP_SUMMARY_HEADER_ALIASES, required={"trip_name"})
        if hdr is not None:
            cols = map_headers(trip_summary_rows[hdr], TRIP_SUMMARY_HEADER_ALIASES)
            for row in trip_summary_rows[hdr + 1 :]:
                if is_summary_or_empty_row(row, [cols.get("trip_name")]):
                    continue
                tname = clean_text(cell_at(row, cols.get("trip_name")))
                if not tname:
                    continue
                trip_meta[tname] = {
                    "status": clean_text(cell_at(row, cols.get("status"))),
                    "note": clean_text(cell_at(row, cols.get("note"))),
                }

    # 3. Parse trip expenses table
    trip_expenses_by_name: dict[str, list[dict[str, Any]]] = defaultdict(list)
    trip_totals_by_name: dict[str, Decimal] = defaultdict(lambda: Decimal("0.00"))
    trip_order: list[str] = []

    def register_trip(name: str) -> None:
        if name not in trip_order:
            trip_order.append(name)

    if trip_expense_rows:
        hdr = find_header_row(
            trip_expense_rows,
            TRIP_EXPENSE_HEADER_ALIASES,
            required={"trip_name", "amount"},
        )
        if hdr is None:
            stats.warnings.append("未能识别旅行明细表头，已跳过旅行明细表")
        else:
            cols = map_headers(trip_expense_rows[hdr], TRIP_EXPENSE_HEADER_ALIASES)
            for row_num, row in enumerate(trip_expense_rows[hdr + 1 :], start=hdr + 2):
                if is_summary_or_empty_row(row, [cols.get("trip_name"), cols.get("amount")]):
                    stats.empty_rows_skipped += 1
                    continue

                tname = clean_text(cell_at(row, cols.get("trip_name")))
                occurred = parse_occurred_at(cell_at(row, cols.get("occurred_at")), tz)
                amount = parse_decimal_exact(cell_at(row, cols.get("amount")), scale=2)
                if not tname or occurred is None or amount is None or amount <= 0:
                    stats.warnings.append(f"旅行明细第 {row_num} 行字段无效，已跳过: {row[:6]}")
                    continue

                category = clean_text(cell_at(row, cols.get("category"))) or "📦其他支出"
                account = clean_text(cell_at(row, cols.get("account"))) or "默认账户"
                note = clean_text(cell_at(row, cols.get("note")))
                f_amt = parse_decimal_exact(cell_at(row, cols.get("foreign_amount")), scale=4)
                f_cur = clean_text(cell_at(row, cols.get("foreign_currency"))).upper()
                if f_amt is not None and f_amt <= 0:
                    f_amt = None
                    f_cur = ""
                if f_amt is None:
                    f_cur = ""
                if f_amt is not None and not f_cur:
                    stats.warnings.append(
                        f"旅行明细第 {row_num} 行存在外币金额 {f_amt} 但缺少外币币种，已忽略原币字段"
                    )
                    f_amt = None

                if f_cur:
                    accounts_currency.setdefault(account, f_cur)
                else:
                    accounts_currency.setdefault(account, "CNY")

                register_trip(tname)
                amount_str = format_cny(amount)
                foreign_amt_str = format_foreign(f_amt) if f_amt is not None else ""
                occurred_iso = occurred.isoformat()
                key = make_idempotency_key(
                    "num_te",
                    [tname, occurred_iso, category, amount_str, account, note, foreign_amt_str, f_cur],
                    trip_exp_seen,
                )
                exp_entry: dict[str, Any] = {
                    "occurredAt": occurred_iso,
                    "category": category,
                    "amountCny": amount_str,
                    "account": account,
                    "note": note,
                    "idempotencyKey": key,
                }
                if foreign_amt_str and f_cur:
                    exp_entry["foreignAmount"] = foreign_amt_str
                    exp_entry["foreignCurrency"] = f_cur

                trip_expenses_by_name[tname].append(exp_entry)
                trip_totals_by_name[tname] += amount

    for tname in trip_meta:
        register_trip(tname)
    for tname in settlements_by_trip:
        if tname not in trip_expenses_by_name:
            stats.warnings.append(
                f"主账存在旅行汇总行「{tname}」，但旅行明细表中未找到对应细项；仍会创建已结账旅行记录"
            )
        register_trip(tname)

    # 4. Assemble trips with split reimbursement reconciliation
    trips_payload: list[dict[str, Any]] = []
    local_trips: dict[str, dict[str, Any]] = {}

    for tname in trip_order:
        expenses = trip_expenses_by_name.get(tname, [])
        total_dec = trip_totals_by_name.get(tname, Decimal("0.00"))
        meta = trip_meta.get(tname, {})
        settlement_raw = settlements_by_trip.get(tname)

        trip_obj: dict[str, Any] = {
            "name": tname,
            "note": meta.get("note", ""),
            "expenses": expenses,
        }

        if settlement_raw is not None:
            settled_dec = Decimal(settlement_raw["settlementAmountCny"])
            split_dec = Decimal("0.00")
            split_note = ""
            if total_dec >= settled_dec:
                split_dec = total_dec - settled_dec
                if split_dec > 0:
                    split_note = "同行分摊返还（历史导入自动核算）"
            else:
                stats.warnings.append(
                    f"旅行「{tname}」明细合计 ¥{format_cny(total_dec)} 小于主账汇总 ¥{format_cny(settled_dec)}，已保留历史入账金额"
                )
            trip_obj["status"] = "settled"
            trip_obj["settlement"] = {
                "occurredAt": settlement_raw["occurredAt"],
                "category": settlement_raw["category"],
                "note": settlement_raw["note"],
                "settlementAmountCny": format_cny(settled_dec),
                "splitReimbursementCny": format_cny(split_dec),
                "splitNote": split_note,
            }
            local_trips[tname] = {
                "status": "settled",
                "expenseCount": len(expenses),
                "totalCny": format_cny(total_dec),
                "splitReimbursementCny": format_cny(split_dec),
                "settlementAmountCny": format_cny(settled_dec),
            }
        else:
            trip_obj["status"] = "ongoing"
            local_trips[tname] = {
                "status": "ongoing",
                "expenseCount": len(expenses),
                "totalCny": format_cny(total_dec),
                "splitReimbursementCny": "0.00",
                "settlementAmountCny": None,
            }

        trips_payload.append(trip_obj)

    # 5. Compute expected monthly main-ledger reconciliation totals
    local_monthly: dict[tuple[int, int], dict[str, Any]] = {}

    def add_monthly(ts: dt.datetime, direction: str, amt: Decimal) -> None:
        ym = (ts.year, ts.month)
        bucket = local_monthly.setdefault(
            ym,
            {"income": Decimal("0.00"), "expense": Decimal("0.00"), "count": 0},
        )
        bucket[direction] += amt
        bucket["count"] += 1

    for tx in normal_transactions:
        ts = dt.datetime.fromisoformat(tx["occurredAt"]).astimezone(tz)
        add_monthly(ts, tx["direction"], Decimal(tx["amountCny"]))

    for trip_obj in trips_payload:
        if "settlement" in trip_obj:
            s = trip_obj["settlement"]
            ts = dt.datetime.fromisoformat(s["occurredAt"]).astimezone(tz)
            add_monthly(ts, "expense", Decimal(s["settlementAmountCny"]))

    formatted_monthly: dict[tuple[int, int], dict[str, Any]] = {}
    for ym, b in sorted(local_monthly.items()):
        formatted_monthly[ym] = {
            "year": ym[0],
            "month": ym[1],
            "incomeCny": format_cny(b["income"]),
            "expenseCny": format_cny(b["expense"]),
            "balanceCny": format_cny(b["income"] - b["expense"]),
            "count": b["count"],
        }

    bundle: dict[str, Any] = {
        "accounts": [
            {"name": name, "defaultCurrency": cur}
            for name, cur in accounts_currency.items()
        ],
        "transactions": normal_transactions,
        "trips": trips_payload,
    }
    if book_name or tracking_start_date:
        settings: dict[str, str] = {}
        if book_name:
            settings["bookName"] = book_name
        if tracking_start_date:
            settings["trackingStartDate"] = tracking_start_date
        bundle["settings"] = settings

    return ParsedLedger(
        bundle=bundle,
        local_monthly=formatted_monthly,
        local_trips=local_trips,
        stats=stats,
    )


def find_header_row(
    rows: list[list[Any]], aliases: dict[str, set[str]], required: set[str], max_scan: int = 10
) -> int | None:
    for idx, row in enumerate(rows[:max_scan]):
        mapped = map_headers(row, aliases)
        if required.issubset(mapped.keys()):
            return idx
    return None


@dataclass
class TableBlock:
    sheet_name: str
    table_name: str
    matrix: list[list[Any]]


def is_summary_table_name(table_name: str) -> bool:
    low = clean_text(table_name).lower()
    return "汇总" in low or "总览" in low or "summary" in low


def is_detail_table_name(table_name: str) -> bool:
    low = clean_text(table_name).lower()
    return "明细" in low or "detail" in low or "expense" in low or "流水" in low


def select_tables_from_sheets(
    tables: list[TableBlock], tx_sheet_hint: str = "", trip_sheet_hint: str = ""
) -> tuple[list[list[Any]], list[list[Any]] | None, list[list[Any]] | None, list[str]]:
    """Select main transactions, trip expenses, and trip summary matrices from workbook tables."""
    tx_rows: list[list[Any]] | None = None
    trip_expense_tables: list[TableBlock] = []
    trip_summary_rows: list[list[Any]] | None = None
    diagnostics: list[str] = []

    def is_trip_sheet(sname: str) -> bool:
        if trip_sheet_hint:
            return sname == trip_sheet_hint
        return "旅行" in sname or "trip" in sname.lower()

    def is_tx_sheet(sname: str) -> bool:
        if tx_sheet_hint:
            return sname == tx_sheet_hint
        return "交易" in sname or "流水" in sname or "transaction" in sname.lower()

    # Pass 1: Identify trip summary tables & trip expense detail tables in trip sheets
    for blk in tables:
        if not blk.matrix:
            continue
        if not is_trip_sheet(blk.sheet_name):
            continue

        hdr_full = find_header_row(
            blk.matrix, TRIP_EXPENSE_HEADER_ALIASES, required={"trip_name", "occurred_at", "amount"}
        )
        hdr_cat = find_header_row(
            blk.matrix, TRIP_EXPENSE_HEADER_ALIASES, required={"trip_name", "category", "amount"}
        )
        hdr_no_trip = find_header_row(
            blk.matrix, TX_HEADER_ALIASES, required={"occurred_at", "amount"}
        )
        hdr_sum = find_header_row(
            blk.matrix, TRIP_SUMMARY_HEADER_ALIASES, required={"trip_name"}
        )

        # Explicitly recognize summary tables FIRST so they never hijack trip_expense_rows.
        if is_summary_table_name(blk.table_name) and hdr_full is None:
            if trip_summary_rows is None and hdr_sum is not None:
                trip_summary_rows = blk.matrix
            continue

        # Expense detail table with explicit trip_name column
        if hdr_full is not None or hdr_cat is not None:
            trip_expense_tables.append(blk)
            continue

        # Detail table explicitly named "明细" with at least trip_name + amount
        if is_detail_table_name(blk.table_name):
            if (
                find_header_row(
                    blk.matrix, TRIP_EXPENSE_HEADER_ALIASES, required={"trip_name", "amount"}
                )
                is not None
            ):
                trip_expense_tables.append(blk)
                continue

        # Per-trip detail table where the table name itself is the trip name (no trip_name column)
        norm_tname = re.sub(r"\s+", "", clean_text(blk.table_name)).lower()
        if hdr_no_trip is not None and not is_summary_table_name(blk.table_name) and norm_tname not in GENERIC_TABLE_NAMES:
            # Synthesize a prepended trip_name column using the table name
            header_row = ["旅行名称", *blk.matrix[hdr_no_trip]]
            augmented = [header_row]
            for r in blk.matrix[hdr_no_trip + 1 :]:
                augmented.append([clean_text(blk.table_name), *r])
            trip_expense_tables.append(TableBlock(blk.sheet_name, blk.table_name, augmented))
            continue

        # Fallback: non-detail table with trip_name column is treated as summary metadata
        if trip_summary_rows is None and hdr_sum is not None:
            trip_summary_rows = blk.matrix

    # Pass 2: Main transactions table
    for blk in tables:
        if not blk.matrix:
            continue
        if tx_rows is None and is_tx_sheet(blk.sheet_name):
            if (
                find_header_row(
                    blk.matrix, TX_HEADER_ALIASES, required={"occurred_at", "amount"}
                )
                is not None
            ):
                tx_rows = blk.matrix
                break

    # Pass 3: Fallback scan across ALL sheets if trip expenses weren't found yet
    if not trip_expense_tables:
        for blk in tables:
            if not blk.matrix or blk.matrix is tx_rows or is_summary_table_name(blk.table_name):
                continue
            if (
                find_header_row(
                    blk.matrix,
                    TRIP_EXPENSE_HEADER_ALIASES,
                    required={"trip_name", "occurred_at", "amount"},
                )
                is not None
            ):
                trip_expense_tables.append(blk)

    # Pass 4: Fallback scan for main transactions if sheet names differed from defaults
    if tx_rows is None:
        trip_matrices = {id(b.matrix) for b in trip_expense_tables}
        for blk in tables:
            if not blk.matrix or id(blk.matrix) in trip_matrices:
                continue
            if (
                find_header_row(
                    blk.matrix, TX_HEADER_ALIASES, required={"occurred_at", "amount"}
                )
                is not None
                and find_header_row(
                    blk.matrix,
                    TRIP_EXPENSE_HEADER_ALIASES,
                    required={"trip_name", "occurred_at", "amount"},
                )
                is None
            ):
                tx_rows = blk.matrix
                break

    if tx_rows is None:
        raise ValueError("在 .numbers 工作簿中未找到交易流水表，请使用 --tx-sheet 指定工作表名")

    # Merge one or multiple trip expense tables into a single canonical matrix
    trip_expense_rows: list[list[Any]] | None = None
    if len(trip_expense_tables) == 1:
        trip_expense_rows = trip_expense_tables[0].matrix
    elif len(trip_expense_tables) > 1:
        canonical_header = ["旅行名称", "日期", "类别", "金额", "账户", "备注", "对手金额", "对手币种"]
        merged: list[list[Any]] = [canonical_header]
        for blk in trip_expense_tables:
            hdr = find_header_row(
                blk.matrix, TRIP_EXPENSE_HEADER_ALIASES, required={"trip_name", "amount"}
            )
            if hdr is None:
                continue
            cols = map_headers(blk.matrix[hdr], TRIP_EXPENSE_HEADER_ALIASES)
            for row in blk.matrix[hdr + 1 :]:
                merged.append(
                    [
                        cell_at(row, cols.get("trip_name")),
                        cell_at(row, cols.get("occurred_at")),
                        cell_at(row, cols.get("category")),
                        cell_at(row, cols.get("amount")),
                        cell_at(row, cols.get("account")),
                        cell_at(row, cols.get("note")),
                        cell_at(row, cols.get("foreign_amount")),
                        cell_at(row, cols.get("foreign_currency")),
                    ]
                )
        trip_expense_rows = merged

    for blk in tables:
        first_non_empty = next(
            ([clean_text(c) for c in r if clean_text(c)] for r in blk.matrix[:5] if any(clean_text(c) for c in r)),
            [],
        )
        diagnostics.append(
            f"工作表「{blk.sheet_name}」/ 表格「{blk.table_name}」({len(blk.matrix)} 行) 首行表头: {first_non_empty[:10]}"
        )

    return tx_rows, trip_expense_rows, trip_summary_rows, diagnostics


CANONICAL_TX_FIELDS = [
    ("occurred_at", "日期"),
    ("direction", "类型"),
    ("category", "类别"),
    ("amount", "金额"),
    ("account", "账户"),
    ("note", "备注"),
    ("foreign_amount", "对手金额"),
    ("foreign_currency", "对手币种"),
]

CANONICAL_TRIP_EXP_FIELDS = [
    ("trip_name", "旅行名称"),
    ("occurred_at", "日期"),
    ("category", "类别"),
    ("amount", "金额"),
    ("account", "账户"),
    ("note", "备注"),
    ("foreign_amount", "对手金额"),
    ("foreign_currency", "对手币种"),
]

CANONICAL_TRIP_SUM_FIELDS = [
    ("trip_name", "旅行名称"),
    ("status", "状态"),
    ("note", "备注"),
]


def normalize_matrix_rows(
    matrix: list[list[Any]] | None,
    aliases: dict[str, set[str]],
    required: set[str],
    canonical_fields: list[tuple[str, str]],
) -> list[list[Any]]:
    """Extract data rows normalized into canonical column order based on each table's own header."""
    if not matrix:
        return []
    hdr = find_header_row(matrix, aliases, required=required)
    if hdr is None:
        return []
    cols = map_headers(matrix[hdr], aliases)
    out: list[list[Any]] = []
    for row in matrix[hdr + 1 :]:
        out.append([cell_at(row, cols.get(field_key)) for field_key, _ in canonical_fields])
    return out


def merge_multi_workbook_tables(
    workbooks: list[tuple[list[list[Any]], list[list[Any]] | None, list[list[Any]] | None]],
) -> tuple[list[list[Any]], list[list[Any]] | None, list[list[Any]] | None]:
    """Normalize and merge transactions, trip expenses, and trip summaries across multiple workbooks."""
    merged_tx: list[list[Any]] = [[label for _, label in CANONICAL_TX_FIELDS]]
    merged_trip_exp: list[list[Any]] = [[label for _, label in CANONICAL_TRIP_EXP_FIELDS]]
    merged_trip_sum: list[list[Any]] = [[label for _, label in CANONICAL_TRIP_SUM_FIELDS]]

    for tx_rows, trip_exp_rows, trip_sum_rows in workbooks:
        merged_tx.extend(
            normalize_matrix_rows(
                tx_rows,
                TX_HEADER_ALIASES,
                required={"occurred_at", "amount"},
                canonical_fields=CANONICAL_TX_FIELDS,
            )
        )
        merged_trip_exp.extend(
            normalize_matrix_rows(
                trip_exp_rows,
                TRIP_EXPENSE_HEADER_ALIASES,
                required={"trip_name", "amount"},
                canonical_fields=CANONICAL_TRIP_EXP_FIELDS,
            )
        )
        merged_trip_sum.extend(
            normalize_matrix_rows(
                trip_sum_rows,
                TRIP_SUMMARY_HEADER_ALIASES,
                required={"trip_name"},
                canonical_fields=CANONICAL_TRIP_SUM_FIELDS,
            )
        )

    return (
        merged_tx,
        merged_trip_exp if len(merged_trip_exp) > 1 else None,
        merged_trip_sum if len(merged_trip_sum) > 1 else None,
    )


def load_numbers_tables(
    numbers_path: Path, tx_sheet_hint: str = "", trip_sheet_hint: str = ""
) -> tuple[list[list[Any]], list[list[Any]] | None, list[list[Any]] | None, list[str]]:
    try:
        from numbers_parser import Document  # type: ignore
    except ImportError as exc:
        raise RuntimeError(
            "缺少 numbers-parser 依赖，请使用 `uv run --with numbers-parser scripts/import_numbers.py ...` 运行"
        ) from exc

    doc = Document(str(numbers_path))
    blocks: list[TableBlock] = []
    for sheet in doc.sheets:
        sname = clean_text(sheet.name)
        for table in sheet.tables:
            tname = clean_text(table.name)
            matrix = [list(r) for r in table.rows(values_only=True)]
            if matrix:
                blocks.append(TableBlock(sname, tname, matrix))

    tx_rows, trip_exp_rows, trip_sum_rows, diag = select_tables_from_sheets(
        blocks, tx_sheet_hint=tx_sheet_hint, trip_sheet_hint=trip_sheet_hint
    )
    prefixed_diag = [f"[{numbers_path.name}] {line}" for line in diag]
    return tx_rows, trip_exp_rows, trip_sum_rows, prefixed_diag


def post_import_bundle(api_base: str, token: str, bundle: dict[str, Any]) -> dict[str, Any]:
    url = api_base.rstrip("/") + "/api/v1/import/bundle"
    body = json.dumps(bundle, ensure_ascii=False).encode("utf-8")
    req = urllib.request.Request(
        url,
        data=body,
        method="POST",
        headers={
            "Content-Type": "application/json; charset=utf-8",
            "Authorization": f"Bearer {token}",
        },
    )
    try:
        with urllib.request.urlopen(req, timeout=120) as resp:
            return json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"导入 API 返回 HTTP {exc.code}: {detail}") from exc


def reconcile_import(
    parsed: ParsedLedger, remote: dict[str, Any], *, strict_full: bool = False
) -> tuple[list[str], list[str]]:
    """Reconcile parsed ledger against backend database totals.

    Returns (mismatches, notes). By default allows extra historical months/trips
    already in the database from previously imported yearly files (reported as notes);
    set strict_full=True to require an exact 1:1 full-database match.
    """
    mismatches: list[str] = []
    notes: list[str] = []

    remote_monthly = {
        (int(row["year"]), int(row["month"])): row
        for row in remote.get("monthlyReconcile", [])
    }
    extra_months: list[str] = []
    all_months = sorted(set(parsed.local_monthly.keys()) | set(remote_monthly.keys()))
    for ym in all_months:
        loc = parsed.local_monthly.get(ym)
        rem = remote_monthly.get(ym)
        if loc is None:
            if strict_full:
                mismatches.append(f"月份 {ym[0]}-{ym[1]:02d}：数据库多出 {rem}")
            else:
                extra_months.append(f"{ym[0]}-{ym[1]:02d}")
            continue
        if rem is None:
            mismatches.append(f"月份 {ym[0]}-{ym[1]:02d}：数据库缺失本地数据 {loc}")
            continue
        for field_name in ("incomeCny", "expenseCny", "balanceCny", "count"):
            if loc[field_name] != rem[field_name]:
                mismatches.append(
                    f"月份 {ym[0]}-{ym[1]:02d} {field_name} 不一致：本地={loc[field_name]} 数据库={rem[field_name]}"
                )

    if extra_months:
        notes.append(
            f"数据库中另有 {len(extra_months)} 个其他月份记录（如此前导入的其他年份：{', '.join(extra_months[:6])}{' 等' if len(extra_months) > 6 else ''}），已原样保留"
        )

    remote_trips = {row["name"]: row for row in remote.get("tripReconcile", [])}
    extra_trips: list[str] = []
    all_trips = sorted(set(parsed.local_trips.keys()) | set(remote_trips.keys()))
    for tname in all_trips:
        loc = parsed.local_trips.get(tname)
        rem = remote_trips.get(tname)
        if loc is None:
            if strict_full:
                mismatches.append(f"旅行「{tname}」：数据库多出 {rem}")
            else:
                extra_trips.append(tname)
            continue
        if rem is None:
            mismatches.append(f"旅行「{tname}」：数据库缺失本地数据 {loc}")
            continue
        for field_name in ("status", "expenseCount", "totalCny", "splitReimbursementCny", "settlementAmountCny"):
            if loc.get(field_name) != rem.get(field_name):
                mismatches.append(
                    f"旅行「{tname}」{field_name} 不一致：本地={loc.get(field_name)} 数据库={rem.get(field_name)}"
                )

    if extra_trips:
        notes.append(
            f"数据库中另有 {len(extra_trips)} 次其他历史旅行记录（如此前导入的其他年份），已原样保留"
        )

    return mismatches, notes


def print_local_report(parsed: ParsedLedger) -> None:
    tx_count = len(parsed.bundle["transactions"])
    trip_count = len(parsed.bundle["trips"])
    trip_exp_count = sum(len(t["expenses"]) for t in parsed.bundle["trips"])
    print(f"\n=== 清洗结果汇总 ===")
    print(
        f"主账普通流水: {tx_count} 笔 | 旅行: {trip_count} 次 | 旅行明细: {trip_exp_count} 笔 | "
        f"跳过空/汇总行: {parsed.stats.empty_rows_skipped}"
    )

    if parsed.stats.warnings:
        print(f"\n[警告] 共 {len(parsed.stats.warnings)} 条：")
        for w in parsed.stats.warnings[:20]:
            print(f"  - {w}")
        if len(parsed.stats.warnings) > 20:
            print(f"  ... 其余 {len(parsed.stats.warnings) - 20} 条已省略")

    print("\n--- 逐月主账对账预览 ---")
    print(f"{'年月':<10} {'笔数':>6} {'收入(CNY)':>14} {'支出(CNY)':>14} {'结余(CNY)':>14}")
    for ym, row in parsed.local_monthly.items():
        print(
            f"{ym[0]}-{ym[1]:02d}    {row['count']:>6} {row['incomeCny']:>14} {row['expenseCny']:>14} {row['balanceCny']:>14}"
        )

    if parsed.local_trips:
        print("\n--- 逐旅行对账预览 ---")
        print(f"{'旅行名称':<20} {'状态':<8} {'笔数':>5} {'总花费':>12} {'同行分摊':>12} {'入主账净额':>12}")
        for name, row in parsed.local_trips.items():
            settled = row["settlementAmountCny"] or "-"
            print(
                f"{name:<20} {row['status']:<8} {row['expenseCount']:>5} "
                f"{row['totalCny']:>12} {row['splitReimbursementCny']:>12} {settled:>12}"
            )


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="解析、清洗并幂等导入一个或多个 Apple Numbers 历史账本至 Kakeibo"
    )
    parser.add_argument(
        "numbers_files",
        type=Path,
        nargs="+",
        help="一个或多个本地 .numbers 账本文件路径（例如 2025.numbers 2026.numbers）",
    )
    parser.add_argument(
        "--api-base",
        default=os.environ.get("KAKEIBO_API_BASE", "http://127.0.0.1:9310"),
        help="Kakeibo 后端地址（默认 http://127.0.0.1:9310）",
    )
    parser.add_argument(
        "--token",
        default=os.environ.get("ADMIN_TOKEN", ""),
        help="ADMIN_TOKEN（也可通过环境变量 ADMIN_TOKEN 提供）",
    )
    parser.add_argument("--tx-sheet", default="", help="可选：交易流水工作表名称")
    parser.add_argument("--trip-sheet", default="", help="可选：旅行工作表名称")
    parser.add_argument(
        "--trip-summary-account",
        default="旅行汇总",
        help="主账中标识旅行结账汇总行的账户名（默认：旅行汇总）",
    )
    parser.add_argument("--book-name", default="", help="可选：覆盖账本名称")
    parser.add_argument("--tracking-start-date", default="", help="可选：覆盖记账起始日 YYYY-MM-DD")
    parser.add_argument("--dry-run", action="store_true", help="仅解析与打印对账报告，不调用后端导入")
    parser.add_argument("--inspect", action="store_true", help="打印工作簿所有工作表/表名及表头列名（不含数据行）用于排查识别问题")
    parser.add_argument(
        "--strict-full-reconcile",
        action="store_true",
        help="严格全库对账（若数据库存在不在本次文件内的其他年份/旅行也视为不一致）",
    )
    parser.add_argument("--dump-json", type=Path, default=None, help="可选：将清洗后的 bundle 导出到指定 JSON 文件")

    args = parser.parse_args(argv)
    seen_paths: set[Path] = set()
    for path in args.numbers_files:
        if not path.is_file():
            print(f"错误：文件不存在: {path}", file=sys.stderr)
            return 2
        resolved = path.resolve()
        if resolved in seen_paths:
            print(
                f"错误：检测到重复传入同一文件: {path}（为防止金额翻倍已中止，请核对文件路径）",
                file=sys.stderr,
            )
            return 2
        seen_paths.add(resolved)

    loaded_workbooks: list[tuple[list[list[Any]], list[list[Any]] | None, list[list[Any]] | None]] = []
    all_diagnostics: list[str] = []
    for path in args.numbers_files:
        tx_rows, trip_exp_rows, trip_sum_rows, diag = load_numbers_tables(
            path, tx_sheet_hint=args.tx_sheet, trip_sheet_hint=args.trip_sheet
        )
        loaded_workbooks.append((tx_rows, trip_exp_rows, trip_sum_rows))
        all_diagnostics.extend(diag)

    if args.inspect:
        print("=== 工作簿表结构诊断（仅表头）===")
        for line in all_diagnostics:
            print(f"  - {line}")
        return 0

    if len(loaded_workbooks) == 1:
        tx_rows, trip_exp_rows, trip_sum_rows = loaded_workbooks[0]
    else:
        tx_rows, trip_exp_rows, trip_sum_rows = merge_multi_workbook_tables(loaded_workbooks)

    parsed = parse_tabular_ledger(
        tx_rows,
        trip_exp_rows,
        trip_sum_rows,
        trip_summary_account=args.trip_summary_account,
        book_name=args.book_name,
        tracking_start_date=args.tracking_start_date,
    )

    print_local_report(parsed)
    trip_exp_total = sum(len(t["expenses"]) for t in parsed.bundle["trips"])
    if trip_exp_total == 0:
        print("\n[提示] 未解析到任何旅行明细行。当前工作簿表格结构如下（仅表头）：")
        for line in all_diagnostics:
            print(f"  - {line}")

    if args.dump_json is not None:
        args.dump_json.write_text(
            json.dumps(parsed.bundle, ensure_ascii=False, indent=2), encoding="utf-8"
        )
        print(f"\n已写入清洗后 bundle JSON: {args.dump_json}")

    if args.dry_run:
        print("\n[dry-run] 已完成本地解析与核对，未向后端写入数据。")
        return 0

    if not args.token.strip():
        print("错误：非 --dry-run 模式必须通过 --token 或环境变量 ADMIN_TOKEN 提供管理密钥", file=sys.stderr)
        return 2

    remote = post_import_bundle(args.api_base, args.token.strip(), parsed.bundle)
    print("\n=== 后端导入结果 ===")
    print(
        f"新增分类: {remote['categoriesCreated']} | 新增账户: {remote['accountsCreated']} | "
        f"主流水写入: {remote['transactionsInserted']}（跳过幂等重复: {remote['transactionsSkipped']}） | "
        f"旅行创建: {remote['tripsCreated']} | 旅行明细写入: {remote['tripExpensesInserted']}（跳过: {remote['tripExpensesSkipped']}） | "
        f"完成结账: {remote['tripsSettled']}"
    )

    mismatches, notes = reconcile_import(
        parsed, remote, strict_full=args.strict_full_reconcile
    )
    for note in notes:
        print(f"\n[提示] {note}")
    if mismatches:
        print("\n[FAIL] 导入后对账存在差异：", file=sys.stderr)
        for msg in mismatches:
            print(f"  - {msg}", file=sys.stderr)
        return 1

    print("\n[PASS] 本次导入涉及的逐月主账与逐旅行金额 100% 精确对账一致！")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
