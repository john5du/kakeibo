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
import xml.etree.ElementTree as ET
import zipfile
from decimal import Decimal, InvalidOperation, ROUND_HALF_UP
from pathlib import Path
from typing import Any

LEDGER_COUNT_RE = re.compile(r"记账本\s*(\d+)\s*笔")
RECON_NOTES_HEADER_RE = re.compile(r"^(?:(?:返现核对|返现|核对|使用|填表)?说明|注意事项|备注|注)(?:[:：]|\s|$)")
GROUPED_DECIMAL_RE = re.compile(r"^[+-]?[0-9]{1,3}(,[0-9]{3})+(\.[0-9]+)?$")
STRICT_DECIMAL_RE = re.compile(r"^[+-]?([0-9]+(\.[0-9]+)?|\.[0-9]+)$")

EXCEL_ERROR_VALUES = {
    "#REF!",
    "#VALUE!",
    "#DIV/0!",
    "#N/A",
    "#NAME?",
    "#NUM!",
    "#NULL!",
    "#GETTING_DATA",
}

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

# (overview_key, row, col, scale, required, allow_negative)
SUMMARY_METRIC_SPECS: list[tuple[str, int, int, int, bool, bool]] = [
    ("poolAvgCostCnyPerUsdt", 6, 1, 6, False, False),   # A6 (blank allowed when holdingUsdt == 0)
    ("holdingUsdt", 6, 4, 4, True, False),              # D6
    ("holdingCostCny", 6, 7, 2, True, False),           # G6
    ("realizedCostDiffCny", 6, 10, 2, True, True),      # J6
    ("totalAllowanceCny", 9, 7, 2, True, False),        # G9
    ("remainingAllowanceCny", 9, 12, 2, True, True),    # L9
    ("totalInvestedCny", 20, 5, 2, True, False),        # E20
    ("totalPurchasedUsdt", 21, 5, 4, True, False),      # E21
    ("totalBatchOutUsdt", 22, 5, 4, True, False),       # E22
    ("totalCashbackHkd", 24, 5, 2, True, False),        # E24
    ("realizedCny", 19, 11, 2, True, False),            # K19
    ("totalRealizedCostCny", 20, 11, 2, True, False),   # K20
    ("closedOfframpRate", 21, 11, 6, False, False),     # K21 (blank allowed when no closed batches)
    ("conservationDiffCny", 22, 11, 6, True, True),     # K22
    ("hkdPoolRemainingHkd", 14, 4, 2, True, False),     # D14
    ("hkdPoolRemainingCost", 14, 9, 2, True, False),    # I14
    ("inTransitUsdt", 15, 4, 3, True, False),           # D15
    ("inTransitCostCny", 15, 9, 2, True, False),        # I15
]


class WorkbookValidationError(ValueError):
    """Raised when workbook cells contain uncached formulas, errors, or invalid data."""

    def __init__(self, issues: list[str]) -> None:
        self.issues = issues
        header = f"Workbook validation failed with {len(issues)} issue(s):"
        body = "\n".join(f"  - {item}" for item in issues)
        super().__init__(f"{header}\n{body}")


def _col_letter(col_idx: int) -> str:
    chars: list[str] = []
    n = col_idx
    while n > 0:
        n, rem = divmod(n - 1, 26)
        chars.append(chr(ord("A") + rem))
    return "".join(reversed(chars))


def _cell_addr(sheet: str, row: int, col: int) -> str:
    return f"{sheet}!{_col_letter(col)}{row}"


def _is_formula(val: Any) -> bool:
    return isinstance(val, str) and val.lstrip().startswith("=")


def _is_excel_error(val: Any) -> bool:
    return isinstance(val, str) and clean_text(val).upper() in EXCEL_ERROR_VALUES


def _is_blank(val: Any) -> bool:
    if val is None:
        return True
    if isinstance(val, str) and clean_text(val) == "":
        return True
    return False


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
    s = clean_text(val)
    if not s:
        return None
    if s.startswith("¥") or s.startswith("￥"):
        s = s[1:].strip()
    if not s:
        return None
    if "," in s:
        if not GROUPED_DECIMAL_RE.fullmatch(s):
            return None
        s = s.replace(",", "")
    if not STRICT_DECIMAL_RE.fullmatch(s):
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
        try:
            dt.date.fromisoformat(s[:10])
            return s[:10]
        except ValueError:
            return ""
    return ""


def fmt_period_or_date(val: Any) -> str:
    if val is None:
        return ""
    if isinstance(val, dt.datetime):
        return val.date().isoformat()
    if isinstance(val, dt.date):
        return val.isoformat()
    s = clean_text(val)
    if re.fullmatch(r"\d{4}-(0[1-9]|1[0-2])", s):
        return s
    if len(s) >= 10 and re.match(r"^\d{4}-\d{2}-\d{2}", s):
        try:
            dt.date.fromisoformat(s[:10])
            return s[:10]
        except ValueError:
            return ""
    return s


def extract_ledger_count(note: str) -> int | None:
    m = LEDGER_COUNT_RE.search(note)
    if not m:
        return None
    return int(m.group(1))


class _CellReader:
    """Distinguishes blank cells, uncached formulas, Excel errors, and invalid values."""

    def __init__(
        self,
        wb_values: Any,
        wb_formulas: Any | None = None,
        uncached_formula_cells: set[tuple[str, str]] | None = None,
    ) -> None:
        self.wb_values = wb_values
        self.wb_formulas = wb_formulas
        self.uncached_formula_cells = uncached_formula_cells
        self.errors: list[str] = []

    def _raw(self, sheet: str, row: int, col: int) -> tuple[Any, Any]:
        val = self.wb_values[sheet].cell(row, col).value
        fval = None
        if self.wb_formulas is not None and sheet in self.wb_formulas.sheetnames:
            fval = self.wb_formulas[sheet].cell(row, col).value
        return val, fval

    def has_cell_content(self, sheet: str, row: int, col: int) -> bool:
        val, fval = self._raw(sheet, row, col)
        if not _is_blank(val):
            return True
        if _is_formula(fval):
            if self.uncached_formula_cells is None:
                return True
            coord = f"{_col_letter(col)}{row}"
            return (sheet, coord) in self.uncached_formula_cells
        return not _is_blank(fval)

    def is_plain_text_matching(self, sheet: str, row: int, col: int, pattern: re.Pattern[str]) -> bool:
        val, fval = self._raw(sheet, row, col)
        if not isinstance(val, str):
            return False
        if _is_formula(val) or _is_formula(fval) or _is_excel_error(val):
            return False
        return bool(pattern.match(clean_text(val)))

    def _check_formula_or_error(self, sheet: str, row: int, col: int, val: Any, fval: Any) -> bool:
        addr = _cell_addr(sheet, row, col)
        if _is_excel_error(val):
            self.errors.append(f"{addr}: Excel 公式错误值 ({clean_text(val)})")
            return False
        if _is_formula(val):
            self.errors.append(f"{addr}: 未计算公式 ({clean_text(val)})，请先在 Excel 中计算并保存缓存值")
            return False
        if _is_blank(val) and _is_formula(fval):
            coord = f"{_col_letter(col)}{row}"
            if self.uncached_formula_cells is None or (sheet, coord) in self.uncached_formula_cells:
                self.errors.append(f"{addr}: 公式缺少缓存结果 ({clean_text(fval)})，请先在 Excel 中计算并保存")
                return False
        return True

    def read_text(self, sheet: str, row: int, col: int, *, required: bool = False, label: str = "") -> str:
        val, fval = self._raw(sheet, row, col)
        if not self._check_formula_or_error(sheet, row, col, val, fval):
            return ""
        text = clean_text(val)
        if not text and required:
            self.errors.append(f"{_cell_addr(sheet, row, col)}: 必填文本缺失 ({label or '必填项'})")
        return text

    def read_decimal(
        self,
        sheet: str,
        row: int,
        col: int,
        scale: int,
        *,
        required: bool = False,
        allow_zero: bool = True,
        allow_negative: bool = False,
        label: str = "",
    ) -> str | None:
        d = self.read_raw_decimal(
            sheet,
            row,
            col,
            required=required,
            allow_zero=allow_zero,
            allow_negative=allow_negative,
            label=label,
        )
        if d is None:
            return None
        q = Decimal("1").scaleb(-scale)
        return f"{d.quantize(q, rounding=ROUND_HALF_UP):.{scale}f}"

    def read_raw_decimal(
        self,
        sheet: str,
        row: int,
        col: int,
        *,
        required: bool = False,
        allow_zero: bool = True,
        allow_negative: bool = False,
        label: str = "",
    ) -> Decimal | None:
        val, fval = self._raw(sheet, row, col)
        if not self._check_formula_or_error(sheet, row, col, val, fval):
            return None
        addr = _cell_addr(sheet, row, col)
        if _is_blank(val):
            if required:
                self.errors.append(f"{addr}: 关键数值缺失 ({label or '必填项'})")
            return None
        d = to_decimal(val)
        if d is None:
            self.errors.append(f"{addr}: 数值格式非法 ({val!r})")
            return None
        if not allow_negative and d < 0:
            self.errors.append(f"{addr}: 数值不能为负数 ({val!r})")
            return None
        if not allow_zero and d == 0:
            self.errors.append(f"{addr}: 数值必须大于 0 ({val!r})")
            return None
        return d

    def read_int(
        self,
        sheet: str,
        row: int,
        col: int,
        *,
        required: bool = False,
        min_value: int | None = None,
        label: str = "",
    ) -> int | None:
        val, fval = self._raw(sheet, row, col)
        if not self._check_formula_or_error(sheet, row, col, val, fval):
            return None
        addr = _cell_addr(sheet, row, col)
        if _is_blank(val):
            if required:
                self.errors.append(f"{addr}: 必填整数缺失 ({label or '必填项'})")
            return None
        d = to_decimal(val)
        if d is None or d != d.to_integral_value():
            self.errors.append(f"{addr}: 整数格式非法 ({val!r})")
            return None
        iv = int(d)
        if min_value is not None and iv < min_value:
            self.errors.append(f"{addr}: 整数不能小于 {min_value} ({iv})")
            return None
        return iv

    def read_date(self, sheet: str, row: int, col: int, *, required: bool = False, label: str = "") -> str:
        val, fval = self._raw(sheet, row, col)
        if not self._check_formula_or_error(sheet, row, col, val, fval):
            return ""
        addr = _cell_addr(sheet, row, col)
        if _is_blank(val):
            if required:
                self.errors.append(f"{addr}: 必填日期缺失 ({label or '日期'})")
            return ""
        formatted = fmt_date(val)
        if not formatted:
            self.errors.append(f"{addr}: 日期格式非法 ({val!r})")
        return formatted

    def read_period_or_date(self, sheet: str, row: int, col: int, *, required: bool = False, label: str = "") -> str:
        val, fval = self._raw(sheet, row, col)
        if not self._check_formula_or_error(sheet, row, col, val, fval):
            return ""
        addr = _cell_addr(sheet, row, col)
        if _is_blank(val):
            if required:
                self.errors.append(f"{addr}: 必填月份/日期缺失 ({label or '月份/日期'})")
            return ""
        formatted = fmt_period_or_date(val)
        if not formatted or not (re.fullmatch(r"\d{4}-(0[1-9]|1[0-2])", formatted) or fmt_date(formatted)):
            self.errors.append(f"{addr}: 月份/日期格式非法 ({val!r})")
            return ""
        return formatted

    def read_bool(self, sheet: str, row: int, col: int) -> bool:
        val, fval = self._raw(sheet, row, col)
        if not self._check_formula_or_error(sheet, row, col, val, fval):
            return False
        if isinstance(val, bool):
            return val
        if isinstance(val, (int, float)):
            return val != 0
        s = clean_text(val).lower()
        return s in ("true", "1", "yes", "是")


def _scan_uncached_formula_cells(path: Path) -> set[tuple[str, str]]:
    """Inspect .xlsx worksheet XML to find formula cells (<f>) lacking any cached <v> element.

    This distinguishes truly uncached formulas (e.g. written by openpyxl without Excel recalculation)
    from Excel-calculated formulas whose cached result is an empty string (<v/> or <v></v>).
    """
    uncached: set[tuple[str, str]] = set()
    try:
        with zipfile.ZipFile(path, "r") as zf:
            wb_xml = ET.fromstring(zf.read("xl/workbook.xml"))
            rels_xml = ET.fromstring(zf.read("xl/_rels/workbook.xml.rels"))
            rel_targets: dict[str, str] = {}
            for rel in rels_xml:
                rid = rel.attrib.get("Id")
                target = rel.attrib.get("Target")
                if rid and target:
                    rel_targets[rid] = target

            for sheet_el in wb_xml.iter():
                if not sheet_el.tag.endswith("}sheet") and sheet_el.tag != "sheet":
                    continue
                sheet_name = sheet_el.attrib.get("name", "")
                rid = None
                for k, v in sheet_el.attrib.items():
                    if k.endswith("}id") or k == "r:id":
                        rid = v
                        break
                if not sheet_name or not rid or rid not in rel_targets:
                    continue
                target = rel_targets[rid].lstrip("/")
                if not target.startswith("xl/"):
                    target = f"xl/{target}"
                if target not in zf.namelist():
                    continue
                ws_xml = ET.fromstring(zf.read(target))
                for c_el in ws_xml.iter():
                    if not c_el.tag.endswith("}c") and c_el.tag != "c":
                        continue
                    has_f = False
                    has_cached_v = False
                    cell_type = c_el.attrib.get("t", "")
                    for child in c_el:
                        if child.tag.endswith("}f") or child.tag == "f":
                            has_f = True
                        elif child.tag.endswith("}v") or child.tag == "v":
                            # Excel caches empty-string formula results with t="str" and <v/>;
                            # openpyxl writes uncached formulas as <f>...</f><v/> without t="str".
                            if (child.text is not None and child.text != "") or cell_type == "str":
                                has_cached_v = True
                    if has_f and not has_cached_v:
                        coord = c_el.attrib.get("r", "")
                        if coord:
                            uncached.add((sheet_name, coord))
    except (zipfile.BadZipFile, KeyError, ET.ParseError):
        return set()
    return uncached


def parse_workbook(path: Path, import_source: str | None = None) -> tuple[dict[str, Any], dict[str, Any]]:
    import openpyxl

    wb_values = openpyxl.load_workbook(path, data_only=True)
    wb_formulas = openpyxl.load_workbook(path, data_only=False)
    uncached = _scan_uncached_formula_cells(path)
    source = import_source or f"withdrawal_xlsx:{path.name}"
    return parse_workbook_object(
        wb_values,
        wb_formulas=wb_formulas,
        import_source=source,
        uncached_formula_cells=uncached,
    )


def parse_workbook_object(
    wb: Any,
    wb_formulas: Any | None = None,
    import_source: str = "withdrawal_xlsx",
    uncached_formula_cells: set[tuple[str, str]] | None = None,
) -> tuple[dict[str, Any], dict[str, Any]]:
    reader = _CellReader(wb, wb_formulas, uncached_formula_cells=uncached_formula_cells)

    # 1. Settings & expected summary metrics from 汇总
    monthly_allowance = reader.read_decimal(
        "汇总", 9, 3, 2, required=False, allow_zero=True, label="每月汇损额度"
    )
    if monthly_allowance is None:
        monthly_allowance = "200.00"

    expected_summary: dict[str, Any] = {}
    for key, row, col, scale, required, allow_neg in SUMMARY_METRIC_SPECS:
        expected_summary[key] = reader.read_decimal(
            "汇总",
            row,
            col,
            scale,
            required=required,
            allow_zero=True,
            allow_negative=allow_neg,
            label=f"汇总指标 {key}",
        )

    # 2. Channels & Cashback Rules from 参数
    channels = [
        {"code": "ZA", "name": "ZA Bank", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "sortOrder": 10},
        {"code": "HSBC", "name": "HSBC", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "sortOrder": 20},
        {"code": "BOCHK", "name": "BOCHK", "usageScope": "hkd", "currency": "HKD", "syncCurrencies": "HKD", "sortOrder": 30},
        {"code": "ether.fi", "name": "ether.fi", "usageScope": "usdt", "currency": "USDC", "syncCurrencies": "USD,USDC,USDT", "sortOrder": 40},
    ]
    cashback_rules: list[dict[str, Any]] = []
    for r in range(14, 18):
        if not (reader.has_cell_content("参数", r, 1) or reader.has_cell_content("参数", r, 2)):
            continue
        ch_raw = reader.read_text("参数", r, 1, required=True, label="返现渠道")
        rate_str = reader.read_decimal("参数", r, 2, 6, required=True, allow_zero=True, label="返现率")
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
        if not (reader.has_cell_content("参数", r, 1) or reader.has_cell_content("参数", r, 2)):
            continue
        eff = reader.read_date("参数", r, 1, required=True, label="返现生效日期")
        rate_str = reader.read_decimal("参数", r, 2, 6, required=True, allow_zero=True, label="返现率")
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
        if not any(reader.has_cell_content("成本池", r, c) for c in (1, 2, 3, 8)):
            continue
        code = reader.read_text("成本池", r, 1, required=True, label="成本期次ID")
        invested = reader.read_decimal("成本池", r, 2, 2, required=True, allow_zero=True, label="投入CNY")
        purchased = reader.read_decimal("成本池", r, 3, 4, required=True, allow_zero=True, label="入池USDT")
        manual_cost = reader.read_decimal("成本池", r, 8, 6, required=False, allow_zero=False, label="手动转出成本")
        note = reader.read_text("成本池", r, 11)
        if not code or invested is None or purchased is None:
            continue
        item: dict[str, Any] = {
            "periodCode": code,
            "investedCny": invested,
            "purchasedUsdt": purchased,
            "note": note,
        }
        if manual_cost is not None:
            item["manualOutCost"] = manual_cost
        cost_periods.append(item)

    # 4. Batches from 明细
    ws_detail = wb["明细"]
    batches: list[dict[str, Any]] = []
    for r in range(2, ws_detail.max_row + 1):
        if not reader.has_cell_content("明细", r, 1):
            continue
        batch_code = reader.read_text("明细", r, 1, required=True, label="出金批次ID")
        w_date = reader.read_date("明细", r, 2, required=True, label="出金日期")
        route_source = reader.read_text("明细", r, 3, required=True, label="路线来源")
        route_type_cn = reader.read_text("明细", r, 4, required=True, label="路线类型")
        status_cn = reader.read_text("明细", r, 5, required=True, label="记录状态")
        note = reader.read_text("明细", r, 6)
        start_usdt = reader.read_decimal("明细", r, 7, 4, required=True, allow_zero=False, label="起始USDT")
        cost_period = reader.read_text("明细", r, 8, required=True, label="关联成本期次")
        kraken_cur = reader.read_text("明细", r, 10)
        platform = "Kraken -> Wise" if route_source in ("EUR路", "GBP路") else route_source

        b: dict[str, Any] = {
            "batchCode": batch_code,
            "withdrawalDate": w_date,
            "routeSource": route_source,
            "routeType": ROUTE_TYPE_MAP.get(route_type_cn, route_type_cn),
            "recordStatus": RECORD_STATUS_MAP.get(status_cn, status_cn),
            "platform": platform,
            "startUsdt": start_usdt,
            "costPeriodCode": cost_period,
            "krakenCurrency": kraken_cur,
            "note": note,
        }
        for col_idx, field_name in [
            (11, "krakenGrossAmount"),
            (12, "krakenTradeFee"),
            (13, "krakenWithdrawFee"),
            (14, "wiseDepositAmount"),
            (16, "wiseArrivalAmount"),
            (17, "wiseFee"),
        ]:
            val_str = reader.read_decimal("明细", r, col_idx, 4, required=False, allow_zero=True, label=field_name)
            if val_str is not None:
                b[field_name] = val_str
        eff_pool = reader.read_date("明细", r, 38, required=False, label="实际入池日")  # AL col
        if eff_pool:
            b["effectivePoolDate"] = eff_pool
        batches.append(b)

    # 5. Legacy pending-audit notes from 资金池!B22:G26
    audit_notes: dict[str, str] = {}
    if "资金池" in wb.sheetnames:
        for r in range(22, 30):
            if not reader.has_cell_content("资金池", r, 2):
                continue
            code = reader.read_text("资金池", r, 2)
            if code.startswith("HK-"):
                note = reader.read_text("资金池", r, 7)
                if note:
                    audit_notes[code] = note

    # 6. HKD Usages from HKD去向
    ws_hkd = wb["HKD去向"]
    hkd_usages: list[dict[str, Any]] = []
    for r in range(2, ws_hkd.max_row + 1):
        has_core = any(reader.has_cell_content("HKD去向", r, c) for c in range(1, 8))
        if not has_core:
            continue
        seq_no = reader.read_int("HKD去向", r, 19, required=False, min_value=1, label="HKD流水号")  # S col
        usage_code = f"HK-{seq_no:04d}" if seq_no is not None else ""
        mode_cn = reader.read_text("HKD去向", r, 1)
        entry_mode = HKD_ENTRY_MODE_MAP.get(mode_cn, mode_cn)
        period_input = reader.read_period_or_date("HKD去向", r, 2, required=False, label="HKD去向日期")
        type_cn = reader.read_text("HKD去向", r, 3, required=True, label="去向类型")
        usage_type = HKD_USAGE_TYPE_MAP.get(type_cn, type_cn)
        ch_raw = reader.read_text("HKD去向", r, 4)
        ch_code = CHANNEL_ALIAS_MAP.get(ch_raw, ch_raw)
        note = reader.read_text("HKD去向", r, 16)  # P col
        pinned_batch = reader.read_text("HKD去向", r, 18)  # R col

        item = {
            "importKey": f"hkd:seq:{seq_no}" if seq_no is not None else f"hkd:row:{r}",
            "entryMode": entry_mode,
            "periodInput": period_input,
            "usageType": usage_type,
            "channelCode": ch_code,
            "pinnedBatchCode": pinned_batch,
            "note": note,
            "auditNote": audit_notes.get(usage_code, "") if usage_code else "",
        }
        if seq_no is not None:
            item["seqNo"] = seq_no

        if (v := reader.read_decimal("HKD去向", r, 5, 2, required=False, allow_zero=False, label="使用HKD")) is not None:
            item["usedHkd"] = v
        if (v := reader.read_decimal("HKD去向", r, 6, 2, required=False, allow_zero=False, label="消费CNY")) is not None:
            item["spendCny"] = v
        if (v := reader.read_decimal("HKD去向", r, 7, 2, required=False, allow_zero=False, label="换汇到账CNY")) is not None:
            item["fxReceivedCny"] = v

        # Historical locked cashback rate (AJ = col 36) for pinned card_spend
        if entry_mode == "pinned" and usage_type == "card_spend":
            locked_r = reader.read_decimal("HKD去向", r, 36, 6, required=False, allow_zero=True, label="锁定返现率")
            if locked_r is not None:
                item["lockedCashbackRate"] = locked_r

        # Historical multi-batch pinned splits (X=24 supp qty, Y=25 primary qty, Z=26 supp batch)
        if entry_mode == "pinned":
            supp_qty = reader.read_raw_decimal("HKD去向", r, 24, required=False, allow_zero=True, label="补充分摊HKD")
            prim_qty = reader.read_raw_decimal("HKD去向", r, 25, required=False, allow_zero=True, label="主批分摊HKD")
            supp_batch = reader.read_text("HKD去向", r, 26)
            if supp_qty and supp_qty > 0 and supp_batch and pinned_batch and prim_qty and prim_qty > 0:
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
    recon_notes_started = False
    for r in range(2, ws_usdt.max_row + 1):
        # Main USDT direct-spend rows (B..F)
        if any(reader.has_cell_content("USDT去向", r, c) for c in range(2, 7)):
            seq_no = reader.read_int("USDT去向", r, 26, required=False, min_value=1, label="USDT流水号")  # Z col
            period_input = reader.read_period_or_date("USDT去向", r, 2, required=True, label="直刷消费月份/日期")
            channel_code = reader.read_text("USDT去向", r, 3) or "ether.fi"
            spend_cny = reader.read_decimal("USDT去向", r, 4, 2, required=True, allow_zero=False, label="直刷消费CNY")
            gross_usdc = reader.read_decimal("USDT去向", r, 5, 3, required=True, allow_zero=False, label="毛扣USDC")
            note = reader.read_text("USDT去向", r, 6)

            u_item: dict[str, Any] = {
                "importKey": f"usdt:seq:{seq_no}" if seq_no is not None else f"usdt:row:{r}",
                "periodInput": period_input,
                "channelCode": channel_code,
                "spendCny": spend_cny,
                "grossUsdc": gross_usdc,
                "note": note,
            }
            if seq_no is not None:
                u_item["seqNo"] = seq_no

            locked_flag = reader.read_bool("USDT去向", r, 38)  # AL col
            if locked_flag:
                locked_rate = reader.read_decimal("USDT去向", r, 43, 6, required=False, allow_zero=True, label="锁定返现率")  # AQ col
                if locked_rate is not None:
                    u_item["lockedCashbackRate"] = locked_rate
            tx_cnt = extract_ledger_count(note)
            if tx_cnt is not None:
                u_item["ledgerTxCount"] = tx_cnt
            usdt_usages.append(u_item)

        # Cashback reconciliation subtable (Q=17..W=23); stop scanning once the trailing notes block starts
        if not recon_notes_started:
            has_q = reader.has_cell_content("USDT去向", r, 17)
            has_recon_nums = any(reader.has_cell_content("USDT去向", r, c) for c in (18, 19, 20, 23))
            if has_q and not has_recon_nums and reader.is_plain_text_matching("USDT去向", r, 17, RECON_NOTES_HEADER_RE):
                recon_notes_started = True
            elif has_q or has_recon_nums:
                rec_date = reader.read_date("USDT去向", r, 17, required=True, label="返现核对日期")
                app_total = reader.read_decimal("USDT去向", r, 18, 2, required=True, allow_zero=True, label="App累计返现USD")
                redeemed = reader.read_decimal("USDT去向", r, 19, 2, required=True, allow_zero=True, label="累计兑换USDC")
                unredeemed = reader.read_decimal("USDT去向", r, 20, 2, required=True, allow_zero=True, label="未兑换USD")
                tok = reader.read_decimal("USDT去向", r, 23, 4, required=False, allow_zero=True, label="累计已兑换代币数")
                if rec_date and app_total is not None and redeemed is not None and unredeemed is not None:
                    rec_item: dict[str, Any] = {
                        "importKey": f"recon:row:{r}",
                        "channelCode": "ether.fi",
                        "reconcileDate": rec_date,
                        "appTotalCashbackUsd": app_total,
                        "redeemedUsdc": redeemed,
                        "unredeemedUsd": unredeemed,
                        "note": "",
                    }
                    if tok is not None:
                        rec_item["redeemedTokenQty"] = tok
                    reconciliations.append(rec_item)

    if reader.errors:
        raise WorkbookValidationError(reader.errors)

    payload = {
        "replaceExisting": False,
        "importSource": import_source,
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


def evaluate_parity(expected: dict[str, Any], actual_overview: dict[str, Any]) -> tuple[list[str], int, int]:
    mismatches: list[str] = []
    compared = 0
    total = len(expected)
    for key, exp_val in expected.items():
        if exp_val is None:
            continue
        compared += 1
        act_val = actual_overview.get(key)
        exp_dec = to_decimal(exp_val)
        act_dec = to_decimal(act_val)
        if exp_dec is None or act_dec is None:
            if str(exp_val) != str(act_val):
                mismatches.append(f"{key}: excel={exp_val} vs kakeibo={act_val}")
            continue
        if abs(exp_dec - act_dec) > Decimal("0.000005"):
            mismatches.append(f"{key}: excel={exp_val} vs kakeibo={act_val} (diff={act_dec - exp_dec})")
    if compared == 0:
        mismatches.append("no expected summary metrics available to compare (0 compared)")
    return mismatches, compared, total


def compare_parity(expected: dict[str, Any], actual_overview: dict[str, Any]) -> list[str]:
    mismatches, _, _ = evaluate_parity(expected, actual_overview)
    return mismatches


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Import withdrawal_summary.xlsx into Kakeibo Offramp module.")
    parser.add_argument("xlsx_path", type=Path, help="Path to withdrawal_summary.xlsx (external path, never commit)")
    parser.add_argument("--api-base", default=os.environ.get("KAKEIBO_API_BASE", "http://127.0.0.1:9310"))
    parser.add_argument("--token", default=os.environ.get("ADMIN_TOKEN", ""))
    parser.add_argument("--import-source", default="", help="Optional stable import provenance label")
    parser.add_argument("--replace", action="store_true", help="Replace existing offramp data atomically")
    parser.add_argument("--dry-run", action="store_true", help="Parse and validate workbook locally without calling API")
    parser.add_argument("--server-dry-run", action="store_true", help="Trial-run import on server and roll back transaction")
    args = parser.parse_args(argv)

    if not args.xlsx_path.exists():
        print(f"Error: file not found: {args.xlsx_path}", file=sys.stderr)
        return 1

    try:
        payload, expected = parse_workbook(args.xlsx_path, import_source=args.import_source or None)
    except WorkbookValidationError as exc:
        print(f"Error: {exc}", file=sys.stderr)
        return 1

    payload["replaceExisting"] = args.replace
    if args.server_dry_run:
        payload["dryRun"] = True

    expected_non_null = {k: v for k, v in expected.items() if v is not None}
    if args.replace or args.server_dry_run:
        payload["expectedOverview"] = expected_non_null

    print(
        f"Parsed workbook: costPeriods={len(payload['costPeriods'])}, "
        f"batches={len(payload['batches'])}, hkdUsages={len(payload['hkdUsages'])}, "
        f"usdtUsages={len(payload['usdtUsages'])}, cashbackRules={len(payload['cashbackRules'])}, "
        f"reconciliations={len(payload['reconciliations'])}, expectedMetrics={len(expected_non_null)}/{len(expected)}"
    )

    if args.dry_run:
        print("Dry run complete (no API calls made).")
        return 0

    try:
        result = post_import(args.api_base, args.token, payload)
    except RuntimeError as exc:
        print(f"Import rejected (no changes committed): {exc}", file=sys.stderr)
        return 2

    overview = result.get("overview", {})
    mode_label = "Server dry-run (rolled back)" if result.get("dryRun") else "Imported"
    print(
        f"{mode_label}: costPeriods={result.get('costPeriodsImported')}, "
        f"batches={result.get('batchesImported')}, hkdUsages={result.get('hkdUsagesImported')}, "
        f"usdtUsages={result.get('usdtUsagesImported')}, cashbackRules={result.get('cashbackRulesImported')}, "
        f"reconciliations={result.get('reconciliationsImported')}"
    )
    print(
        f"Conservation check: diff={overview.get('conservationDiffCny')} CNY "
        f"(balanced={overview.get('conservationBalanced')})"
    )

    mismatches, compared, total = evaluate_parity(expected, overview)
    if mismatches:
        print(f"PARITY MISMATCHES DETECTED ({compared}/{total} metrics compared):", file=sys.stderr)
        for m in mismatches:
            print(f"  - {m}", file=sys.stderr)
        return 2

    print(
        f"100% PARITY VERIFIED ({compared}/{total} metrics compared): "
        "all summary KPIs, pool balances, realized costs, and conservation match Excel!"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
