#!/usr/bin/env python3
"""Generate and Apple-sign Kakeibo's Apple Shortcuts (.shortcut) templates.

Produces two zero-secret shortcuts backed by a shared iCloud Drive config file
(`iCloud Drive/Shortcuts/kakeibo-config.json`) ready for static web hosting
(frontend/public/shortcuts/) and one-click import on iOS / macOS:
  1. kakeibo-auto-record.shortcut  — Screenshot OCR auto-accounting (isTrip="auto")
  2. kakeibo-trip-control.shortcut — Trip mode control (start / status / settle)

Run on macOS (uses /usr/bin/shortcuts sign --mode anyone):
    python3 scripts/build_shortcuts.py
"""

from __future__ import annotations

import argparse
import pathlib
import sys
import tempfile
from typing import Any

_SCRIPTS_DIR = str(pathlib.Path(__file__).resolve().parent)
if _SCRIPTS_DIR not in sys.path:
    sys.path.insert(0, _SCRIPTS_DIR)

from lib.shortcut_dsl import (  # noqa: E402
    ShortcutBuilder,
    attachment,
    dict_text_item,
    out_ref,
    sign_shortcut,
    token_string,
    var_ref,
    wf_dict_value,
)

AMOUNT_REGEX = (
    r"(?<!\d:)(?<![A-Za-z0-9v])(?:[+-]\s?)?"
    r"(?:¥\s?(?!0+(?:\.0{1,2})?(?![\d.]))(?:\d{1,3}(?:,\d{3})+|\d+)(?:\.\d{1,2})?"
    r"|(?!0+(?:\.0{1,2})?(?![\d.]))(?:\d{1,3}(?:,\d{3})+|\d+)\.\d{1,2}"
    r"|(?!0+(?!\d))(?:\d{1,3}(?:,\d{3})+|\d+)\s?元)"
    r"(?![:：]\d)(?![\d.])"
)

DATE_REGEX = (
    r"\d{4}[-年/]\d{1,2}[-月/]\d{1,2}日?\s?\d{2}:\d{2}(?::\d{2})?"
    r"|\d{4}[-/]\d{1,2}[-/]\d{1,2}"
)

# Shortcuts' "Get Dictionary Value" treats "." as nested path syntax, so replace
# literal dots in foreignCurrencies keys and the lookup key with a safe token.
FOREIGN_KEY_DOT_PLACEHOLDER = "___DOT___"


def build_auto_record_shortcut() -> dict[str, Any]:
    """Build Kakeibo 自动记账 shortcut (OCR + shared iCloud config + dynamic options + auto trip routing)."""
    b = ShortcutBuilder("kakeibo-auto-record-v3", icon_color=4282601983, icon_glyph=59514)

    # 1. Screenshot -> OCR text first (capture payment screen before any file or network I/O)
    shot_uuid = b.next_uuid("screenshot")
    b.add("is.workflow.actions.takescreenshot", {"UUID": shot_uuid})

    ocr_uuid = b.next_uuid("ocr")
    b.add(
        "is.workflow.actions.extracttextfromimage",
        {
            "UUID": ocr_uuid,
            "WFImage": attachment(out_ref(shot_uuid, "截屏")),
        },
    )

    # 2. Load server URL & write-only API token from shared iCloud Drive config
    b.add_server_and_token_config()

    # 2.5 Fetch live active categories, accounts, and foreign currency map from backend
    opts_req_uuid = b.next_uuid("opts-http")
    b.add(
        "is.workflow.actions.downloadurl",
        {
            "UUID": opts_req_uuid,
            "WFURL": token_string([var_ref("服务器地址"), "/api/v1/ingest/options"]),
            "WFHTTPMethod": "GET",
            "Advanced": True,
            "ShowHeaders": True,
            "WFHTTPHeaders": wf_dict_value(
                [
                    dict_text_item("Authorization", ["Bearer ", var_ref("Token")]),
                ]
            ),
        },
    )
    opts_dict_uuid = b.next_uuid("opts-dict")
    b.add(
        "is.workflow.actions.detect.dictionary",
        {
            "UUID": opts_dict_uuid,
            "WFInput": attachment(out_ref(opts_req_uuid, "URL的内容")),
        },
    )
    opts_acc_uuid = b.next_uuid("opts-accounts")
    b.add(
        "is.workflow.actions.getvalueforkey",
        {
            "UUID": opts_acc_uuid,
            "WFDictionaryKey": "accounts",
            "WFGetDictionaryValueType": "Value",
            "WFInput": attachment(out_ref(opts_dict_uuid, "词典")),
        },
    )

    opts_empty_group = b.next_uuid("if-opts-empty")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": opts_empty_group,
            "WFControlFlowMode": 0,
            "WFCondition": 101,  # accounts missing -> auth/network error
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(opts_acc_uuid, "词典值")),
            },
        },
    )
    opts_err_uuid = b.next_uuid("opts-error")
    b.add(
        "is.workflow.actions.getvalueforkey",
        {
            "UUID": opts_err_uuid,
            "WFDictionaryKey": "error",
            "WFGetDictionaryValueType": "Value",
            "WFInput": attachment(out_ref(opts_dict_uuid, "词典")),
        },
    )
    opts_err_group = b.next_uuid("if-opts-err")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": opts_err_group,
            "WFControlFlowMode": 0,
            "WFCondition": 101,
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(opts_err_uuid, "词典值")),
            },
        },
    )
    b.add(
        "is.workflow.actions.notification",
        {
            "UUID": b.next_uuid("opts-notify-fallback"),
            "WFNotificationActionTitle": "❌ Kakeibo 获取账户与分类失败",
            "WFNotificationActionBody": "请检查服务器地址、网络连通性或快捷指令 Token",
        },
    )
    b.add(
        "is.workflow.actions.conditional",
        {"GroupingIdentifier": opts_err_group, "WFControlFlowMode": 1},
    )
    b.add(
        "is.workflow.actions.notification",
        {
            "UUID": b.next_uuid("opts-notify-err"),
            "WFNotificationActionTitle": "❌ Kakeibo 获取账户与分类失败",
            "WFNotificationActionBody": token_string([out_ref(opts_err_uuid, "词典值")]),
        },
    )
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("opts-endif-err"),
            "GroupingIdentifier": opts_err_group,
            "WFControlFlowMode": 2,
        },
    )
    b.add("is.workflow.actions.exit", {})
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("opts-endif-empty"),
            "GroupingIdentifier": opts_empty_group,
            "WFControlFlowMode": 2,
        },
    )

    opts_exp_uuid = b.next_uuid("opts-expense-cats")
    b.add(
        "is.workflow.actions.getvalueforkey",
        {
            "UUID": opts_exp_uuid,
            "WFDictionaryKey": "expenseCategories",
            "WFGetDictionaryValueType": "Value",
            "WFInput": attachment(out_ref(opts_dict_uuid, "词典")),
        },
    )
    opts_inc_uuid = b.next_uuid("opts-income-cats")
    b.add(
        "is.workflow.actions.getvalueforkey",
        {
            "UUID": opts_inc_uuid,
            "WFDictionaryKey": "incomeCategories",
            "WFGetDictionaryValueType": "Value",
            "WFInput": attachment(out_ref(opts_dict_uuid, "词典")),
        },
    )
    opts_fx_raw_uuid = b.next_uuid("opts-fx-raw")
    b.add(
        "is.workflow.actions.getvalueforkey",
        {
            "UUID": opts_fx_raw_uuid,
            "WFDictionaryKey": "foreignCurrencies",
            "WFGetDictionaryValueType": "Value",
            "WFInput": attachment(out_ref(opts_dict_uuid, "词典")),
        },
    )
    opts_fx_sanitized_uuid = b.next_uuid("opts-fx-sanitize-dot")
    b.add(
        "is.workflow.actions.text.replace",
        {
            "UUID": opts_fx_sanitized_uuid,
            "WFInput": token_string([out_ref(opts_fx_raw_uuid, "词典值")]),
            "WFReplaceTextFind": ".",
            "WFReplaceTextReplace": FOREIGN_KEY_DOT_PLACEHOLDER,
            "WFReplaceTextRegularExpression": False,
        },
    )
    opts_fx_dict_uuid = b.next_uuid("opts-fx-dict")
    b.add(
        "is.workflow.actions.detect.dictionary",
        {
            "UUID": opts_fx_dict_uuid,
            "WFInput": attachment(out_ref(opts_fx_sanitized_uuid, "更新后的文本")),
        },
    )

    # 3. Extract amount via regex; handle >1, ==1, ==0 cleanly
    amt_match_uuid = b.next_uuid("amount-match")
    b.add(
        "is.workflow.actions.text.match",
        {
            "UUID": amt_match_uuid,
            "WFMatchTextPattern": AMOUNT_REGEX,
            "text": token_string([out_ref(ocr_uuid, "图像中的文本")]),
        },
    )

    amt_count_uuid = b.next_uuid("amount-count")
    b.add(
        "is.workflow.actions.count",
        {
            "UUID": amt_count_uuid,
            "Input": attachment(out_ref(amt_match_uuid, "匹配")),
        },
    )

    amt_gt1_group = b.next_uuid("if-amt-gt1")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": amt_gt1_group,
            "WFControlFlowMode": 0,
            "WFCondition": 2,  # greater than
            "WFNumberValue": "1",
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(amt_count_uuid, "计数")),
            },
        },
    )
    amt_pick_uuid = b.next_uuid("amount-pick")
    b.add(
        "is.workflow.actions.choosefromlist",
        {
            "UUID": amt_pick_uuid,
            "WFInput": attachment(out_ref(amt_match_uuid, "匹配")),
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {
            "WFInput": attachment(out_ref(amt_pick_uuid, "所选项目")),
            "WFVariableName": "amount",
        },
    )

    b.add(
        "is.workflow.actions.conditional",
        {"GroupingIdentifier": amt_gt1_group, "WFControlFlowMode": 1},
    )

    amt_gt0_group = b.next_uuid("if-amt-gt0")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": amt_gt0_group,
            "WFControlFlowMode": 0,
            "WFCondition": 2,  # greater than 0 -> exactly 1 match
            "WFNumberValue": "0",
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(amt_count_uuid, "计数")),
            },
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {
            "WFInput": attachment(out_ref(amt_match_uuid, "匹配")),
            "WFVariableName": "amount",
        },
    )

    b.add(
        "is.workflow.actions.conditional",
        {"GroupingIdentifier": amt_gt0_group, "WFControlFlowMode": 1},
    )
    amt_ask_uuid = b.next_uuid("amount-ask")
    b.add(
        "is.workflow.actions.ask",
        {
            "UUID": amt_ask_uuid,
            "WFAllowsMultilineText": False,
            "WFAskActionAllowsNegativeNumbers": False,
            "WFInputType": "Number",
            "WFAskActionPrompt": "未识别到金额，请手动输入",
        },
    )
    amt_empty_group = b.next_uuid("if-amt-empty")
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-amt-empty-start"),
            "GroupingIdentifier": amt_empty_group,
            "WFControlFlowMode": 0,
            "WFCondition": 101,
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(amt_ask_uuid, "请求输入")),
            },
        },
    )
    b.add(
        "is.workflow.actions.notification",
        {
            "UUID": b.next_uuid("notify-bad-amt"),
            "WFNotificationActionTitle": "✖ 金额输入错误",
            "WFNotificationActionBody": "请重新运行并正确输入",
        },
    )
    b.add("is.workflow.actions.exit", {})
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-amt-empty-end"),
            "GroupingIdentifier": amt_empty_group,
            "WFControlFlowMode": 2,
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {
            "WFInput": attachment(out_ref(amt_ask_uuid, "请求输入")),
            "WFVariableName": "amount",
        },
    )
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-amt-gt0-end"),
            "GroupingIdentifier": amt_gt0_group,
            "WFControlFlowMode": 2,
        },
    )
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-amt-gt1-end"),
            "GroupingIdentifier": amt_gt1_group,
            "WFControlFlowMode": 2,
        },
    )

    # Normalize amount: strip '-' and '¥', detect number, format
    strip_minus_uuid = b.next_uuid("strip-minus")
    b.add(
        "is.workflow.actions.text.replace",
        {
            "UUID": strip_minus_uuid,
            "WFInput": token_string([var_ref("amount")]),
            "WFReplaceTextFind": "-",
            "WFReplaceTextReplace": " ",
        },
    )
    strip_yen_uuid = b.next_uuid("strip-yen")
    b.add(
        "is.workflow.actions.text.replace",
        {
            "UUID": strip_yen_uuid,
            "WFInput": token_string([out_ref(strip_minus_uuid, "更新后的文本")]),
            "WFReplaceTextFind": "¥",
            "WFReplaceTextReplace": " ",
        },
    )
    detect_num_uuid = b.next_uuid("detect-amount")
    b.add(
        "is.workflow.actions.detect.number",
        {
            "UUID": detect_num_uuid,
            "WFInput": attachment(out_ref(strip_yen_uuid, "更新后的文本")),
        },
    )
    fmt_num_uuid = b.next_uuid("format-amount")
    b.add(
        "is.workflow.actions.format.number",
        {
            "UUID": fmt_num_uuid,
            "WFNumber": attachment(out_ref(detect_num_uuid, "数字")),
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {
            "WFInput": attachment(out_ref(fmt_num_uuid, "格式化后的数字")),
            "WFVariableName": "金额",
        },
    )

    # 4. Direction & dynamic Category menu fetched from GET /api/v1/ingest/options
    dir_menu_group = b.next_uuid("dir-menu")
    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "GroupingIdentifier": dir_menu_group,
            "WFControlFlowMode": 0,
            "WFMenuPrompt": token_string(["记账金额为", var_ref("金额"), "元，它属于"]),
            "WFMenuItems": ["📤支出", "📥收入"],
        },
    )

    # Expense branch
    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "GroupingIdentifier": dir_menu_group,
            "WFControlFlowMode": 1,
            "WFMenuItemTitle": "📤支出",
        },
    )
    exp_dir_uuid = b.next_uuid("dir-expense")
    b.add("is.workflow.actions.gettext", {"UUID": exp_dir_uuid, "WFTextActionText": "支出"})
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(exp_dir_uuid, "文本")), "WFVariableName": "收支"},
    )
    exp_pick_uuid = b.next_uuid("expense-cat-pick")
    b.add(
        "is.workflow.actions.choosefromlist",
        {"UUID": exp_pick_uuid, "WFInput": attachment(out_ref(opts_exp_uuid, "词典值"))},
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(exp_pick_uuid, "选取的项目")), "WFVariableName": "分类"},
    )

    # Income branch
    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "GroupingIdentifier": dir_menu_group,
            "WFControlFlowMode": 1,
            "WFMenuItemTitle": "📥收入",
        },
    )
    inc_dir_uuid = b.next_uuid("dir-income")
    b.add("is.workflow.actions.gettext", {"UUID": inc_dir_uuid, "WFTextActionText": "收入"})
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(inc_dir_uuid, "文本")), "WFVariableName": "收支"},
    )
    inc_pick_uuid = b.next_uuid("income-cat-pick")
    b.add(
        "is.workflow.actions.choosefromlist",
        {"UUID": inc_pick_uuid, "WFInput": attachment(out_ref(opts_inc_uuid, "词典值"))},
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(inc_pick_uuid, "选取的项目")), "WFVariableName": "分类"},
    )

    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "UUID": b.next_uuid("dir-menu-end"),
            "GroupingIdentifier": dir_menu_group,
            "WFControlFlowMode": 2,
        },
    )

    # 5. Dynamic Account selection + automatic foreign currency prompt from foreignCurrencies map
    acc_pick_uuid = b.next_uuid("account-pick")
    b.add(
        "is.workflow.actions.choosefromlist",
        {"UUID": acc_pick_uuid, "WFInput": attachment(out_ref(opts_acc_uuid, "词典值"))},
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(acc_pick_uuid, "所选项目")), "WFVariableName": "账户"},
    )

    fx_init_empty_uuid = b.next_uuid("fx-init-empty")
    b.add("is.workflow.actions.gettext", {"UUID": fx_init_empty_uuid, "WFTextActionText": ""})
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(fx_init_empty_uuid, "文本")), "WFVariableName": "对手金额"},
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(fx_init_empty_uuid, "文本")), "WFVariableName": "对手币种"},
    )

    acc_key_uuid = b.next_uuid("fx-account-key")
    b.add(
        "is.workflow.actions.text.replace",
        {
            "UUID": acc_key_uuid,
            "WFInput": token_string([var_ref("账户")]),
            "WFReplaceTextFind": ".",
            "WFReplaceTextReplace": FOREIGN_KEY_DOT_PLACEHOLDER,
            "WFReplaceTextRegularExpression": False,
        },
    )

    fx_cur_uuid = b.next_uuid("fx-account-currency")
    b.add(
        "is.workflow.actions.getvalueforkey",
        {
            "UUID": fx_cur_uuid,
            "WFDictionaryKey": token_string([out_ref(acc_key_uuid, "更新后的文本")]),
            "WFGetDictionaryValueType": "Value",
            "WFInput": attachment(out_ref(opts_fx_dict_uuid, "词典")),
        },
    )

    fx_group = b.next_uuid("if-fx-account")
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-fx-start"),
            "GroupingIdentifier": fx_group,
            "WFControlFlowMode": 0,
            "WFCondition": 101,  # no foreign currency mapping -> base currency (CNY) account
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(fx_cur_uuid, "词典值")),
            },
        },
    )

    b.add(
        "is.workflow.actions.conditional",
        {"GroupingIdentifier": fx_group, "WFControlFlowMode": 1},
    )
    fx_ask_uuid = b.next_uuid("fx-ask")
    b.add(
        "is.workflow.actions.ask",
        {
            "UUID": fx_ask_uuid,
            "WFAllowsMultilineText": False,
            "WFInputType": "Text",
            "WFAskActionPrompt": token_string(
                ["对手金额（", out_ref(fx_cur_uuid, "词典值"), "，可留空）"]
            ),
        },
    )
    fx_strip_minus_uuid = b.next_uuid("fx-strip-minus")
    b.add(
        "is.workflow.actions.text.replace",
        {
            "UUID": fx_strip_minus_uuid,
            "WFInput": token_string([out_ref(fx_ask_uuid, "请求输入")]),
            "WFReplaceTextFind": "-",
            "WFReplaceTextReplace": " ",
            "WFReplaceTextRegularExpression": False,
        },
    )
    fx_num_uuid = b.next_uuid("fx-detect")
    b.add(
        "is.workflow.actions.detect.number",
        {"UUID": fx_num_uuid, "WFInput": attachment(out_ref(fx_strip_minus_uuid, "更新后的文本"))},
    )

    fx_empty_group = b.next_uuid("if-fx-num-empty")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": fx_empty_group,
            "WFControlFlowMode": 0,
            "WFCondition": 101,  # empty or non-numeric -> leave omitted
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(fx_num_uuid, "数字")),
            },
        },
    )
    b.add(
        "is.workflow.actions.conditional",
        {"GroupingIdentifier": fx_empty_group, "WFControlFlowMode": 1},
    )

    fx_pos_group = b.next_uuid("if-fx-positive")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": fx_pos_group,
            "WFControlFlowMode": 0,
            "WFCondition": 2,  # greater than 0
            "WFNumberValue": "0",
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(fx_num_uuid, "数字")),
            },
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(fx_num_uuid, "数字")), "WFVariableName": "对手金额"},
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(fx_cur_uuid, "词典值")), "WFVariableName": "对手币种"},
    )
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-fx-positive-end"),
            "GroupingIdentifier": fx_pos_group,
            "WFControlFlowMode": 2,
        },
    )
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-fx-num-empty-end"),
            "GroupingIdentifier": fx_empty_group,
            "WFControlFlowMode": 2,
        },
    )
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-fx-end"),
            "GroupingIdentifier": fx_group,
            "WFControlFlowMode": 2,
        },
    )

    # 6. Note prompt (empty stays empty — no \u200b placeholder needed)
    note_ask_uuid = b.next_uuid("note-ask")
    b.add(
        "is.workflow.actions.ask",
        {
            "UUID": note_ask_uuid,
            "WFAllowsMultilineText": False,
            "WFInputType": "Text",
            "WFAskActionPrompt": "备注（可留空）",
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(note_ask_uuid, "请求输入")), "WFVariableName": "备注"},
    )

    # 7. Extract date from OCR text; leave empty when unmatched so server uses Asia/Shanghai now
    date_match_uuid = b.next_uuid("date-match")
    b.add(
        "is.workflow.actions.text.match",
        {
            "UUID": date_match_uuid,
            "WFMatchTextPattern": DATE_REGEX,
            "text": token_string([out_ref(ocr_uuid, "图像中的文本")]),
        },
    )
    date_count_uuid = b.next_uuid("date-count")
    b.add(
        "is.workflow.actions.count",
        {"UUID": date_count_uuid, "Input": attachment(out_ref(date_match_uuid, "匹配"))},
    )

    date_gt1_group = b.next_uuid("if-date-gt1")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": date_gt1_group,
            "WFControlFlowMode": 0,
            "WFCondition": 2,
            "WFNumberValue": "1",
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(date_count_uuid, "计数")),
            },
        },
    )
    date_pick_uuid = b.next_uuid("date-pick")
    b.add(
        "is.workflow.actions.choosefromlist",
        {"UUID": date_pick_uuid, "WFInput": attachment(out_ref(date_match_uuid, "匹配"))},
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(date_pick_uuid, "所选项目")), "WFVariableName": "日期"},
    )

    b.add(
        "is.workflow.actions.conditional",
        {"GroupingIdentifier": date_gt1_group, "WFControlFlowMode": 1},
    )
    date_gt0_group = b.next_uuid("if-date-gt0")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": date_gt0_group,
            "WFControlFlowMode": 0,
            "WFCondition": 2,
            "WFNumberValue": "0",
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(out_ref(date_count_uuid, "计数")),
            },
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(date_match_uuid, "匹配")), "WFVariableName": "日期"},
    )
    b.add(
        "is.workflow.actions.conditional",
        {"GroupingIdentifier": date_gt0_group, "WFControlFlowMode": 1},
    )
    empty_date_uuid = b.next_uuid("empty-date")
    b.add("is.workflow.actions.gettext", {"UUID": empty_date_uuid, "WFTextActionText": ""})
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(empty_date_uuid, "文本")), "WFVariableName": "日期"},
    )
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-date-gt0-end"),
            "GroupingIdentifier": date_gt0_group,
            "WFControlFlowMode": 2,
        },
    )
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("if-date-gt1-end"),
            "GroupingIdentifier": date_gt1_group,
            "WFControlFlowMode": 2,
        },
    )

    # 8. POST /api/v1/ingest/transaction with isTrip="auto" and show summary notification
    b.add_post_and_notify(
        tag="tx",
        api_path="/api/v1/ingest/transaction",
        json_items=[
            dict_text_item("occurredAt", [var_ref("日期")]),
            dict_text_item("direction", [var_ref("收支")]),
            dict_text_item("category", [var_ref("分类")]),
            dict_text_item("amount", [var_ref("金额")]),
            dict_text_item("account", [var_ref("账户")]),
            dict_text_item("note", [var_ref("备注")]),
            dict_text_item("foreignAmount", [var_ref("对手金额")]),
            dict_text_item("foreignCurrency", [var_ref("对手币种")]),
            dict_text_item("isTrip", ["auto"]),
        ],
        success_title="✅ Kakeibo 记账成功",
        failure_title="❌ Kakeibo 记账失败",
    )

    # 9. Return to home screen
    b.add("is.workflow.actions.returntohomescreen", {})

    return b.build()


def build_trip_control_shortcut() -> dict[str, Any]:
    """Build Kakeibo 旅行模式控制 shortcut (shared iCloud config + start / status / settle)."""
    b = ShortcutBuilder("kakeibo-trip-control-v2", icon_color=4292093695, icon_glyph=59771)

    # 1. Load server URL & write-only API token from shared iCloud Drive config
    b.add_server_and_token_config()

    # 2. Trip control menu
    menu_group = b.next_uuid("trip-menu")
    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "GroupingIdentifier": menu_group,
            "WFControlFlowMode": 0,
            "WFMenuPrompt": "Kakeibo 旅行模式",
            "WFMenuItems": [
                "✈️ 开始旅行",
                "📊 查看当前旅行",
                "🏁 结束旅行",
            ],
        },
    )

    # Option 1: Start trip
    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "GroupingIdentifier": menu_group,
            "WFControlFlowMode": 1,
            "WFMenuItemTitle": "✈️ 开始旅行",
        },
    )
    name_ask_uuid = b.next_uuid("trip-name-ask")
    b.add(
        "is.workflow.actions.ask",
        {
            "UUID": name_ask_uuid,
            "WFAllowsMultilineText": False,
            "WFInputType": "Text",
            "WFAskActionPrompt": "旅行名称（例如：2026东京）",
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(name_ask_uuid, "请求输入")), "WFVariableName": "旅行名称"},
    )
    name_empty_group = b.next_uuid("if-trip-name-empty")
    b.add(
        "is.workflow.actions.conditional",
        {
            "GroupingIdentifier": name_empty_group,
            "WFControlFlowMode": 0,
            "WFCondition": 101,
            "WFInput": {
                "Type": "Variable",
                "Variable": attachment(var_ref("旅行名称")),
            },
        },
    )
    b.add(
        "is.workflow.actions.notification",
        {
            "UUID": b.next_uuid("notify-trip-name-empty"),
            "WFNotificationActionTitle": "未开始旅行",
            "WFNotificationActionBody": "旅行名称不能为空",
        },
    )
    b.add("is.workflow.actions.exit", {})
    b.add(
        "is.workflow.actions.conditional",
        {
            "UUID": b.next_uuid("endif-trip-name-empty"),
            "GroupingIdentifier": name_empty_group,
            "WFControlFlowMode": 2,
        },
    )
    b.add_post_and_notify(
        tag="trip-start",
        api_path="/api/v1/ingest/trip",
        json_items=[
            dict_text_item("action", ["start"]),
            dict_text_item("name", [var_ref("旅行名称")]),
        ],
        success_title="✈️ 已开始旅行",
        failure_title="❌ 开始旅行失败",
    )

    # Option 2: Check current trip status
    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "GroupingIdentifier": menu_group,
            "WFControlFlowMode": 1,
            "WFMenuItemTitle": "📊 查看当前旅行",
        },
    )
    b.add_post_and_notify(
        tag="trip-status",
        api_path="/api/v1/ingest/trip",
        json_items=[
            dict_text_item("action", ["status"]),
        ],
        success_title="📊 当前旅行状态",
        failure_title="❌ 查询旅行状态失败",
    )

    # Option 3: Settle active trip (optional AA reimbursement)
    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "GroupingIdentifier": menu_group,
            "WFControlFlowMode": 1,
            "WFMenuItemTitle": "🏁 结束旅行",
        },
    )
    split_ask_uuid = b.next_uuid("trip-split-ask")
    b.add(
        "is.workflow.actions.ask",
        {
            "UUID": split_ask_uuid,
            "WFAllowsMultilineText": False,
            "WFAskActionAllowsNegativeNumbers": False,
            "WFInputType": "Number",
            "WFAskActionPrompt": "同行分摊返还（CNY，无分摊直接点完成）",
        },
    )
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(split_ask_uuid, "请求输入")), "WFVariableName": "分摊返还"},
    )
    b.add_post_and_notify(
        tag="trip-settle",
        api_path="/api/v1/ingest/trip",
        json_items=[
            dict_text_item("action", ["settle"]),
            dict_text_item("splitReimbursementCny", [var_ref("分摊返还")]),
        ],
        success_title="🏁 旅行已结账入主账",
        failure_title="❌ 结束旅行失败",
    )

    b.add(
        "is.workflow.actions.choosefrommenu",
        {
            "UUID": b.next_uuid("trip-menu-end"),
            "GroupingIdentifier": menu_group,
            "WFControlFlowMode": 2,
        },
    )

    b.add("is.workflow.actions.returntohomescreen", {})

    return b.build()


SHORTCUT_SPECS = [
    ("kakeibo-auto-record.shortcut", build_auto_record_shortcut),
    ("kakeibo-trip-control.shortcut", build_trip_control_shortcut),
]


def generate_shortcuts(output_dir: pathlib.Path, *, sign: bool = True, mode: str = "anyone") -> list[pathlib.Path]:
    output_dir.mkdir(parents=True, exist_ok=True)
    generated: list[pathlib.Path] = []

    with tempfile.TemporaryDirectory(prefix="kakeibo-shortcuts-") as tmp_dir:
        tmp_path = pathlib.Path(tmp_dir)
        for filename, builder in SHORTCUT_SPECS:
            workflow = builder()
            target = output_dir / filename
            sign_shortcut(workflow, filename, target, tmp_path, sign=sign, mode=mode)
            generated.append(target)

    return generated


def main() -> int:
    repo_root = pathlib.Path(__file__).resolve().parent.parent
    parser = argparse.ArgumentParser(description="Build and sign Kakeibo Apple Shortcuts templates")
    parser.add_argument(
        "--output-dir",
        type=pathlib.Path,
        default=repo_root / "frontend" / "public" / "shortcuts",
        help="Destination directory for signed .shortcut files",
    )
    parser.add_argument(
        "--mode",
        choices=["anyone", "people-who-know-me"],
        default="anyone",
        help="macOS `shortcuts sign` signing mode (default: anyone)",
    )
    parser.add_argument(
        "--unsigned",
        action="store_true",
        help="Write unsigned binary plist .shortcut files without calling `shortcuts sign`",
    )
    args = parser.parse_args()

    paths = generate_shortcuts(args.output_dir, sign=not args.unsigned, mode=args.mode)
    for p in paths:
        print(f"Generated {p} ({p.stat().st_size} bytes)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
