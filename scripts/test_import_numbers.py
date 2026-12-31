"""Unit tests for scripts/import_numbers.py using purely synthetic sample data."""

from __future__ import annotations

import datetime as dt
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import import_numbers as mod


class ImportNumbersTests(unittest.TestCase):
    def test_validate_thousands_groups_before_import(self) -> None:
        self.assertEqual(mod.format_cny(mod.parse_decimal_exact("1,234.56")), "1234.56")
        self.assertEqual(mod.format_cny(mod.parse_decimal_exact("-1,234,567.89")), "-1234567.89")
        for raw in ["12,50", "1,,2", "1,23,456", "1234,567", ",123", "123,", "1.2,345", "1,234.5,6"]:
            for scale in (2, 4):
                self.assertIsNone(mod.parse_decimal_exact(raw, scale), raw)
        with self.assertRaisesRegex(ValueError, "交易流水第 2 行人民币"):
            mod.parse_tabular_ledger([["日期", "金额"], ["2026-01-01", "12,50"]])
        with self.assertRaisesRegex(ValueError, "旅行明细第 2 行原币"):
            mod.parse_tabular_ledger([], [
                ["旅行名称", "日期", "金额", "原币金额"],
                ["旅行A", "2026-01-01", 100, "1,,2"],
            ])

    def test_foreign_fields_and_trip_order_across_tables(self) -> None:
        rows = [
            ["日期", "金额", "账户", "原币金额", "原币币种", "备注"],
            ["2026-01-01", 20, "外币卡", "3.5012", " hkd "],
            ["2026-01-02", 21, "外币卡", 4, ""],
            ["2026-01-03", 22, "旅行汇总", None, None, "仅结账"],
        ]
        details = [["旅行名称", *rows[0]], ["甲", *rows[1]], ["甲", *rows[2]],
                   ["乙", "2026-01-02", 30, "现金", 0, "EUR"]]
        summary = [["旅行名称", "备注"], ["丙", "待出发"], ["甲", "已出发"]]
        parsed = mod.parse_tabular_ledger(rows, details, summary)
        trips = parsed.bundle["trips"]
        self.assertEqual([trip["name"] for trip in trips], ["甲", "乙", "丙", "仅结账"])
        self.assertEqual(trips[0]["note"], "已出发")
        for entries in [parsed.bundle["transactions"], trips[0]["expenses"]]:
            self.assertEqual(entries[0]["foreignAmount"], "3.5012")
            self.assertEqual(entries[0]["foreignCurrency"], "HKD")
            self.assertNotIn("foreignAmount", entries[1])
            self.assertNotIn("foreignCurrency", entries[1])
        self.assertNotIn("foreignCurrency", trips[1]["expenses"][0])
        self.assertEqual([a["defaultCurrency"] for a in parsed.bundle["accounts"]], ["HKD", "CNY"])
        for table in ("交易流水", "旅行明细"):
            self.assertTrue(any(f"{table}第 3 行存在外币金额" in w for w in parsed.stats.warnings))

    def test_travel_ledger_never_doubles_as_main_ledger(self) -> None:
        main = mod.TableBlock("交易流水", "主账", [
            ["日期", "类型", "金额", "类别"], ["2026-01-01", "收入", 500, "工资"],
        ])
        for trip in [
            mod.TableBlock("旅行流水", "明细", [
                ["旅行名称", "日期", "金额"], ["旅行A", "2026-01-01", 100],
            ]),
            mod.TableBlock("旅行流水", "旅行A", [
                ["日期", "金额"], ["2026-01-01", 100],
            ]),
        ]:
            for blocks in ([trip, main], [main, trip]):
                tx, expenses, summary, _ = mod.select_tables_from_sheets(blocks)
                parsed = mod.parse_tabular_ledger(tx, expenses, summary)
                self.assertEqual([t["amountCny"] for t in parsed.bundle["transactions"]], ["500.00"])
                self.assertEqual(parsed.local_monthly[(2026, 1)]["incomeCny"], "500.00")
                self.assertEqual(parsed.local_trips["旅行A"]["totalCny"], "100.00")
            with self.assertRaisesRegex(ValueError, "未找到交易流水表"):
                mod.select_tables_from_sheets([trip])

    def test_main_ledger_ambiguity_and_explicit_hints(self) -> None:
        first = mod.TableBlock("交易流水", "甲", [["日期", "金额", "方向"]])
        second = mod.TableBlock("交易流水", "乙", [["日期", "金额", "类型"]])
        other = mod.TableBlock("流水", "其他", [["日期", "金额"]])
        self.assertIs(mod.select_tables_from_sheets([other, first])[0], first.matrix)
        with self.assertRaisesRegex(ValueError, "甲.*乙.*--tx-table"):
            mod.select_tables_from_sheets([first, second])
        self.assertIs(mod.select_tables_from_sheets([first, second], tx_table_hint="乙")[0], second.matrix)
        self.assertIs(mod.select_tables_from_sheets([first, other], tx_sheet_hint="流水")[0], other.matrix)
        with self.assertRaisesRegex(ValueError, "未找到交易流水表"):
            mod.select_tables_from_sheets([first], tx_sheet_hint="不存在")

    def test_mixed_sheet_explicit_main_table(self) -> None:
        main = mod.TableBlock("交易与旅行流水", "主账", [["日期", "金额", "方向"]])
        trip = mod.TableBlock(main.sheet_name, "旅程", [["旅行名称", "日期", "金额"]])
        tx, expenses, _, _ = mod.select_tables_from_sheets(
            [trip, main], tx_sheet_hint=main.sheet_name, tx_table_hint=main.table_name
        )
        self.assertIs(tx, main.matrix)
        self.assertIs(expenses, trip.matrix)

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
        mismatches_ok, _ = mod.reconcile_import(parsed, remote_ok, strict_full=True)
        self.assertEqual(mismatches_ok, [])

        remote_bad = {
            "monthlyReconcile": [{**sep, "expenseCny": "645.00"}],
            "tripReconcile": [
                {"name": "合成测试行", **settled_trip},
                {"name": "进行中测试行", **ongoing_trip},
            ],
        }
        mismatches_bad, _ = mod.reconcile_import(parsed, remote_bad, strict_full=True)
        self.assertTrue(len(mismatches_bad) > 0)

        # Incremental reconcile allows pre-existing months from another yearly file
        remote_with_prior_year = {
            "monthlyReconcile": [
                {"year": 2025, "month": 11, "incomeCny": "5000.00", "expenseCny": "1000.00", "balanceCny": "4000.00", "count": 4},
                sep,
            ],
            "tripReconcile": [
                {"name": "2025旧旅行", "status": "settled", "expenseCount": 2, "totalCny": "500.00", "splitReimbursementCny": "0.00", "settlementAmountCny": "500.00"},
                {"name": "合成测试行", **settled_trip},
                {"name": "进行中测试行", **ongoing_trip},
            ],
        }
        inc_mismatches, inc_notes = mod.reconcile_import(parsed, remote_with_prior_year)
        self.assertEqual(inc_mismatches, [])
        self.assertEqual(len(inc_notes), 2)

    def test_trip_summary_table_before_detail_table_does_not_hijack_expenses(self) -> None:
        tx_matrix = [
            ["日期", "类型", "类别", "金额", "账户", "备注"],
            ["2026-10-05 18:00:00", "支出", "⛰️风景", "800", "旅行汇总", "示例旅行A"],
        ]
        # Summary table appears FIRST in the "旅行" sheet and includes "旅行名称" + "花费"/"CNY"
        summary_matrix = [
            ["旅行名称", "状态", "CNY", "备注"],
            ["示例旅行A", "已结束", "1000", "二人出行"],
        ]
        detail_matrix = [
            ["旅行名称", "消费时间", "类别", "金额（CNY）", "账户", "备注"],
            ["示例旅行A", "2026-10-02 12:00:00", "🍽️餐饮", "400", "卡A", "午餐"],
            ["示例旅行A", "2026-10-03 19:00:00", "🏠住宿", "600", "卡A", "酒店"],
        ]

        blocks = [
            mod.TableBlock("交易流水", "交易", tx_matrix),
            mod.TableBlock("旅行", "旅行汇总", summary_matrix),
            mod.TableBlock("旅行", "旅行明细", detail_matrix),
        ]

        tx_rows, trip_exp_rows, trip_sum_rows, _ = mod.select_tables_from_sheets(blocks)
        self.assertIsNotNone(trip_exp_rows)
        self.assertIsNotNone(trip_sum_rows)

        parsed = mod.parse_tabular_ledger(tx_rows, trip_exp_rows, trip_sum_rows)
        self.assertEqual(len(parsed.bundle["trips"]), 1)
        self.assertEqual(len(parsed.bundle["trips"][0]["expenses"]), 2)
        self.assertEqual(parsed.local_trips["示例旅行A"]["totalCny"], "1000.00")
        self.assertEqual(parsed.local_trips["示例旅行A"]["splitReimbursementCny"], "200.00")
        self.assertEqual(parsed.local_trips["示例旅行A"]["settlementAmountCny"], "800.00")

    def test_merge_multiple_yearly_workbooks_with_different_column_order_and_cross_year_trip(self) -> None:
        # 2025 file: different column order + cross-year trip expenses recorded in Dec 2025
        wb_2025_tx = [
            ["金额", "日期", "类别", "类型", "账户", "备注"],
            ["100", "2025-12-20 12:00:00", "🍽️餐饮", "支出", "卡A", "年末聚餐"],
        ]
        wb_2025_trip_exp = [
            ["日期", "旅行名称", "金额", "类别", "账户", "备注"],
            ["2025-12-31 19:00:00", "跨年雪乡行", "600", "🏠住宿", "卡A", "跨年酒店"],
        ]

        # 2026 file: standard column order + remaining expense & settlement in Jan 2026
        wb_2026_tx = [
            ["日期", "类型", "类别", "金额", "账户", "备注"],
            ["2026-01-03 20:00:00", "支出", "⛰️风景", "500", "旅行汇总", "跨年雪乡行"],
        ]
        wb_2026_trip_exp = [
            ["旅行名称", "日期", "类别", "金额", "账户", "备注"],
            ["跨年雪乡行", "2026-01-01 12:00:00", "🍽️餐饮", "400", "卡B", "新年午餐"],
        ]

        tx_rows, trip_exp_rows, trip_sum_rows = mod.merge_multi_workbook_tables(
            [
                (wb_2025_tx, wb_2025_trip_exp, None),
                (wb_2026_tx, wb_2026_trip_exp, None),
            ]
        )
        parsed = mod.parse_tabular_ledger(tx_rows, trip_exp_rows, trip_sum_rows)

        self.assertEqual(len(parsed.bundle["transactions"]), 1)
        self.assertEqual(len(parsed.bundle["trips"]), 1)
        cross = parsed.local_trips["跨年雪乡行"]
        self.assertEqual(cross["expenseCount"], 2)
        self.assertEqual(cross["totalCny"], "1000.00")
        self.assertEqual(cross["splitReimbursementCny"], "500.00")
        self.assertEqual(cross["settlementAmountCny"], "500.00")
        self.assertIn((2025, 12), parsed.local_monthly)
        self.assertIn((2026, 1), parsed.local_monthly)

    def test_account_default_currency_infers_foreign_after_blank_rows(self) -> None:
        tx_rows = [
            ["日期", "类型", "类别", "金额", "账户", "备注", "对手金额", "对手币种"],
            ["2026-01-01 10:00:00", "支出", "🏠住宿", "100", "U", "首笔无原币", "", ""],
            ["2026-01-02 10:00:00", "支出", "🍽️餐饮", "50", "旅卡", "主账无原币", "", ""],
            ["2026-01-03 10:00:00", "支出", "🍽️餐饮", "80", "多币卡", "首笔无原币", "", ""],
            ["2026-01-04 10:00:00", "支出", "🍽️餐饮", "20", "现金", "人民币支出", "", ""],
            ["2026-01-05 10:00:00", "支出", "🛍️购物", "72", "U", "次笔美元", "10", "usd"],
            ["2026-01-06 10:00:00", "支出", "🛍️购物", "50", "多币卡", "日元", "1000", "JPY"],
            ["2026-01-07 10:00:00", "支出", "🛍️购物", "90", "多币卡", "港币1", "100", "HKD"],
            ["2026-01-08 10:00:00", "支出", "🛍️购物", "90", "多币卡", "港币2", "100", "HKD"],
            ["2026-01-09 10:00:00", "支出", "🍽️餐饮", "30", "现金", "显式CNY", "30", "CNY"],
        ]
        trip_exp_rows = [
            ["旅行名称", "日期", "类别", "金额", "账户", "备注", "对手金额", "对手币种"],
            ["合成旅行", "2026-02-01 12:00:00", "🚌交通", "100", "旅卡", "港铁", "110", "hkd"],
        ]
        parsed = mod.parse_tabular_ledger(tx_rows, trip_exp_rows)
        self.assertEqual(
            parsed.bundle["accounts"],
            [
                {"name": "U", "defaultCurrency": "USD"},
                {"name": "旅卡", "defaultCurrency": "HKD"},
                {"name": "多币卡", "defaultCurrency": "HKD"},
                {"name": "现金", "defaultCurrency": "CNY"},
            ],
        )


if __name__ == "__main__":
    unittest.main()
