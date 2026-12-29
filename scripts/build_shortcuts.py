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
import plistlib
import shutil
import subprocess
import tempfile
import uuid
from typing import Any

# Match modern macOS / iOS Shortcuts client metadata.
WORKFLOW_CLIENT_VERSION = "5206.0.6.501"
WORKFLOW_MIN_CLIENT_VERSION = 1106
WORKFLOW_MIN_CLIENT_VERSION_STR = "1106"

# Shared config file relative to the default iCloud Drive "Shortcuts" folder.
SHARED_CONFIG_PATH = "kakeibo-config.json"

DEFAULT_INPUT_CLASSES = [
    "WFAppContentItem",
    "WFAppStoreAppContentItem",
    "WFArticleContentItem",
    "WFContactContentItem",
    "WFDateContentItem",
    "WFEmailAddressContentItem",
    "WFFolderContentItem",
    "WFGenericFileContentItem",
    "WFImageContentItem",
    "WFiTunesProductContentItem",
    "WFLocationContentItem",
    "WFDCMapsLinkContentItem",
    "WFAVAssetContentItem",
    "WFPDFContentItem",
    "WFPhoneNumberContentItem",
    "WFRichTextContentItem",
    "WFSafariWebPageContentItem",
    "WFStringContentItem",
    "WFURLContentItem",
]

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

# Deterministic namespace UUID so regenerated plists are reproducible in Git.
_UUID_NAMESPACE = uuid.UUID("7f3b98e1-2a4c-4c19-9e6a-510d8b2f1c44")


def _utf16_len(text: str) -> int:
    return len(text.encode("utf-16-le")) // 2


def var_ref(name: str) -> dict[str, Any]:
    return {"Type": "Variable", "VariableName": name}


def out_ref(action_uuid: str, output_name: str) -> dict[str, Any]:
    return {
        "Type": "ActionOutput",
        "OutputUUID": action_uuid,
        "OutputName": output_name,
    }


def attachment(value: dict[str, Any]) -> dict[str, Any]:
    return {
        "Value": value,
        "WFSerializationType": "WFTextTokenAttachment",
    }


def token_string(parts: list[str | dict[str, Any]]) -> dict[str, Any]:
    """Build a WFTextTokenString with accurate UTF-16 attachment offsets."""
    buf: list[str] = []
    attachments: dict[str, dict[str, Any]] = {}
    offset = 0
    for part in parts:
        if isinstance(part, str):
            buf.append(part)
            offset += _utf16_len(part)
        else:
            buf.append("\ufffc")
            attachments[f"{{{offset}, 1}}"] = part
            offset += 1
    return {
        "Value": {
            "string": "".join(buf),
            "attachmentsByRange": attachments,
        },
        "WFSerializationType": "WFTextTokenString",
    }


def dict_text_item(key: str, value_parts: list[str | dict[str, Any]]) -> dict[str, Any]:
    return {
        "WFItemType": 0,
        "WFKey": token_string([key]),
        "WFValue": token_string(value_parts),
    }


def wf_dict_value(items: list[dict[str, Any]]) -> dict[str, Any]:
    return {
        "Value": {
            "WFDictionaryFieldValueItems": items,
        },
        "WFSerializationType": "WFDictionaryFieldValue",
    }


class ShortcutBuilder:
    """Imperative builder for deterministic Apple Shortcuts workflow plists."""

    def __init__(self, seed_prefix: str, icon_color: int, icon_glyph: int) -> None:
        self._seed = seed_prefix
        self._seq = 0
        self._icon_color = icon_color
        self._icon_glyph = icon_glyph
        self.actions: list[dict[str, Any]] = []
        self.import_questions: list[dict[str, Any]] = []

    def next_uuid(self, label: str) -> str:
        self._seq += 1
        return str(uuid.uuid5(_UUID_NAMESPACE, f"{self._seed}:{self._seq}:{label}")).upper()

    def add(self, identifier: str, params: dict[str, Any] | None = None) -> int:
        idx = len(self.actions)
        self.actions.append(
            {
                "WFWorkflowActionIdentifier": identifier,
                "WFWorkflowActionParameters": params or {},
            }
        )
        return idx

    def add_import_question(
        self,
        action_index: int,
        parameter_key: str,
        prompt: str,
        default_value: str = "",
    ) -> None:
        self.import_questions.append(
            {
                "ActionIndex": action_index,
                "Category": "Parameter",
                "DefaultValue": default_value,
                "ParameterKey": parameter_key,
                "Text": prompt,
            }
        )

    def add_server_and_token_config(self) -> None:
        """Load server URL and API Token from shared iCloud Drive config (prompt once on first run)."""
        # Initialize empty variables so downstream character-count checks are always well-defined.
        empty_init_uuid = self.next_uuid("cfg-init-empty")
        self.add("is.workflow.actions.gettext", {"UUID": empty_init_uuid, "WFTextActionText": ""})
        for var_name in ("服务器地址", "Token", "配置已更新"):
            self.add(
                "is.workflow.actions.setvariable",
                {
                    "WFInput": attachment(out_ref(empty_init_uuid, "文本")),
                    "WFVariableName": var_name,
                },
            )

        # 1. Read iCloud Drive/Shortcuts/kakeibo-config.json (silent when absent)
        cfg_file_uuid = self.next_uuid("cfg-file-read")
        self.add(
            "is.workflow.actions.documentpicker.open",
            {
                "UUID": cfg_file_uuid,
                "WFGetFilePath": SHARED_CONFIG_PATH,
                "WFFileErrorIfNotFound": False,
            },
        )

        cfg_file_group = self.next_uuid("if-cfg-file-missing")
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": cfg_file_group,
                "WFControlFlowMode": 0,
                "WFCondition": 101,  # does not have any value
                "WFInput": {
                    "Type": "Variable",
                    "Variable": attachment(out_ref(cfg_file_uuid, "文件")),
                },
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": cfg_file_group,
                "WFControlFlowMode": 1,
            },
        )
        cfg_dict_uuid = self.next_uuid("cfg-file-dict")
        self.add(
            "is.workflow.actions.detect.dictionary",
            {
                "UUID": cfg_dict_uuid,
                "WFInput": attachment(out_ref(cfg_file_uuid, "文件")),
            },
        )

        file_url_uuid = self.next_uuid("cfg-file-url")
        self.add(
            "is.workflow.actions.getvalueforkey",
            {
                "UUID": file_url_uuid,
                "WFDictionaryKey": "serverUrl",
                "WFGetDictionaryValueType": "Value",
                "WFInput": attachment(out_ref(cfg_dict_uuid, "词典")),
            },
        )
        file_url_trim_uuid = self.next_uuid("cfg-file-url-trim")
        self.add(
            "is.workflow.actions.text.replace",
            {
                "UUID": file_url_trim_uuid,
                "WFInput": token_string([out_ref(file_url_uuid, "词典值")]),
                "WFReplaceTextFind": r"^\s+|[/\s]+$",
                "WFReplaceTextReplace": "",
                "WFReplaceTextRegularExpression": True,
            },
        )
        self.add(
            "is.workflow.actions.setvariable",
            {
                "WFInput": attachment(out_ref(file_url_trim_uuid, "更新后的文本")),
                "WFVariableName": "服务器地址",
            },
        )

        file_tok_uuid = self.next_uuid("cfg-file-token")
        self.add(
            "is.workflow.actions.getvalueforkey",
            {
                "UUID": file_tok_uuid,
                "WFDictionaryKey": "token",
                "WFGetDictionaryValueType": "Value",
                "WFInput": attachment(out_ref(cfg_dict_uuid, "词典")),
            },
        )
        file_tok_trim_uuid = self.next_uuid("cfg-file-token-trim")
        self.add(
            "is.workflow.actions.text.replace",
            {
                "UUID": file_tok_trim_uuid,
                "WFInput": token_string([out_ref(file_tok_uuid, "词典值")]),
                "WFReplaceTextFind": r"^\s+|\s+$",
                "WFReplaceTextReplace": "",
                "WFReplaceTextRegularExpression": True,
            },
        )
        self.add(
            "is.workflow.actions.setvariable",
            {
                "WFInput": attachment(out_ref(file_tok_trim_uuid, "更新后的文本")),
                "WFVariableName": "Token",
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "UUID": self.next_uuid("endif-cfg-file-missing"),
                "GroupingIdentifier": cfg_file_group,
                "WFControlFlowMode": 2,
            },
        )

        # 2. Prompt for serverUrl if missing/empty
        url_len_uuid = self.next_uuid("cfg-url-len")
        self.add(
            "is.workflow.actions.count",
            {
                "UUID": url_len_uuid,
                "WFCountType": "Characters",
                "Input": attachment(var_ref("服务器地址")),
            },
        )
        url_present_group = self.next_uuid("if-cfg-url-present")
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": url_present_group,
                "WFControlFlowMode": 0,
                "WFCondition": 2,  # greater than 0
                "WFNumberValue": "0",
                "WFInput": {
                    "Type": "Variable",
                    "Variable": attachment(out_ref(url_len_uuid, "计数")),
                },
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": url_present_group,
                "WFControlFlowMode": 1,
            },
        )
        ask_url_uuid = self.next_uuid("cfg-ask-url")
        self.add(
            "is.workflow.actions.ask",
            {
                "UUID": ask_url_uuid,
                "WFAllowsMultilineText": False,
                "WFInputType": "Text",
                "WFAskActionPrompt": "首次配置：请输入 Kakeibo 服务器地址（例如 https://kakeibo.example.com）",
            },
        )
        ask_url_trim_uuid = self.next_uuid("cfg-ask-url-trim")
        self.add(
            "is.workflow.actions.text.replace",
            {
                "UUID": ask_url_trim_uuid,
                "WFInput": token_string([out_ref(ask_url_uuid, "请求输入")]),
                "WFReplaceTextFind": r"^\s+|[/\s]+$",
                "WFReplaceTextReplace": "",
                "WFReplaceTextRegularExpression": True,
            },
        )
        ask_url_len_uuid = self.next_uuid("cfg-ask-url-len")
        self.add(
            "is.workflow.actions.count",
            {
                "UUID": ask_url_len_uuid,
                "WFCountType": "Characters",
                "Input": attachment(out_ref(ask_url_trim_uuid, "更新后的文本")),
            },
        )
        ask_url_ok_group = self.next_uuid("if-cfg-ask-url-ok")
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": ask_url_ok_group,
                "WFControlFlowMode": 0,
                "WFCondition": 2,  # greater than 0
                "WFNumberValue": "0",
                "WFInput": {
                    "Type": "Variable",
                    "Variable": attachment(out_ref(ask_url_len_uuid, "计数")),
                },
            },
        )
        self.add(
            "is.workflow.actions.setvariable",
            {
                "WFInput": attachment(out_ref(ask_url_trim_uuid, "更新后的文本")),
                "WFVariableName": "服务器地址",
            },
        )
        dirty_url_uuid = self.next_uuid("cfg-dirty-url")
        self.add("is.workflow.actions.gettext", {"UUID": dirty_url_uuid, "WFTextActionText": "1"})
        self.add(
            "is.workflow.actions.setvariable",
            {
                "WFInput": attachment(out_ref(dirty_url_uuid, "文本")),
                "WFVariableName": "配置已更新",
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": ask_url_ok_group,
                "WFControlFlowMode": 1,
            },
        )
        self.add(
            "is.workflow.actions.notification",
            {
                "UUID": self.next_uuid("cfg-notify-no-url"),
                "WFNotificationActionTitle": "❌ 未配置服务器地址",
                "WFNotificationActionBody": "请重新运行并输入 Kakeibo 服务器地址",
            },
        )
        self.add("is.workflow.actions.exit", {})
        self.add(
            "is.workflow.actions.conditional",
            {
                "UUID": self.next_uuid("endif-cfg-ask-url-ok"),
                "GroupingIdentifier": ask_url_ok_group,
                "WFControlFlowMode": 2,
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "UUID": self.next_uuid("endif-cfg-url-present"),
                "GroupingIdentifier": url_present_group,
                "WFControlFlowMode": 2,
            },
        )

        # 3. Prompt for write-only API token if missing/empty
        tok_len_uuid = self.next_uuid("cfg-token-len")
        self.add(
            "is.workflow.actions.count",
            {
                "UUID": tok_len_uuid,
                "WFCountType": "Characters",
                "Input": attachment(var_ref("Token")),
            },
        )
        tok_present_group = self.next_uuid("if-cfg-token-present")
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": tok_present_group,
                "WFControlFlowMode": 0,
                "WFCondition": 2,  # greater than 0
                "WFNumberValue": "0",
                "WFInput": {
                    "Type": "Variable",
                    "Variable": attachment(out_ref(tok_len_uuid, "计数")),
                },
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": tok_present_group,
                "WFControlFlowMode": 1,
            },
        )
        ask_tok_uuid = self.next_uuid("cfg-ask-token")
        self.add(
            "is.workflow.actions.ask",
            {
                "UUID": ask_tok_uuid,
                "WFAllowsMultilineText": False,
                "WFInputType": "Text",
                "WFAskActionPrompt": "首次配置：请粘贴 Kakeibo 快捷指令只写 API Token（以 kb_ 开头）",
            },
        )
        ask_tok_trim_uuid = self.next_uuid("cfg-ask-token-trim")
        self.add(
            "is.workflow.actions.text.replace",
            {
                "UUID": ask_tok_trim_uuid,
                "WFInput": token_string([out_ref(ask_tok_uuid, "请求输入")]),
                "WFReplaceTextFind": r"^\s+|\s+$",
                "WFReplaceTextReplace": "",
                "WFReplaceTextRegularExpression": True,
            },
        )
        ask_tok_len_uuid = self.next_uuid("cfg-ask-token-len")
        self.add(
            "is.workflow.actions.count",
            {
                "UUID": ask_tok_len_uuid,
                "WFCountType": "Characters",
                "Input": attachment(out_ref(ask_tok_trim_uuid, "更新后的文本")),
            },
        )
        ask_tok_ok_group = self.next_uuid("if-cfg-ask-token-ok")
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": ask_tok_ok_group,
                "WFControlFlowMode": 0,
                "WFCondition": 2,  # greater than 0
                "WFNumberValue": "0",
                "WFInput": {
                    "Type": "Variable",
                    "Variable": attachment(out_ref(ask_tok_len_uuid, "计数")),
                },
            },
        )
        self.add(
            "is.workflow.actions.setvariable",
            {
                "WFInput": attachment(out_ref(ask_tok_trim_uuid, "更新后的文本")),
                "WFVariableName": "Token",
            },
        )
        dirty_tok_uuid = self.next_uuid("cfg-dirty-token")
        self.add("is.workflow.actions.gettext", {"UUID": dirty_tok_uuid, "WFTextActionText": "1"})
        self.add(
            "is.workflow.actions.setvariable",
            {
                "WFInput": attachment(out_ref(dirty_tok_uuid, "文本")),
                "WFVariableName": "配置已更新",
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": ask_tok_ok_group,
                "WFControlFlowMode": 1,
            },
        )
        self.add(
            "is.workflow.actions.notification",
            {
                "UUID": self.next_uuid("cfg-notify-no-token"),
                "WFNotificationActionTitle": "❌ 未配置 API Token",
                "WFNotificationActionBody": "请在 Kakeibo「设置 → 快捷指令」生成只写 Token 后重试",
            },
        )
        self.add("is.workflow.actions.exit", {})
        self.add(
            "is.workflow.actions.conditional",
            {
                "UUID": self.next_uuid("endif-cfg-ask-token-ok"),
                "GroupingIdentifier": ask_tok_ok_group,
                "WFControlFlowMode": 2,
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "UUID": self.next_uuid("endif-cfg-token-present"),
                "GroupingIdentifier": tok_present_group,
                "WFControlFlowMode": 2,
            },
        )

        # 4. Persist shared JSON config to iCloud Drive/Shortcuts/kakeibo-config.json when updated
        dirty_len_uuid = self.next_uuid("cfg-dirty-len")
        self.add(
            "is.workflow.actions.count",
            {
                "UUID": dirty_len_uuid,
                "WFCountType": "Characters",
                "Input": attachment(var_ref("配置已更新")),
            },
        )
        save_cfg_group = self.next_uuid("if-cfg-dirty")
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": save_cfg_group,
                "WFControlFlowMode": 0,
                "WFCondition": 2,  # greater than 0
                "WFNumberValue": "0",
                "WFInput": {
                    "Type": "Variable",
                    "Variable": attachment(out_ref(dirty_len_uuid, "计数")),
                },
            },
        )
        cfg_save_dict_uuid = self.next_uuid("cfg-save-dict")
        self.add(
            "is.workflow.actions.dictionary",
            {
                "UUID": cfg_save_dict_uuid,
                "WFItems": wf_dict_value(
                    [
                        dict_text_item("serverUrl", [var_ref("服务器地址")]),
                        dict_text_item("token", [var_ref("Token")]),
                    ]
                ),
            },
        )
        cfg_named_uuid = self.next_uuid("cfg-set-name")
        self.add(
            "is.workflow.actions.setitemname",
            {
                "UUID": cfg_named_uuid,
                "WFInput": attachment(out_ref(cfg_save_dict_uuid, "词典")),
                "WFName": SHARED_CONFIG_PATH,
                "WFDontIncludeFileExtension": True,
            },
        )
        cfg_save_uuid = self.next_uuid("cfg-file-save")
        self.add(
            "is.workflow.actions.documentpicker.save",
            {
                "UUID": cfg_save_uuid,
                "WFInput": attachment(out_ref(cfg_named_uuid, "重新命名的项目")),
                "WFAskWhereToSave": False,
                "WFFileDestinationPath": SHARED_CONFIG_PATH,
                "WFSaveFileOverwrite": True,
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "UUID": self.next_uuid("endif-cfg-dirty"),
                "GroupingIdentifier": save_cfg_group,
                "WFControlFlowMode": 2,
            },
        )

    def add_post_and_notify(
        self,
        *,
        tag: str,
        api_path: str,
        json_items: list[dict[str, Any]],
        success_title: str,
        failure_title: str,
    ) -> None:
        """POST JSON to Kakeibo ingest API and display summary/error notification."""
        req_uuid = self.next_uuid(f"{tag}-http")
        self.add(
            "is.workflow.actions.downloadurl",
            {
                "UUID": req_uuid,
                "WFURL": token_string([var_ref("服务器地址"), api_path]),
                "WFHTTPMethod": "POST",
                "Advanced": True,
                "ShowHeaders": True,
                "WFHTTPHeaders": wf_dict_value(
                    [
                        dict_text_item("Authorization", ["Bearer ", var_ref("Token")]),
                        dict_text_item("Content-Type", ["application/json"]),
                    ]
                ),
                "WFHTTPBodyType": "JSON",
                "WFJSONValues": wf_dict_value(json_items),
            },
        )

        dict_uuid = self.next_uuid(f"{tag}-dict")
        self.add(
            "is.workflow.actions.detect.dictionary",
            {
                "UUID": dict_uuid,
                "WFInput": attachment(out_ref(req_uuid, "URL的内容")),
            },
        )

        summary_uuid = self.next_uuid(f"{tag}-summary")
        self.add(
            "is.workflow.actions.getvalueforkey",
            {
                "UUID": summary_uuid,
                "WFDictionaryKey": "summary",
                "WFGetDictionaryValueType": "Value",
                "WFInput": attachment(out_ref(dict_uuid, "词典")),
            },
        )

        outer_group = self.next_uuid(f"{tag}-if-summary")
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": outer_group,
                "WFControlFlowMode": 0,
                "WFCondition": 101,  # does not have any value
                "WFInput": {
                    "Type": "Variable",
                    "Variable": attachment(out_ref(summary_uuid, "词典值")),
                },
            },
        )

        err_uuid = self.next_uuid(f"{tag}-error")
        self.add(
            "is.workflow.actions.getvalueforkey",
            {
                "UUID": err_uuid,
                "WFDictionaryKey": "error",
                "WFGetDictionaryValueType": "Value",
                "WFInput": attachment(out_ref(dict_uuid, "词典")),
            },
        )

        inner_group = self.next_uuid(f"{tag}-if-error")
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": inner_group,
                "WFControlFlowMode": 0,
                "WFCondition": 101,  # does not have any value
                "WFInput": {
                    "Type": "Variable",
                    "Variable": attachment(out_ref(err_uuid, "词典值")),
                },
            },
        )
        self.add(
            "is.workflow.actions.notification",
            {
                "UUID": self.next_uuid(f"{tag}-notify-fallback"),
                "WFNotificationActionTitle": failure_title,
                "WFNotificationActionBody": "请检查服务器地址、网络连通性或只写 API Token",
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": inner_group,
                "WFControlFlowMode": 1,
            },
        )
        self.add(
            "is.workflow.actions.notification",
            {
                "UUID": self.next_uuid(f"{tag}-notify-err"),
                "WFNotificationActionTitle": failure_title,
                "WFNotificationActionBody": token_string([out_ref(err_uuid, "词典值")]),
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "UUID": self.next_uuid(f"{tag}-endif-error"),
                "GroupingIdentifier": inner_group,
                "WFControlFlowMode": 2,
            },
        )

        # Otherwise: summary has a value -> success notification
        self.add(
            "is.workflow.actions.conditional",
            {
                "GroupingIdentifier": outer_group,
                "WFControlFlowMode": 1,
            },
        )
        self.add(
            "is.workflow.actions.notification",
            {
                "UUID": self.next_uuid(f"{tag}-notify-ok"),
                "WFNotificationActionTitle": success_title,
                "WFNotificationActionBody": token_string([out_ref(summary_uuid, "词典值")]),
            },
        )
        self.add(
            "is.workflow.actions.conditional",
            {
                "UUID": self.next_uuid(f"{tag}-endif-summary"),
                "GroupingIdentifier": outer_group,
                "WFControlFlowMode": 2,
            },
        )

    def build(self) -> dict[str, Any]:
        return {
            "WFQuickActionSurfaces": [],
            "WFWorkflowActions": self.actions,
            "WFWorkflowClientVersion": WORKFLOW_CLIENT_VERSION,
            "WFWorkflowHasOutputFallback": False,
            "WFWorkflowHasShortcutInputVariables": False,
            "WFWorkflowIcon": {
                "WFWorkflowIconGlyphNumber": self._icon_glyph,
                "WFWorkflowIconStartColor": self._icon_color,
            },
            "WFWorkflowImportQuestions": self.import_questions,
            "WFWorkflowInputContentItemClasses": DEFAULT_INPUT_CLASSES,
            "WFWorkflowMinimumClientVersion": WORKFLOW_MIN_CLIENT_VERSION,
            "WFWorkflowMinimumClientVersionString": WORKFLOW_MIN_CLIENT_VERSION_STR,
            "WFWorkflowOutputContentItemClasses": [],
            "WFWorkflowTypes": ["Watch", "WFWorkflowTypeShowInSearch"],
        }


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
    opts_fx_dict_uuid = b.next_uuid("opts-fx-dict")
    b.add(
        "is.workflow.actions.detect.dictionary",
        {
            "UUID": opts_fx_dict_uuid,
            "WFInput": attachment(out_ref(opts_fx_raw_uuid, "词典值")),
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

    fx_cur_uuid = b.next_uuid("fx-account-currency")
    b.add(
        "is.workflow.actions.getvalueforkey",
        {
            "UUID": fx_cur_uuid,
            "WFDictionaryKey": token_string([var_ref("账户")]),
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
    empty_fx_amt = b.next_uuid("empty-fx-amt")
    b.add("is.workflow.actions.gettext", {"UUID": empty_fx_amt, "WFTextActionText": ""})
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(empty_fx_amt, "文本")), "WFVariableName": "对手金额"},
    )
    empty_fx_cur = b.next_uuid("empty-fx-cur")
    b.add("is.workflow.actions.gettext", {"UUID": empty_fx_cur, "WFTextActionText": ""})
    b.add(
        "is.workflow.actions.setvariable",
        {"WFInput": attachment(out_ref(empty_fx_cur, "文本")), "WFVariableName": "对手币种"},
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
            "WFAskActionAllowsNegativeNumbers": False,
            "WFInputType": "Number",
            "WFAskActionPrompt": token_string(
                ["对手金额（", out_ref(fx_cur_uuid, "词典值"), "，可留空）"]
            ),
        },
    )
    fx_num_uuid = b.next_uuid("fx-detect")
    b.add(
        "is.workflow.actions.detect.number",
        {"UUID": fx_num_uuid, "WFInput": attachment(out_ref(fx_ask_uuid, "请求输入"))},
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

    if sign and shutil.which("shortcuts") is None:
        raise RuntimeError("macOS `/usr/bin/shortcuts` CLI is required to sign .shortcut files")

    with tempfile.TemporaryDirectory(prefix="kakeibo-shortcuts-") as tmp_dir:
        tmp_path = pathlib.Path(tmp_dir)
        for filename, builder in SHORTCUT_SPECS:
            workflow = builder()
            target = output_dir / filename
            if sign:
                unsigned_file = tmp_path / f"unsigned-{filename}"
                with unsigned_file.open("wb") as f:
                    plistlib.dump(workflow, f, fmt=plistlib.FMT_BINARY)
                cmd = [
                    "shortcuts",
                    "sign",
                    "--mode",
                    mode,
                    "--input",
                    str(unsigned_file),
                    "--output",
                    str(target),
                ]
                res = subprocess.run(cmd, capture_output=True, text=True, check=False)
                if res.returncode != 0:
                    raise RuntimeError(
                        f"shortcuts sign failed for {filename} (exit {res.returncode}): {res.stderr.strip()}"
                    )
            else:
                with target.open("wb") as f:
                    plistlib.dump(workflow, f, fmt=plistlib.FMT_BINARY)
            # Ensure world-readable permissions (shortcuts sign defaults to 0600,
            # which would be unreadable by the non-root container user in Docker).
            target.chmod(0o644)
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
