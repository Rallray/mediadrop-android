#!/usr/bin/env python3
"""Command-line interface for downloading MP4 or MP3 from supported media links."""

from __future__ import annotations

import argparse
import shutil
import sys
import uuid
from pathlib import Path

from downloader import DownloaderError, download_media


def _print_progress(data: dict) -> None:
    percent = data.get("percent", 0.0)
    stage = data.get("stage", "")
    speed = data.get("speed") or 0
    speed_str = f"{speed / (1024 * 1024):.2f} MB/s" if speed > 0 else ""
    line = f"\r[{percent:5.1f}%] {stage} {speed_str}".ljust(60)
    sys.stdout.write(line)
    sys.stdout.flush()


def main() -> int:
    parser = argparse.ArgumentParser(
        description="從 YouTube、Bilibili 等公開連結下載 MP4 影片或 MP3 音訊"
    )
    parser.add_argument("url", help="影片或音訊網頁連結")
    parser.add_argument(
        "-f",
        "--format",
        choices=["mp4", "mp3"],
        default="mp4",
        help="輸出格式：mp4 或 mp3（預設：mp4）",
    )
    parser.add_argument(
        "-q",
        "--quality",
        default="best",
        help="畫質或音質（MP4: best/2160/1080/720/480；MP3: 320/256/192/128）",
    )
    parser.add_argument(
        "-o",
        "--output",
        default="downloads",
        help="輸出資料夾路徑（預設：./downloads）",
    )
    args = parser.parse_args()

    out_dir = Path(args.output).resolve()
    out_dir.mkdir(parents=True, exist_ok=True)
    task_id = uuid.uuid4().hex[:10]

    try:
        result = download_media(
            raw_url=args.url,
            media_type=args.format,
            quality=args.quality,
            output_dir=out_dir,
            task_id=task_id,
            progress_cb=_print_progress,
        )
        src: Path = result["file_path"]
        dest = out_dir / result["download_name"]
        if dest.exists():
            dest = out_dir / f"{dest.stem}_{task_id[:4]}{dest.suffix}"
        shutil.move(str(src), str(dest))
        size_mb = result["file_size"] / (1024 * 1024)
        print(f"\n完成：{dest} ({size_mb:.2f} MB)")
        return 0
    except DownloaderError as exc:
        print(f"\n錯誤：{exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
