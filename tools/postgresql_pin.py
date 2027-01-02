#!/usr/bin/env python3
"""Validate, inspect, and update packaging/postgresql-pin.json.

Single source of truth for the pinned PostgreSQL 17 version, official source
archive SHA-256, build dependency SHA-256 digests, and the 6 published target
archive SHA-256 digests. Pure validation logic is separated from file I/O.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path
from typing import Any

PIN_FORMAT = 1
TARGETS: tuple[str, ...] = (
    "linux-amd64",
    "linux-arm64",
    "darwin-amd64",
    "darwin-arm64",
    "windows-amd64",
    "windows-arm64",
)
RE_PG17_VERSION = re.compile(r"^17\.([0-9]{1,3})\Z")
RE_RELEASE_TAG = re.compile(r"^postgresql-(17\.[0-9]{1,3})-([1-9][0-9]{0,2})\Z")
RE_SHA256 = re.compile(r"^[0-9a-f]{64}\Z")
RE_DEP_VERSION = re.compile(r"^[0-9]+(?:\.[0-9]+){1,3}\Z")
PG_SOURCE_BASE = "https://ftp.postgresql.org/pub/source"


class PinError(ValueError):
    """Raised when a PostgreSQL pin document fails schema validation."""


def archive_name_for(version: str, target: str) -> str:
    """Return the canonical PostgreSQL archive filename for version and target."""
    if target not in TARGETS:
        raise PinError(f"unknown target: {target!r}")
    ext = "zip" if target.startswith("windows-") else "tar.gz"
    return f"odea-pg-{version}-{target}.{ext}"


def expected_source_urls(version: str) -> tuple[str, str]:
    """Return the official ftp.postgresql.org tarball and .sha256 URLs."""
    tarball = f"{PG_SOURCE_BASE}/v{version}/postgresql-{version}.tar.bz2"
    return tarball, f"{tarball}.sha256"


def _require_sha256(value: Any, label: str) -> str:
    if not isinstance(value, str) or not RE_SHA256.match(value):
        raise PinError(f"{label}: expected 64 lowercase hex characters")
    return value


def _validate_dependency(deps: Any, name: str) -> dict[str, str]:
    if not isinstance(deps, dict) or not isinstance(deps.get(name), dict):
        raise PinError(f"build_dependencies.{name}: object required")
    entry = deps[name]
    version = entry.get("version")
    url = entry.get("url")
    if not isinstance(version, str) or not RE_DEP_VERSION.match(version):
        raise PinError(f"build_dependencies.{name}.version: invalid version {version!r}")
    if not isinstance(url, str) or not url.startswith("https://"):
        raise PinError(f"build_dependencies.{name}.url: https URL required")
    sha = _require_sha256(entry.get("sha256"), f"build_dependencies.{name}.sha256")
    return {"version": version, "url": url, "sha256": sha}


def validate_pin(data: Any, *, require_published: bool = False) -> dict[str, Any]:
    """Validate the full postgresql-pin.json object and return it."""
    if not isinstance(data, dict):
        raise PinError("pin document must be a JSON object")
    if isinstance(data.get("format"), bool) or data.get("format") != PIN_FORMAT:
        raise PinError(f"format: expected {PIN_FORMAT}, got {data.get('format')!r}")

    version = data.get("version")
    if not isinstance(version, str) or not RE_PG17_VERSION.match(version):
        raise PinError(f"version: expected 17.x, got {version!r}")

    release_tag = data.get("release_tag")
    if not isinstance(release_tag, str):
        raise PinError("release_tag: string required")
    tag_match = RE_RELEASE_TAG.match(release_tag)
    if not tag_match or tag_match.group(1) != version:
        raise PinError(f"release_tag: expected postgresql-{version}-<N>, got {release_tag!r}")

    source = data.get("source")
    if not isinstance(source, dict):
        raise PinError("source: object required")
    exp_url, exp_sha_url = expected_source_urls(version)
    if source.get("url") != exp_url:
        raise PinError(f"source.url: expected {exp_url!r}, got {source.get('url')!r}")
    if source.get("sha256_url") != exp_sha_url:
        raise PinError(f"source.sha256_url: expected {exp_sha_url!r}, got {source.get('sha256_url')!r}")
    _require_sha256(source.get("sha256"), "source.sha256")

    deps = data.get("build_dependencies")
    _validate_dependency(deps, "zlib")
    _validate_dependency(deps, "winflexbison")

    targets = data.get("targets")
    if not isinstance(targets, dict):
        raise PinError("targets: object required")
    if set(targets.keys()) != set(TARGETS):
        missing = sorted(set(TARGETS) - set(targets.keys()))
        extra = sorted(set(targets.keys()) - set(TARGETS))
        raise PinError(f"targets: mismatch (missing={missing}, extra={extra})")

    for target in TARGETS:
        entry = targets[target]
        if not isinstance(entry, dict):
            raise PinError(f"targets.{target}: object required")
        exp_archive = archive_name_for(version, target)
        if entry.get("archive") != exp_archive:
            raise PinError(f"targets.{target}.archive: expected {exp_archive!r}, got {entry.get('archive')!r}")
        sha = entry.get("sha256")
        if not isinstance(sha, str):
            raise PinError(f"targets.{target}.sha256: string required")
        if sha == "":
            if require_published:
                raise PinError(
                    f"targets.{target}.sha256 is empty; publish {release_tag} and "
                    "populate target digests in packaging/postgresql-pin.json first"
                )
        elif not RE_SHA256.match(sha):
            raise PinError(f"targets.{target}.sha256: expected 64 lowercase hex characters or empty string")

    return data


def apply_manifest_to_pin(pin_data: dict[str, Any], manifest_data: dict[str, Any]) -> dict[str, Any]:
    """Return a copy of pin_data with all 6 target SHA-256 values filled from a postgresql manifest."""
    validated_pin = validate_pin(pin_data, require_published=False)
    if not isinstance(manifest_data, dict) or manifest_data.get("kind") != "postgresql":
        raise PinError("manifest must have kind 'postgresql'")
    if manifest_data.get("release_tag") != validated_pin["release_tag"]:
        raise PinError(
            f"manifest release_tag {manifest_data.get('release_tag')!r} "
            f"does not match pin release_tag {validated_pin['release_tag']!r}"
        )
    pg_meta = manifest_data.get("postgresql")
    if not isinstance(pg_meta, dict) or pg_meta.get("version") != validated_pin["version"]:
        raise PinError("manifest postgresql.version does not match pin version")
    if pg_meta.get("source_sha256") != validated_pin["source"]["sha256"]:
        raise PinError("manifest postgresql.source_sha256 does not match pin source.sha256")

    artifacts = manifest_data.get("artifacts")
    if not isinstance(artifacts, dict) or set(artifacts.keys()) != set(TARGETS):
        raise PinError("manifest artifacts must contain all 6 targets")

    updated = json.loads(json.dumps(validated_pin))
    for target in TARGETS:
        art = artifacts[target]
        if not isinstance(art, dict):
            raise PinError(f"manifest artifacts.{target}: object required")
        exp_archive = archive_name_for(validated_pin["version"], target)
        if art.get("filename") != exp_archive:
            raise PinError(f"manifest artifacts.{target}.filename: expected {exp_archive!r}")
        updated["targets"][target]["sha256"] = _require_sha256(
            art.get("sha256"), f"manifest artifacts.{target}.sha256"
        )
    return validate_pin(updated, require_published=True)


def github_outputs_for_pin(pin_data: dict[str, Any]) -> dict[str, str]:
    """Return workflow output key-value pairs derived from a validated pin document."""
    pin = validate_pin(pin_data, require_published=False)
    deps = pin["build_dependencies"]
    return {
        "pg_version": pin["version"],
        "release_tag": pin["release_tag"],
        "pg_source_url": pin["source"]["url"],
        "pg_source_sha256_url": pin["source"]["sha256_url"],
        "pg_source_sha256": pin["source"]["sha256"],
        "zlib_version": deps["zlib"]["version"],
        "zlib_url": deps["zlib"]["url"],
        "zlib_sha256": deps["zlib"]["sha256"],
        "winflexbison_version": deps["winflexbison"]["version"],
        "winflexbison_url": deps["winflexbison"]["url"],
        "winflexbison_sha256": deps["winflexbison"]["sha256"],
    }


def canonical_pin_text(pin_data: dict[str, Any]) -> str:
    """Serialize a pin document canonically with sorted keys and trailing newline."""
    return json.dumps(pin_data, indent=2, sort_keys=True, ensure_ascii=False) + "\n"


def _load_json(path: Path) -> Any:
    try:
        return json.loads(path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        raise PinError(f"cannot read {path}: {exc}") from exc


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Validate and inspect packaging/postgresql-pin.json.")
    sub = parser.add_subparsers(dest="cmd", required=True)

    p_val = sub.add_parser("validate", help="validate pin file schema")
    p_val.add_argument("pin", type=Path)
    p_val.add_argument("--require-published", action="store_true")
    p_val.add_argument("--expect-tag", default="")

    p_out = sub.add_parser("github-outputs", help="emit KEY=VALUE lines for GITHUB_OUTPUT")
    p_out.add_argument("pin", type=Path)
    p_out.add_argument("--expect-tag", default="")
    p_out.add_argument("--output-file", type=Path, default=None)

    p_apply = sub.add_parser("apply-manifest", help="populate target SHA-256 values from a postgresql manifest")
    p_apply.add_argument("--pin", type=Path, required=True)
    p_apply.add_argument("--manifest", type=Path, required=True)
    p_apply.add_argument("--write", action="store_true")

    args = parser.parse_args(argv)
    try:
        if args.cmd == "validate":
            pin = validate_pin(_load_json(args.pin), require_published=args.require_published)
            if args.expect_tag and pin["release_tag"] != args.expect_tag:
                raise PinError(f"expected release_tag {args.expect_tag!r}, found {pin['release_tag']!r}")
            print(f"OK: {args.pin} valid ({pin['release_tag']})")
            return 0

        if args.cmd == "github-outputs":
            pin = validate_pin(_load_json(args.pin), require_published=False)
            if args.expect_tag and pin["release_tag"] != args.expect_tag:
                raise PinError(f"expected release_tag {args.expect_tag!r}, found {pin['release_tag']!r}")
            lines = "".join(f"{k}={v}\n" for k, v in github_outputs_for_pin(pin).items())
            if args.output_file is not None:
                with args.output_file.open("a", encoding="utf-8") as fh:
                    fh.write(lines)
            else:
                sys.stdout.write(lines)
            return 0

        if args.cmd == "apply-manifest":
            updated = apply_manifest_to_pin(_load_json(args.pin), _load_json(args.manifest))
            rendered = canonical_pin_text(updated)
            if args.write:
                args.pin.write_text(rendered, encoding="utf-8")
                print(f"Updated {args.pin} with 6 target SHA-256 digests ({updated['release_tag']})")
            else:
                sys.stdout.write(rendered)
            return 0
    except PinError as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 1
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
