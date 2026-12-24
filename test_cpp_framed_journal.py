"""Deterministic process-level recovery and corruption tests."""
import pathlib
import struct
import subprocess
import sys
import tempfile
import zlib

binary = pathlib.Path(sys.argv[1]).resolve()

def run(*args, code=0):
    completed = subprocess.run([str(binary), *map(str, args)],
                               text=True, capture_output=True)
    assert completed.returncode == code, completed
    return completed.stdout

def frame(payload):
    header = b"JNL1" + struct.pack("<II", len(payload), len(payload) ^ 0xFFFFFFFF)
    contents = header + payload
    return contents + struct.pack("<I", zlib.crc32(contents))

with tempfile.TemporaryDirectory() as tmp:
    p = pathlib.Path(tmp) / "journal.bin"
    run("append", p, "order-1")
    first = p.read_bytes()
    assert first == frame(b"order-1")
    run("append", p, "order-2")
    full = p.read_bytes()
    assert full == first + frame(b"order-2")
    assert "clean records=2" in run("inspect", p)
    cuts = 0
    for end in range(len(full) + 1):
        p.write_bytes(full[:end])
        boundary = 0 if end < len(first) else len(first) if end < len(full) else len(full)
        if end == boundary:
            assert "clean" in run("inspect", p)
        else:
            assert f"valid_bytes={boundary}" in run("inspect", p, code=2)
            run("append", p, "blocked", code=1)
            assert p.read_bytes() == full[:end]
            run("repair", p)
            assert p.read_bytes() == full[:boundary]
            assert "clean" in run("inspect", p)
            run("append", p, "recovered")
            assert p.read_bytes() == full[:boundary] + frame(b"recovered")
        cuts += 1
    mutations = 0
    for i in range(len(full)):
        for bit in range(8):
            damaged = bytearray(full)
            damaged[i] ^= 1 << bit
            p.write_bytes(damaged)
            assert "corrupt" in run("inspect", p, code=3)
            run("repair", p, code=3)
            assert p.read_bytes() == damaged
            mutations += 1
    # A short tail with bytes already disproved by validation is corruption.
    prefix = first + full[len(first): -3]
    wrong_crc_prefix = bytearray(prefix)
    wrong_crc_prefix[-1] ^= 1
    p.write_bytes(wrong_crc_prefix)
    assert "corrupt" in run("repair", p, code=3)
    assert p.read_bytes() == wrong_crc_prefix
    p.write_bytes(first + b"JNO")
    assert "corrupt" in run("repair", p, code=3)
    p.write_bytes(first + b"JNL1" + struct.pack("<I", 7) + b"\x00")
    assert "corrupt" in run("repair", p, code=3)
    # A complete, complement-consistent header exceeds the configured cap.
    p.write_bytes(b"JNL1" + struct.pack("<II", 1048577, 1048577 ^ 0xffffffff))
    assert "corrupt" in run("inspect", p, code=3)
    p.write_bytes(frame(b"") + frame(bytes(range(256))) + frame(b"x" * 1048576))
    assert "clean records=3" in run("inspect", p)
    run("inspect", p.parent / "missing", code=3)
    run("inspect", p.parent, code=3)
    print(f"PASS: {cuts} crash-cut positions, {mutations} single-bit mutations, "
          "short invalid CRC/header prefixes, length ceiling, empty/binary/max payload, missing/non-regular file, append/repair/reopen.")

