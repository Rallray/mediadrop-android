"""Core media inspection and download logic built on yt-dlp and ffmpeg.

Designed with zero third-party dependencies beyond yt-dlp so it runs cleanly on:
- Desktop (macOS / Windows / Linux)
- Android standalone (Termux)
- iPhone / iPad standalone (a-Shell / a-Shell mini)
"""

from __future__ import annotations

import ipaddress
import os
import re
import shutil
import socket
import subprocess
from pathlib import Path
from typing import Any, Callable
from urllib.parse import urlparse

import yt_dlp


AUDIO_QUALITIES = [
    {"value": "320", "label": "320 kbps", "badge": "極高音質"},
    {"value": "256", "label": "256 kbps", "badge": "高音質"},
    {"value": "192", "label": "192 kbps", "badge": "標準推薦"},
    {"value": "128", "label": "128 kbps", "badge": "輕量省空間"},
]

PLATFORM_LABELS = {
    "youtube": "YouTube",
    "bilibili": "Bilibili",
    "bilibilibangumi": "Bilibili",
    "vimeo": "Vimeo",
    "twitch": "Twitch",
    "soundcloud": "SoundCloud",
    "tiktok": "TikTok",
    "twitter": "X / Twitter",
    "instagram": "Instagram",
    "facebook": "Facebook",
    "dailymotion": "Dailymotion",
    "niconico": "Niconico",
}

STANDARD_HEIGHTS = [2160, 1440, 1080, 720, 480, 360]


class DownloaderError(Exception):
    """User-facing error raised during URL validation, inspection, or download."""


def detect_ffmpeg() -> tuple[bool, str | None]:
    """Check whether ffmpeg is callable via PATH or shell (including iOS a-Shell)."""
    ffmpeg_path = shutil.which("ffmpeg")
    if ffmpeg_path:
        return True, ffmpeg_path

    # In some mobile environments (such as iOS a-Shell), ffmpeg may be callable
    # even when shutil.which returns None.
    try:
        proc = subprocess.run(
            ["ffmpeg", "-version"],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            timeout=5,
            check=False,
        )
        if proc.returncode == 0:
            return True, "ffmpeg"
    except OSError:
        pass

    return False, None


def detect_mobile_save_dir() -> Path | None:
    """Detect standard user-accessible download folder on Android Termux or iOS a-Shell."""
    env_dir = os.environ.get("MEDIADROP_SAVE_DIR")
    if env_dir:
        return Path(env_dir).expanduser()

    # Android Termux shared storage
    termux_storage = Path("/sdcard/Download")
    if os.environ.get("TERMUX_VERSION") or termux_storage.exists():
        if os.access(termux_storage, os.W_OK):
            return termux_storage / "MediaDrop"

    # iOS a-Shell Documents directory (visible in iPhone Files app)
    if os.environ.get("APP_NAME") == "a-Shell" or "a-Shell" in str(Path.home()):
        docs = Path.home() / "Documents"
        if docs.exists() and os.access(docs, os.W_OK):
            return docs / "MediaDrop"

    return None


def check_dependencies() -> dict[str, Any]:
    """Return runtime status for yt-dlp, ffmpeg, and detected mobile storage."""
    ffmpeg_ok, ffmpeg_path = detect_ffmpeg()
    save_dir = detect_mobile_save_dir()
    return {
        "yt_dlp_version": getattr(yt_dlp.version, "__version__", "unknown"),
        "ffmpeg_available": ffmpeg_ok,
        "ffmpeg_path": ffmpeg_path,
        "auto_save_dir": str(save_dir) if save_dir else None,
    }


def _is_private_or_local_host(hostname: str) -> bool:
    """Reject loopback, link-local, or private network hosts to prevent SSRF."""
    lowered = hostname.lower().strip(".")
    if lowered in {"localhost", "localhost.localdomain"} or lowered.endswith(".local"):
        return True

    try:
        ip = ipaddress.ip_address(lowered)
        return (
            ip.is_private
            or ip.is_loopback
            or ip.is_link_local
            or ip.is_multicast
            or ip.is_reserved
            or ip.is_unspecified
        )
    except ValueError:
        pass

    try:
        infos = socket.getaddrinfo(lowered, None, proto=socket.IPPROTO_TCP)
        for info in infos:
            addr = info[4][0]
            ip = ipaddress.ip_address(addr)
            if (
                ip.is_private
                or ip.is_loopback
                or ip.is_link_local
                or ip.is_multicast
                or ip.is_reserved
                or ip.is_unspecified
            ):
                return True
    except OSError:
        return False

    return False


def validate_url(raw_url: str) -> str:
    """Validate and normalize an incoming media URL."""
    url = (raw_url or "").strip()
    if not url:
        raise DownloaderError("請先貼上影片或音訊連結。")

    # Extract URL automatically if user shared text like "影片標題 https://youtu.be/..."
    if not url.startswith(("http://", "https://")):
        match = re.search(r"https?://\S+", url)
        if match:
            url = match.group(0).rstrip(".,);!?。，！？】」》）")

    parsed = urlparse(url)
    if parsed.scheme not in {"http", "https"} or not parsed.netloc:
        raise DownloaderError("連結格式無效，請輸入以 http:// 或 https:// 開頭的完整網址。")

    hostname = parsed.hostname or ""
    if not hostname or _is_private_or_local_host(hostname):
        raise DownloaderError("不支援本機或內網位址，請輸入公開的影片網址。")

    return url


def sanitize_filename(name: str, ext: str) -> str:
    """Produce a safe cross-platform download filename preserving Unicode titles."""
    cleaned = re.sub(r'[\\/:*?"<>|\r\n\t]+', " ", name or "media").strip()
    cleaned = re.sub(r"\s+", " ", cleaned).strip(". ")
    if not cleaned:
        cleaned = "media"
    if len(cleaned) > 120:
        cleaned = cleaned[:120].rstrip(". ")
    return f"{cleaned}.{ext}"


def format_duration(seconds: int | float | None) -> str:
    """Format duration in seconds to MM:SS or HH:MM:SS."""
    if seconds is None:
        return "--:--"
    total = max(0, int(seconds))
    hours, rem = divmod(total, 3600)
    minutes, secs = divmod(rem, 60)
    if hours > 0:
        return f"{hours}:{minutes:02d}:{secs:02d}"
    return f"{minutes}:{secs:02d}"


def _format_platform(extractor_key: str | None) -> str:
    if not extractor_key:
        return "Web Media"
    key = extractor_key.lower()
    for prefix, label in PLATFORM_LABELS.items():
        if key.startswith(prefix):
            return label
    return extractor_key


def _translate_yt_dlp_error(err: Exception) -> str:
    msg = str(err)
    lower = msg.lower()
    if "drm" in lower:
        return "此影片受 DRM 加密保護，基於版權與技術限制無法下載。"
    if "private video" in lower or "sign in" in lower or "login" in lower:
        return "此影片為私人內容或需要登入帳號才能存取，無法直接下載。"
    if "video unavailable" in lower or "not available" in lower:
        return "影片目前無法存取，可能已被刪除或有地區播放限制。"
    if "unsupported url" in lower:
        return "目前無法識別此網址，請確認連結是否為支援的公開影片頁面。"
    if "timed out" in lower or "urlopen error" in lower or "connection" in lower:
        return "連線至來源網站逾時或失敗，請檢查網路狀態後再試一次。"
    clean = re.sub(r"\x1b\[[0-9;]*m", "", msg).strip()
    return f"處理連結時發生錯誤：{clean[:240]}"


def _extract_resolutions(formats: list[dict[str, Any]]) -> tuple[list[dict[str, str]], bool]:
    """Build selectable MP4 resolution options from yt-dlp format list."""
    heights: set[int] = set()
    has_video = False

    for fmt in formats:
        vcodec = fmt.get("vcodec")
        height = fmt.get("height")
        if vcodec and vcodec != "none":
            has_video = True
            if isinstance(height, int) and height >= 144:
                heights.add(height)

    if not has_video:
        return [], True

    options: list[dict[str, str]] = [
        {"value": "best", "label": "最佳畫質 (自動)", "badge": "最高"}
    ]

    selected_heights: list[int] = []
    for h in sorted(heights, reverse=True):
        if h in STANDARD_HEIGHTS or (h >= 360 and h not in selected_heights):
            if h not in selected_heights:
                selected_heights.append(h)

    for h in selected_heights[:6]:
        badge = ""
        if h >= 2160:
            badge = "4K"
        elif h >= 1440:
            badge = "2K"
        elif h >= 1080:
            badge = "Full HD"
        elif h >= 720:
            badge = "HD"
        options.append({"value": str(h), "label": f"{h}p", "badge": badge})

    return options, False


def extract_media_info(raw_url: str) -> dict[str, Any]:
    """Fetch metadata and selectable qualities for a public media URL."""
    url = validate_url(raw_url)

    ydl_opts: dict[str, Any] = {
        "quiet": True,
        "no_warnings": True,
        "noplaylist": True,
        "skip_download": True,
        "socket_timeout": 20,
    }

    try:
        with yt_dlp.YoutubeDL(ydl_opts) as ydl:
            info = ydl.extract_info(url, download=False)
    except Exception as exc:
        raise DownloaderError(_translate_yt_dlp_error(exc)) from exc

    if not info:
        raise DownloaderError("無法取得影片資訊，請確認連結是否有效。")

    if info.get("_type") == "playlist" and info.get("entries"):
        first = next((e for e in info["entries"] if e), None)
        if first:
            info = first

    formats = info.get("formats") or []
    resolutions, is_audio_only = _extract_resolutions(formats)

    duration = info.get("duration")
    thumbnail = info.get("thumbnail")
    if not thumbnail and info.get("thumbnails"):
        thumbnail = info["thumbnails"][-1].get("url")

    return {
        "url": url,
        "webpage_url": info.get("webpage_url") or url,
        "title": info.get("title") or "未命名影片",
        "uploader": info.get("uploader") or info.get("channel") or "未知來源",
        "duration": duration,
        "duration_string": format_duration(duration),
        "thumbnail": thumbnail,
        "platform": _format_platform(info.get("extractor_key") or info.get("extractor")),
        "is_audio_only": is_audio_only,
        "resolutions": resolutions,
        "audio_qualities": AUDIO_QUALITIES,
    }


def _save_mobile_copy(src: Path, download_name: str, save_dir: Path) -> Path | None:
    """Copy finished media to phone-accessible storage and trigger Android media scan."""
    try:
        save_dir.mkdir(parents=True, exist_ok=True)
        dest = save_dir / download_name
        if dest.exists():
            stem = dest.stem
            suffix = dest.suffix
            counter = 1
            while dest.exists():
                dest = save_dir / f"{stem} ({counter}){suffix}"
                counter += 1
        shutil.copy2(src, dest)

        # Notify Android gallery / music library if running inside Termux
        if shutil.which("termux-media-scan"):
            subprocess.run(
                ["termux-media-scan", str(dest)],
                stdout=subprocess.DEVNULL,
                stderr=subprocess.DEVNULL,
                timeout=10,
                check=False,
            )
        return dest
    except OSError:
        return None


def download_media(
    raw_url: str,
    media_type: str,
    quality: str,
    output_dir: Path,
    task_id: str,
    progress_cb: Callable[[dict[str, Any]], None] | None = None,
    save_copy_dir: Path | None = None,
) -> dict[str, Any]:
    """Download and convert/remux a media URL to MP4 or MP3."""
    url = validate_url(raw_url)
    media_type = media_type.lower().strip()
    if media_type not in {"mp4", "mp3"}:
        raise DownloaderError("不支援的格式，請選擇 MP4 或 MP3。")

    ffmpeg_ok, _ = detect_ffmpeg()
    if media_type == "mp3" and not ffmpeg_ok:
        raise DownloaderError("系統尚未偵測到 ffmpeg，無法轉換為 MP3（請確認已安裝 ffmpeg）。")

    output_dir.mkdir(parents=True, exist_ok=True)
    outtmpl = str(output_dir / f"{task_id}.%(ext)s")

    def _emit(payload: dict[str, Any]) -> None:
        if progress_cb:
            progress_cb(payload)

    def _progress_hook(d: dict[str, Any]) -> None:
        status = d.get("status")
        if status == "downloading":
            total = d.get("total_bytes") or d.get("total_bytes_estimate") or 0
            downloaded = d.get("downloaded_bytes") or 0
            percent = (downloaded / total * 100.0) if total > 0 else 0.0
            _emit(
                {
                    "status": "downloading",
                    "stage": "下載串流中",
                    "percent": round(min(percent, 99.5), 1),
                    "downloaded_bytes": downloaded,
                    "total_bytes": total,
                    "speed": d.get("speed") or 0,
                    "eta": d.get("eta"),
                }
            )
        elif status == "finished":
            _emit(
                {
                    "status": "processing",
                    "stage": "正在轉檔為 MP3..." if media_type == "mp3" else "正在合併影音為 MP4...",
                    "percent": 99.5,
                }
            )

    def _postprocessor_hook(d: dict[str, Any]) -> None:
        if d.get("status") in {"started", "processing"}:
            _emit(
                {
                    "status": "processing",
                    "stage": "正在轉檔為 MP3..." if media_type == "mp3" else "正在封裝為 MP4...",
                    "percent": 99.5,
                }
            )

    ydl_opts: dict[str, Any] = {
        "outtmpl": outtmpl,
        "quiet": True,
        "no_warnings": True,
        "noplaylist": True,
        "socket_timeout": 30,
        "retries": 3,
        "fragment_retries": 3,
        "progress_hooks": [_progress_hook],
        "postprocessor_hooks": [_postprocessor_hook],
    }

    if media_type == "mp3":
        bitrate = quality if quality in {"128", "192", "256", "320"} else "192"
        ydl_opts["format"] = "bestaudio/best"
        ydl_opts["postprocessors"] = [
            {
                "key": "FFmpegExtractAudio",
                "preferredcodec": "mp3",
                "preferredquality": bitrate,
            },
            {
                "key": "FFmpegMetadata",
                "add_metadata": True,
            },
        ]
    else:
        if ffmpeg_ok:
            if quality.isdigit():
                h = int(quality)
                ydl_opts["format"] = (
                    f"bestvideo[height<={h}][ext=mp4]+bestaudio[ext=m4a]/"
                    f"bestvideo[height<={h}]+bestaudio/"
                    f"best[height<={h}]/best"
                )
            else:
                ydl_opts["format"] = "bestvideo[ext=mp4]+bestaudio[ext=m4a]/bestvideo+bestaudio/best"
            ydl_opts["format_sort"] = ["res", "ext:mp4:m4a", "vcodec:h264"]
            ydl_opts["merge_output_format"] = "mp4"
            ydl_opts["postprocessors"] = [
                {
                    "key": "FFmpegVideoRemuxer",
                    "preferedformat": "mp4",
                }
            ]
        else:
            # Fallback for restricted environments without ffmpeg: progressive single-file MP4
            if quality.isdigit():
                h = int(quality)
                ydl_opts["format"] = f"best[height<={h}][ext=mp4]/best[ext=mp4]/best"
            else:
                ydl_opts["format"] = "best[ext=mp4]/best"

    try:
        with yt_dlp.YoutubeDL(ydl_opts) as ydl:
            info = ydl.extract_info(url, download=True)
    except Exception as exc:
        raise DownloaderError(_translate_yt_dlp_error(exc)) from exc

    preferred = output_dir / f"{task_id}.{media_type}"
    final_path: Path | None = None
    if preferred.exists():
        final_path = preferred
    else:
        candidates = sorted(
            (p for p in output_dir.glob(f"{task_id}.*") if p.is_file() and not p.name.endswith(".part")),
            key=lambda p: p.stat().st_mtime,
            reverse=True,
        )
        if candidates:
            final_path = candidates[0]

    if not final_path or not final_path.exists():
        raise DownloaderError("下載完成但找不到輸出檔案，請再試一次。")

    actual_ext = final_path.suffix.lstrip(".") or media_type
    title = (info or {}).get("title") or "media"
    download_name = sanitize_filename(title, actual_ext)

    saved_copy: Path | None = None
    if save_copy_dir is not None:
        saved_copy = _save_mobile_copy(final_path, download_name, save_copy_dir)

    return {
        "file_path": final_path,
        "saved_copy_path": str(saved_copy) if saved_copy else None,
        "download_name": download_name,
        "title": title,
        "file_size": final_path.stat().st_size,
        "ext": actual_ext,
        "platform": _format_platform((info or {}).get("extractor_key") or (info or {}).get("extractor")),
    }
