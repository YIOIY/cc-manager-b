#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
claude_oauth — Claude (Anthropic) OAuth login, browser-assisted with manual code paste.

Replicates the OAuth2 + PKCE authorization-code flow of the Claude CLI client.
You open the printed authorize URL in a browser that is
ALREADY logged in to claude.ai (possibly on ANOTHER machine), click "Authorize",
copy the code out of the resulting callback URL, and paste it back here. Then:

  1. generates PKCE (code_verifier / code_challenge S256) + random state
  2. prints the authorize URL
  3. waits for you to paste the authorization code (or the full callback URL)
  4. exchanges the authorization code for tokens at platform.claude.com
  5. fetches the account profile + claude_cli roles (login companion calls)
  6. writes the final credential JSON (same shape as claude-<email>.json)

No local callback server is used, so the browser can live on a different machine:
the redirect target (http://localhost:54545/callback) simply fails to load, and
you copy the code out of its address bar.

Usage:
    python claude-hub.py claude_oauth --proxy http://user:pass@ip:port
    python claude_oauth/claude_oauth.py --proxy http://user:pass@ip:port --out claude-account.json
"""

import argparse
import base64
import datetime
import hashlib
import json
import os
import secrets
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from zoneinfo import ZoneInfo

# ---- OAuth endpoints / client parameters (Claude Code client) ----
AUTH_URL = "https://claude.ai/oauth/authorize"
TOKEN_URL = "https://platform.claude.com/v1/oauth/token"
PROFILE_URL = "https://api.anthropic.com/api/oauth/profile"
ROLES_URL = "https://api.anthropic.com/api/oauth/claude_cli/roles"
CLIENT_ID = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
REDIRECT_URI = "http://localhost:54545/callback"
SCOPE = "user:profile user:inference user:sessions:claude_code user:mcp_servers user:file_upload"


# ------------------------------- PKCE ------------------------------------------
def b64url_nopad(raw: bytes) -> str:
    return base64.urlsafe_b64encode(raw).rstrip(b"=").decode("ascii")


def generate_pkce():
    # 96 random bytes -> base64url no padding -> 128-char verifier
    verifier = b64url_nopad(secrets.token_bytes(96))
    challenge = b64url_nopad(hashlib.sha256(verifier.encode("ascii")).digest())
    return verifier, challenge


def generate_state() -> str:
    # 16 random bytes hex (32 hex chars)
    return secrets.token_hex(16)


def generate_device_id() -> str:
    # 32 random bytes -> lowercase hex (64 chars)
    return secrets.token_bytes(32).hex()


# --------------------------- authorize URL --------------------------------------
def build_auth_url(state: str, challenge: str) -> str:
    # Query string keys sorted alphabetically so the URL is byte-identical to
    # what the reference client emits.
    params = {
        "client_id": CLIENT_ID,
        "code": "true",
        "code_challenge": challenge,
        "code_challenge_method": "S256",
        "redirect_uri": REDIRECT_URI,
        "response_type": "code",
        "scope": SCOPE,
        "state": state,
    }
    query = urllib.parse.urlencode(sorted(params.items()))
    return f"{AUTH_URL}?{query}"


# ------------------------------- HTTP helpers ----------------------------------
def validate_proxy(proxy: str) -> str:
    """Accept the HTTP proxy transport supported by urllib."""
    proxy = (proxy or "").strip()
    try:
        parsed = urllib.parse.urlsplit(proxy)
        if parsed.scheme == "http" and parsed.hostname and parsed.port != 0:
            return proxy
    except ValueError:
        pass
    raise SystemExit("--proxy must be an http:// proxy URL, "
                     "e.g. http://user:pass@1.2.3.4:8080")


class _ForcedProxyHandler(urllib.request.ProxyHandler):
    """ProxyHandler that never honours NO_PROXY / system bypass lists."""

    def proxy_open(self, req, proxy, _request_type):
        parsed = urllib.parse.urlsplit(proxy)
        if parsed.username is not None:
            username = urllib.parse.unquote(parsed.username)
            password = urllib.parse.unquote(parsed.password or "")
            credentials = base64.b64encode(f"{username}:{password}".encode()).decode("ascii")
            req.add_header("Proxy-Authorization", "Basic " + credentials)
        host = parsed.netloc.rsplit("@", 1)[-1]
        if parsed.port is None:
            host = f"{host.rstrip(':')}:80"
        req.set_proxy(host, "http")


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        # urllib would otherwise copy the Authorization header to the next URL.
        return None


def _opener(proxy: str):
    proxy = validate_proxy(proxy)
    return urllib.request.build_opener(_ForcedProxyHandler({"http": proxy, "https": proxy}), _NoRedirect())


def _axios_headers() -> dict:
    # Impersonate Claude Code's axios client.
    return {
        "Accept": "application/json, text/plain, */*",
        "Content-Type": "application/json",
        "User-Agent": "axios/1.15.2",
        "Accept-Encoding": "identity",  # keep it simple; avoid gzip/br decoding
        "Connection": "close",
    }


def http_post_json(url: str, body: dict, proxy: str) -> tuple[int, bytes]:
    data = json.dumps(body).encode("utf-8")
    req = urllib.request.Request(url, data=data, method="POST")
    for k, v in _axios_headers().items():
        req.add_header(k, v)
    try:
        resp = _opener(proxy).open(req, timeout=30)
        return resp.getcode(), resp.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


def http_get_json(url: str, access_token: str, proxy: str) -> tuple[int, bytes]:
    req = urllib.request.Request(url, method="GET")
    for k, v in _axios_headers().items():
        req.add_header(k, v)
    req.add_header("Authorization", "Bearer " + access_token)
    req.add_header("Cache-Control", "no-cache")
    try:
        resp = _opener(proxy).open(req, timeout=30)
        return resp.getcode(), resp.read()
    except urllib.error.HTTPError as e:
        return e.code, e.read()


# --------------------------- manual code paste parsing -------------------------
def parse_callback_input(raw: str) -> dict:
    raw = raw.strip()
    if not raw:
        return {}
    # Accept a full callback URL, a bare query string, or "code#state".
    if raw.startswith("http://") or raw.startswith("https://"):
        qs = urllib.parse.parse_qs(urllib.parse.urlparse(raw).query)
        return {
            "code": qs.get("code", [""])[0],
            "state": qs.get("state", [""])[0],
            "error": qs.get("error", [""])[0],
        }
    if "code=" in raw:
        qs = urllib.parse.parse_qs(raw.lstrip("?"))
        return {
            "code": qs.get("code", [""])[0],
            "state": qs.get("state", [""])[0],
            "error": qs.get("error", [""])[0],
        }
    # treat whole thing as the code (possibly code#state)
    return {"code": raw, "state": "", "error": ""}


# ---------------------- code#state split ----------------------------------------
def split_code_state(code: str) -> tuple[str, str]:
    parts = code.split("#")
    if len(parts) > 1:
        return parts[0], parts[1]
    return parts[0], ""


# ------------------------- proxy-exit timezone -> timestamps -------------------
def detect_proxy_timezone(proxy: str) -> "datetime.tzinfo | None":
    """Query the proxy's EXIT IP timezone (ip-api.com through the proxy itself).
    Returns a tzinfo, or None on any failure (caller falls back to UTC)."""
    try:
        req = urllib.request.Request("http://ip-api.com/json/?fields=status,timezone,query",
                                     method="GET")
        resp = _opener(proxy).open(req, timeout=15)
        data = json.loads(resp.read())
        if data.get("status") == "success" and data.get("timezone"):
            print(f"(proxy exit {data.get('query', '?')} timezone: {data['timezone']})",
                  file=sys.stderr)
            return ZoneInfo(data["timezone"])
    except Exception as e:
        print(f"(proxy timezone lookup failed: {e}; using UTC)", file=sys.stderr)
    return None


def rfc3339(epoch: float, tz: "datetime.tzinfo | None") -> str:
    """RFC3339 timestamp in tz (UTC with 'Z' when tz is None)."""
    if tz is None:
        return datetime.datetime.fromtimestamp(epoch, datetime.timezone.utc) \
            .strftime("%Y-%m-%dT%H:%M:%SZ")
    s = datetime.datetime.fromtimestamp(epoch, tz).strftime("%Y-%m-%dT%H:%M:%S%z")
    # RFC3339 wants a colon in the offset: +0800 -> +08:00
    if s and s[-5] in "+-":
        s = s[:-2] + ":" + s[-2:]
    return s


# --------------------------------- OAuth flow ----------------------------------
def run_oauth(proxy: str, out: str | None = None, print_json: bool = False) -> int:
    proxy = validate_proxy(proxy)
    verifier, challenge = generate_pkce()
    state = generate_state()
    auth_url = build_auth_url(state, challenge)

    print("=" * 80)
    print("1) Open this URL in a browser that is ALREADY logged in to claude.ai")
    print("   (it may be on another machine), then click 'Authorize':\n")
    print(auth_url)
    print("\n2) The browser will redirect to")
    print("   " + REDIRECT_URI + "?code=...&state=...")
    print("   That page will FAIL to load — that's expected. Copy the code from")
    print("   the address bar (the whole callback URL also works).")
    print("=" * 80, flush=True)

    raw = input("\n3) Paste the code (or the full callback URL) here and press Enter:\n> ")
    cb = parse_callback_input(raw)

    if cb.get("error"):
        print(f"OAuth returned an error: {cb['error']}", file=sys.stderr)
        return 1

    code_raw = cb.get("code", "")
    if not code_raw:
        print("No authorization code received.", file=sys.stderr)
        return 1

    new_code, new_state = split_code_state(code_raw)

    # A state that does not match this run means the code came from another
    # authorization (or was tampered with); never exchange it.
    got_state = cb.get("state", "") or new_state
    if got_state and got_state != state:
        print("State mismatch: this code belongs to a different authorization. "
              "Run the script again and use the new link.", file=sys.stderr)
        return 1
    effective_state = state

    # ---- token exchange. Field ORDER matters. ----
    exchange_body = {
        "grant_type": "authorization_code",
        "code": new_code,
        "redirect_uri": REDIRECT_URI,
        "client_id": CLIENT_ID,
        "code_verifier": verifier,
        "state": effective_state,
    }
    status, body = http_post_json(TOKEN_URL, exchange_body, proxy)
    if status != 200:
        print(f"Token exchange failed (HTTP {status}): {body.decode('utf-8', 'replace')}",
              file=sys.stderr)
        return 1

    tok = json.loads(body)
    access_token = tok.get("access_token", "")
    refresh_token = tok.get("refresh_token", "")
    expires_in = int(tok.get("expires_in", 0) or 0)
    email = tok.get("account", {}).get("email_address", "")
    account_uuid = tok.get("account", {}).get("uuid", "")
    org_uuid = tok.get("organization", {}).get("uuid", "")
    org_name = tok.get("organization", {}).get("name", "")
    verification_status = tok.get("account", {}).get("verification_status", "")

    # ---- login companion lookups: profile then roles ----
    try:
        pstatus, pbody = http_get_json(PROFILE_URL, access_token, proxy)
        if pstatus == 200:
            prof = json.loads(pbody)
            acc = prof.get("account", {})
            org = prof.get("organization", {})
            if acc.get("uuid"):
                account_uuid = acc["uuid"]
            if acc.get("email"):
                email = acc["email"]
            if acc.get("verification_status"):
                verification_status = acc["verification_status"]
            if org.get("uuid"):
                org_uuid = org["uuid"]
            if org.get("name"):
                org_name = org["name"]
        else:
            print(f"(profile lookup returned HTTP {pstatus}; ignoring)", file=sys.stderr)
    except Exception as e:
        print(f"(profile lookup failed: {e}; ignoring)", file=sys.stderr)

    try:
        rstatus, _ = http_get_json(ROLES_URL, access_token, proxy)
        if rstatus != 200:
            print(f"(claude_cli roles lookup returned HTTP {rstatus}; ignoring)", file=sys.stderr)
    except Exception as e:
        print(f"(claude_cli roles lookup failed: {e}; ignoring)", file=sys.stderr)

    proxy_tz = detect_proxy_timezone(proxy)
    now = rfc3339(time.time(), proxy_tz)
    expired = ""
    if expires_in:
        expired = rfc3339(time.time() + expires_in, proxy_tz)

    # ---- final credential JSON ----
    storage = {
        "id_token": "",
        "access_token": access_token,
        "refresh_token": refresh_token,
        "last_refresh": now,
        "email": email,
        "account_uuid": account_uuid,
        "organization_uuid": org_uuid,
        "organization_name": org_name,
        "claude_device_ids": [generate_device_id()],
        "type": "claude",
        "expired": expired,
        "proxy_url": proxy,
        "verification_status": verification_status or "verified",
    }
    # drop empty fields to match the reference credential format
    for k in ("account_uuid", "organization_uuid", "organization_name"):
        if not storage[k]:
            del storage[k]

    out_json = json.dumps(storage, indent=2, ensure_ascii=False)
    if print_json:
        print("\n===== CREDENTIAL JSON =====")
        print(out_json)
    else:
        print("\n===== CREDENTIAL SUMMARY (tokens hidden) =====")
        print(f"email:   {email or '-'}")
        print(f"org:     {org_name or '-'}")
        print(f"expired: {expired or '-'}")

    if out:
        target = out
    elif email:
        target = f"claude-{email}.json"
    else:
        target = "claude-account.json"
    # The file holds full tokens and the proxy password: owner read/write only.
    fd = os.open(target, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    os.chmod(target, 0o600)
    with os.fdopen(fd, "w", encoding="utf-8") as f:
        f.write(out_json)
    print(f"\nSaved to {os.path.abspath(target)} (mode 0600). It contains full credentials; "
          "do not share it or screenshots of it.", file=sys.stderr)
    return 0


# ------------------------------- CLI / hub entry -------------------------------
def _add_arguments(p):
    p.add_argument("--out", help="write the credential JSON to this file too")
    p.add_argument("--proxy", required=True,
                   help="http:// proxy URL for every request (required; NO_PROXY is ignored)")
    p.add_argument("--print-json", action="store_true",
                   help="also print the full credential JSON (tokens included) to the terminal")


def add_parser(subparsers):
    """Register this tool as a claude-hub subcommand."""
    p = subparsers.add_parser(
        "claude_oauth",
        help="Claude OAuth 登录取 token 文件（浏览器授权 + 粘贴 code）",
        description="Claude OAuth login (browser-assisted, manual code paste). "
                    "打印 authorize URL → 浏览器点 Authorize → 粘回 code → 写 claude-<email>.json。",
        formatter_class=argparse.ArgumentDefaultsHelpFormatter,
    )
    _add_arguments(p)
    p.set_defaults(func=_run)
    return p


def _run(args):
    return run_oauth(args.proxy, args.out, args.print_json)


def main(argv=None):
    ap = argparse.ArgumentParser(
        prog="claude_oauth",
        description="Claude OAuth login (browser-assisted, manual code paste)",
        formatter_class=argparse.ArgumentDefaultsHelpFormatter,
    )
    _add_arguments(ap)
    args = ap.parse_args(argv)
    return run_oauth(args.proxy, args.out, args.print_json)


if __name__ == "__main__":
    sys.exit(main())
