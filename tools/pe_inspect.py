#!/usr/bin/env python3
"""Pure-Python PE32/PE32+ import table and architecture verifier for Windows builds.

Verifies that every .exe and .dll inside a built Windows PostgreSQL archive:
1. Matches the expected CPU architecture (amd64 -> 0x8664, arm64 -> 0xAA64).
2. Imports only built-in Windows OS / UCRT DLLs or DLLs bundled app-local in bin/.

Zero external dependencies: runs on any Python 3.12+ runner without Visual Studio
in PATH.
"""

from __future__ import annotations

import argparse
import struct
import sys
from pathlib import Path
from typing import Any

MACHINE_BY_ARCH: dict[str, int] = {
    "amd64": 0x8664,
    "arm64": 0xAA64,
}
PE_SIGNATURE = b"PE\x00\x00"
OPT_MAGIC_PE32 = 0x10B
OPT_MAGIC_PE32_PLUS = 0x20B

SYSTEM_DLLS: frozenset[str] = frozenset(
    {
        "advapi32.dll",
        "bcrypt.dll",
        "crypt32.dll",
        "dbghelp.dll",
        "gdi32.dll",
        "iphlpapi.dll",
        "kernel32.dll",
        "msvcrt.dll",
        "netapi32.dll",
        "ntdll.dll",
        "ole32.dll",
        "oleaut32.dll",
        "psapi.dll",
        "rpcrt4.dll",
        "secur32.dll",
        "shell32.dll",
        "shlwapi.dll",
        "ucrtbase.dll",
        "user32.dll",
        "version.dll",
        "ws2_32.dll",
        "wsock32.dll",
    }
)
SYSTEM_DLL_PREFIXES: tuple[str, ...] = (
    "api-ms-win-",
    "ext-ms-win-",
)


class PEInspectError(ValueError):
    """Raised when a PE binary cannot be parsed or fails policy checks."""


def is_windows_system_dll(name: str) -> bool:
    """Return True when name is an OS-provided Windows / UCRT DLL."""
    low = name.strip().lower()
    if low in SYSTEM_DLLS:
        return True
    return any(low.startswith(prefix) for prefix in SYSTEM_DLL_PREFIXES)


def _rva_to_offset(rva: int, sections: list[tuple[int, int, int, int]]) -> int | None:
    for vaddr, vsize, raw_ptr, raw_size in sections:
        span = max(vsize, raw_size)
        if vaddr <= rva < vaddr + span:
            return raw_ptr + (rva - vaddr)
    return None


def _read_c_string(data: bytes, offset: int) -> str:
    end = data.find(b"\x00", offset)
    if end == -1:
        raise PEInspectError(f"unterminated DLL name at offset {offset}")
    return data[offset:end].decode("ascii", errors="strict")


def inspect_pe_bytes(data: bytes) -> tuple[int, list[str]]:
    """Return (machine_id, imported_dll_names) parsed from raw PE bytes."""
    if len(data) < 0x40 or data[:2] != b"MZ":
        raise PEInspectError("missing MZ header")
    pe_offset = struct.unpack_from("<I", data, 0x3C)[0]
    if pe_offset + 24 > len(data) or data[pe_offset : pe_offset + 4] != PE_SIGNATURE:
        raise PEInspectError("missing PE signature")

    machine, num_sections, _, _, _, opt_size, _ = struct.unpack_from("<HHIIIHH", data, pe_offset + 4)
    opt_offset = pe_offset + 24
    if opt_offset + opt_size > len(data) or opt_size < 2:
        raise PEInspectError("truncated optional header")

    magic = struct.unpack_from("<H", data, opt_offset)[0]
    if magic == OPT_MAGIC_PE32:
        dd_offset = opt_offset + 96
        num_dd_offset = opt_offset + 92
    elif magic == OPT_MAGIC_PE32_PLUS:
        dd_offset = opt_offset + 112
        num_dd_offset = opt_offset + 108
    else:
        raise PEInspectError(f"unsupported PE optional header magic: 0x{magic:x}")

    num_rva = struct.unpack_from("<I", data, num_dd_offset)[0]
    import_rva = 0
    if num_rva > 1 and dd_offset + 16 <= opt_offset + opt_size:
        import_rva, _ = struct.unpack_from("<II", data, dd_offset + 8)

    sections: list[tuple[int, int, int, int]] = []
    sec_offset = opt_offset + opt_size
    for index in range(num_sections):
        pos = sec_offset + index * 40
        if pos + 40 > len(data):
            raise PEInspectError("truncated section table")
        vsize, vaddr, raw_size, raw_ptr = struct.unpack_from("<IIII", data, pos + 8)
        sections.append((vaddr, vsize, raw_ptr, raw_size))

    imports: list[str] = []
    if import_rva:
        table_off = _rva_to_offset(import_rva, sections)
        if table_off is None:
            raise PEInspectError(f"cannot map import table RVA 0x{import_rva:x}")
        pos = table_off
        while pos + 20 <= len(data):
            orig_first, ts, fwd, name_rva, first_thunk = struct.unpack_from("<IIIII", data, pos)
            if (orig_first, ts, fwd, name_rva, first_thunk) == (0, 0, 0, 0, 0):
                break
            name_off = _rva_to_offset(name_rva, sections)
            if name_off is None:
                raise PEInspectError(f"cannot map import name RVA 0x{name_rva:x}")
            imports.append(_read_c_string(data, name_off))
            pos += 20
    return machine, imports


def verify_windows_pg_tree(pg_root: Path, expected_arch: str) -> dict[str, Any]:
    """Verify every .exe/.dll under pg_root/bin and pg_root/lib for arch and DLL self-containment."""
    if expected_arch not in MACHINE_BY_ARCH:
        raise PEInspectError(f"unsupported expected_arch: {expected_arch!r}")
    expected_machine = MACHINE_BY_ARCH[expected_arch]

    bin_dir = pg_root / "bin"
    if not bin_dir.is_dir():
        raise PEInspectError(f"missing bin directory: {bin_dir}")

    bundled_bin = {p.name.lower() for p in bin_dir.iterdir() if p.is_file()}
    pe_files: list[Path] = []
    for sub_name in ("bin", "lib"):
        sub = pg_root / sub_name
        if not sub.is_dir():
            continue
        for path in sorted(sub.rglob("*")):
            if path.is_file() and path.suffix.lower() in (".exe", ".dll"):
                pe_files.append(path)
    if not pe_files:
        raise PEInspectError(f"no .exe or .dll files found under {pg_root}")

    errors: list[str] = []
    all_imports: set[str] = set()
    bundled_imports: set[str] = set()
    for pe_path in pe_files:
        rel = pe_path.relative_to(pg_root).as_posix()
        machine, imports = inspect_pe_bytes(pe_path.read_bytes())
        if machine != expected_machine:
            errors.append(
                f"{rel}: machine 0x{machine:04x} != expected 0x{expected_machine:04x} ({expected_arch})"
            )
        for dll in imports:
            low = dll.lower()
            all_imports.add(low)
            if is_windows_system_dll(low):
                continue
            if low in bundled_bin:
                bundled_imports.add(low)
                continue
            errors.append(f"{rel}: imports non-system DLL {dll!r} not bundled in bin/")

    if errors:
        raise PEInspectError("\n".join(errors))

    return {
        "arch": expected_arch,
        "pe_count": len(pe_files),
        "bundled_imports": sorted(bundled_imports),
        "uses_vcruntime": any(name.startswith("vcruntime140") for name in all_imports),
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Verify Windows PE architecture and app-local DLL dependencies.")
    parser.add_argument("--pg-root", type=Path, required=True)
    parser.add_argument("--arch", choices=sorted(MACHINE_BY_ARCH.keys()), required=True)
    args = parser.parse_args(argv)
    try:
        report = verify_windows_pg_tree(args.pg_root, args.arch)
        bundled = ", ".join(report["bundled_imports"]) or "none"
        print(
            f"OK: {report['pe_count']} PE files verified for {report['arch']} "
            f"(app-local DLLs: {bundled}; uses_vcruntime={report['uses_vcruntime']})"
        )
        return 0
    except (PEInspectError, OSError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
