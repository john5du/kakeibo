"""Apple Shortcuts (.shortcut) plist DSL, builder, and signing helpers."""

from __future__ import annotations

import pathlib
import plistlib
import shutil
import subprocess
import uuid
from typing import Any

# Match modern macOS / iOS Shortcuts client metadata.
WORKFLOW_CLIENT_VERSION = "5206.0.6.501"
WORKFLOW_MIN_CLIENT_VERSION = 1106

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

    def next_uuid(self, label: str) -> str:
        self._seq += 1
        return str(uuid.uuid5(_UUID_NAMESPACE, f"{self._seed}:{self._seq}:{label}")).upper()

    def add(self, identifier: str, params: dict[str, Any] | None = None) -> None:
        self.actions.append(
            {
                "WFWorkflowActionIdentifier": identifier,
                "WFWorkflowActionParameters": params or {},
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
            "WFWorkflowImportQuestions": [],
            "WFWorkflowInputContentItemClasses": DEFAULT_INPUT_CLASSES,
            "WFWorkflowMinimumClientVersion": WORKFLOW_MIN_CLIENT_VERSION,
            "WFWorkflowMinimumClientVersionString": str(WORKFLOW_MIN_CLIENT_VERSION),
            "WFWorkflowOutputContentItemClasses": [],
            "WFWorkflowTypes": ["Watch", "WFWorkflowTypeShowInSearch"],
        }


def sign_shortcut(
    workflow: dict[str, Any],
    filename: str,
    target: pathlib.Path,
    tmp_path: pathlib.Path,
    *,
    sign: bool = True,
    mode: str = "anyone",
) -> None:
    """Write a workflow plist to target, optionally Apple-signing via `/usr/bin/shortcuts`."""
    if sign:
        if shutil.which("shortcuts") is None:
            raise RuntimeError("macOS `/usr/bin/shortcuts` CLI is required to sign .shortcut files")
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
