#!/usr/bin/env python3
"""Export this account’s Copilot OAuth JSON after the account holder authorizes it on GitHub."""

import argparse
import json
import os
import re
import sys
import tempfile
import time
from http.client import RemoteDisconnected
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode
from urllib.request import HTTPRedirectHandler, Request, build_opener


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


http = build_opener(NoRedirect())


def call(url, fields=None, token=None):
    headers = {"Accept": "application/json", "User-Agent": "copilot-account-onboarding"}
    if token:
        headers["Authorization"] = "Bearer " + token
    data = urlencode(fields).encode() if fields is not None else None
    with http.open(Request(url, data=data, headers=headers), timeout=20) as res:
        return json.load(res)


def write_private(path, value):
    # Publish only a complete record. Hard link instead of replacing an existing credential.
    with tempfile.NamedTemporaryFile(mode="w", dir=path.parent, delete=False) as f:
        tmp = Path(f.name)
        try:
            json.dump(value, f)
            f.flush()
            os.fsync(f.fileno())
            os.link(tmp, path)
        finally:
            tmp.unlink(missing_ok=True)


def login(args):
    if not re.fullmatch(r"[A-Za-z0-9-]{1,39}", args.account):
        sys.exit("Invalid GitHub username")
    if args.out.exists():
        sys.exit("Output already exists")
    if not args.out.parent.is_dir() or args.out.parent.stat().st_mode & 0o077:
        sys.exit("Use a private output directory (0700)")
    challenge = call(
        "https://github.com/login/device/code", {"client_id": args.client_id, "scope": "read:user"}
    )
    if challenge.get("verification_uri") != "https://github.com/login/device" or not challenge.get(
        "device_code"
    ):
        sys.exit("GitHub did not return a valid device challenge")
    ttl = min(int(challenge["expires_in"]), 900)
    delay = max(int(challenge.get("interval", 5)), 5)
    deadline = time.monotonic() + ttl
    print(
        json.dumps(
            {
                "account": args.account,
                "url": challenge["verification_uri"],
                "user_code": challenge["user_code"],
                "valid_seconds": ttl,
            }
        ),
        flush=True,
    )
    while time.monotonic() + delay < deadline:
        time.sleep(delay)
        try:
            reply = call(
                "https://github.com/login/oauth/access_token",
                {
                    "client_id": args.client_id,
                    "device_code": challenge["device_code"],
                    "grant_type": "urn:ietf:params:oauth:grant-type:device_code",
                },
            )
        except HTTPError as exc:
            if exc.code not in {429, 500, 502, 503, 504}:
                raise
            delay = min(max(10, delay * 2), 60)
            continue
        except (URLError, TimeoutError, ConnectionError, RemoteDisconnected):
            delay = min(max(10, delay * 2), 60)
            continue
        if reply.get("error") == "authorization_pending":
            continue
        if reply.get("error") == "slow_down":
            delay = max(delay + 5, int(reply.get("interval", 0)))
            continue
        token = reply.get("access_token")
        if not token:
            sys.exit("Authorization ended without token")
        identity = call("https://api.github.com/user", token=token)
        if str(identity.get("login", "")).casefold() != args.account.casefold():
            sys.exit("Different account authorized; no credential saved")
        if reply.get("expires_in") or reply.get("refresh_token"):
            sys.exit("Expiring OAuth credential needs a refresh integration; no credential saved")
        entitlement = call("https://api.github.com/copilot_internal/user", token=token)
        plan = entitlement.get("copilot_plan")
        if not isinstance(plan, str) or not plan.strip():
            sys.exit("Cannot verify Copilot plan; no file saved")
        write_private(args.out, {
            "type": "github_oauth",
            "oauth_token": token,
            "expected_login": identity["login"],
            "expected_plan": plan,
        })
        print(f"账号 {identity['login']}，套餐 {plan}，文件 {args.out}", flush=True)
        print("Authorized identity verified; private auth.json ready.", flush=True)
        return
    sys.exit("Device code expired")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.set_defaults(client_id="Iv1.b507a08c87ecfe98")
    p.add_argument("account", help="GitHub username")
    try:
        args = p.parse_args()
        if not re.fullmatch(r"[A-Za-z0-9-]{1,39}", args.account):
            sys.exit("请填写 GitHub 用户名")
        root = Path("copilot-auth")
        root.mkdir(mode=0o700, exist_ok=True)
        if root.is_symlink() or root.stat().st_uid != os.getuid() or root.stat().st_mode & 0o077:
            sys.exit("请在自己的本地目录解压并运行")
        folder = root / args.account
        folder.mkdir(mode=0o700, exist_ok=True)
        if folder.is_symlink() or folder.stat().st_uid != os.getuid():
            sys.exit("请在自己的本地目录解压并运行")
        args.out = folder / "auth.json"
        login(args)
    except HTTPError as exc:
        sys.exit(f"GitHub HTTP {exc.code}")
    except (URLError, OSError, ValueError, KeyError) as exc:
        sys.exit(f"Onboarding failed: {type(exc).__name__}")
