#!/usr/bin/env python3
# /// script
# requires-python = ">=3.10"
# dependencies = [
#   "openpyxl>=3.1",
# ]
# ///
"""One-time withdrawal_summary.xlsx -> Kakeibo Offramp migration & reconciliation CLI.

Usage:
  # Parse and inspect locally without calling API
  uv run --with openpyxl scripts/import_withdrawal.py /path/to/withdrawal_summary.xlsx --dry-run

  # Import into Kakeibo (replace existing offramp data) and verify exact parity against Excel
  uv run --with openpyxl scripts/import_withdrawal.py /path/to/withdrawal_summary.xlsx \
    --api-base http://127.0.0.1:9310 --token "$ADMIN_TOKEN" --replace

Privacy notice:
  Never commit personal .xlsx files or dumped JSON files to Git.
"""

from __future__ import annotations

import argparse
import datetime as dt
import json
import os
import re
import sys
import urllib.error
import urllib.request
from decimal import Decimal, InvalidOperation, ROUND_HALF_UP
from pathlib import Path
from typing import Any

LEDGER_COUNT_RE = re.compile(r"记账本\s*(\d+)\s*笔")

ROUTE_TYPE_MAP = {
    "先到HKD": "to_hkd",
    "直出CNY": "direct_cny",
    "直刷CNY": "direct_card_cny",
}

RECORD_STATUS_MAP = {
    "已完成": "completed",
    "只到HKD": "hkd_only",
    "在途": "in_transit",
    "作废": "void",
}

HKD_ENTRY_MODE_MAP = {
    "": "auto",
    "自动": "auto",
    "原批次": "pinned",
    "待核": "pending_audit",
    "不计入": "excluded",
}

HKD_USAGE_TYPE_MAP = {
    "刷卡消费": "card_spend",
    "换成CNY": "fx_to_cny",
    "计划换汇": "planned_fx",
}

CHANNEL_ALIAS_MAP = {
    "汇丰": "HSBC",
    "中银香港": "BOCHK",
}


def clean_text(val: Any) -> str:
    if val is None:
        return ""
    return str(val).replace("\u200b", "").replace("\ufeff", "").strip()


def to_decimal(val: Any) -> Decimal | None:
    if val is None or isinstance(val, bool):
        return None
    if isinstance(val, Decimal):
        return val if val.is_finite() else None
    if isinstance(val, (int, float)):
        try:
            d = Decimal(str(val))
            return d if d.is_finite() else None
        except InvalidOperation:
            return None
    s = clean_text(val).lstrip("¥￥").replace(",", "").strip()
    if not s:
        return None
    try:
        d = Decimal(s)
        return d if d.is_finite() else None
    except InvalidOperation:
        return None


def fmt_dec(val: Any, scale: int) -> str | None:
    d = to_decimal(val)
    if d is None:
        return None
    q = Decimal("1").scaleb(-scale)
    return f"{d.quantize(q, rounding=ROUND_HALF_UP):.{scale}f}"


def fmt_date(val: Any) -> str:
    if val is None:
        return ""
    if isinstance(val, dt.datetime):
        return val.date().isoformat()
    if isinstance(val, dt.date):
        return val.isoformat()
    s = clean_text(val)
    if len(s) >= 10 and re.match(r"^\d{4}-\d{2}-\d{2}$", s[:10]):
        return s[:10]
    return ""


def fmt_period_or_date(val: Any) -> str:
    if val is None:
        return ""
    if isinstance(val, dt.datetime):
        return val.date().isoformat()
    if isinstance(val, dt.date):
        return val.isoformat()
    s = clean_text(val)
    if re.fullmatch(r"\d{4}-\d{2}", s):
        return s
    if len(s) >= 10 and re.match(r"^\d{4}-\d{2}-\d{2}", s):
        return s[:10]
    return s


def extract_ledger_count(note: str) -> int | None:
    m = LEDGER_COUNT_RE.search(note)
    if not m:
        return None
    return int(m.group(1))


def parse_workbook(path: Path) -> tuple[dict[str, Any], dict[str, Any]]:
    import openpyxl

    wb = openpyxl.load_workbook(path, data_only=True)
    return parse_workbook_object(wb)


def parse_workbook_object(wb: Any) -> tuple[dict[str, Any], dict[str, Any]]:
    # 1. Settings & expected summary metrics from 汇总
    ws_sum = wb["汇总"]
    monthly_allowance = fmt_dec(ws_sum["C9"].value, 2) or "200.00"
    expected_summary = {
        "poolAvgCostCnyPerUsdt": fmt_dec(ws_sum["A6"].value, 6),
        "holdingUsdt": fmt_dec(ws_sum["D6"].value, 4),
        "holdingCostCny": fmt_dec(ws_sum["G6"].value, 2),
        "realizedCostDiffCny": fmt_dec(ws_sum["J6"].value, 2),
        "totalAllowanceCny": fmt_dec(ws_sum["G9"].value, 2),
        "remainingAllowanceCny": fmt_dec(ws_sum["L9"].value, 2),
        "totalInvestedCny": fmt_dec(ws_sum["E20"].value, 2),
        "totalPurchasedUsdt": fmt_dec(ws_sum["E21"].value, 4),
        "totalBatchOutUsdt": fmt_dec(ws_sum["E22"].value, 4),
        "totalCashbackHkd": fmt_dec(ws_sum["E24"].value, 2),
        "realizedCny": fmt_dec(ws_sum["K19"].value, 2),
        "totalRealizedCostCny": fmt_dec(ws_sum["K20"].value, 2),
        "closedOfframpRate": fmt_dec(ws_sum["K21"].value, 6),
        "conservationDiffCny": fmt_dec(ws_sum["K22"].value, 6),
        "hkdPoolRemainingHkd": fmt_dec(ws_sum["D14"].value, 2),
        "hkdPoolRemainingCost": fmt_dec(ws_sum["I14"].value, 2),
        "inTransitUsdt": fmt_dec(ws_sum["D15"].value, 3),
        "inTransitCostCny": fmt_dec(ws_sum["I15"].value, 2),
    }

    # 2. Channels & Cashback Rules from 参数
    ws_param = wb["参数"]
    channels = [
        {"code": "ZA", "name": "ZA Bank", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "sortOrder": 10},
        {"code": "HSBC", "name": "HSBC", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "sortOrder": 20},
        {"code": "BOCHK", "name": "BOCHK", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "sortOrder": 30},
        {"code": "ether.fi", "name": "ether.fi", "usageScope": "usdt", "currency": "USDC", "syncCurrencies": "USD,USDC,USDT", "sortOrder": 40},
    ]
    cashback_rules: list[dict[str, Any]] = []
    for r in range(14, 18):
        ch_raw = clean_text(ws_param.cell(r, 1).value)
        rate_str = fmt_dec(ws_param.cell(r, 2).value, 6)
        if not ch_raw or rate_str is None:
            continue
        ch_code = CHANNEL_ALIAS_MAP.get(ch_raw, ch_raw)
        cashback_rules.append({
            "channelCode": ch_code,
            "effectiveDate": "2000-01-01",
            "rate": rate_str,
            "note": "从参数表导入",
        })
    for r in range(20, 61):
        eff = fmt_date(ws_param.cell(r, 1).value)
        rate_str = fmt_dec(ws_param.cell(r, 2).value, 6)
        if not eff or rate_str is None:
            continue
        cashback_rules.append({
            "channelCode": "ether.fi",
            "effectiveDate": eff,
            "rate": rate_str,
            "note": "从参数表导入",
        })

    # 3. Cost Periods from 成本池
    ws_cost = wb["成本池"]
    cost_periods: list[dict[str, Any]] = []
    for r in range(2, ws_cost.max_row + 1):
        code = clean_text(ws_cost.cell(r, 1).value)
        if not code:
            continue
        item: dict[str, Any] = {
            "periodCode": code,
            "investedCny": fmt_dec(ws_cost.cell(r, 2).value, 2) or "0.00",
            "purchasedUsdt": fmt_dec(ws_cost.cell(r, 3).value, 4) or "0.0000",
            "note": clean_text(ws_cost.cell(r, 11).value),
        }
        manual_cost = fmt_dec(ws_cost.cell(r, 8).value, 6)
        if manual_cost is not None:
            item["manualOutCost"] = manual_cost
        cost_periods.append(item)

    # 4. Batches from 明细
    ws_detail = wb["明细"]
    batches: list[dict[str, Any]] = []
    for r in range(2, ws_detail.max_row + 1):
        batch_code = clean_text(ws_detail.cell(r, 1).value)
        if not batch_code:
            continue
        route_source = clean_text(ws_detail.cell(r, 3).value)
        route_type_cn = clean_text(ws_detail.cell(r, 4).value)
        status_cn = clean_text(ws_detail.cell(r, 5).value)
        platform = "Kraken -> Wise" if route_source in ("EUR路", "GBP路") else route_source
        b: dict[str, Any] = {
            "batchCode": batch_code,
            "withdrawalDate": fmt_date(ws_detail.cell(r, 2).value),
            "routeSource": route_source,
            "routeType": ROUTE_TYPE_MAP.get(route_type_cn, route_type_cn),
            "recordStatus": RECORD_STATUS_MAP.get(status_cn, status_cn),
            "platform": platform,
            "startUsdt": fmt_dec(ws_detail.cell(r, 7).value, 4),
            "costPeriodCode": clean_text(ws_detail.cell(r, 8).value),
            "krakenCurrency": clean_text(ws_detail.cell(r, 10).value),
            "note": clean_text(ws_detail.cell(r, 6).value),
        }
        for col_idx, field_name in [
            (11, "krakenGrossAmount"),
            (12, "krakenTradeFee"),
            (13, "krakenWithdrawFee"),
            (14, "wiseDepositAmount"),
            (16, "wiseArrivalAmount"),
            (17, "wiseFee"),
        ]:
            val_str = fmt_dec(ws_detail.cell(r, col_idx).value, 4)
            if val_str is not None:
                b[field_name] = val_str
        eff_pool = fmt_date(ws_detail.cell(r, 38).value)  # AL col
        if eff_pool:
            b["effectivePoolDate"] = eff_pool
        batches.append(b)

    # 5. Legacy pending-audit notes from 资金池!B22:G26
    audit_notes: dict[str, str] = {}
    if "资金池" in wb.sheetnames:
        ws_pool = wb["资金池"]
        for r in range(22, 30):
            code = clean_text(ws_pool.cell(r, 2).value)
            if code.startswith("HK-"):
                note = clean_text(ws_pool.cell(r, 7).value)
                if note:
                    audit_notes[code] = note

    # 6. HKD Usages from HKD去向
    ws_hkd = wb["HKD去向"]
    hkd_usages: list[dict[str, Any]] = []
    for r in range(2, ws_hkd.max_row + 1):
        seq_raw = ws_hkd.cell(r, 19).value  # S col
        has_core = any(ws_hkd.cell(r, c).value is not None for c in range(1, 8))
        if not has_core:
            continue
        seq_no = int(seq_raw) if seq_raw is not None else len(hkd_usages) + 1
        usage_code = f"HK-{seq_no:04d}"
        mode_cn = clean_text(ws_hkd.cell(r, 1).value)
        entry_mode = HKD_ENTRY_MODE_MAP.get(mode_cn, mode_cn)
        type_cn = clean_text(ws_hkd.cell(r, 3).value)
        usage_type = HKD_USAGE_TYPE_MAP.get(type_cn, type_cn)
        ch_raw = clean_text(ws_hkd.cell(r, 4).value)
        ch_code = CHANNEL_ALIAS_MAP.get(ch_raw, ch_raw)
        note = clean_text(ws_hkd.cell(r, 16).value)  # P col
        pinned_batch = clean_text(ws_hkd.cell(r, 18).value)  # R col

        item = {
            "seqNo": seq_no,
            "entryMode": entry_mode,
            "periodInput": fmt_period_or_date(ws_hkd.cell(r, 2).value),
            "usageType": usage_type,
            "channelCode": ch_code,
            "pinnedBatchCode": pinned_batch,
            "note": note,
            "auditNote": audit_notes.get(usage_code, ""),
        }
        if (v := fmt_dec(ws_hkd.cell(r, 5).value, 2)) is not None:
            item["usedHkd"] = v
        if (v := fmt_dec(ws_hkd.cell(r, 6).value, 2)) is not None:
            item["spendCny"] = v
        if (v := fmt_dec(ws_hkd.cell(r, 7).value, 2)) is not None:
            item["fxReceivedCny"] = v

        # Historical locked cashback rate (AJ = col 36) for pinned card_spend
        if entry_mode == "pinned" and usage_type == "card_spend":
            locked_r = fmt_dec(ws_hkd.cell(r, 36).value, 6)
            if locked_r is not None:
                item["lockedCashbackRate"] = locked_r

        # Historical multi-batch pinned splits (X=24 supp qty, Y=25 primary qty, Z=26 supp batch)
        supp_qty = to_decimal(ws_hkd.cell(r, 24).value)
        prim_qty = to_decimal(ws_hkd.cell(r, 25).value)
        supp_batch = clean_text(ws_hkd.cell(r, 26).value)
        if entry_mode == "pinned" and supp_qty and supp_qty > 0 and supp_batch and pinned_batch and prim_qty and prim_qty > 0:
            item["pinnedSplits"] = [
                {"batchCode": pinned_batch, "allocatedHkd": f"{prim_qty:.2f}"},
                {"batchCode": supp_batch, "allocatedHkd": f"{supp_qty:.2f}"},
            ]

        tx_cnt = extract_ledger_count(note)
        if tx_cnt is not None:
            item["ledgerTxCount"] = tx_cnt
        hkd_usages.append(item)

    # 7. USDT Usages & Cashback Reconciliations from USDT去向
    ws_usdt = wb["USDT去向"]
    usdt_usages: list[dict[str, Any]] = []
    reconciliations: list[dict[str, Any]] = []
    for r in range(2, ws_usdt.max_row + 1):
        # Main USDT direct-spend rows (B..F)
        if any(ws_usdt.cell(r, c).value is not None for c in range(2, 7)):
            seq_raw = ws_usdt.cell(r, 26).value  # Z col
            seq_no = int(seq_raw) if seq_raw is not None else len(usdt_usages) + 1
            note = clean_text(ws_usdt.cell(r, 6).value)
            u_item: dict[str, Any] = {
                "seqNo": seq_no,
                "periodInput": fmt_period_or_date(ws_usdt.cell(r, 2).value),
                "channelCode": clean_text(ws_usdt.cell(r, 3).value) or "ether.fi",
                "spendCny": fmt_dec(ws_usdt.cell(r, 4).value, 2),
                "grossUsdc": fmt_dec(ws_usdt.cell(r, 5).value, 3),
                "note": note,
            }
            locked_flag = ws_usdt.cell(r, 38).value  # AL col
            locked_rate = fmt_dec(ws_usdt.cell(r, 43).value, 6)  # AQ col
            if locked_flag and locked_rate is not None:
                u_item["lockedCashbackRate"] = locked_rate
            tx_cnt = extract_ledger_count(note)
            if tx_cnt is not None:
                u_item["ledgerTxCount"] = tx_cnt
            usdt_usages.append(u_item)

        # Cashback reconciliation subtable (Q=17..W=23)
        rec_date = fmt_date(ws_usdt.cell(r, 17).value)
        if rec_date:
            rec_item: dict[str, Any] = {
                "channelCode": "ether.fi",
                "reconcileDate": rec_date,
                "appTotalCashbackUsd": fmt_dec(ws_usdt.cell(r, 18).value, 2) or "0.00",
                "redeemedUsdc": fmt_dec(ws_usdt.cell(r, 19).value, 2) or "0.00",
                "unredeemedUsd": fmt_dec(ws_usdt.cell(r, 20).value, 2) or "0.00",
                "note": "",
            }
            if (tok := fmt_dec(ws_usdt.cell(r, 23).value, 4)) is not None:
                rec_item["redeemedTokenQty"] = tok
            reconciliations.append(rec_item)

    payload = {
        "replaceExisting": False,
        "monthlyFxLossAllowanceCny": monthly_allowance,
        "channels": channels,
        "cashbackRules": cashback_rules,
        "costPeriods": cost_periods,
        "batches": batches,
        "hkdUsages": hkd_usages,
        "usdtUsages": usdt_usages,
        "reconciliations": reconciliations,
    }
    return payload, expected_summary


def post_import(api_base: str, token: str, payload: dict[str, Any]) -> dict[str, Any]:
    url = f"{api_base.rstrip('/')}/api/v1/offramp/import"
    data = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    headers = {"Content-Type": "application/json; charset=utf-8"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, data=data, headers=headers, method="POST")
    try:
        with urllib.request.urlopen(req, timeout=30) as resp:
            return json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        body = exc.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"HTTP {exc.code} from {url}: {body}") from exc


def compare_parity(expected: dict[str, Any], actual_overview: dict[str, Any]) -> list[str]:
    mismatches: list[str] = []
    for key, exp_val in expected.items():
        if exp_val is None:
            continue
        act_val = actual_overview.get(key)
        exp_dec = to_decimal(exp_val)
        act_dec = to_decimal(act_val)
        if exp_dec is None or act_dec is None:
            if str(exp_val) != str(act_val):
                mismatches.append(f"{key}: excel={exp_val} vs kakeibo={act_val}")
            continue
        if abs(exp_dec - act_dec) > Decimal("0.000005"):
            mismatches.append(f"{key}: excel={exp_val} vs kakeibo={act_val} (diff={act_dec - exp_dec})")
    return mismatches


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Import withdrawal_summary.xlsx into Kakeibo Offramp module.")
    parser.add_argument("xlsx_path", type=Path, help="Path to withdrawal_summary.xlsx (external path, never commit)")
    parser.add_argument("--api-base", default=os.environ.get("KAKEIBO_API_BASE", "http://127.0.0.1:9310"))
    parser.add_argument("--token", default=os.environ.get("ADMIN_TOKEN", ""))
    parser.add_argument("--replace", action="store_true", help="Replace existing offramp data atomically")
    parser.add_argument("--dry-run", action="store_true", help="Parse workbook and print counts only without calling API")
    args = parser.parse_args(argv)

    if not args.xlsx_path.exists():
        print(f"Error: file not found: {args.xlsx_path}", file=sys.stderr)
        return 1

    payload, expected = parse_workbook(args.xlsx_path)
    payload["replaceExisting"] = args.replace

    print(
        f"Parsed workbook: costPeriods={len(payload['costPeriods'])}, "
        f"batches={len(payload['batches'])}, hkdUsages={len(payload['hkdUsages'])}, "
        f"usdtUsages={len(payload['usdtUsages'])}, cashbackRules={len(payload['cashbackRules'])}, "
        f"reconciliations={len(payload['reconciliations'])}"
    )

    if args.dry_run:
        print("Dry run complete (no API calls made).")
        return 0

    result = post_import(args.api_base, args.token, payload)
    overview = result.get("overview", {})
    print(
        f"Imported: costPeriods={result.get('costPeriodsImported')}, "
        f"batches={result.get('batchesImported')}, hkdUsages={result.get('hkdUsagesImported')}, "
        f"usdtUsages={result.get('usdtUsagesImported')}, cashbackRules={result.get('cashbackRulesImported')}, "
        f"reconciliations={result.get('reconciliationsImported')}"
    )
    print(
        f"Conservation check: diff={overview.get('conservationDiffCny')} CNY "
        f"(balanced={overview.get('conservationBalanced')})"
    )

    mismatches = compare_parity(expected, overview)
    if mismatches:
        print("PARITY MISMATCHES DETECTED:", file=sys.stderr)
        for m in mismatches:
            print(f"  - {m}", file=sys.stderr)
        return 2

    print("100% PARITY VERIFIED: all summary KPIs, pool balances, realized costs, and conservation match Excel!")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
