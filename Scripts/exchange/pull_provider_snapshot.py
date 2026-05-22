#!/usr/bin/env python3
"""Emit a no-secret Manax ProviderAccountSnapshot from fixtures or read-only exchange adapters.

The default mode is fixture/noop. The optional ``--adapter ccxt`` mode uses the
``ccxt`` Python package and reads credentials only from server-side environment
variables. It is intended for read-only balance/fill pulls with withdrawal
permissions disabled on the exchange API key. The script never prints raw API
keys, signatures, passphrases, or provider response bodies.
"""

from __future__ import annotations

import argparse
import datetime as _dt
import json
import os
import sys
from typing import Any, Dict, Iterable, List, Mapping, Optional


_SUPPORTED_CCXT = {
    "binance": "binance",
    "kraken": "kraken",
    "kucoin": "kucoin",
    "bybit": "bybit",
    "bitget": "bitget",
    "bitfinex": "bitfinex",
    "htx": "htx",
    "huobi": "huobi",
    "crypto_com": "cryptocom",
    "cryptocom": "cryptocom",
    "upbit": "upbit",
}


def _utc_now() -> str:
    """Return an RFC3339 UTC timestamp for snapshot metadata."""
    return _dt.datetime.now(tz=_dt.timezone.utc).isoformat().replace("+00:00", "Z")


def _env_name(provider: str, suffix: str) -> str:
    """Build the conventional provider-specific environment variable name."""
    normalized = provider.upper().replace("-", "_").replace(".", "_")
    return f"MANAX_{normalized}_{suffix}"


def _load_fixture(path: str) -> Dict[str, Any]:
    """Load a recorded no-secret ProviderAccountSnapshot fixture from disk."""
    with open(path, "r", encoding="utf-8") as handle:
        payload = json.load(handle)
    if not isinstance(payload, dict):
        raise ValueError("provider snapshot fixture must be a JSON object")
    return payload


def _safe_decimal(value: Any) -> str:
    """Convert provider numeric fields into bounded decimal strings without locale formatting."""
    if value is None:
        return ""
    text = str(value).strip()
    if len(text) > 80:
        return text[:80]
    return text


def _asset_amounts(balance: Mapping[str, Any], source: str) -> Iterable[Dict[str, str]]:
    """Yield Manax balance rows from a ccxt-style balance object."""
    total = balance.get("total") if isinstance(balance.get("total"), Mapping) else {}
    free = balance.get("free") if isinstance(balance.get("free"), Mapping) else {}
    used = balance.get("used") if isinstance(balance.get("used"), Mapping) else {}
    assets = sorted({str(a).upper() for a in list(total.keys()) + list(free.keys()) + list(used.keys())})
    for asset in assets:
        row = {
            "asset": asset,
            "free": _safe_decimal(free.get(asset) or free.get(asset.upper()) or free.get(asset.lower()) or "0"),
            "locked": _safe_decimal(used.get(asset) or used.get(asset.upper()) or used.get(asset.lower()) or "0"),
            "total": _safe_decimal(total.get(asset) or total.get(asset.upper()) or total.get(asset.lower()) or "0"),
            "source": source,
            "updated_at": _utc_now(),
        }
        if row["free"] != "0" or row["locked"] != "0" or row["total"] != "0":
            yield row


def _normalize_trade(provider: str, account: str, trade: Mapping[str, Any]) -> Dict[str, Any]:
    """Map a ccxt trade dictionary into a Manax ProviderAccountFill row."""
    fee = trade.get("fee") if isinstance(trade.get("fee"), Mapping) else {}
    ts = trade.get("datetime") or ""
    if not ts and isinstance(trade.get("timestamp"), (int, float)):
        ts = _dt.datetime.fromtimestamp(float(trade["timestamp"]) / 1000, tz=_dt.timezone.utc).isoformat().replace("+00:00", "Z")
    symbol = str(trade.get("symbol") or "").upper()
    base = ""
    quote = ""
    if "/" in symbol:
        base, quote = symbol.split("/", 1)
    return {
        "trade_time": ts,
        "provider": provider,
        "exchange_account_id": account,
        "symbol": symbol.replace("/", ""),
        "side": str(trade.get("side") or "").lower(),
        "base_asset": base,
        "quote_asset": quote,
        "filled_amount": _safe_decimal(trade.get("amount")),
        "average_price": _safe_decimal(trade.get("price")),
        "fee_amount": _safe_decimal(fee.get("cost")),
        "fee_asset": str(fee.get("currency") or "").upper(),
        "fill_id": str(trade.get("id") or "")[:180],
        "external_reference": str(trade.get("order") or "")[:180],
    }


def _build_ccxt_exchange(provider: str, endpoint: str) -> Any:
    """Create a ccxt exchange instance using read-only credentials from environment variables."""
    try:
        import ccxt  # type: ignore
    except Exception as exc:  # pragma: no cover - depends on deployment env.
        raise RuntimeError("ccxt is not installed; install it only inside the isolated provider worker environment") from exc
    class_name = _SUPPORTED_CCXT.get(provider)
    if not class_name:
        raise RuntimeError(f"provider {provider!r} is not mapped to a ccxt read-only adapter")
    cls = getattr(ccxt, class_name)
    options: Dict[str, Any] = {
        "apiKey": os.environ.get(_env_name(provider, "API_KEY"), ""),
        "secret": os.environ.get(_env_name(provider, "API_SECRET"), ""),
        "password": os.environ.get(_env_name(provider, "PASSPHRASE"), ""),
        "enableRateLimit": True,
        "timeout": int(os.environ.get("MANAX_PROVIDER_CCXT_TIMEOUT_MS", "20000")),
    }
    exchange = cls({key: value for key, value in options.items() if value})
    if endpoint == "sandbox" and hasattr(exchange, "set_sandbox_mode"):
        exchange.set_sandbox_mode(True)
    return exchange


def _pull_ccxt_snapshot(args: argparse.Namespace) -> Dict[str, Any]:
    """Pull balances and optional recent trades through ccxt without printing secrets or raw responses."""
    provider = args.provider.lower().strip()
    exchange = _build_ccxt_exchange(provider, args.endpoint)
    balances: List[Dict[str, str]] = []
    fills: List[Dict[str, Any]] = []
    findings: List[Dict[str, str]] = []
    balance = exchange.fetch_balance()
    balances.extend(_asset_amounts(balance, "ccxt_read_only"))
    if args.symbol:
        since = int(args.since_ms) if args.since_ms else None
        limit = max(1, min(int(args.trade_limit or 50), 200))
        trades = exchange.fetch_my_trades(args.symbol, since=since, limit=limit)
        for trade in trades:
            if isinstance(trade, Mapping):
                fills.append(_normalize_trade(provider, args.account, trade))
    else:
        findings.append({"severity": "warning", "code": "symbol_required_for_fills", "message": "Balance pull ran without --symbol; fills were not requested."})
    return {
        "provider": provider,
        "exchange_account_id": args.account,
        "endpoint_mode": args.endpoint,
        "source": "ccxt_read_only_adapter",
        "external_reference": f"ccxt:{provider}:{_utc_now()}",
        "observed_at": _utc_now(),
        "balances": balances,
        "fills": fills,
        "findings": findings,
    }


def _empty_fixture(args: argparse.Namespace) -> Dict[str, Any]:
    """Build a safe empty snapshot when no fixture or real read-only adapter is configured."""
    return {
        "provider": args.provider,
        "exchange_account_id": args.account,
        "endpoint_mode": args.endpoint,
        "source": "command_worker_fixture",
        "external_reference": "local-fixture",
        "observed_at": _utc_now(),
        "balances": [{"asset": args.quote.upper(), "free": "0", "locked": "0", "total": "0", "source": "fixture"}],
        "fills": [],
        "findings": [{"severity": "warning", "code": "fixture_only", "message": "Replace fixture mode with --adapter ccxt or a provider-specific read-only adapter before trusting balances or fills."}],
    }


def main() -> int:
    """Parse CLI arguments and print exactly one ProviderAccountSnapshot JSON object."""
    parser = argparse.ArgumentParser(description="Emit a Manax ProviderAccountSnapshot JSON payload.")
    parser.add_argument("--provider", required=True)
    parser.add_argument("--account", default="")
    parser.add_argument("--endpoint", default="sandbox")
    parser.add_argument("--quote", default="USDT")
    parser.add_argument("--fixture", default=os.environ.get("MANAX_PROVIDER_SNAPSHOT_FIXTURE", ""))
    parser.add_argument("--adapter", choices=["fixture", "ccxt"], default=os.environ.get("MANAX_PROVIDER_SNAPSHOT_ADAPTER", "fixture"))
    parser.add_argument("--symbol", default=os.environ.get("MANAX_PROVIDER_SNAPSHOT_SYMBOL", ""))
    parser.add_argument("--since-ms", default=os.environ.get("MANAX_PROVIDER_SNAPSHOT_SINCE_MS", ""))
    parser.add_argument("--trade-limit", default=os.environ.get("MANAX_PROVIDER_SNAPSHOT_TRADE_LIMIT", "50"))
    args = parser.parse_args()

    if args.fixture:
        payload = _load_fixture(args.fixture)
    elif args.adapter == "ccxt":
        payload = _pull_ccxt_snapshot(args)
    else:
        payload = _empty_fixture(args)
    print(json.dumps(payload, ensure_ascii=False, separators=(",", ":")))
    return 0


if __name__ == "__main__":
    sys.exit(main())
