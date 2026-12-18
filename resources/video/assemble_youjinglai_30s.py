#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""用四段 AI 分镜素材 + 品牌提示词汇编 30 秒主片。

素材：
  shot-01-inkdrop.mp4  墨滴落纸
  shot-02-born.mp4     墨聚成鲸
  shot-03-swim.mp4     鲸鱼游动
  brand-promo.mp4      深墨蓝品牌定格

输出：
  youjinglai-30s-main-16x9-2k.mp4     2560x1440 / 24fps
  youjinglai-30s-main-16x9-1080p.mp4  1920x1080 / 24fps
"""

from __future__ import annotations

import argparse
import math
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter, ImageFont

VIDEO_DIR = Path(__file__).resolve().parent
ROOT = VIDEO_DIR.parents[1]
OUT_DIR = VIDEO_DIR / "output"
FFMPEG = os.environ.get("FFMPEG", r"C:\ProgramData\ScreenToGif\ffmpeg.exe")

SRC_1 = VIDEO_DIR / "shot-01-inkdrop.mp4"
SRC_2 = VIDEO_DIR / "shot-02-born.mp4"
SRC_3 = VIDEO_DIR / "shot-03-swim.mp4"
SRC_BRAND = VIDEO_DIR / "brand-promo.mp4"
OUT_2K = OUT_DIR / "youjinglai-30s-main-16x9-2k.mp4"
OUT_1080 = OUT_DIR / "youjinglai-30s-main-16x9-1080p.mp4"
POSTER = OUT_DIR / "youjinglai-30s-poster.jpg"

W, H = 2560, 1440
FPS = 24
DURATION = 30.0

PAPER = (0xF0, 0xE7, 0xD5)
PAPER_LIGHT = (0xEF, 0xE7, 0xD5)
INK = (0x14, 0x38, 0x49)
INK_DEEP = (0x0D, 0x27, 0x3B)
FONT_TITLE = Path(r"C:\Windows\Fonts\STSONG.TTF")

# 各段长度与叠化时长（秒），最终总长正好 30 秒
LEN_1 = 5.17
LEN_2 = 5.17
LEN_3 = 5.17
LEN_4 = 5.00
LEN_5 = 5.19
LEN_6 = 5.95
XF_12, XF_23, XF_34, XF_45, XF_56 = 0.25, 0.25, 0.25, 0.55, 0.35
OFF_2 = LEN_1 - XF_12
OFF_3 = OFF_2 + LEN_2 - XF_23
OFF_4 = OFF_3 + LEN_3 - XF_34
OFF_5 = OFF_4 + LEN_4 - XF_45
OFF_6 = OFF_5 + LEN_5 - XF_56


def run(cmd: list[str]) -> None:
    print(" ".join(str(x) for x in cmd))
    subprocess.run(cmd, check=True)


def ease_in_out(x: float) -> float:
    x = max(0.0, min(1.0, x))
    return x * x * (3 - 2 * x)


def smoothstep(a: float, b: float, x: float) -> float:
    if b == a:
        return 1.0 if x >= b else 0.0
    t = max(0.0, min(1.0, (x - a) / (b - a)))
    return t * t * (3 - 2 * t)


def build_still(still_path: Path) -> None:
    run([
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        "-ss", "5.0", "-i", str(SRC_BRAND), "-frames:v", "1",
        "-vf", "scale=2560:1440:force_original_aspect_ratio=increase,crop=2560:1440",
        str(still_path),
    ])


def build_symbol_overlay(out_path: Path) -> None:
    """生成 5 秒透明符号层，供第 4 段叠加。"""
    w, h, fps = 1280, 720, FPS
    dur = LEN_4
    n = round(dur * fps)
    specs = [
        ("brace", 0.35, 2.10, 0.52, 0.275, 0.20),
        ("ripple", 1.15, 3.10, 0.29, 0.675, 0.17),
        ("pad", 1.95, 3.90, 0.75, 0.645, 0.17),
    ]

    cmd = [
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        "-f", "rawvideo", "-pix_fmt", "rgba", "-s", f"{w}x{h}", "-r", str(fps),
        "-i", "-", "-an", "-c:v", "qtrle", "-pix_fmt", "argb", str(out_path),
    ]
    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE)
    assert proc.stdin is not None
    for i in range(n):
        t = i / fps
        im = Image.new("RGBA", (w, h), (0, 0, 0, 0))
        d = ImageDraw.Draw(im)
        for kind, start, end, nx, ny, size in specs:
            if t <= start or t >= end:
                continue
            mid = (start + end) / 2
            f = (t - start) / (mid - start) if t < mid else (end - t) / (end - mid)
            f = max(0.0, min(1.0, f))
            a = int(148 * f)
            cx, cy, s = nx * w, ny * h, size * min(w, h)
            if kind == "brace":
                brace_font = ImageFont.truetype(str(FONT_TITLE), max(20, int(s * 1.05)))
                for ch, sign in (("{", -1), ("}", 1)):
                    bb = d.textbbox((0, 0), ch, font=brace_font)
                    tw, th = bb[2] - bb[0], bb[3] - bb[1]
                    px = cx + sign * s * 0.72 - tw / 2 - bb[0]
                    py = cy - th / 2 - bb[1]
                    d.text((px, py), ch, font=brace_font, fill=(*INK, a))
            elif kind == "ripple":
                for k in range(3):
                    rr = s * (0.38 + 0.28 * k)
                    d.ellipse(
                        [cx - rr, cy - rr * 0.50, cx + rr, cy + rr * 0.50],
                        outline=(*INK, max(0, a - k * 26)),
                        width=max(2, int(s * 0.035)),
                    )
            elif kind == "pad":
                box = [cx - s * 0.75, cy - s * 0.42, cx + s * 0.75, cy + s * 0.42]
                d.arc(box, 195, 345, fill=(*INK, a), width=max(2, int(s * 0.06)))
                d.ellipse([cx - s * 0.42, cy - s * 0.18, cx - s * 0.27, cy - s * 0.03], fill=(*INK, a))
                d.ellipse([cx + s * 0.28, cy - s * 0.18, cx + s * 0.43, cy - s * 0.03], fill=(*INK, a))
        im = im.filter(ImageFilter.GaussianBlur(0.7))
        proc.stdin.write(im.tobytes())
    proc.stdin.close()
    rc = proc.wait()
    if rc != 0:
        raise RuntimeError("symbol overlay encoding failed")


def build_base_segments(tmp: Path) -> dict[str, Path]:
    segs: dict[str, Path] = {}
    common = "fps=24,scale=2560:1440:flags=lanczos,setsar=1"

    # 镜 1-3：AI 分镜原片
    for key, src, length in [
        ("1", SRC_1, LEN_1),
        ("2", SRC_2, LEN_2),
        ("3", SRC_3, LEN_3),
    ]:
        out = tmp / f"seg{key}.mp4"
        run([
            FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
            "-i", str(src), "-t", f"{length:.3f}",
            "-vf", common, "-an", "-c:v", "libx264", "-preset", "fast", "-crf", "12",
            "-pix_fmt", "yuv420p", str(out),
        ])
        segs[key] = out

    # 镜 4：复用游动镜头尾部，慢放并轻微推近，给符号留出呼吸
    seg4_base = tmp / "seg4_base.mp4"
    run([
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        "-ss", "1.17", "-t", "4.0", "-i", str(SRC_3),
        "-vf", "setpts=1.25*PTS,scale=2765:1555:flags=lanczos,crop=2560:1440,fps=24,setsar=1",
        "-t", f"{LEN_4:.3f}", "-an", "-c:v", "libx264", "-preset", "fast", "-crf", "12",
        "-pix_fmt", "yuv420p", str(seg4_base),
    ])
    symbols = tmp / "symbols.mov"
    build_symbol_overlay(symbols)
    seg4 = tmp / "seg4.mp4"
    run([
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        "-i", str(seg4_base), "-i", str(symbols),
        "-filter_complex", "[1:v]scale=2560:1440:flags=lanczos,format=rgba[o];[0:v][o]overlay=format=auto",
        "-t", f"{LEN_4:.3f}", "-an", "-c:v", "libx264", "-preset", "fast", "-crf", "12",
        "-pix_fmt", "yuv420p", str(seg4),
    ])
    segs["4"] = seg4

    # 镜 5：品牌定格动态素材
    seg5 = tmp / "seg5.mp4"
    run([
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        "-i", str(SRC_BRAND), "-t", f"{LEN_5:.3f}",
        "-vf", "scale=2560:1440:force_original_aspect_ratio=increase,crop=2560:1440,fps=24,setsar=1",
        "-an", "-c:v", "libx264", "-preset", "fast", "-crf", "12",
        "-pix_fmt", "yuv420p", str(seg5),
    ])
    segs["5"] = seg5
    return segs


def build_final_still_segment(still_path: Path, out_path: Path) -> None:
    """把定格画面做成极缓推近 + “有鲸来，有将来” + 末尾淡出。"""
    still = Image.open(still_path).convert("RGB")
    fps, dur = FPS, LEN_6
    frames = round(dur * fps)
    tag_font = ImageFont.truetype(str(FONT_TITLE), 44)

    cmd = [
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{W}x{H}", "-r", str(fps),
        "-i", "-", "-an", "-c:v", "libx264", "-preset", "fast", "-crf", "14",
        "-pix_fmt", "yuv420p", str(out_path),
    ]
    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE)
    assert proc.stdin is not None

    def tagline_frame(base: Image.Image, opacity: float) -> None:
        if opacity <= 0:
            return
        overlay = Image.new("RGBA", (W, H), (0, 0, 0, 0))
        d = ImageDraw.Draw(overlay)
        text = "有鲸来，有将来"
        spacing = 16
        widths = [d.textlength(ch, font=tag_font) for ch in text]
        total = sum(widths) + spacing * (len(text) - 1)
        x = W / 2 - total / 2
        y = 1275
        for ch, cw in zip(text, widths):
            d.text((x, y), ch, font=tag_font, fill=(*PAPER_LIGHT, int(240 * opacity)))
            x += cw + spacing
        base.paste(overlay, (0, 0), overlay)

    for i in range(frames):
        t = i / fps
        p = min(1.0, t / dur)
        zoom = 1.0 + 0.026 * ease_in_out(p)
        cw, ch = int(W / zoom), int(H / zoom)
        x0, y0 = (W - cw) // 2, (H - ch) // 2
        frame = still.crop((x0, y0, x0 + cw, y0 + ch)).resize((W, H), Image.Resampling.LANCZOS)
        tag_op = smoothstep(0.55, 1.35, t) * (1 - smoothstep(4.75, 5.35, t))
        tagline_frame(frame, tag_op)
        # 最后 0.8 秒收束到深墨蓝
        fade = smoothstep(5.10, 5.92, t)
        if fade > 0:
            frame = Image.blend(frame, Image.new("RGB", (W, H), INK_DEEP), fade * 0.96)
        proc.stdin.write(frame.tobytes())
    proc.stdin.close()
    rc = proc.wait()
    if rc != 0:
        raise RuntimeError("still segment encoding failed")


def build_audio(tmp: Path) -> Path:
    sys.path.insert(0, str(VIDEO_DIR))
    import render_youjinglai_promo as R

    voice_dir = tmp / "voice"
    voice_dir.mkdir(parents=True, exist_ok=True)
    narration = R.synthesize_narration(voice_dir)
    placements = [
        ("line1", 0.45),
        ("line2", 5.15),
        ("line3", 10.05),
        ("line4", 15.00),
        ("line5", 20.25),
        ("line6", 25.00),
    ]
    audio = tmp / "audio-30s.wav"
    R.mix_audio(DURATION, "wide", narration, placements, 101, audio)
    return audio


def xfade_final(segs: dict[str, Path], seg6: Path, audio: Path, out_path: Path) -> None:
    inputs: list[str] = []
    for key in ["1", "2", "3", "4", "5"]:
        inputs += ["-i", str(segs[key])]
    inputs += ["-i", str(seg6), "-i", str(audio)]
    fc = (
        f"[0:v][1:v]xfade=transition=fade:duration={XF_12}:offset={OFF_2:.3f}[v1];"
        f"[v1][2:v]xfade=transition=fade:duration={XF_23}:offset={OFF_3:.3f}[v2];"
        f"[v2][3:v]xfade=transition=fade:duration={XF_34}:offset={OFF_4:.3f}[v3];"
        f"[v3][4:v]xfade=transition=fade:duration={XF_45}:offset={OFF_5:.3f}[v4];"
        f"[v4][5:v]xfade=transition=fade:duration={XF_56}:offset={OFF_6:.3f}[v5]"
    )
    run([
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        *inputs,
        "-filter_complex", fc,
        "-map", "[v5]", "-map", "6:a",
        "-t", f"{DURATION:.3f}", "-r", "24",
        "-c:v", "libx264", "-preset", "medium", "-crf", "18",
        "-pix_fmt", "yuv420p", "-c:a", "aac", "-b:a", "192k", "-ar", "48000",
        "-movflags", "+faststart", "-shortest", str(out_path),
    ])


def make_1080p(src: Path, out_path: Path) -> None:
    run([
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        "-i", str(src), "-vf", "scale=1920:1080:flags=lanczos,setsar=1",
        "-c:v", "libx264", "-preset", "medium", "-crf", "18", "-pix_fmt", "yuv420p",
        "-c:a", "copy", "-movflags", "+faststart", str(out_path),
    ])


def make_poster(video: Path, out_path: Path) -> None:
    run([
        FFMPEG, "-y", "-hide_banner", "-loglevel", "error",
        "-ss", "26.2", "-i", str(video), "-frames:v", "1", "-q:v", "2", str(out_path),
    ])


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--keep", action="store_true", help="保留临时分段，便于检查")
    args = ap.parse_args()

    OUT_DIR.mkdir(parents=True, exist_ok=True)
    tmp = Path(tempfile.mkdtemp(prefix="yjl-storyboard-"))
    print("temp:", tmp)
    try:
        still = tmp / "brand-last.png"
        build_still(still)
        segs = build_base_segments(tmp)
        seg6 = tmp / "seg6.mp4"
        build_final_still_segment(still, seg6)
        audio = build_audio(tmp)
        xfade_final(segs, seg6, audio, OUT_2K)
        make_1080p(OUT_2K, OUT_1080)
        make_poster(OUT_2K, POSTER)
        print("done:")
        print(OUT_2K)
        print(OUT_1080)
        print(POSTER)
    finally:
        if args.keep:
            print("kept temp:", tmp)
        else:
            shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    main()
