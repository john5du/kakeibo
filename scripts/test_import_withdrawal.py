#!/usr/bin/env python3
"""Unit tests for scripts/import_withdrawal.py using synthetic workbook fixtures."""

from __future__ import annotations

import datetime as dt
import re
import sys
import tempfile
import unittest
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parent))
import import_withdrawal as mod

try:
    import openpyxl
except ModuleNotFoundError:  # pragma: no cover - optional in stdlib-only CI
    openpyxl = None

CELL_REF_RE = re.compile(r"^([A-Z]+)(\d+)$")


def _col_to_index(col: str) -> int:
    idx = 0
    for ch in col:
        idx = idx * 26 + (ord(ch) - ord("A") + 1)
    return idx


class _FakeCell:
    def __init__(self, value: Any = None) -> None:
        self.value = value


class _FakeWorksheet:
    def __init__(self, title: str) -> None:
        self.title = title
        self._cells: dict[tuple[int, int], Any] = {}
        self.max_row = 0

    def _set(self, row: int, col: int, value: Any) -> None:
        self._cells[(row, col)] = value
        if row > self.max_row:
            self.max_row = row

    def __setitem__(self, ref: str, value: Any) -> None:
        m = CELL_REF_RE.fullmatch(ref)
        if not m:
            raise ValueError(f"invalid cell ref: {ref}")
        self._set(int(m.group(2)), _col_to_index(m.group(1)), value)

    def __getitem__(self, ref: str) -> _FakeCell:
        m = CELL_REF_RE.fullmatch(ref)
        if not m:
            raise ValueError(f"invalid cell ref: {ref}")
        return _FakeCell(self._cells.get((int(m.group(2)), _col_to_index(m.group(1)))))

    def append(self, values: list[Any]) -> None:
        row = self.max_row + 1
        for idx, val in enumerate(values, start=1):
            self._set(row, idx, val)

    def cell(self, row: int, col: int, value: Any = None) -> _FakeCell:
        if value is not None:
            self._set(row, col, value)
        return _FakeCell(self._cells.get((row, col)))


class _FakeWorkbook:
    def __init__(self) -> None:
        self._sheets: dict[str, _FakeWorksheet] = {}
        self.active = _FakeWorksheet("Sheet")
        self._sheets[self.active.title] = self.active

    @property
    def sheetnames(self) -> list[str]:
        return list(self._sheets.keys())

    def create_sheet(self, title: str) -> _FakeWorksheet:
        ws = _FakeWorksheet(title)
        self._sheets[title] = ws
        return ws

    def __getitem__(self, title: str) -> _FakeWorksheet:
        if title in self._sheets:
            return self._sheets[title]
        if self.active.title == title:
            return self.active
        raise KeyError(title)


def populate_synthetic_workbook(wb: Any) -> None:
    ws_sum = wb.active
    ws_sum.title = "汇总"
    ws_sum["C9"] = 200.00
    ws_sum["A6"] = 7.000000
    ws_sum["D6"] = 500.0000
    ws_sum["G6"] = 3500.00
    ws_sum["J6"] = -50.00
    ws_sum["G9"] = 200.00
    ws_sum["L9"] = 150.00
    ws_sum["E20"] = 7000.00
    ws_sum["E21"] = 1000.0000
    ws_sum["E22"] = 500.0000
    ws_sum["E24"] = 0.00
    ws_sum["K19"] = 3450.00
    ws_sum["K20"] = 3500.00
    ws_sum["K21"] = 6.900000
    ws_sum["K22"] = 0.000000
    ws_sum["D14"] = 0.00
    ws_sum["I14"] = 0.00
    ws_sum["D15"] = 0.000
    ws_sum["I15"] = 0.00

    ws_param = wb.create_sheet("参数")
    ws_param["A14"], ws_param["B14"] = "ZA", 0.015
    ws_param["A15"], ws_param["B15"] = "BOCHK", 0
    ws_param["A16"], ws_param["B16"] = "HSBC", 0.004
    ws_param["A20"], ws_param["B20"] = dt.datetime(2026, 9, 1), 0.03

    ws_cost = wb.create_sheet("成本池")
    ws_cost.append(["成本期次ID", "投入CNY", "入池USDT"])
    ws_cost.append(["COST-202601", 7000.00, 1000.00])

    ws_detail = wb.create_sheet("明细")
    ws_detail.append(["出金批次ID"])
    ws_detail.cell(2, 1, "WD-20260110-01")
    ws_detail.cell(2, 2, dt.datetime(2026, 1, 10))
    ws_detail.cell(2, 3, "GBP路")
    ws_detail.cell(2, 4, "先到HKD")
    ws_detail.cell(2, 5, "已完成")
    ws_detail.cell(2, 6, "测试批次")
    ws_detail.cell(2, 7, 500.00)
    ws_detail.cell(2, 8, "COST-202601")
    ws_detail.cell(2, 10, "GBP")
    ws_detail.cell(2, 16, 3900.00)
    ws_detail.cell(2, 17, 0.00)

    ws_hkd = wb.create_sheet("HKD去向")
    ws_hkd.append(["入账方式"])
    ws_hkd.cell(2, 1, "原批次")
    ws_hkd.cell(2, 2, "2026-01")
    ws_hkd.cell(2, 3, "刷卡消费")
    ws_hkd.cell(2, 4, "汇丰")
    ws_hkd.cell(2, 5, 1000.00)
    ws_hkd.cell(2, 6, 900.00)
    ws_hkd.cell(2, 16, "记账本 5 笔")
    ws_hkd.cell(2, 18, "WD-20260110-01")
    ws_hkd.cell(2, 19, 1)
    ws_hkd.cell(2, 36, 0.004)  # AJ locked rate

    ws_usdt = wb.create_sheet("USDT去向")
    ws_usdt.append(["取价期次"])
    ws_usdt.cell(2, 2, "2026-09")
    ws_usdt.cell(2, 3, "ether.fi")
    ws_usdt.cell(2, 4, 700.00)
    ws_usdt.cell(2, 5, 100.123)
    ws_usdt.cell(2, 6, "记账本 12 笔")
    ws_usdt.cell(2, 26, 1)
    ws_usdt.cell(2, 38, True)
    ws_usdt.cell(2, 43, 0.03)
    ws_usdt.cell(2, 17, dt.datetime(2026, 9, 20))
    ws_usdt.cell(2, 18, 50.00)
    ws_usdt.cell(2, 19, 40.00)
    ws_usdt.cell(2, 20, 8.00)
    ws_usdt.cell(2, 23, 60.0000)

    ws_pool = wb.create_sheet("资金池")
    ws_pool["B22"] = "HK-0001"
    ws_pool["G22"] = "示例核对说明"


class TestImportWithdrawal(unittest.TestCase):
    def _assert_parsed(self, payload: dict[str, Any], expected: dict[str, Any]) -> None:
        self.assertEqual(payload["monthlyFxLossAllowanceCny"], "200.00")
        self.assertEqual(len(payload["costPeriods"]), 1)
        self.assertEqual(len(payload["batches"]), 1)
        self.assertEqual(payload["batches"][0]["routeType"], "to_hkd")
        self.assertEqual(payload["hkdUsages"][0]["channelCode"], "HSBC")
        self.assertEqual(payload["hkdUsages"][0]["ledgerTxCount"], 5)
        self.assertEqual(payload["hkdUsages"][0]["lockedCashbackRate"], "0.004000")
        self.assertEqual(payload["hkdUsages"][0]["auditNote"], "示例核对说明")
        self.assertEqual(payload["usdtUsages"][0]["ledgerTxCount"], 12)
        self.assertEqual(payload["usdtUsages"][0]["lockedCashbackRate"], "0.030000")
        self.assertEqual(len(payload["reconciliations"]), 1)
        self.assertEqual(mod.compare_parity(expected, expected), [])

    def test_parse_synthetic_workbook_object(self) -> None:
        wb = _FakeWorkbook()
        populate_synthetic_workbook(wb)
        payload, expected = mod.parse_workbook_object(wb)
        self._assert_parsed(payload, expected)

    @unittest.skipIf(openpyxl is None, "openpyxl is not installed")
    def test_parse_synthetic_xlsx_roundtrip(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            xlsx = Path(tmp) / "synthetic.xlsx"
            wb = openpyxl.Workbook()
            populate_synthetic_workbook(wb)
            wb.save(xlsx)
            payload, expected = mod.parse_workbook(xlsx)
        self._assert_parsed(payload, expected)


if __name__ == "__main__":
    unittest.main()
