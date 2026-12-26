#!/usr/bin/env python3
"""Minimal SIA1 TLS client for helper bring-up. Not the Mac product client."""

from __future__ import annotations

import argparse
import hashlib
import socket
import ssl
import struct
import sys
import time

MAGIC = b"SIA1"
VERSION = 1
HEADER = 20

TYPE_HELLO = 0x01
TYPE_HELLO_ACK = 0x02
TYPE_PING = 0x03
TYPE_PONG = 0x04
TYPE_ERROR = 0x05
TYPE_LIST_APPS = 0x07
TYPE_APP_LIST = 0x08
TYPE_OPEN_SESSION = 0x09
TYPE_SESSION_OPENED = 0x0A
TYPE_CLOSE_SESSION = 0x0B
TYPE_SESSION_CLOSED = 0x0C
TYPE_VIDEO_CONFIG = 0x20
TYPE_VIDEO_FRAME = 0x21
TYPE_DISPLAY_EVENT = 0x2E

OPEN_START_APP = 1


def u16(n: int) -> bytes:
    return struct.pack(">H", n)


def u32(n: int) -> bytes:
    return struct.pack(">I", n)


def read_u16(b: bytes, off: int) -> int:
    return struct.unpack_from(">H", b, off)[0]


def read_u32(b: bytes, off: int) -> int:
    return struct.unpack_from(">I", b, off)[0]


class Client:
    def __init__(self, sock: ssl.SSLSocket):
        self.sock = sock
        self.seq = 1

    def send(self, typ: int, payload: bytes = b"", session_id: int = 0, flags: int = 0) -> None:
        header = MAGIC + bytes([VERSION, typ]) + u16(flags) + u32(session_id) + u32(len(payload)) + u32(self.seq)
        self.seq += 1
        self.sock.sendall(header + payload)

    def recv(self, timeout: float = 60.0) -> tuple[int, int, int, bytes]:
        self.sock.settimeout(timeout)
        header = recvn(self.sock, HEADER)
        if header[:4] != MAGIC:
            raise RuntimeError(f"bad magic {header[:4]!r}")
        typ = header[5]
        flags = read_u16(header, 6)
        session_id = read_u32(header, 8)
        plen = read_u32(header, 12)
        payload = recvn(self.sock, plen) if plen else b""
        return typ, flags, session_id, payload


def recvn(sock: ssl.SSLSocket, n: int) -> bytes:
    buf = bytearray()
    while len(buf) < n:
        chunk = sock.recv(n - len(buf))
        if not chunk:
            raise RuntimeError("eof")
        buf.extend(chunk)
    return bytes(buf)


def parse_app_list(payload: bytes) -> list[tuple[str, str, bool]]:
    count = read_u16(payload, 0)
    off = 2
    apps = []
    for _ in range(count):
        pkg_len = read_u16(payload, off)
        off += 2
        pkg = payload[off : off + pkg_len].decode()
        off += pkg_len
        label_len = read_u16(payload, off)
        off += 2
        label = payload[off : off + label_len].decode()
        off += label_len
        flags = payload[off]
        off += 1
        apps.append((pkg, label, bool(flags & 1)))
    return apps


def main() -> int:
    p = argparse.ArgumentParser()
    p.add_argument("--host", default="127.0.0.1")
    p.add_argument("--port", type=int, required=True)
    p.add_argument("--token-file", required=True)
    p.add_argument("--cert-sha256", required=True)
    p.add_argument("--package", default="com.android.settings")
    p.add_argument("--width", type=int, default=1280)
    p.add_argument("--height", type=int, default=800)
    p.add_argument("--dpi", type=int, default=240)
    p.add_argument("--frames", type=int, default=8)
    p.add_argument("--skip-open", action="store_true")
    args = p.parse_args()

    token = open(args.token_file, "rb").read()
    if len(token) != 32:
        print(f"token length {len(token)}", file=sys.stderr)
        return 2

    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_NONE
    ctx.minimum_version = ssl.TLSVersion.TLSv1_3
    raw = socket.create_connection((args.host, args.port), timeout=8)
    sock = ctx.wrap_socket(raw, server_hostname="SiaHelper")
    der = sock.getpeercert(True)
    digest = hashlib.sha256(der).hexdigest()
    if digest != args.cert_sha256.lower():
        print(f"cert pin mismatch got={digest} want={args.cert_sha256}", file=sys.stderr)
        return 3
    print(f"tls ok cipher={sock.cipher()} pin={digest}")

    c = Client(sock)
    name = b"sia-helper-bringup"
    hello = u16(1) + u16(1) + token + u16(len(name)) + name + u32(0x1)
    c.send(TYPE_HELLO, hello)
    typ, _, _, payload = c.recv()
    if typ == TYPE_ERROR:
        print("HELLO error", payload)
        return 4
    if typ != TYPE_HELLO_ACK:
        print("expected HELLO_ACK, got", hex(typ))
        return 4
    print(f"HELLO_ACK protocol={read_u16(payload, 0)} sdk={read_u32(payload, 2 + 2 + read_u16(payload, 2))} caps=0x{read_u32(payload, 2 + 2 + read_u16(payload, 2) + 4):x}")

    c.send(TYPE_LIST_APPS)
    typ, _, _, payload = c.recv(timeout=60)
    if typ != TYPE_APP_LIST:
        print("expected APP_LIST, got", hex(typ), payload)
        return 5
    apps = parse_app_list(payload)
    print(f"APP_LIST count={len(apps)}")
    for pkg, label, system in apps[:12]:
        print(f"  {pkg}\t{label}\tsystem={system}")
    if not any(pkg == args.package for pkg, _, _ in apps):
        print(f"package {args.package} not in list; continuing with OPEN_SESSION anyway")

    if args.skip_open:
        return 0

    pkg = args.package.encode()
    open_payload = (
        u16(args.width)
        + u16(args.height)
        + u16(args.dpi)
        + bytes([1, 0, 0, 0, 0])  # codec H.264, bitrate filled below
        + bytes([60, OPEN_START_APP, 255])
        + u16(len(pkg))
        + pkg
    )
    # bitrate is u32 at offset 7; rebuild cleanly
    open_payload = (
        u16(args.width)
        + u16(args.height)
        + u16(args.dpi)
        + bytes([1])
        + u32(8_000_000)
        + bytes([60, OPEN_START_APP, 255])
        + u16(len(pkg))
        + pkg
    )
    c.send(TYPE_OPEN_SESSION, open_payload)

    session_id = None
    display_id = None
    got_config = False
    frames = 0
    deadline = time.time() + 90
    while time.time() < deadline and frames < args.frames:
        try:
            typ, flags, sid, payload = c.recv(timeout=30)
        except Exception as e:
            print("recv failed", e)
            break
        if typ == TYPE_ERROR:
            code = read_u16(payload, 0)
            msg_len = read_u16(payload, 2)
            msg = payload[4 : 4 + msg_len].decode(errors="replace")
            print(f"ERROR code={code} {msg}")
            return 6
        if typ == TYPE_SESSION_OPENED:
            session_id = sid
            display_id = read_u32(payload, 0)
            w = read_u16(payload, 4)
            h = read_u16(payload, 6)
            dpi = read_u16(payload, 8)
            print(f"SESSION_OPENED session={session_id} display={display_id} {w}x{h}/{dpi}")
        elif typ == TYPE_VIDEO_CONFIG:
            got_config = True
            codec = payload[0]
            w = read_u16(payload, 1)
            h = read_u16(payload, 3)
            print(f"VIDEO_CONFIG codec={codec} {w}x{h} config_len={read_u16(payload, 12)}")
        elif typ == TYPE_VIDEO_FRAME:
            frames += 1
            print(f"VIDEO_FRAME n={frames} session={sid} flags={flags} bytes={len(payload)}")
        elif typ == TYPE_DISPLAY_EVENT:
            reason = payload[0]
            msg_len = read_u16(payload, 8)
            msg = payload[10 : 10 + msg_len].decode(errors="replace")
            print(f"DISPLAY_EVENT reason={reason} {msg}")
        elif typ == TYPE_SESSION_CLOSED:
            print("SESSION_CLOSED", payload)
            break
        else:
            print(f"msg type=0x{typ:02x} session={sid} len={len(payload)}")

    print(f"summary session={session_id} display={display_id} config={got_config} frames={frames}")
    if session_id is not None:
        c.send(TYPE_CLOSE_SESSION, b"", session_id=session_id)
        try:
            typ, _, _, payload = c.recv(timeout=5)
            print("after close", hex(typ))
        except Exception as e:
            print("close recv", e)
    return 0 if session_id and got_config and frames > 0 else 7


if __name__ == "__main__":
    sys.exit(main())
