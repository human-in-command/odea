#!/usr/bin/env python3
"""Compare upstream PostgreSQL 17.x releases on ftp.postgresql.org against the pin.

Pure parsing, version comparison, and deduplicated alert-issue planning logic
for .github/workflows/postgresql-watch.yml.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).resolve().parent))
import postgresql_pin  # noqa: E402

ALERT_TAG = "[postgresql-watch]"
ALERT_MARKER_PREFIX = "<!-- odea-postgresql-watch"
RE_INDEX_VERSION = re.compile(r'href=["\']v17\.([0-9]{1,3})/?["\']')
RE_MARKER_LATEST = re.compile(r"<!--\s*odea-postgresql-watch:latest=(17\.[0-9]{1,3})\s*-->")
RE_SHA256_LINE = re.compile(r"^([0-9a-f]{64})\s+\*?(\S+)\s*$")


class WatchError(ValueError):
    """Raised when upstream index or checksum data cannot be parsed."""


def parse_pg17_version_tuple(version: str) -> tuple[int, int]:
    """Parse a '17.<minor>' version string into a comparable (17, minor) tuple."""
    match = postgresql_pin.RE_PG17_VERSION.match(version.strip())
    if not match:
        raise WatchError(f"invalid PostgreSQL 17 version: {version!r}")
    return (17, int(match.group(1)))


def parse_pg17_versions_from_index(html: str) -> list[str]:
    """Return sorted unique stable PostgreSQL 17.x versions from ftp.postgresql.org HTML."""
    minors = sorted({int(m.group(1)) for m in RE_INDEX_VERSION.finditer(html)})
    return [f"17.{minor}" for minor in minors]


def latest_pg17_version(html: str) -> str:
    """Return the highest stable 17.x version listed in the upstream index HTML."""
    versions = parse_pg17_versions_from_index(html)
    if not versions:
        raise WatchError("no stable v17.x directories found in upstream index HTML")
    return versions[-1]


def is_newer_version(pinned: str, candidate: str) -> bool:
    """Return True iff candidate is strictly newer than pinned."""
    return parse_pg17_version_tuple(candidate) > parse_pg17_version_tuple(pinned)


def parse_official_sha256(text: str, expected_filename: str) -> str:
    """Extract and validate the 64-hex SHA-256 for expected_filename from .sha256 content."""
    for raw_line in text.splitlines():
        line = raw_line.strip()
        if not line:
            continue
        match = RE_SHA256_LINE.match(line)
        if match and Path(match.group(2)).name == expected_filename:
            return match.group(1)
    raise WatchError(f"checksum for {expected_filename!r} not found in official .sha256 file")


def build_alert_title(pinned_version: str, latest_version: str) -> str:
    """Build the deduplicated alert issue title."""
    return f"chore(pg): PostgreSQL {latest_version} available (pinned {pinned_version}) {ALERT_TAG}"


def build_alert_body(
    *,
    pinned_version: str,
    pinned_tag: str,
    latest_version: str,
    source_url: str,
    sha256_url: str,
    source_sha256: str,
) -> str:
    """Build a structured GitHub issue body compatible with the repository issue checks."""
    next_tag = f"postgresql-{latest_version}-1"
    return (
        f"<!-- odea-postgresql-watch:latest={latest_version} -->\n\n"
        "### Summary\n\n"
        f"- **What happens**: `packaging/postgresql-pin.json` pins PostgreSQL `{pinned_version}` "
        f"(`{pinned_tag}`), while PostgreSQL `{latest_version}` is now published on `ftp.postgresql.org`.\n"
        "- **For whom**: users installing standalone Odea without Docker.\n"
        f"- **What changes**: update the pinned PostgreSQL 17 archive to `{latest_version}` "
        f"(`{next_tag}`) and publish refreshed signed archives for all 6 targets.\n\n"
        "### Does it change a screen?\n\n"
        "No\n\n"
        "No example: scheduled upstream PostgreSQL version alert, no UI screen change.\n\n"
        "### Problem or need\n\n"
        f"Upstream PostgreSQL `{latest_version}` is available:\n\n"
        f"- Source archive: `{source_url}`\n"
        f"- Official checksum: `{sha256_url}`\n"
        f"- Verified SHA-256: `{source_sha256}`\n\n"
        "### Proposed behavior\n\n"
        f"1. Update `packaging/postgresql-pin.json` to version `{latest_version}`, "
        f"release tag `{next_tag}`, and source SHA-256 `{source_sha256}` (clearing the 6 target digests until built).\n"
        f"2. Wait for `.github/workflows/postgresql-build.yml` to pass on the pull request, then merge.\n"
        f"3. Tag `{next_tag}` on `main` to build, sign, attest, and publish the 6 minimal PostgreSQL `{latest_version}` archives (`--latest=false`).\n"
        "4. Apply the published manifest digests:\n\n"
        "```bash\n"
        "python3 tools/postgresql_pin.py apply-manifest \\\n"
        "  --pin packaging/postgresql-pin.json \\\n"
        "  --manifest postgresql-manifest.json \\\n"
        "  --write\n"
        "```\n\n"
        "### Acceptance criteria\n\n"
        f"- All 6 targets for `{next_tag}` are built, verified, signed, attested, and published with `--latest=false`.\n"
        f"- `packaging/postgresql-pin.json` pins `{latest_version}` and all 6 published target SHA-256 digests.\n\n"
        "### Who raised this?\n\n"
        "An automated scheduled check (`.github/workflows/postgresql-watch.yml`).\n\n"
        "### Checks\n\n"
        "- [x] This issue contains no secrets, tokens or personal data.\n"
    )


def _find_existing_alert_issue(existing_issues: list[dict[str, Any]]) -> dict[str, Any] | None:
    candidates: list[dict[str, Any]] = []
    for issue in existing_issues:
        if not isinstance(issue, dict):
            continue
        title = str(issue.get("title") or "")
        body = str(issue.get("body") or "")
        if ALERT_TAG in title or ALERT_MARKER_PREFIX in body:
            candidates.append(issue)
    if not candidates:
        return None
    candidates.sort(key=lambda item: int(item.get("number", 0)))
    return candidates[0]


def decide_alert_action(
    *,
    existing_issues: list[dict[str, Any]],
    pinned_version: str,
    pinned_tag: str,
    latest_version: str,
    source_url: str,
    sha256_url: str,
    source_sha256: str,
) -> dict[str, Any]:
    """Return the deduplicated alert action: 'noop', 'create', or 'update'."""
    if not is_newer_version(pinned_version, latest_version):
        return {"action": "noop", "reason": f"pinned {pinned_version} is up to date (latest {latest_version})"}

    title = build_alert_title(pinned_version, latest_version)
    body = build_alert_body(
        pinned_version=pinned_version,
        pinned_tag=pinned_tag,
        latest_version=latest_version,
        source_url=source_url,
        sha256_url=sha256_url,
        source_sha256=source_sha256,
    )
    existing = _find_existing_alert_issue(existing_issues)
    if existing is None:
        return {"action": "create", "title": title, "body": body}

    issue_number = int(existing["number"])
    existing_body = str(existing.get("body") or "")
    existing_title = str(existing.get("title") or "")
    marker_match = RE_MARKER_LATEST.search(existing_body)
    tracked_version = marker_match.group(1) if marker_match else ""
    if tracked_version == latest_version and existing_title == title and existing_body.strip() == body.strip():
        return {
            "action": "noop",
            "issue_number": issue_number,
            "reason": f"open issue #{issue_number} already tracks PostgreSQL {latest_version}",
        }
    comment = ""
    if tracked_version != latest_version:
        comment = (
            f"A newer upstream PostgreSQL 17 release is now available: `{latest_version}` "
            f"(source SHA-256: `{source_sha256}`)."
        )
    return {
        "action": "update",
        "issue_number": issue_number,
        "title": title,
        "body": body,
        "comment": comment,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Check upstream PostgreSQL 17 releases and plan alerts.")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_check = sub.add_parser("check", help="compare pinned version against ftp.postgresql.org index HTML")
    p_check.add_argument("--pin", type=Path, required=True)
    p_check.add_argument("--index-file", type=Path, required=True)
    p_check.add_argument("--github-output", type=Path, default=None)

    p_sha = sub.add_parser("parse-sha256", help="extract official tarball SHA-256 from .sha256 file")
    p_sha.add_argument("--version", required=True)
    p_sha.add_argument("--sha256-file", type=Path, required=True)

    p_plan = sub.add_parser("plan-alert", help="decide whether to create, update, or skip alert issue")
    p_plan.add_argument("--pin", type=Path, required=True)
    p_plan.add_argument("--latest", required=True)
    p_plan.add_argument("--source-sha256", required=True)
    p_plan.add_argument("--existing-issues-json", type=Path, required=True)
    p_plan.add_argument("--output-json", type=Path, required=True)

    args = parser.parse_args(argv)
    try:
        if args.cmd == "check":
            pin = postgresql_pin.validate_pin(json.loads(args.pin.read_text(encoding="utf-8")))
            latest = latest_pg17_version(args.index_file.read_text(encoding="utf-8", errors="replace"))
            update_available = is_newer_version(pin["version"], latest)
            src_url, sha_url = postgresql_pin.expected_source_urls(latest)
            outputs = {
                "pinned_version": pin["version"],
                "pinned_tag": pin["release_tag"],
                "latest_version": latest,
                "update_available": "true" if update_available else "false",
                "source_url": src_url,
                "sha256_url": sha_url,
            }
            text = "".join(f"{k}={v}\n" for k, v in outputs.items())
            if args.github_output is not None:
                with args.github_output.open("a", encoding="utf-8") as fh:
                    fh.write(text)
            else:
                sys.stdout.write(text)
            return 0

        if args.cmd == "parse-sha256":
            parse_pg17_version_tuple(args.version)
            filename = f"postgresql-{args.version}.tar.bz2"
            digest = parse_official_sha256(args.sha256_file.read_text(encoding="utf-8"), filename)
            print(digest)
            return 0

        if args.cmd == "plan-alert":
            pin = postgresql_pin.validate_pin(json.loads(args.pin.read_text(encoding="utf-8")))
            if not postgresql_pin.RE_SHA256.match(args.source_sha256):
                raise WatchError("invalid --source-sha256")
            src_url, sha_url = postgresql_pin.expected_source_urls(args.latest)
            existing = json.loads(args.existing_issues_json.read_text(encoding="utf-8"))
            if not isinstance(existing, list):
                raise WatchError("existing-issues-json must contain a JSON array")
            plan = decide_alert_action(
                existing_issues=existing,
                pinned_version=pin["version"],
                pinned_tag=pin["release_tag"],
                latest_version=args.latest,
                source_url=src_url,
                sha256_url=sha_url,
                source_sha256=args.source_sha256,
            )
            args.output_json.write_text(json.dumps(plan, indent=2, sort_keys=True) + "\n", encoding="utf-8")
            print(f"Alert plan: {plan['action']}")
            return 0
    except (WatchError, postgresql_pin.PinError, OSError, json.JSONDecodeError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 1
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
