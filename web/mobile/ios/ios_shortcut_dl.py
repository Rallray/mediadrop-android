#!/usr/bin/env python3
"""iOS Shortcuts + a-Shell standalone downloader script for MediaDrop.

Usage from iOS Shortcuts ("Execute Command" in a-Shell / a-Shell mini):
    python3 ~/Documents/media-downloader/mobile/ios/ios_shortcut_dl.py "<URL>" mp4 1080
    python3 ~/Documents/media-downloader/mobile/ios/ios_shortcut_dl.py "<URL>" mp3 320

Files are saved directly to ~/Documents/MediaDrop, which is immediately accessible
inside the iPhone "檔案 (Files)" app under: 我的 iPhone -> a-Shell -> MediaDrop.
"""

from __future__ import annotations

import shutil
import sys
import uuid
from pathlib import Path

# Allow importing downloader.py from repository root
REPO_ROOT = Path(__file__).resolve().parents[2]
if str(REPO_ROOT) not in sys.path:
    sys.path.insert(0, str(REPO_ROOT))

from downloader import DownloaderError, download_media  # noqa: E402


def main() -> int:
    if len(sys.argv) < 2:
        print("用法: python3 ios_shortcut_dl.py <影片連結> [mp4|mp3] [畫質/音質]")
        return 1

    raw_url = sys.argv[1]
    fmt = (sys.argv[2] if len(sys.argv) >= 3 else "mp4").lower().strip()
    quality = (sys.argv[3] if len(sys.argv) >= 4 else ("192" if fmt == "mp3" else "best")).strip()

    save_dir = Path.home() / "Documents" / "MediaDrop"
    staging_dir = save_dir / ".tmp"
    save_dir.mkdir(parents=True, exist_ok=True)
    staging_dir.mkdir(parents=True, exist_ok=True)

    task_id = uuid.uuid4().hex[:10]

    def _progress(data: dict) -> None:
        pct = data.get("percent", 0.0)
        stage = data.get("stage", "")
        sys.stderr.write(f"\r[{pct:5.1f}%] {stage}".ljust(44))
        sys.stderr.flush()

    try:
        result = download_media(
            raw_url=raw_url,
            media_type=fmt,
            quality=quality,
            output_dir=staging_dir,
            task_id=task_id,
            progress_cb=_progress,
        )
        src: Path = result["file_path"]
        dest = save_dir / result["download_name"]
        if dest.exists():
            dest = save_dir / f"{dest.stem}_{task_id[:4]}{dest.suffix}"
        shutil.move(str(src), str(dest))

        sys.stderr.write("\n")
        # Print the final saved path on stdout so iOS Shortcuts can optionally use it
        print(str(dest))
        return 0
    except DownloaderError as exc:
        sys.stderr.write(f"\n錯誤：{exc}\n")
        return 1
    finally:
        # Clean up temporary staging folder if empty
        try:
            if staging_dir.exists() and not any(staging_dir.iterdir()):
                staging_dir.rmdir()
        except OSError:
            pass


if __name__ == "__main__":
    raise SystemExit(main())
