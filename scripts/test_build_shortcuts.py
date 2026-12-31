#!/usr/bin/env python3
"""Unit tests for Kakeibo Apple Shortcuts generator and signed templates."""

from __future__ import annotations

import pathlib
import plistlib
import struct
import tempfile
import unittest
from typing import Any

import build_shortcuts as bs
from lib.shortcut_dsl import SHARED_CONFIG_PATH


def _collect_token_strings(obj: Any) -> list[dict[str, Any]]:
    found: list[dict[str, Any]] = []
    if isinstance(obj, dict):
        if obj.get("WFSerializationType") == "WFTextTokenString":
            found.append(obj)
        for v in obj.values():
            found.extend(_collect_token_strings(v))
    elif isinstance(obj, list):
        for item in obj:
            found.extend(_collect_token_strings(item))
    return found


def _collect_output_refs(obj: Any) -> list[str]:
    refs: list[str] = []
    if isinstance(obj, dict):
        if obj.get("Type") == "ActionOutput" and isinstance(obj.get("OutputUUID"), str):
            refs.append(obj["OutputUUID"])
        for v in obj.values():
            refs.extend(_collect_output_refs(v))
    elif isinstance(obj, list):
        for item in obj:
            refs.extend(_collect_output_refs(item))
    return refs


def _validate_workflow(test: unittest.TestCase, workflow: dict[str, Any]) -> None:
    actions = workflow["WFWorkflowActions"]
    test.assertGreater(len(actions), 10)

    # 1. Verify no import questions (credentials live in shared iCloud Drive config, never hardcoded).
    questions = workflow["WFWorkflowImportQuestions"]
    test.assertEqual(questions, [])

    open_actions = [
        a["WFWorkflowActionParameters"]
        for a in actions
        if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.documentpicker.open"
    ]
    test.assertEqual(len(open_actions), 1)
    test.assertEqual(open_actions[0]["WFGetFilePath"], SHARED_CONFIG_PATH)
    test.assertIs(open_actions[0]["WFFileErrorIfNotFound"], False)

    save_actions = [
        a["WFWorkflowActionParameters"]
        for a in actions
        if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.documentpicker.save"
    ]
    test.assertEqual(len(save_actions), 1)
    test.assertIs(save_actions[0]["WFAskWhereToSave"], False)
    test.assertEqual(save_actions[0]["WFFileDestinationPath"], SHARED_CONFIG_PATH)
    test.assertIs(save_actions[0]["WFSaveFileOverwrite"], True)

    rename_actions = [
        a["WFWorkflowActionParameters"]
        for a in actions
        if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.setitemname"
    ]
    test.assertEqual(len(rename_actions), 1)
    test.assertEqual(rename_actions[0]["WFName"], SHARED_CONFIG_PATH)
    test.assertIs(rename_actions[0]["WFDontIncludeFileExtension"], True)

    dict_actions = [
        a["WFWorkflowActionParameters"]
        for a in actions
        if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.dictionary"
    ]
    test.assertEqual(len(dict_actions), 1)
    saved_keys = {
        item["WFKey"]["Value"]["string"]
        for item in dict_actions[0]["WFItems"]["Value"]["WFDictionaryFieldValueItems"]
    }
    test.assertEqual(saved_keys, {"serverUrl", "token"})

    # 2. Verify control-flow grouping balance (conditionals & menus).
    stack: list[tuple[str, str]] = []
    seen_uuids: set[str] = set()
    for i, act in enumerate(actions):
        ident = act["WFWorkflowActionIdentifier"]
        params = act["WFWorkflowActionParameters"]

        # Every ActionOutput reference must point to an earlier action UUID.
        for ref_uuid in _collect_output_refs(params):
            test.assertIn(ref_uuid, seen_uuids, f"action[{i}] ({ident}) references unknown UUID {ref_uuid}")

        if isinstance(params.get("UUID"), str):
            test.assertNotIn(params["UUID"], seen_uuids, f"duplicate UUID {params['UUID']}")
            seen_uuids.add(params["UUID"])

        # Validate UTF-16 offsets in every WFTextTokenString.
        for ts in _collect_token_strings(params):
            val = ts["Value"]
            text = val["string"]
            attachments = val["attachmentsByRange"]
            for rng, att in attachments.items():
                test.assertTrue(rng.startswith("{") and rng.endswith(", 1}"), f"bad range {rng}")
                utf16_pos = int(rng[1:].split(",")[0])
                code_units = text.encode("utf-16-le")
                test.assertLess(utf16_pos * 2 + 1, len(code_units), f"range {rng} out of bounds in {text!r}")
                ch = code_units[utf16_pos * 2 : utf16_pos * 2 + 2].decode("utf-16-le")
                test.assertEqual(ch, "\ufffc", f"expected U+FFFC at UTF-16 pos {utf16_pos} in {text!r}")
                test.assertIn(att["Type"], {"Variable", "ActionOutput"})

        # Track control-flow nesting.
        if ident in {"is.workflow.actions.conditional", "is.workflow.actions.choosefrommenu"}:
            mode = params["WFControlFlowMode"]
            gid = params["GroupingIdentifier"]
            if mode == 0:
                stack.append((ident, gid))
            elif mode == 1:
                test.assertTrue(stack, f"unexpected middle control flow at action[{i}]")
                test.assertEqual(stack[-1], (ident, gid), f"mismatched middle block at action[{i}]")
            elif mode == 2:
                test.assertTrue(stack, f"unexpected end control flow at action[{i}]")
                test.assertEqual(stack.pop(), (ident, gid), f"mismatched end block at action[{i}]")
            else:
                test.fail(f"invalid WFControlFlowMode {mode} at action[{i}]")

    test.assertEqual(stack, [], f"unclosed control-flow blocks: {stack}")

    # 3. Ensure binary plist round-trips cleanly and never contains zero-width placeholders or real tokens.
    blob = plistlib.dumps(workflow, fmt=plistlib.FMT_BINARY)
    reparsed = plistlib.loads(blob)
    test.assertEqual(len(reparsed["WFWorkflowActions"]), len(actions))
    test.assertNotIn(b"\xe2\x80\x8b", blob)  # No \u200b placeholder
    test.assertNotIn(b"kb_live_", blob)


class BuildShortcutsTest(unittest.TestCase):
    def test_auto_record_shortcut_structure(self) -> None:
        wf = bs.build_auto_record_shortcut()
        _validate_workflow(self, wf)

        actions = wf["WFWorkflowActions"]
        # Categories and accounts are fetched dynamically (no hardcoded static lists).
        static_lists = [
            a for a in actions if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.list"
        ]
        self.assertEqual(static_lists, [])

        # Dynamic dictionary lookups for options + foreign currency by selected account.
        dict_keys = [
            a["WFWorkflowActionParameters"].get("WFDictionaryKey")
            for a in actions
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.getvalueforkey"
        ]
        for expected_key in ("accounts", "expenseCategories", "incomeCategories", "foreignCurrencies"):
            self.assertIn(expected_key, dict_keys)
        dynamic_fx_keys = [
            k for k in dict_keys
            if isinstance(k, dict) and k.get("WFSerializationType") == "WFTextTokenString"
        ]
        self.assertEqual(len(dynamic_fx_keys), 1)

        # Literal dot sanitization protects accounts containing "." (e.g. "ether.fi")
        # from Shortcuts' nested dictionary key path lookup.
        dot_replaces = [
            a["WFWorkflowActionParameters"]
            for a in actions
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.text.replace"
            and a["WFWorkflowActionParameters"].get("WFReplaceTextFind") == "."
        ]
        self.assertEqual(len(dot_replaces), 2)
        for rep in dot_replaces:
            self.assertIs(rep.get("WFReplaceTextRegularExpression"), False)
            self.assertEqual(rep.get("WFReplaceTextReplace"), bs.FOREIGN_KEY_DOT_PLACEHOLDER)

        fx_dict_replace, fx_acc_replace = dot_replaces
        fx_dict_idx = next(
            i for i, a in enumerate(actions)
            if a["WFWorkflowActionParameters"].get("WFReplaceTextFind") == "."
            and a["WFWorkflowActionParameters"] is fx_dict_replace
        )
        fx_detect_idx = next(
            i for i, a in enumerate(actions)
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.detect.dictionary"
            and fx_dict_replace["UUID"] in _collect_output_refs(a["WFWorkflowActionParameters"])
        )
        self.assertLess(fx_dict_idx, fx_detect_idx)

        fx_acc_idx = next(
            i for i, a in enumerate(actions)
            if a["WFWorkflowActionParameters"] is fx_acc_replace
        )
        fx_lookup_idx = next(
            i for i, a in enumerate(actions)
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.getvalueforkey"
            and isinstance(a["WFWorkflowActionParameters"].get("WFDictionaryKey"), dict)
        )
        self.assertLess(fx_acc_idx, fx_lookup_idx)
        self.assertIn(
            fx_acc_replace["UUID"],
            _collect_output_refs(actions[fx_lookup_idx]["WFWorkflowActionParameters"]["WFDictionaryKey"]),
        )

        # Foreign amount prompt accepts Text so blank skip works smoothly on iOS,
        # strips "-", and only writes variables when detected number > 0.
        fx_ask = next(
            a["WFWorkflowActionParameters"]
            for a in actions
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.ask"
            and isinstance(a["WFWorkflowActionParameters"].get("WFAskActionPrompt"), dict)
            and "对手金额" in a["WFWorkflowActionParameters"]["WFAskActionPrompt"]["Value"]["string"]
        )
        self.assertEqual(fx_ask["WFInputType"], "Text")
        self.assertNotIn("WFAskActionAllowsNegativeNumbers", fx_ask)

        fx_minus_replace = next(
            a["WFWorkflowActionParameters"]
            for a in actions
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.text.replace"
            and a["WFWorkflowActionParameters"].get("WFReplaceTextFind") == "-"
            and fx_ask["UUID"] in _collect_output_refs(a["WFWorkflowActionParameters"]["WFInput"])
        )
        self.assertIs(fx_minus_replace.get("WFReplaceTextRegularExpression"), False)

        fx_detect_num = next(
            a["WFWorkflowActionParameters"]
            for a in actions
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.detect.number"
            and fx_minus_replace["UUID"] in _collect_output_refs(a["WFWorkflowActionParameters"]["WFInput"])
        )
        fx_empty_if = next(
            i for i, a in enumerate(actions)
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.conditional"
            and a["WFWorkflowActionParameters"].get("WFControlFlowMode") == 0
            and a["WFWorkflowActionParameters"].get("WFCondition") == 101
            and fx_detect_num["UUID"] in _collect_output_refs(a["WFWorkflowActionParameters"].get("WFInput"))
        )
        fx_pos_if = next(
            i for i, a in enumerate(actions)
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.conditional"
            and a["WFWorkflowActionParameters"].get("WFControlFlowMode") == 0
            and a["WFWorkflowActionParameters"].get("WFCondition") == 2
            and a["WFWorkflowActionParameters"].get("WFNumberValue") == "0"
            and fx_detect_num["UUID"] in _collect_output_refs(a["WFWorkflowActionParameters"].get("WFInput"))
        )
        self.assertLess(fx_empty_if, fx_pos_if)
        fx_set_amt_idx = next(
            i for i, a in enumerate(actions)
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.setvariable"
            and a["WFWorkflowActionParameters"].get("WFVariableName") == "对手金额"
            and fx_detect_num["UUID"] in _collect_output_refs(a["WFWorkflowActionParameters"].get("WFInput"))
        )
        self.assertLess(fx_pos_if, fx_set_amt_idx)

        # Two HTTP calls: GET /api/v1/ingest/options then POST /api/v1/ingest/transaction.
        http_actions = [
            a["WFWorkflowActionParameters"]
            for a in actions
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.downloadurl"
        ]
        self.assertEqual(len(http_actions), 2)

        opts_req, tx_req = http_actions
        self.assertEqual(opts_req["WFHTTPMethod"], "GET")
        self.assertTrue(opts_req["WFURL"]["Value"]["string"].endswith("/api/v1/ingest/options"))

        self.assertEqual(tx_req["WFHTTPMethod"], "POST")
        self.assertEqual(tx_req["WFHTTPBodyType"], "JSON")
        self.assertTrue(tx_req["WFURL"]["Value"]["string"].endswith("/api/v1/ingest/transaction"))

        json_kv = {
            item["WFKey"]["Value"]["string"]: item["WFValue"]["Value"]["string"]
            for item in tx_req["WFJSONValues"]["Value"]["WFDictionaryFieldValueItems"]
        }
        self.assertEqual(json_kv["isTrip"], "auto")
        self.assertIn("occurredAt", json_kv)
        self.assertIn("foreignAmount", json_kv)
        self.assertIn("foreignCurrency", json_kv)

        # Screenshot happens before reading iCloud config or making HTTP requests.
        action_ids = [a["WFWorkflowActionIdentifier"] for a in actions]
        self.assertLess(
            action_ids.index("is.workflow.actions.takescreenshot"),
            action_ids.index("is.workflow.actions.documentpicker.open"),
        )

        # Ends with return to home screen.
        self.assertEqual(actions[-1]["WFWorkflowActionIdentifier"], "is.workflow.actions.returntohomescreen")

    def test_both_shortcuts_share_same_icloud_config_path(self) -> None:
        auto_wf = bs.build_auto_record_shortcut()
        trip_wf = bs.build_trip_control_shortcut()

        def config_paths(wf: dict[str, Any]) -> tuple[str, str]:
            opens = [
                a["WFWorkflowActionParameters"]["WFGetFilePath"]
                for a in wf["WFWorkflowActions"]
                if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.documentpicker.open"
            ]
            saves = [
                a["WFWorkflowActionParameters"]["WFFileDestinationPath"]
                for a in wf["WFWorkflowActions"]
                if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.documentpicker.save"
            ]
            self.assertEqual(len(opens), 1)
            self.assertEqual(len(saves), 1)
            return opens[0], saves[0]

        auto_paths = config_paths(auto_wf)
        trip_paths = config_paths(trip_wf)
        self.assertEqual(auto_paths, (SHARED_CONFIG_PATH, SHARED_CONFIG_PATH))
        self.assertEqual(trip_paths, auto_paths)

    def test_trip_control_shortcut_structure(self) -> None:
        wf = bs.build_trip_control_shortcut()
        _validate_workflow(self, wf)

        actions = wf["WFWorkflowActions"]
        http_actions = [
            a["WFWorkflowActionParameters"]
            for a in actions
            if a["WFWorkflowActionIdentifier"] == "is.workflow.actions.downloadurl"
        ]
        self.assertEqual(len(http_actions), 3)

        seen_actions: set[str] = set()
        for req in http_actions:
            self.assertEqual(req["WFHTTPMethod"], "POST")
            self.assertTrue(req["WFURL"]["Value"]["string"].endswith("/api/v1/ingest/trip"))
            kv = {
                item["WFKey"]["Value"]["string"]: item["WFValue"]["Value"]["string"]
                for item in req["WFJSONValues"]["Value"]["WFDictionaryFieldValueItems"]
            }
            seen_actions.add(kv["action"])
        self.assertEqual(seen_actions, {"start", "status", "settle"})
        self.assertEqual(actions[-1]["WFWorkflowActionIdentifier"], "is.workflow.actions.returntohomescreen")

    def test_unsigned_generation(self) -> None:
        with tempfile.TemporaryDirectory() as td:
            files = bs.generate_shortcuts(pathlib.Path(td), sign=False)
            self.assertEqual(len(files), 2)
            for path in files:
                raw = path.read_bytes()
                self.assertTrue(raw.startswith(b"bplist00"))

    def test_committed_signed_shortcuts_have_valid_aea_headers(self) -> None:
        repo_root = pathlib.Path(__file__).resolve().parent.parent
        shortcut_dir = repo_root / "frontend" / "public" / "shortcuts"
        for filename, _ in bs.SHORTCUT_SPECS:
            path = shortcut_dir / filename
            if not path.exists():
                self.skipTest(f"{path} not generated yet")
            raw = path.read_bytes()
            self.assertEqual(path.stat().st_mode & 0o444, 0o444, f"{filename} must be world-readable for non-root Docker")
            self.assertTrue(raw.startswith(b"AEA1"), f"{filename} is not Apple-signed AEA1")
            auth_len = struct.unpack("<I", raw[8:12])[0]
            auth_plist = plistlib.loads(raw[12 : 12 + auth_len])
            self.assertIn("SigningCertificateChain", auth_plist)
            self.assertGreaterEqual(len(auth_plist["SigningCertificateChain"]), 1)


if __name__ == "__main__":
    unittest.main()
