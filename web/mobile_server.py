#!/usr/bin/env python3
"""Zero-dependency portable HTTP server for MediaDrop (iPhone a-Shell / Android Termux / Desktop).

Uses only Python's standard library + yt-dlp (no FastAPI/Pydantic/Uvicorn/C extensions),
making it 100% compatible with iOS a-Shell and lightweight on Android Termux.
"""

from __future__ import annotations

import argparse
import json
import mimetypes
import shutil
import threading
import time
import uuid
from concurrent.futures import ThreadPoolExecutor
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from typing import Any
from urllib.parse import quote, urlparse

from downloader import (
    DownloaderError,
    check_dependencies,
    detect_mobile_save_dir,
    download_media,
    extract_media_info,
    validate_url,
)

BASE_DIR = Path(__file__).resolve().parent
STATIC_DIR = BASE_DIR / "static"
DOWNLOADS_DIR = BASE_DIR / "downloads"
DOWNLOADS_DIR.mkdir(parents=True, exist_ok=True)

TASK_TTL_SECONDS = 2 * 60 * 60
MAX_JSON_BODY = 64 * 1024

_executor = ThreadPoolExecutor(max_workers=2, thread_name_prefix="mobile-dl")
_tasks_lock = threading.Lock()
_tasks: dict[str, dict[str, Any]] = {}
_auto_save_dir: Path | None = None


def _public_task(task: dict[str, Any]) -> dict[str, Any]:
    return {
        "id": task["id"],
        "url": task["url"],
        "format": task["format"],
        "quality": task["quality"],
        "title": task["title"],
        "platform": task["platform"],
        "thumbnail": task["thumbnail"],
        "status": task["status"],
        "stage": task["stage"],
        "percent": task["percent"],
        "downloaded_bytes": task["downloaded_bytes"],
        "total_bytes": task["total_bytes"],
        "speed": task["speed"],
        "eta": task["eta"],
        "file_size": task["file_size"],
        "download_name": task["download_name"],
        "saved_copy_path": task.get("saved_copy_path"),
        "error": task["error"],
        "created_at": task["created_at"],
        "completed_at": task["completed_at"],
    }


def _cleanup_expired_tasks() -> None:
    now = time.time()
    to_remove: list[str] = []
    paths_to_delete: list[Path] = []

    with _tasks_lock:
        for tid, task in _tasks.items():
            finished = task["status"] in {"completed", "failed"}
            ref_time = task["completed_at"] or task["created_at"]
            if finished and (now - ref_time) > TASK_TTL_SECONDS:
                to_remove.append(tid)
                if task.get("file_path"):
                    paths_to_delete.append(Path(task["file_path"]))

        for tid in to_remove:
            _tasks.pop(tid, None)

    for path in paths_to_delete:
        try:
            if path.exists():
                path.unlink()
        except OSError:
            pass


def _run_download_job(task_id: str, url: str, fmt: str, quality: str) -> None:
    def _on_progress(update: dict[str, Any]) -> None:
        with _tasks_lock:
            task = _tasks.get(task_id)
            if not task:
                return
            for key in ("status", "stage", "percent", "downloaded_bytes", "total_bytes", "speed", "eta"):
                if key in update:
                    task[key] = update[key]

    with _tasks_lock:
        task = _tasks.get(task_id)
        if not task:
            return
        task["status"] = "downloading"
        task["stage"] = "準備下載中..."

    try:
        result = download_media(
            raw_url=url,
            media_type=fmt,
            quality=quality,
            output_dir=DOWNLOADS_DIR,
            task_id=task_id,
            progress_cb=_on_progress,
            save_copy_dir=_auto_save_dir,
        )
        with _tasks_lock:
            task = _tasks.get(task_id)
            if task:
                task["status"] = "completed"
                task["stage"] = (
                    "已存至手機資料夾" if result.get("saved_copy_path") else "下載完成"
                )
                task["percent"] = 100.0
                task["speed"] = 0
                task["eta"] = 0
                task["file_path"] = str(result["file_path"])
                task["saved_copy_path"] = result.get("saved_copy_path")
                task["file_size"] = result["file_size"]
                task["download_name"] = result["download_name"]
                task["title"] = result["title"] or task["title"]
                task["platform"] = result["platform"] or task["platform"]
                task["completed_at"] = time.time()
    except DownloaderError as exc:
        with _tasks_lock:
            task = _tasks.get(task_id)
            if task:
                task["status"] = "failed"
                task["stage"] = "下載失敗"
                task["error"] = str(exc)
                task["completed_at"] = time.time()
    except Exception as exc:
        with _tasks_lock:
            task = _tasks.get(task_id)
            if task:
                task["status"] = "failed"
                task["stage"] = "下載失敗"
                task["error"] = f"發生未預期的錯誤：{exc}"
                task["completed_at"] = time.time()


class MediaDropHandler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, format: str, *args: Any) -> None:
        # Compact log output suitable for mobile terminals
        print(f"[MediaDrop] {self.command} {self.path} -> {args[1] if len(args) > 1 else ''}")

    def _send_json(self, status: int, payload: Any) -> None:
        raw = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(raw)))
        self.send_header("Cache-Control", "no-store")
        self.end_headers()
        self.wfile.write(raw)

    def _send_file(self, path: Path, content_type: str | None = None, extra_headers: dict[str, str] | None = None) -> None:
        if not path.exists() or not path.is_file():
            self._send_json(HTTPStatus.NOT_FOUND, {"detail": "找不到檔案。"})
            return

        ctype = content_type or mimetypes.guess_type(str(path))[0] or "application/octet-stream"
        size = path.stat().st_size
        self.send_response(HTTPStatus.OK)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(size))
        if extra_headers:
            for k, v in extra_headers.items():
                self.send_header(k, v)
        self.end_headers()
        with path.open("rb") as fh:
            shutil.copyfileobj(fh, self.wfile, length=64 * 1024)

    def _read_json_body(self) -> dict[str, Any]:
        length = int(self.headers.get("Content-Length", "0") or "0")
        if length <= 0 or length > MAX_JSON_BODY:
            raise ValueError("無效的請求內容。")
        raw = self.rfile.read(length)
        data = json.loads(raw.decode("utf-8"))
        if not isinstance(data, dict):
            raise ValueError("請求格式必須為 JSON 物件。")
        return data

    def do_GET(self) -> None:
        parsed = urlparse(self.path)
        path = parsed.path

        if path == "/" or path == "/index.html":
            self._send_file(STATIC_DIR / "index.html", "text/html; charset=utf-8")
            return

        if path == "/manifest.webmanifest":
            self._send_file(STATIC_DIR / "manifest.webmanifest", "application/manifest+json; charset=utf-8")
            return

        if path == "/sw.js":
            self._send_file(
                STATIC_DIR / "sw.js",
                "application/javascript; charset=utf-8",
                {"Service-Worker-Allowed": "/"},
            )
            return

        if path == "/icon.svg":
            self._send_file(STATIC_DIR / "icon.svg", "image/svg+xml")
            return

        if path.startswith("/static/"):
            rel = path[len("/static/"):]
            target = (STATIC_DIR / rel).resolve()
            if not str(target).startswith(str(STATIC_DIR.resolve())) or not target.is_file():
                self._send_json(HTTPStatus.NOT_FOUND, {"detail": "找不到靜態資源。"})
                return
            self._send_file(target)
            return

        if path == "/api/health":
            deps = check_dependencies()
            if _auto_save_dir:
                deps["auto_save_dir"] = str(_auto_save_dir)
            deps["server_mode"] = "portable"
            self._send_json(HTTPStatus.OK, {"status": "ok", **deps})
            return

        if path == "/api/downloads":
            with _tasks_lock:
                ordered = sorted(_tasks.values(), key=lambda t: t["created_at"], reverse=True)
                data = [_public_task(t) for t in ordered[:25]]
            self._send_json(HTTPStatus.OK, data)
            return

        if path.startswith("/api/downloads/"):
            rest = path[len("/api/downloads/"):]
            parts = [p for p in rest.split("/") if p]
            if len(parts) == 1:
                task_id = parts[0]
                with _tasks_lock:
                    task = _tasks.get(task_id)
                if not task:
                    self._send_json(HTTPStatus.NOT_FOUND, {"detail": "找不到此下載任務。"})
                    return
                self._send_json(HTTPStatus.OK, _public_task(task))
                return

            if len(parts) == 2 and parts[1] == "file":
                task_id = parts[0]
                with _tasks_lock:
                    task = _tasks.get(task_id)
                    if not task:
                        self._send_json(HTTPStatus.NOT_FOUND, {"detail": "找不到此下載任務。"})
                        return
                    if task["status"] != "completed" or not task.get("file_path"):
                        self._send_json(HTTPStatus.CONFLICT, {"detail": "檔案尚未準備完成。"})
                        return
                    file_path = Path(task["file_path"])
                    download_name = task["download_name"] or f"media.{task['format']}"
                    fmt = task["format"]

                media_type = "audio/mpeg" if fmt == "mp3" else "video/mp4"
                ascii_fallback = f"media_{task_id}.{fmt}"
                encoded_name = quote(download_name, safe="")
                headers = {
                    "Content-Disposition": (
                        f'attachment; filename="{ascii_fallback}"; filename*=UTF-8\'\'{encoded_name}'
                    )
                }
                self._send_file(file_path, media_type, headers)
                return

        self._send_json(HTTPStatus.NOT_FOUND, {"detail": "找不到此路徑。"})

    def do_POST(self) -> None:
        parsed = urlparse(self.path)
        path = parsed.path

        try:
            body = self._read_json_body()
        except Exception as exc:
            self._send_json(HTTPStatus.BAD_REQUEST, {"detail": str(exc)})
            return

        if path == "/api/inspect":
            try:
                info = extract_media_info(str(body.get("url", "")))
                self._send_json(HTTPStatus.OK, info)
            except DownloaderError as exc:
                self._send_json(HTTPStatus.BAD_REQUEST, {"detail": str(exc)})
            return

        if path == "/api/downloads":
            try:
                clean_url = validate_url(str(body.get("url", "")))
            except DownloaderError as exc:
                self._send_json(HTTPStatus.BAD_REQUEST, {"detail": str(exc)})
                return

            fmt = str(body.get("format", "mp4")).lower().strip()
            if fmt not in {"mp4", "mp3"}:
                self._send_json(HTTPStatus.BAD_REQUEST, {"detail": "不支援的格式，請選擇 MP4 或 MP3。"})
                return

            quality = str(body.get("quality", "best")).strip() or "best"
            _cleanup_expired_tasks()

            task_id = uuid.uuid4().hex[:12]
            now = time.time()
            task: dict[str, Any] = {
                "id": task_id,
                "url": clean_url,
                "format": fmt,
                "quality": quality,
                "title": body.get("title") or "正在取得影片標題...",
                "platform": body.get("platform") or "Web Media",
                "thumbnail": body.get("thumbnail"),
                "status": "queued",
                "stage": "排隊中...",
                "percent": 0.0,
                "downloaded_bytes": 0,
                "total_bytes": 0,
                "speed": 0,
                "eta": None,
                "file_path": None,
                "saved_copy_path": None,
                "file_size": 0,
                "download_name": None,
                "error": None,
                "created_at": now,
                "completed_at": None,
            }

            with _tasks_lock:
                _tasks[task_id] = task

            _executor.submit(_run_download_job, task_id, clean_url, fmt, quality)
            self._send_json(HTTPStatus.CREATED, _public_task(task))
            return

        self._send_json(HTTPStatus.NOT_FOUND, {"detail": "找不到此路徑。"})

    def do_DELETE(self) -> None:
        parsed = urlparse(self.path)
        path = parsed.path

        if path.startswith("/api/downloads/"):
            task_id = path[len("/api/downloads/"):].strip("/")
            file_path: Path | None = None
            with _tasks_lock:
                task = _tasks.pop(task_id, None)
                if not task:
                    self._send_json(HTTPStatus.NOT_FOUND, {"detail": "找不到此下載任務。"})
                    return
                if task.get("file_path"):
                    file_path = Path(task["file_path"])

            if file_path and file_path.exists():
                try:
                    file_path.unlink()
                except OSError:
                    pass

            self._send_json(HTTPStatus.OK, {"status": "deleted"})
            return

        self._send_json(HTTPStatus.NOT_FOUND, {"detail": "找不到此路徑。"})


def main() -> None:
    global _auto_save_dir
    parser = argparse.ArgumentParser(description="MediaDrop 輕量手機單機伺服器（免 FastAPI/Uvicorn）")
    parser.add_argument("--host", default="127.0.0.1", help="監聽位址（預設 127.0.0.1）")
    parser.add_argument("--port", type=int, default=8000, help="連接埠（預設 8000）")
    parser.add_argument("--save-dir", default="", help="下載完成後自動複製存檔的手機資料夾路徑")
    args = parser.parse_args()

    _auto_save_dir = Path(args.save_dir).expanduser() if args.save_dir else detect_mobile_save_dir()

    server = ThreadingHTTPServer((args.host, args.port), MediaDropHandler)
    print("=" * 48)
    print("  MediaDrop 手機單機伺服器已啟動")
    print(f"  請用手機瀏覽器開啟：http://127.0.0.1:{args.port}")
    if _auto_save_dir:
        print(f"  自動存檔資料夾：{_auto_save_dir}")
    print("  按 Ctrl+C 可停止伺服器")
    print("=" * 48)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        print("\n已停止 MediaDrop 伺服器。")
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
