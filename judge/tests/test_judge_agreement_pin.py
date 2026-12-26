"""Pinning tests for sha256_file parity across judge_agreement and capsulectl_calls."""
import hashlib
import pathlib
import sys
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import capsulectl_calls as cc  # noqa: E402
import judge_agreement as ja  # noqa: E402


class Sha256FileParityPinTests(unittest.TestCase):
    def test_sha256_file_parity_across_payload_sizes_and_path_types(self):
        payloads = [
            ("empty.bin", b""),
            ("utf8.txt", "hello world \u2603\n".encode("utf-8")),
            ("exact_chunk.bin", bytes(range(256)) * 256),  # 65,536 bytes
            ("multi_chunk.bin", bytes(range(256)) * 513 + b"\x00\xff"),  # 131,330 bytes
        ]
        with tempfile.TemporaryDirectory() as tmp:
            root = pathlib.Path(tmp)
            for name, data in payloads:
                p = root / name
                p.write_bytes(data)
                want = hashlib.sha256(data).hexdigest()
                self.assertEqual(ja.sha256_file(p), want, f"judge_agreement Path {name}")
                self.assertEqual(cc.sha256_file(p), want, f"capsulectl_calls Path {name}")
                self.assertEqual(ja.sha256_file(str(p)), want, f"judge_agreement str {name}")
                self.assertEqual(cc.sha256_file(str(p)), want, f"capsulectl_calls str {name}")

    def test_sha256_file_missing_raises_file_not_found(self):
        with tempfile.TemporaryDirectory() as tmp:
            missing = pathlib.Path(tmp) / "does-not-exist.bin"
            with self.assertRaises(FileNotFoundError):
                ja.sha256_file(missing)
            with self.assertRaises(FileNotFoundError):
                cc.sha256_file(missing)


if __name__ == "__main__":
    unittest.main()
