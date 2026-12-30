#!/usr/bin/env python3
"""
Capture 100% real, crisp screenshots directly from the live Agents View v2.0.0
web application using Chrome/Chromium DevTools Protocol (CDP) — zero npm/pip deps!

Usage:
  make screenshots
  # or:
  python3 scripts/capture-screenshots.py
"""

from __future__ import annotations

import base64
import hashlib
import json
import os
import pathlib
import shutil
import socket
import struct
import subprocess
import sys
import tempfile
import time
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
BIN = ROOT / "bin" / "agents-view"
DOCS = ROOT / "docs"
PORT = 17788
CDP_PORT = 19222
BASE_URL = f"http://127.0.0.1:{PORT}"
VIEWPORT_W = 1600
VIEWPORT_H = 1000


def find_browser() -> str | None:
    env_browser = os.environ.get("CHROME_BIN") or os.environ.get("BROWSER_BIN")
    if env_browser and shutil.which(env_browser):
        return env_browser
    candidates = [
        "google-chrome",
        "google-chrome-stable",
        "chromium",
        "chromium-browser",
        "brave-browser",
        "microsoft-edge",
        "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
        "/Applications/Chromium.app/Contents/MacOS/Chromium",
        "/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
    ]
    for cand in candidates:
        found = shutil.which(cand) if not cand.startswith("/") else (cand if os.path.exists(cand) else None)
        if found:
            return found
    return None


class SimpleCDPClient:
    """RFC-6455 localhost WebSocket client for Chrome DevTools Protocol (handles fragmented frames)."""

    def __init__(self, ws_url: str) -> None:
        assert ws_url.startswith("ws://"), f"Unexpected WS URL: {ws_url}"
        rest = ws_url[len("ws://") :]
        host_port, path = rest.split("/", 1)
        path = "/" + path
        host, port_s = host_port.split(":")
        self.sock = socket.create_connection((host, int(port_s)), timeout=60)
        key = base64.b64encode(os.urandom(16)).decode("ascii")
        req = (
            f"GET {path} HTTP/1.1\r\n"
            f"Host: {host_port}\r\n"
            f"Upgrade: websocket\r\n"
            f"Connection: Upgrade\r\n"
            f"Sec-WebSocket-Key: {key}\r\n"
            f"Sec-WebSocket-Version: 13\r\n\r\n"
        )
        self.sock.sendall(req.encode("ascii"))
        buf = b""
        while b"\r\n\r\n" not in buf:
            chunk = self.sock.recv(4096)
            if not chunk:
                raise RuntimeError("WebSocket handshake failed")
            buf += chunk
        header, self._buf = buf.split(b"\r\n\r\n", 1)
        if b"101 " not in header.splitlines()[0]:
            raise RuntimeError(f"WebSocket upgrade rejected: {header.splitlines()[0]!r}")
        expected_accept = base64.b64encode(
            hashlib.sha1((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").encode("ascii")).digest()
        ).decode("ascii")
        if expected_accept.encode("ascii") not in header:
            raise RuntimeError("WebSocket Sec-WebSocket-Accept mismatch")
        self._msg_id = 0

    def _recv_exact(self, n: int) -> bytes:
        while len(self._buf) < n:
            chunk = self.sock.recv(max(65536, n - len(self._buf)))
            if not chunk:
                raise RuntimeError("WebSocket connection closed")
            self._buf += chunk
        out = self._buf[:n]
        self._buf = self._buf[n:]
        return out

    def _send_frame(self, opcode: int, payload: bytes) -> None:
        mask = os.urandom(4)
        header = bytearray([0x80 | opcode])
        length = len(payload)
        if length < 126:
            header.append(0x80 | length)
        elif length < 65536:
            header.append(0x80 | 126)
            header.extend(struct.pack("!H", length))
        else:
            header.append(0x80 | 127)
            header.extend(struct.pack("!Q", length))
        header.extend(mask)
        masked = bytes(b ^ mask[i & 3] for i, b in enumerate(payload))
        self.sock.sendall(bytes(header) + masked)

    def _recv_frame(self) -> tuple[bool, int, bytes]:
        b1, b2 = self._recv_exact(2)
        fin = bool(b1 & 0x80)
        opcode = b1 & 0x0F
        masked = bool(b2 & 0x80)
        length = b2 & 0x7F
        if length == 126:
            length = struct.unpack("!H", self._recv_exact(2))[0]
        elif length == 127:
            length = struct.unpack("!Q", self._recv_exact(8))[0]
        mask = self._recv_exact(4) if masked else b""
        data = self._recv_exact(length)
        if masked:
            data = bytes(b ^ mask[i & 3] for i, b in enumerate(data))
        return fin, opcode, data

    def _recv_text(self) -> str:
        chunks: list[bytes] = []
        while True:
            fin, opcode, data = self._recv_frame()
            if opcode == 0x8:  # close
                raise RuntimeError("WebSocket closed by browser")
            if opcode == 0x9:  # ping -> pong
                self._send_frame(0xA, data)
                continue
            if opcode == 0xA:  # pong
                continue
            if opcode in (0x1, 0x0):
                chunks.append(data)
                if fin:
                    return b"".join(chunks).decode("utf-8")

    def call(self, method: str, params: dict | None = None) -> dict:
        self._msg_id += 1
        req_id = self._msg_id
        self._send_frame(0x1, json.dumps({"id": req_id, "method": method, "params": params or {}}).encode("utf-8"))
        while True:
            msg = json.loads(self._recv_text())
            if msg.get("id") == req_id:
                if "error" in msg:
                    raise RuntimeError(f"CDP {method} failed: {msg['error']}")
                return msg.get("result", {})

    def eval_js(self, expr: str):
        res = self.call(
            "Runtime.evaluate",
            {"expression": expr, "awaitPromise": True, "returnByValue": True},
        )
        if "exceptionDetails" in res:
            raise RuntimeError(f"JS error: {res['exceptionDetails']}")
        return res.get("result", {}).get("value")

    def screenshot(self, dest: pathlib.Path) -> None:
        res = self.call("Page.captureScreenshot", {"format": "png", "fromSurface": True})
        raw = base64.b64decode(res["data"])
        if len(raw) < 10_000:
            raise RuntimeError(f"Screenshot {dest.name} looks unexpectedly small ({len(raw)} bytes)")
        dest.write_bytes(raw)
        print(f"  ✓ Saved real screenshot: {dest.relative_to(ROOT)} ({len(raw) // 1024} KB)", flush=True)

    def close(self) -> None:
        try:
            self.sock.close()
        except Exception:
            pass


def wait_http_ok(url: str, timeout: float = 15.0) -> None:
    deadline = time.time() + timeout
    last_err = None
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(url, timeout=1.5) as resp:
                if resp.status == 200:
                    return
        except Exception as err:
            last_err = err
        time.sleep(0.2)
    raise RuntimeError(f"Timed out waiting for {url}: {last_err}")


def post_json(url: str, payload: dict) -> None:
    data = json.dumps(payload).encode("utf-8")
    req = urllib.request.Request(url, data=data, headers={"Content-Type": "application/json"}, method="POST")
    with urllib.request.urlopen(req, timeout=5) as resp:
        resp.read()


def wait_render(cdp: SimpleCDPClient, frames: int = 4, max_ms: int = 2500) -> None:
    """Wait up to `frames` animation frames, bounded by `max_ms` so headless Chrome can never hang."""
    cdp.eval_js(
        f"""new Promise(resolve => {{
            const timer = setTimeout(() => resolve('timeout'), {max_ms});
            let left = {frames};
            function step() {{
                if (--left <= 0) {{
                    clearTimeout(timer);
                    resolve('raf');
                }} else {{
                    requestAnimationFrame(step);
                }}
            }}
            requestAnimationFrame(step);
        }})"""
    )


def wait_dashboard_ready(cdp: SimpleCDPClient, timeout: float = 20.0) -> None:
    deadline = time.time() + timeout
    while time.time() < deadline:
        ready = cdp.eval_js(
            """(() => {
                if (document.readyState !== 'complete') return false;
                const c = document.getElementById('officeCanvas');
                const kpi = document.getElementById('kpiActive');
                const n = kpi ? parseInt(kpi.textContent || '0', 10) : 0;
                return Boolean(c && c.width > 0 && n > 0);
            })()"""
        )
        if ready:
            return
        time.sleep(0.35)
    raise RuntimeError("Timed out waiting for Agents View canvas and demo agents to load")


def main() -> int:
    browser = find_browser()
    if not browser:
        print(
            "Error: No Chromium/Chrome browser found.\n"
            "Install Google Chrome or Chromium, or set CHROME_BIN=/path/to/chrome and re-run.",
            file=sys.stderr,
        )
        return 1

    if not BIN.exists():
        print("Building ./bin/agents-view...", flush=True)
        subprocess.run(["make", "build"], cwd=ROOT, check=True)

    DOCS.mkdir(parents=True, exist_ok=True)
    profile_dir = tempfile.mkdtemp(prefix="av-chrome-")
    server_proc = None
    chrome_proc = None

    try:
        print(f"Starting Agents View v2.0.0 demo server on {BASE_URL} ...", flush=True)
        server_proc = subprocess.Popen(
            [
                str(BIN),
                "--port",
                str(PORT),
                "--no-open",
                "--headless",
                "--demo",
                "--demo-scale",
                "12",
                "--ledger-file",
                "none",
                "--rules-file",
                "none",
            ],
            cwd=ROOT,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        wait_http_ok(f"{BASE_URL}/api/health")

        chrome_args = [
            browser,
            "--headless=new",
            f"--remote-debugging-port={CDP_PORT}",
            f"--user-data-dir={profile_dir}",
            f"--window-size={VIEWPORT_W},{VIEWPORT_H}",
            "--hide-scrollbars",
            "--no-first-run",
            "--no-default-browser-check",
            "--disable-background-networking",
            "--disable-background-timer-throttling",
            "--disable-renderer-backgrounding",
            "--enable-webgl",
            "--ignore-gpu-blocklist",
        ]
        # Only fall back to software SwiftShader when explicitly requested or when no display/GPU is present.
        if os.environ.get("AV_SWIFTSHADER") == "1" or (
            sys.platform.startswith("linux") and not os.environ.get("DISPLAY") and not os.environ.get("WAYLAND_DISPLAY")
        ):
            chrome_args.extend(["--use-gl=angle", "--use-angle=swiftshader", "--enable-unsafe-swiftshader"])
        chrome_args.append("about:blank")

        print(f"Launching headless browser ({browser}) ...", flush=True)
        chrome_proc = subprocess.Popen(chrome_args, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        wait_http_ok(f"http://127.0.0.1:{CDP_PORT}/json/list")

        with urllib.request.urlopen(f"http://127.0.0.1:{CDP_PORT}/json/list", timeout=5) as resp:
            targets = json.loads(resp.read().decode("utf-8"))
        page = next((t for t in targets if t.get("type") == "page"), None)
        if not page:
            raise RuntimeError("No page target exposed by Chrome CDP")

        cdp = SimpleCDPClient(page["webSocketDebuggerUrl"])
        try:
            cdp.call("Page.enable")
            cdp.call("Runtime.enable")
            cdp.call(
                "Emulation.setDeviceMetricsOverride",
                {"width": VIEWPORT_W, "height": VIEWPORT_H, "deviceScaleFactor": 1, "mobile": False},
            )

            print("Navigating to live Agents View dashboard ...", flush=True)
            cdp.call("Page.navigate", {"url": BASE_URL})
            wait_dashboard_ready(cdp, timeout=25.0)
            time.sleep(1.2)
            wait_render(cdp, frames=5, max_ms=2500)

            # Dismiss onboarding toast & ensure Chalk Ivory daylight theme
            cdp.eval_js(
                """(() => {
                    const t = document.getElementById('cameraToast');
                    if (t) t.style.display = 'none';
                    const dayBtn = document.querySelector('#moodSwitcher button[data-mood="day"]');
                    if (dayBtn) dayBtn.click();
                    return true;
                })()"""
            )
            time.sleep(0.7)
            wait_render(cdp, frames=4, max_ms=2000)

            # 1. Chalk Ivory 6-Room 3D Studio + Detached Telemetry Inspector open on an active Lead
            cdp.eval_js(
                """(() => {
                    const drawerBtn = document.getElementById('drawerToggleBtn');
                    if (drawerBtn && drawerBtn.getAttribute('aria-pressed') !== 'true') drawerBtn.click();
                    const rosterTab = document.querySelector('button[data-tab="roster"]');
                    if (rosterTab) rosterTab.click();
                    return true;
                })()"""
            )
            time.sleep(0.5)
            cdp.eval_js(
                """(() => {
                    const firstLead = document.querySelector('#rosterList [data-agent-id], #rosterList button');
                    if (firstLead) firstLead.click();
                    const actTab = document.querySelector('button[data-tab="activity"]');
                    if (actTab) actTab.click();
                    return true;
                })()"""
            )
            time.sleep(0.9)
            wait_render(cdp, frames=4, max_ms=2000)
            cdp.screenshot(DOCS / "studio-daylight.png")

            # 2. Warm Obsidian 3D Studio (full-bleed 6-room cutaway)
            cdp.eval_js(
                """(() => {
                    const drawerBtn = document.getElementById('drawerToggleBtn');
                    if (drawerBtn && drawerBtn.getAttribute('aria-pressed') === 'true') drawerBtn.click();
                    const nightBtn = document.querySelector('#moodSwitcher button[data-mood="night"]');
                    if (nightBtn) nightBtn.click();
                    return true;
                })()"""
            )
            time.sleep(1.0)
            wait_render(cdp, frames=4, max_ms=2500)
            cdp.screenshot(DOCS / "studio-obsidian.png")

            # 3. 100-Agent Spatial Fleet Matrix (Warm Obsidian)
            post_json(f"{BASE_URL}/api/demo", {"enabled": True, "scale": 100})
            time.sleep(1.5)
            cdp.eval_js(
                """(() => {
                    const btn = document.getElementById('viewModeToggleBtn');
                    if (btn && btn.getAttribute('aria-pressed') !== 'true') btn.click();
                    return true;
                })()"""
            )
            time.sleep(1.0)
            wait_render(cdp, frames=3, max_ms=1500)
            cdp.screenshot(DOCS / "fleet-matrix-100.png")

            # 4. Files & Worktree Topology View (100-Agent Overlap Map)
            cdp.eval_js(
                """(() => {
                    const topoBtn = document.querySelector('button[data-fleet-view="topology"]');
                    if (topoBtn) topoBtn.click();
                    return true;
                })()"""
            )
            time.sleep(0.8)
            wait_render(cdp, frames=3, max_ms=1500)
            cdp.screenshot(DOCS / "files-topology.png")

            # 5. Swarm Playbooks Multi-Agent DAG Modal
            cdp.eval_js(
                """(() => {
                    const swarmsBtn = document.querySelector('button[data-fleet-view="swarms"]');
                    if (swarmsBtn) swarmsBtn.click();
                    const btn = document.getElementById('fleetPlaybooksBtn') || document.getElementById('playbooksBtn');
                    if (btn) btn.click();
                    return true;
                })()"""
            )
            time.sleep(0.8)
            wait_render(cdp, frames=3, max_ms=1500)
            cdp.screenshot(DOCS / "playbooks-dag.png")

            # 6. Ops, Spend Analytics & Event Automation Rules Modal
            cdp.eval_js(
                """(() => {
                    const closePb = document.getElementById('closePlaybooksModal');
                    if (closePb) closePb.click();
                    const opsBtn = document.getElementById('opsModalBtn');
                    if (opsBtn) opsBtn.click();
                    return true;
                })()"""
            )
            time.sleep(0.5)
            cdp.eval_js(
                """(() => {
                    const autoTab = document.getElementById('otabBtn-automation');
                    if (autoTab) autoTab.click();
                    return true;
                })()"""
            )
            time.sleep(0.8)
            wait_render(cdp, frames=3, max_ms=1500)
            cdp.screenshot(DOCS / "automation-analytics.png")

            print("\nAll 6 real screenshots captured in docs/!", flush=True)
            return 0
        finally:
            cdp.close()
    finally:
        if chrome_proc:
            chrome_proc.terminate()
            try:
                chrome_proc.wait(timeout=4)
            except Exception:
                chrome_proc.kill()
        if server_proc:
            server_proc.terminate()
            try:
                server_proc.wait(timeout=4)
            except Exception:
                server_proc.kill()
        shutil.rmtree(profile_dir, ignore_errors=True)


if __name__ == "__main__":
    raise SystemExit(main())
