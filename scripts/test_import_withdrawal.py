#!/usr/bin/env python3
"""Unit tests for scripts/import_withdrawal.py using synthetic workbook fixtures."""

from __future__ import annotations

import datetime as dt
import io
import re
import sys
import tempfile
import unittest
import zipfile
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from typing import Any
from unittest import mock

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
        self.assertEqual(mod.evaluate_parity(expected, expected)[0], [])

    def test_date_cells_only_allow_months_for_usage_periods(self) -> None:
        wb = _FakeWorkbook()
        wb.active.append(["2024-02", "2024-02-29 09:00:00", "2025-02-29", "2026-13"])
        reader = mod._CellReader(wb)
        self.assertEqual(reader.read_date("Sheet", 1, 1, allow_month=True), "2024-02")
        self.assertEqual(reader.read_date("Sheet", 1, 2), "2024-02-29")
        self.assertEqual(reader.errors, [])
        self.assertEqual(reader.read_date("Sheet", 1, 1), "")
        self.assertEqual(reader.read_date("Sheet", 1, 3, allow_month=True), "")
        self.assertEqual(reader.read_date("Sheet", 1, 4, allow_month=True), "")
        self.assertEqual(len(reader.errors), 3)
        for addr, error in zip(["A1", "C1", "D1"], reader.errors, strict=True):
            self.assertIn(addr, error)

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
        self.assertEqual(payload["importSource"], "withdrawal_xlsx:synthetic.xlsx")
        self.assertEqual(payload["hkdUsages"][0]["importKey"], "hkd:seq:1")
        self.assertEqual(payload["usdtUsages"][0]["importKey"], "usdt:seq:1")
        self.assertEqual(payload["reconciliations"][0]["importKey"], "recon:row:2")

    @unittest.skipIf(openpyxl is None, "openpyxl is not installed")
    def test_uncached_formulas_stop_before_api_call(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            xlsx = Path(tmp) / "uncached.xlsx"
            wb = openpyxl.Workbook()
            populate_synthetic_workbook(wb)
            wb["成本池"]["B2"] = "=700*10"
            wb["成本池"]["C2"] = "=100*10"
            wb["汇总"]["E20"] = "=SUM(成本池!B2:B2)"
            wb.save(xlsx)

            with self.assertRaises(mod.WorkbookValidationError) as ctx:
                mod.parse_workbook(xlsx)
            msg = str(ctx.exception)
            self.assertIn("成本池!B2", msg)
            self.assertIn("成本池!C2", msg)
            self.assertIn("汇总!E20", msg)

            with mock.patch.object(mod, "post_import") as mock_post:
                stderr = io.StringIO()
                with redirect_stderr(stderr):
                    rc = mod.main([str(xlsx), "--replace"])
                self.assertEqual(rc, 1)
                mock_post.assert_not_called()
                self.assertIn("成本池!B2", stderr.getvalue())

    def test_compare_parity_fails_when_all_expected_metrics_missing(self) -> None:
        empty_expected = {k: None for k, *_ in mod.SUMMARY_METRIC_SPECS}
        mismatches, compared, total = mod.evaluate_parity(empty_expected, {})
        self.assertEqual(compared, 0)
        self.assertEqual(total, len(mod.SUMMARY_METRIC_SPECS))
        self.assertTrue(mismatches)

    def test_missing_source_seq_no_is_omitted_and_uses_stable_import_key(self) -> None:
        wb = _FakeWorkbook()
        populate_synthetic_workbook(wb)
        wb["HKD去向"].cell(2, 19, None)
        wb["HKD去向"]._cells[(2, 19)] = None
        wb["USDT去向"]._cells[(2, 26)] = None
        payload, _ = mod.parse_workbook_object(wb, import_source="withdrawal_xlsx:noseq.xlsx")
        self.assertNotIn("seqNo", payload["hkdUsages"][0])
        self.assertEqual(payload["hkdUsages"][0]["importKey"], "hkd:row:2")
        self.assertNotIn("seqNo", payload["usdtUsages"][0])
        self.assertEqual(payload["usdtUsages"][0]["importKey"], "usdt:row:2")

    def test_invalid_thousands_grouping_rejected_with_cell_address(self) -> None:
        wb = _FakeWorkbook()
        populate_synthetic_workbook(wb)
        wb["成本池"]["B2"] = "1,23"
        wb["成本池"]["C2"] = "1,,234"
        with self.assertRaises(mod.WorkbookValidationError) as ctx:
            mod.parse_workbook_object(wb)
        msg = str(ctx.exception)
        self.assertIn("成本池!B2", msg)
        self.assertIn("成本池!C2", msg)

        wb_ok = _FakeWorkbook()
        populate_synthetic_workbook(wb_ok)
        wb_ok["成本池"]["B2"] = "1,234.56"
        payload, _ = mod.parse_workbook_object(wb_ok)
        self.assertEqual(payload["costPeriods"][0]["investedCny"], "1234.56")

    @unittest.skipIf(openpyxl is None, "openpyxl is not installed")
    def test_replace_sends_expected_overview_and_reports_compared_count(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            xlsx = Path(tmp) / "valid.xlsx"
            wb = openpyxl.Workbook()
            populate_synthetic_workbook(wb)
            wb.save(xlsx)
            _, expected = mod.parse_workbook(xlsx)

            captured: dict[str, Any] = {}

            def fake_post(api_base: str, token: str, payload: dict[str, Any]) -> dict[str, Any]:
                captured.update(payload)
                return {
                    "costPeriodsImported": 1,
                    "batchesImported": 1,
                    "hkdUsagesImported": 1,
                    "usdtUsagesImported": 1,
                    "cashbackRulesImported": 4,
                    "reconciliationsImported": 1,
                    "overview": {**expected, "conservationBalanced": True},
                }

            stdout = io.StringIO()
            with mock.patch.object(mod, "post_import", side_effect=fake_post), redirect_stdout(stdout):
                rc = mod.main([str(xlsx), "--replace"])
            self.assertEqual(rc, 0)
            self.assertIn("expectedOverview", captured)
            self.assertEqual(len(captured["expectedOverview"]), 18)
            self.assertIn("18/18 metrics compared", stdout.getvalue())

    @unittest.skipIf(openpyxl is None, "openpyxl is not installed")
    def test_cached_empty_optional_formula_allowed_while_uncached_rejected(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            raw_xlsx = Path(tmp) / "raw.xlsx"
            cached_xlsx = Path(tmp) / "cached_empty.xlsx"
            wb = openpyxl.Workbook()
            populate_synthetic_workbook(wb)
            wb["汇总"]["K21"] = '=IF(1=1,"",6.9)'
            wb.save(raw_xlsx)

            # Without <v>, K21 is an uncached formula and must fail
            with self.assertRaises(mod.WorkbookValidationError) as ctx:
                mod.parse_workbook(raw_xlsx)
            self.assertIn("汇总!K21", str(ctx.exception))

            # Simulate Excel caching empty string (t="str" + <v />) for optional K21
            with zipfile.ZipFile(raw_xlsx, "r") as zin, zipfile.ZipFile(cached_xlsx, "w") as zout:
                for item in zin.infolist():
                    data = zin.read(item.filename)
                    if item.filename == "xl/worksheets/sheet1.xml":
                        text = data.decode("utf-8").replace(
                            '<c r="K21">',
                            '<c r="K21" t="str">',
                        )
                        data = text.encode("utf-8")
                    zout.writestr(item, data)

            _, expected = mod.parse_workbook(cached_xlsx)
            self.assertIsNone(expected["closedOfframpRate"])

    def test_reconciliation_trailing_notes_block_skipped_while_bad_rows_rejected(self) -> None:
        wb = _FakeWorkbook()
        populate_synthetic_workbook(wb)
        ws_usdt = wb["USDT去向"]
        # Footer explanation block below the reconciliation subtable (mirrors real workbook Q34:Q39)
        ws_usdt.cell(34, 17, "返现核对说明：独立记录，不参与原有USDT计算。")
        ws_usdt.cell(35, 17, "每次核对新增一行，不按月；各行是快照，不相加。")
        ws_usdt.cell(36, 17, "差额=R−S−T；较基准变化=本行差额−首行差额。")
        # Main USDT direct-spend rows at or below row 34 must still be parsed
        ws_usdt.cell(35, 2, "2026-10")
        ws_usdt.cell(35, 3, "ether.fi")
        ws_usdt.cell(35, 4, 350.00)
        ws_usdt.cell(35, 5, 50.000)
        ws_usdt.cell(35, 6, "记账本 3 笔")
        ws_usdt.cell(35, 26, 2)

        payload, _ = mod.parse_workbook_object(wb)
        self.assertEqual(len(payload["reconciliations"]), 1)
        self.assertEqual(len(payload["usdtUsages"]), 2)
        self.assertEqual(payload["usdtUsages"][1]["periodInput"], "2026-10")

        # Malformed date inside the reconciliation table (before notes header) must still fail
        wb_bad = _FakeWorkbook()
        populate_synthetic_workbook(wb_bad)
        wb_bad["USDT去向"].cell(4, 17, "2026-13-40")
        with self.assertRaises(mod.WorkbookValidationError) as ctx:
            mod.parse_workbook_object(wb_bad)
        self.assertIn("USDT去向!Q4", str(ctx.exception))

        # A row with notes-like text in Q but numeric cells in R..W must still fail
        wb_mixed = _FakeWorkbook()
        populate_synthetic_workbook(wb_mixed)
        wb_mixed["USDT去向"].cell(34, 17, "返现核对说明：误填数值")
        wb_mixed["USDT去向"].cell(34, 18, 12.34)
        with self.assertRaises(mod.WorkbookValidationError) as ctx_mixed:
            mod.parse_workbook_object(wb_mixed)
        self.assertIn("USDT去向!Q34", str(ctx_mixed.exception))


if __name__ == "__main__":
    unittest.main()
