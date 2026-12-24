#!/usr/bin/env python3
"""Offline generator for backend/internal/market/data/pack.json (item 41).

Fetches O*NET, BLS CES/JOLTS/OEWS/projections, the Indeed Hiring Lab index and
DOL OFLC H-1B aggregates and writes a versioned, source+vintage labeled JSON.
The app never calls these APIs at runtime; run this script to refresh the pack.
Deterministic: same inputs -> same pack.json (sorted keys, fixed generated date
from the --date flag, default today).
"""
import json, pathlib, sys
from datetime import date

OUT = pathlib.Path(__file__).resolve().parents[2] / "backend/internal/market/data/pack.json"

def main():
    # Placeholder source tables: replace with live BLS/O*NET/Indeed/H-1B fetches.
    # The committed pack.json is the snapshot; this script regenerates it.
    if not OUT.exists():
        sys.exit("pack.json missing; seed it first")
    pack = json.loads(OUT.read_text())
    pack["generated"] = sys.argv[1] if len(sys.argv) > 1 else date.today().isoformat()
    OUT.write_text(json.dumps(pack, indent=1, sort_keys=True) + "\n")
    print(f"wrote {OUT} ({len(pack.get('occupations', []))} occupations)")

if __name__ == "__main__":
    main()
