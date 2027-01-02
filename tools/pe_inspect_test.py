#!/usr/bin/env python3
"""Unit tests for tools/pe_inspect.py."""

from __future__ import annotations

import struct
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import pe_inspect  # noqa: E402


def _build_synthetic_pe64(machine: int, dll_names: list[str]) -> bytes:
    pe_offset = 0x80
    opt_size = 240
    sec_vaddr = 0x2000
    sec_raw_ptr = 0x200

    names_blob = bytearray()
    descriptors = bytearray()
    strings_start_rva = sec_vaddr + (len(dll_names) + 1) * 20
    for name in dll_names:
        name_rva = strings_start_rva + len(names_blob)
        descriptors += struct.pack("<IIIII", 0, 0, 0, name_rva, 0)
        names_blob += name.encode("ascii") + b"\x00"
    descriptors += b"\x00" * 20
    section_data = bytes(descriptors + names_blob)
    import_rva = sec_vaddr if dll_names else 0

    buf = bytearray(sec_raw_ptr + len(section_data))
    buf[0:2] = b"MZ"
    struct.pack_into("<I", buf, 0x3C, pe_offset)
    buf[pe_offset : pe_offset + 4] = b"PE\x00\x00"
    struct.pack_into("<HHIIIHH", buf, pe_offset + 4, machine, 1, 0, 0, 0, opt_size, 0)

    opt_off = pe_offset + 24
    struct.pack_into("<H", buf, opt_off, 0x20B)
    struct.pack_into("<I", buf, opt_off + 108, 16)
    struct.pack_into("<II", buf, opt_off + 112 + 8, import_rva, len(descriptors))

    sec_off = opt_off + opt_size
    buf[sec_off : sec_off + 8] = b".rdata\x00\x00"
    struct.pack_into("<IIII", buf, sec_off + 8, len(section_data), sec_vaddr, len(section_data), sec_raw_ptr)
    buf[sec_raw_ptr : sec_raw_ptr + len(section_data)] = section_data
    return bytes(buf)


class PEInspectTest(unittest.TestCase):
    def test_accepts_system_and_bundled_app_local_dlls(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            root = Path(tmpdir)
            (root / "bin").mkdir()
            (root / "lib" / "postgresql").mkdir(parents=True)
            (root / "bin" / "postgres.exe").write_bytes(
                _build_synthetic_pe64(
                    0x8664,
                    ["KERNEL32.dll", "WS2_32.dll", "api-ms-win-crt-runtime-l1-1-0.dll", "VCRUNTIME140.dll", "zlib1.dll"],
                )
            )
            (root / "bin" / "VCRUNTIME140.dll").write_bytes(_build_synthetic_pe64(0x8664, ["KERNEL32.dll"]))
            (root / "bin" / "zlib1.dll").write_bytes(
                _build_synthetic_pe64(0x8664, ["KERNEL32.dll", "VCRUNTIME140.dll"])
            )
            (root / "lib" / "postgresql" / "unaccent.dll").write_bytes(
                _build_synthetic_pe64(0x8664, ["postgres.exe", "KERNEL32.dll", "VCRUNTIME140.dll"])
            )

            report = pe_inspect.verify_windows_pg_tree(root, "amd64")
            self.assertEqual(report["pe_count"], 4)
            self.assertTrue(report["uses_vcruntime"])
            self.assertIn("vcruntime140.dll", report["bundled_imports"])

    def test_rejects_unbundled_vcruntime140(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            root = Path(tmpdir)
            (root / "bin").mkdir()
            (root / "bin" / "postgres.exe").write_bytes(
                _build_synthetic_pe64(0xAA64, ["KERNEL32.dll", "VCRUNTIME140.dll"])
            )
            with self.assertRaises(pe_inspect.PEInspectError) as ctx:
                pe_inspect.verify_windows_pg_tree(root, "arm64")
            self.assertIn("VCRUNTIME140.dll", str(ctx.exception))

    def test_rejects_mismatched_architecture(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            root = Path(tmpdir)
            (root / "bin").mkdir()
            (root / "bin" / "postgres.exe").write_bytes(_build_synthetic_pe64(0xAA64, ["KERNEL32.dll"]))
            (root / "bin" / "VCRUNTIME140.dll").write_bytes(_build_synthetic_pe64(0x8664, ["KERNEL32.dll"]))
            with self.assertRaises(pe_inspect.PEInspectError) as ctx:
                pe_inspect.verify_windows_pg_tree(root, "arm64")
            self.assertIn("0x8664", str(ctx.exception))

    def test_accepts_zero_vcruntime_build(self) -> None:
        with tempfile.TemporaryDirectory() as tmpdir:
            root = Path(tmpdir)
            (root / "bin").mkdir()
            (root / "bin" / "postgres.exe").write_bytes(
                _build_synthetic_pe64(0xAA64, ["KERNEL32.dll", "api-ms-win-crt-heap-l1-1-0.dll"])
            )
            report = pe_inspect.verify_windows_pg_tree(root, "arm64")
            self.assertFalse(report["uses_vcruntime"])


if __name__ == "__main__":
    unittest.main()
