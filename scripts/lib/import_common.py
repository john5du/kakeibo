"""Shared parsing and HTTP utilities for Kakeibo import scripts."""

from __future__ import annotations

import json
import re
import urllib.error
import urllib.request
from decimal import Decimal, InvalidOperation
from typing import Any

ZERO_WIDTH_RE = re.compile(r"[\u200b\u200c\u200d\u2060\ufeff]")
GROUPED_DECIMAL_RE = re.compile(r"^[+-]?[0-9]{1,3}(?:,[0-9]{3})+(?:\.[0-9]*)?$")
STRICT_DECIMAL_RE = re.compile(r"^[+-]?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)$")


def clean_text(value: Any) -> str:
    """Strip zero-width characters and surrounding whitespace from a cell value."""
    if value is None:
        return ""
    return ZERO_WIDTH_RE.sub("", str(value)).strip()


def parse_decimal_raw(value: Any, *, allow_trailing_dot: bool = False) -> Decimal | None:
    """Parse a finite Decimal strictly, requiring valid thousands grouping when commas exist."""
    if value is None or isinstance(value, bool):
        return None
    if isinstance(value, Decimal):
        return value if value.is_finite() else None
    if isinstance(value, (int, float)):
        try:
            dec = Decimal(str(value))
            return dec if dec.is_finite() else None
        except InvalidOperation:
            return None

    raw = clean_text(value)
    if not raw:
        return None
    if raw.startswith(("¥", "￥")):
        raw = raw[1:].strip()
    if not raw:
        return None
    if "," in raw:
        if not GROUPED_DECIMAL_RE.fullmatch(raw):
            return None
        raw = raw.replace(",", "")
    if not allow_trailing_dot and not STRICT_DECIMAL_RE.fullmatch(raw):
        return None
    try:
        dec = Decimal(raw)
        return dec if dec.is_finite() else None
    except InvalidOperation:
        return None


def post_json(
    api_base: str,
    path: str,
    token: str,
    payload: dict[str, Any],
    *,
    timeout: int = 30,
    error_prefix: str = "HTTP",
) -> dict[str, Any]:
    """POST JSON payload to Kakeibo backend and return decoded response object."""
    url = f"{api_base.rstrip('/')}/{path.lstrip('/')}"
    body = json.dumps(payload, ensure_ascii=False).encode()
    headers = {"Content-Type": "application/json; charset=utf-8"}
    if token:
        headers["Authorization"] = f"Bearer {token}"
    req = urllib.request.Request(url, data=body, headers=headers, method="POST")
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return json.loads(resp.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"{error_prefix} {exc.code} from {url}: {detail}") from exc
