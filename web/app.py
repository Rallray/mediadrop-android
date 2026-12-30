"""FastAPI server for the MP3/MP4 multi-platform media downloader."""

from __future__ import annotations

import asyncio
import threading
import time
import uuid
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path
from typing import Any, Literal
from urllib.parse import quote

from fastapi import FastAPI, HTTPException
from fastapi.responses import FileResponse
from fastapi.staticfiles import StaticFiles
from pydantic import BaseModel, Field

from downloader import (
    DownloaderError,
    check_dependencies,
    download_media,
    extract_media_info,
    validate_url,
)

BASE_DIR = Path(__file__).resolve().parent
STATIC_DIR = BASE_DIR / "static"
DOWNLOADS_DIR = BASE_DIR / "downloads"
DOWNLOADS_DIR.mkdir(parents=True, exist_ok=True)

TASK_TTL_SECONDS = 2 * 60 * 60  # Clean up finished downloads after 2 hours

app = FastAPI(
    title="MediaDrop — 影片 / 音訊下載器",
    description="支援 YouTube、Bilibili 等公開影音連結的 MP4 / MP3 下載工具",
)

app.mount("/static", StaticFiles(directory=str(STATIC_DIR)), name="static")

_executor = ThreadPoolExecutor(max_workers=3, thread_name_prefix="media-dl")
_tasks_lock = threading.Lock()
_tasks: dict[str, dict[str, Any]] = {}


class InspectRequest(BaseModel):
    url: str = Field(..., min_length=1, max_length=2048)


class DownloadRequest(BaseModel):
    url: str = Field(..., min_length=1, max_length=2048)
    format: Literal["mp4", "mp3"] = "mp4"
    quality: str = "best"
    title: str | None = None
    platform: str | None = None
    thumbnail: str | None = None


def _public_task(task: dict[str, Any]) -> dict[str, Any]:
    """Strip internal filesystem paths before returning task JSON."""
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
        )
        with _tasks_lock:
            task = _tasks.get(task_id)
            if task:
                task["status"] = "completed"
                task["stage"] = "下載完成"
                task["percent"] = 100.0
                task["speed"] = 0
                task["eta"] = 0
                task["file_path"] = str(result["file_path"])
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


@app.get("/")
async def index() -> FileResponse:
    return FileResponse(STATIC_DIR / "index.html")


@app.get("/manifest.webmanifest")
async def manifest() -> FileResponse:
    return FileResponse(
        STATIC_DIR / "manifest.webmanifest",
        media_type="application/manifest+json",
    )


@app.get("/sw.js")
async def service_worker() -> FileResponse:
    return FileResponse(
        STATIC_DIR / "sw.js",
        media_type="application/javascript",
        headers={"Service-Worker-Allowed": "/"},
    )


@app.get("/icon.svg")
async def app_icon() -> FileResponse:
    return FileResponse(STATIC_DIR / "icon.svg", media_type="image/svg+xml")


@app.get("/api/health")
async def health() -> dict[str, Any]:
    return {"status": "ok", **check_dependencies()}


@app.post("/api/inspect")
async def inspect_url(payload: InspectRequest) -> dict[str, Any]:
    try:
        return await asyncio.to_thread(extract_media_info, payload.url)
    except DownloaderError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc


@app.post("/api/downloads", status_code=201)
async def create_download(payload: DownloadRequest) -> dict[str, Any]:
    try:
        clean_url = validate_url(payload.url)
    except DownloaderError as exc:
        raise HTTPException(status_code=400, detail=str(exc)) from exc

    _cleanup_expired_tasks()

    task_id = uuid.uuid4().hex[:12]
    now = time.time()
    task: dict[str, Any] = {
        "id": task_id,
        "url": clean_url,
        "format": payload.format,
        "quality": payload.quality,
        "title": payload.title or "正在取得影片標題...",
        "platform": payload.platform or "Web Media",
        "thumbnail": payload.thumbnail,
        "status": "queued",
        "stage": "排隊中...",
        "percent": 0.0,
        "downloaded_bytes": 0,
        "total_bytes": 0,
        "speed": 0,
        "eta": None,
        "file_path": None,
        "file_size": 0,
        "download_name": None,
        "error": None,
        "created_at": now,
        "completed_at": None,
    }

    with _tasks_lock:
        _tasks[task_id] = task

    _executor.submit(_run_download_job, task_id, clean_url, payload.format, payload.quality)
    return _public_task(task)


@app.get("/api/downloads")
async def list_downloads() -> list[dict[str, Any]]:
    with _tasks_lock:
        ordered = sorted(_tasks.values(), key=lambda t: t["created_at"], reverse=True)
        return [_public_task(t) for t in ordered[:25]]


@app.get("/api/downloads/{task_id}")
async def get_download(task_id: str) -> dict[str, Any]:
    with _tasks_lock:
        task = _tasks.get(task_id)
        if not task:
            raise HTTPException(status_code=404, detail="找不到此下載任務。")
        return _public_task(task)


@app.get("/api/downloads/{task_id}/file")
async def download_file(task_id: str) -> FileResponse:
    with _tasks_lock:
        task = _tasks.get(task_id)
        if not task:
            raise HTTPException(status_code=404, detail="找不到此下載任務。")
        if task["status"] != "completed" or not task.get("file_path"):
            raise HTTPException(status_code=409, detail="檔案尚未準備完成。")
        file_path = Path(task["file_path"])
        download_name = task["download_name"] or f"media.{task['format']}"
        fmt = task["format"]

    if not file_path.exists():
        raise HTTPException(status_code=404, detail="檔案已過期或被移除。")

    media_type = "audio/mpeg" if fmt == "mp3" else "video/mp4"
    ascii_fallback = f"media_{task_id}.{fmt}"
    encoded_name = quote(download_name, safe="")
    headers = {
        "Content-Disposition": (
            f'attachment; filename="{ascii_fallback}"; filename*=UTF-8\'\'{encoded_name}'
        )
    }
    return FileResponse(path=file_path, media_type=media_type, headers=headers)


@app.delete("/api/downloads/{task_id}")
async def delete_download(task_id: str) -> dict[str, str]:
    file_path: Path | None = None
    with _tasks_lock:
        task = _tasks.pop(task_id, None)
        if not task:
            raise HTTPException(status_code=404, detail="找不到此下載任務。")
        if task.get("file_path"):
            file_path = Path(task["file_path"])

    if file_path and file_path.exists():
        try:
            file_path.unlink()
        except OSError:
            pass

    return {"status": "deleted"}


if __name__ == "__main__":
    import uvicorn

    uvicorn.run("app:app", host="127.0.0.1", port=8000, reload=False)
