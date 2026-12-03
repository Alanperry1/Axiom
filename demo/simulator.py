#!/usr/bin/env python3
"""Run Axiom's seven-request loopback fixture sequence using the management API."""
import json
import os
import sys
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.request import HTTPRedirectHandler, ProxyHandler, Request, build_opener


class LoopbackOnly(HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def key_file():
    if sys.platform == "darwin":
        base = Path.home() / "Library" / "Application Support"
    elif os.name == "nt":
        base = Path(os.environ["AppData"])
    else:
        base = Path(os.environ.get("XDG_CONFIG_HOME") or Path.home() / ".config")
    return base / "axiom" / "api.key"


def main():
    key = os.environ.get("AXIOM_API_KEY") or key_file().read_text().strip()
    request = Request("http://127.0.0.1:9090/api/simulate", method="POST",
                      headers={"X-API-Key": key})
    opener = build_opener(ProxyHandler({}), LoopbackOnly())
    with opener.open(request, timeout=30) as response:
        result = json.load(response)
    print(f"Sent {result['sent']} local fixture requests; {result['blocked']} blocked.")


if __name__ == "__main__":
    try:
        main()
    except HTTPError as error:
        sys.exit(f"Gateway returned {error.code}: {error.read().decode()}")
    except (OSError, URLError, ValueError) as error:
        sys.exit(f"Could not run local simulation: {error}")
