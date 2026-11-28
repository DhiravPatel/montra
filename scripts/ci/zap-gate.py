#!/usr/bin/env python3
"""Turn OWASP ZAP JSON reports into a CI verdict (SEC-008).

    zap-gate.py --rules ops/zap/rules.tsv REPORT.json [REPORT.json ...]

Exit 1 when any High-risk alert (riskcode 3) is present that the rules file
does not IGNORE; Medium (2) alerts become GitHub warnings; Low and
Informational alerts are only summarized. A missing or unreadable report is
a failure too: a scan that did not run must not pass. Writes a Markdown
table to $GITHUB_STEP_SUMMARY when set. Standard library only.
"""

import argparse
import json
import os
import sys

RISK = {"3": "High", "2": "Medium", "1": "Low", "0": "Informational"}


def load_rules(path):
    """Return {plugin_id: (action, note)} from a ZAP rules TSV."""
    rules = {}
    with open(path, encoding="utf-8") as fh:
        for n, line in enumerate(fh, 1):
            line = line.rstrip("\n")
            if not line.strip() or line.lstrip().startswith("#"):
                continue
            parts = line.split("\t")
            if len(parts) < 2 or not parts[0].strip().isdigit() or parts[1].strip() not in ("IGNORE", "WARN", "FAIL"):
                raise SystemExit(f"{path}:{n}: expected '<plugin id>\\t<IGNORE|WARN|FAIL>\\t<note>'")
            if parts[1].strip() == "IGNORE" and len(" ".join(parts[2:]).strip()) < 20:
                raise SystemExit(f"{path}:{n}: an IGNORE needs a written justification")
            rules[parts[0].strip()] = (parts[1].strip(), " ".join(parts[2:]).strip())
    return rules


def alerts(report_path):
    with open(report_path, encoding="utf-8") as fh:
        data = json.load(fh)
    for site in data.get("site", []):
        for a in site.get("alerts", []):
            yield {
                "site": site.get("@name", ""),
                "id": str(a.get("pluginid", "")),
                "name": a.get("alert") or a.get("name", ""),
                "risk": str(a.get("riskcode", "0")),
                "count": int(a.get("count") or len(a.get("instances", [])) or 0),
                "uri": (a.get("instances") or [{}])[0].get("uri", ""),
            }


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--rules", required=True, help="ZAP rules TSV (IGNORE entries are skipped)")
    ap.add_argument("--allow-missing", action="store_true", help="treat a missing report as empty instead of failing")
    ap.add_argument("reports", nargs="+")
    args = ap.parse_args()
    rules = load_rules(args.rules)

    rows, failed = [], False
    for path in args.reports:
        label = os.path.splitext(os.path.basename(path))[0]
        if not os.path.exists(path):
            if args.allow_missing:
                print(f"::notice::{label}: no report (scan skipped)")
                continue
            print(f"::error::{label}: report {path} is missing; the scan did not produce output")
            failed = True
            continue
        try:
            found = list(alerts(path))
        except (OSError, ValueError) as exc:
            print(f"::error::{label}: cannot read {path}: {exc}")
            failed = True
            continue
        for a in found:
            action, note = rules.get(a["id"], ("WARN", ""))
            verdict = "ignored" if action == "IGNORE" else RISK.get(a["risk"], "Informational")
            rows.append((label, a["id"], a["name"], RISK.get(a["risk"], "?"), a["count"], verdict, a["uri"], note))
            where = f"{a['name']} (plugin {a['id']}, {a['count']} instance(s), e.g. {a['uri']})"
            if action == "IGNORE":
                print(f"{label}: ignored {where}: {note}")
            elif a["risk"] == "3":
                print(f"::error::{label}: HIGH {where}")
                failed = True
            elif a["risk"] == "2":
                print(f"::warning::{label}: MEDIUM {where}")
            else:
                print(f"{label}: {RISK.get(a['risk'], '?')} {where}")

    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary:
        with open(summary, "a", encoding="utf-8") as fh:
            fh.write("## OWASP ZAP (DAST)\n\n")
            fh.write("Verdict: **FAILED (High alerts)**\n\n" if failed else "Verdict: **passed** (no High alerts)\n\n")
            if rows:
                fh.write("| Scan | Plugin | Alert | Risk | Instances | Verdict |\n|---|---|---|---|---|---|\n")
                for label, pid, name, risk, count, verdict, _, _ in sorted(rows, key=lambda r: (r[0], -int({"High": 3, "Medium": 2, "Low": 1}.get(r[3], 0)), r[2])):
                    fh.write(f"| {label} | {pid} | {name} | {risk} | {count} | {verdict} |\n")
            else:
                fh.write("No alerts.\n")
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main())
