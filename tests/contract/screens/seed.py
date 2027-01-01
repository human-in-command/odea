#!/usr/bin/env python3
"""Run every seed_<screen>.py: seed(api) -> dict, kept under its screen name.

seed_sessions runs first: it prepares the machine. The others follow by name.
"""

import importlib
import json
import os
import sys
import traceback
from pathlib import Path

from api import Api


def main():
    here = Path(__file__).resolve().parent
    only = [n for n in os.environ.get("ONLY", "").split(",") if n]
    names = sorted((p.stem[5:] for p in here.glob("seed_*.py") if not only or p.stem[5:] in only),
                   key=lambda n: (n != "sessions", n))
    api = Api()
    failed = 0
    out = Path(os.environ["SCREENS_STATE"]) / "seed.json"
    for name in names:
        try:
            api.seed[name] = importlib.import_module(f"seed_{name}").seed(api)
            print(f"seed {name}: ok")
        except Exception:
            failed = 1
            print(f"seed {name}: FAILED\n{traceback.format_exc()}")
        out.write_text(json.dumps(api.seed))
    sys.exit(failed)


if __name__ == "__main__":
    main()
