"""Unit tests for scripts/import_numbers.py using purely synthetic sample data."""

from __future__ import annotations

import datetime as dt
import unittest
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
import import_numbers as mod


class ImportNumbersTests(unittest.TestCase):
    def test_dirty_data_cleaning_and_fused_dates(self) -> None:
        tz = dt.timezone(dt.timedelta(hours=8))
        d1 = mod.parse_occurred_at("\u200b2026/9/516:10:00", tz)
        self.assertEqual(d1, dt.datetime(2026, 9, 5, 16, 10, 0, tzinfo=tz))

        d2 = mod.parse_occurred_at("2026/10/1516:10:00", tz)
        self.assertEqual(d2, dt.datetime(2026, 10, 15, 16, 10, 0, tzinfo=tz))

        d3 = mod.parse_occurred_at(dt.datetime(2026, 5, 1, 9, 30), tz)
        self.assertEqual(d3, dt.datetime(2026, 5, 1, 9, 30, 0, tzinfo=tz))

        self.assertEqual(mod.clean_text("\u200b 午餐 \ufeff"), "午餐")
        self.assertEqual(mod.format_foreign(mod.parse_decimal_exact("\u200b2.84", scale=4)), "2.84")

    def test_parse_tabular_ledger_with_trips_aa_split_and_reconcile(self) -> None:
        tx_rows = [
            ["日期", "类型", "类别", "金额", "账户", "备注", "对手金额", "对手币种"],
            [None, None, None, None, None, None, None, None],  # empty month separator
            ["\u200b2026/9/516:10:00", "支出", "🍽️餐饮", "45.5", "卡A", "\u200b午饭", "\u200b6.88", "usd"],
            ["2026-09-10 09:00:00", "收入", "💵工资", 10000, "卡B", "九月薪资", "", ""],
            ["2026-09-20 20:00:00", "支出", "⛰️风景", "600", "旅行汇总", "合成测试行", "", ""],
            ["合计", "", "", "645.5", "", "", "", ""],  # summary row skipped
        ]
        trip_exp_rows = [
            ["旅行名称", "日期", "类别", "金额", "账户", "备注", "对手金额", "对手币种"],
            [None, None, None, None, None, None, None, None],
            ["合成测试行", "2026-09-18 12:00:00", "🍽️餐饮", "300", "卡A", "晚餐", "42.50", "USD"],
            ["合成测试行", "2026-09-19 14:00:00", "🏠住宿", "700", "卡B", "酒店", "", ""],
            ["进行中测试行", "2026-09-28 11:00:00", "🚌交通", "120", "卡A", "高铁", "", ""],
        ]

        parsed = mod.parse_tabular_ledger(tx_rows, trip_exp_rows)

        # Normal transactions exclude the "旅行汇总" settlement row and summary/empty rows
        self.assertEqual(len(parsed.bundle["transactions"]), 2)
        self.assertEqual(parsed.bundle["transactions"][0]["amountCny"], "45.50")
        self.assertEqual(parsed.bundle["transactions"][0]["foreignAmount"], "6.88")
        self.assertEqual(parsed.bundle["transactions"][0]["foreignCurrency"], "USD")

        # Trips: 1 settled with AA split 1000 - 600 = 400, 1 ongoing
        self.assertEqual(len(parsed.bundle["trips"]), 2)
        settled_trip = parsed.local_trips["合成测试行"]
        self.assertEqual(settled_trip["status"], "settled")
        self.assertEqual(settled_trip["totalCny"], "1000.00")
        self.assertEqual(settled_trip["splitReimbursementCny"], "400.00")
        self.assertEqual(settled_trip["settlementAmountCny"], "600.00")

        ongoing_trip = parsed.local_trips["进行中测试行"]
        self.assertEqual(ongoing_trip["status"], "ongoing")
        self.assertEqual(ongoing_trip["totalCny"], "120.00")
        self.assertIsNone(ongoing_trip["settlementAmountCny"])

        # Monthly main-ledger total includes normal expense (45.50) + settled trip net (600.00) = 645.50
        sep = parsed.local_monthly[(2026, 9)]
        self.assertEqual(sep["incomeCny"], "10000.00")
        self.assertEqual(sep["expenseCny"], "645.50")
        self.assertEqual(sep["balanceCny"], "9354.50")
        self.assertEqual(sep["count"], 3)

        # Reconciliation passes on exact match and flags drift
        remote_ok = {
            "monthlyReconcile": [sep],
            "tripReconcile": [
                {"name": "合成测试行", **settled_trip},
                {"name": "进行中测试行", **ongoing_trip},
            ],
        }
        self.assertEqual(mod.reconcile_import(parsed, remote_ok), [])

        remote_bad = {
            "monthlyReconcile": [{**sep, "expenseCny": "645.00"}],
            "tripReconcile": [
                {"name": "合成测试行", **settled_trip},
                {"name": "进行中测试行", **ongoing_trip},
            ],
        }
        self.assertTrue(len(mod.reconcile_import(parsed, remote_bad)) > 0)


if __name__ == "__main__":
    unittest.main()
