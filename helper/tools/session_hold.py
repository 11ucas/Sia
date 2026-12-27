#!/usr/bin/env python3
"""Keep a session open, save frames, then watch for task_moved."""

from __future__ import annotations

import argparse
import hashlib
import socket
import ssl
import sys
import time

from session_client import (
    TYPE_DISPLAY_EVENT,
    TYPE_ERROR,
    TYPE_HELLO,
    TYPE_HELLO_ACK,
    TYPE_LIST_APPS,
    TYPE_APP_LIST,
    TYPE_OPEN_SESSION,
    TYPE_SESSION_OPENED,
    TYPE_VIDEO_CONFIG,
    TYPE_VIDEO_FRAME,
    OPEN_START_APP,
    Client,
    parse_app_list,
    read_u16,
    read_u32,
    u16,
    u32,
)


def main() -> int:
    p = argparse.ArgumentParser()
    p.add_argument("--port", type=int, required=True)
    p.add_argument("--token-file", required=True)
    p.add_argument("--cert-sha256", required=True)
    p.add_argument("--package", default="com.android.settings")
    p.add_argument("--frame-out", default="/tmp/sia-evidence/frame.h264")
    p.add_argument("--ready-file", default="")
    p.add_argument("--hold-seconds", type=float, default=90)
    p.add_argument("--width", type=int, default=1280)
    p.add_argument("--height", type=int, default=800)
    p.add_argument("--dpi", type=int, default=240)
    args = p.parse_args()

    token = open(args.token_file, "rb").read()
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_NONE
    ctx.minimum_version = ssl.TLSVersion.TLSv1_3
    raw = socket.create_connection(("127.0.0.1", args.port), timeout=8)
    sock = ctx.wrap_socket(raw, server_hostname="SiaHelper")
    digest = hashlib.sha256(sock.getpeercert(True)).hexdigest()
    if digest != args.cert_sha256.lower():
        print("pin mismatch", digest)
        return 3
    c = Client(sock)
    name = b"sia-helper-hold"
    c.send(TYPE_HELLO, u16(1) + u16(1) + token + u16(len(name)) + name + u32(0))
    typ, _, _, payload = c.recv(timeout=30)
    if typ != TYPE_HELLO_ACK:
        print("no ack", typ)
        return 4
    c.send(TYPE_LIST_APPS)
    typ, _, _, payload = c.recv(timeout=60)
    apps = parse_app_list(payload) if typ == TYPE_APP_LIST else []
    print("APP_LIST", len(apps), flush=True)
    for pkg_name, label, system in apps[:12]:
        print(f"  {pkg_name}\t{label}\tsystem={system}", flush=True)
    pkg = args.package.encode()
    open_payload = u16(args.width) + u16(args.height) + u16(args.dpi) + bytes([1]) + u32(8_000_000) + bytes([60, OPEN_START_APP, 255]) + u16(len(pkg)) + pkg
    c.send(TYPE_OPEN_SESSION, open_payload)

    saved = False
    session_id = None
    display_id = None
    moved = False
    frames = 0
    keyframes = 0
    config = b""
    stream = bytearray()
    deadline = time.time() + args.hold_seconds
    while time.time() < deadline:
        try:
            typ, flags, sid, payload = c.recv(timeout=120)
        except Exception as e:
            print("recv", e)
            break
        if typ == TYPE_SESSION_OPENED:
            session_id = sid
            display_id = read_u32(payload, 0)
            print(f"SESSION_OPENED session={session_id} display={display_id}", flush=True)
            deadline = time.time() + args.hold_seconds
        elif typ == TYPE_VIDEO_CONFIG:
            cfg_len = read_u16(payload, 12) if len(payload) >= 14 else -1
            config = payload[14 : 14 + cfg_len] if cfg_len > 0 else b""
            print(
                f"VIDEO_CONFIG codec={payload[0]} payload={len(payload)} config_len={cfg_len} hex={payload[:24].hex()}",
                flush=True,
            )
            if config:
                open(args.frame_out + ".config", "wb").write(config)
        elif typ == TYPE_VIDEO_FRAME:
            frames += 1
            print(f"VIDEO_FRAME n={frames} flags={flags} bytes={len(payload)}", flush=True)
            if frames == 1:
                deadline = time.time() + args.hold_seconds
            nal = payload[8:] if len(payload) > 8 else b""
            stream.extend(nal)
            if nal:
                open(args.frame_out + ".annexb", "wb").write((config or b"") + bytes(stream))
            if nal and (not saved or (flags & 1)):
                blob = (config or b"") + nal
                open(args.frame_out, "wb").write(blob)
                saved = True
                if flags & 1:
                    keyframes += 1
                    open(f"{args.frame_out}.kf{keyframes}", "wb").write(blob)
                print("saved", args.frame_out, "bytes", len(nal), "flags", flags, "frames", frames, "keyframes", keyframes, flush=True)
                if args.ready_file and frames >= 8:
                    open(args.ready_file, "w").write(f"frames={frames} keyframes={keyframes}\n")
        elif typ == TYPE_DISPLAY_EVENT:
            reason = payload[0]
            msg_len = read_u16(payload, 8)
            msg = payload[10 : 10 + msg_len].decode(errors="replace")
            print(f"DISPLAY_EVENT reason={reason} {msg}", flush=True)
            if reason == 4:
                moved = True
        elif typ == TYPE_ERROR:
            print("ERROR", payload)
        else:
            print("msg", hex(typ), len(payload))
    if stream:
        open(args.frame_out + ".annexb", "wb").write((config or b"") + bytes(stream))
    print(f"summary session={session_id} display={display_id} frames={frames} moved={moved} saved={saved}")
    return 0 if session_id and frames and saved else 7


if __name__ == "__main__":
    sys.exit(main())
