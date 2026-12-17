#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""有鲸来品牌宣传片生成脚本。

基于 resources/brand-kit 与 resources/merch 素材，用 Pillow/NumPy 生成画面帧，
用 ffmpeg 编码，并合成 Windows 本地旁白与程序化氛围音乐。

用法：
  python render_youjinglai_promo.py            # 生成两个成片
  python render_youjinglai_promo.py --preview # 只导出若干预览帧
"""

from __future__ import annotations

import argparse
import math
import os
import random
import subprocess
import tempfile
import wave
from pathlib import Path

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont, ImageOps

ROOT = Path(__file__).resolve().parents[2]
VIDEO_DIR = ROOT / "resources" / "video"
BRAND_DIR = ROOT / "resources" / "brand-kit" / "Youjinglai-Brand-Kit"
OUT_DIR = VIDEO_DIR / "output"
FFMPEG = os.environ.get("FFMPEG", r"C:\ProgramData\ScreenToGif\ffmpeg.exe")
FONT_SONGTI = Path(r"C:\Windows\Fonts\STSONG.TTF")
FONT_KAI = Path(r"C:\Windows\Fonts\STXINGKA.TTF")
FONT_SANS = Path(r"C:\Windows\Fonts\msyh.ttc")

PAPER = (0xF0, 0xE7, 0xD5)
PAPER_LIGHT = (0xEF, 0xE7, 0xD5)
INK = (0x14, 0x38, 0x49)
INK_DEEP = (0x0D, 0x27, 0x3B)
INK_LIGHT = (0x9F, 0xB6, 0xC8)

FPS = 30
_FONT_CACHE: dict[tuple[str, int], ImageFont.FreeTypeFont] = {}


def get_font(path: Path, size: int) -> ImageFont.FreeTypeFont:
    key = (str(path), int(size))
    if key not in _FONT_CACHE:
        _FONT_CACHE[key] = ImageFont.truetype(str(path), int(size))
    return _FONT_CACHE[key]


def ease_out(x: float) -> float:
    x = max(0.0, min(1.0, x))
    return 1 - (1 - x) ** 2


def ease_in_out(x: float) -> float:
    x = max(0.0, min(1.0, x))
    return x * x * (3 - 2 * x)


def lerp(a: float, b: float, t: float) -> float:
    return a + (b - a) * max(0.0, min(1.0, t))


def make_paper(w: int, h: int, dark: bool, seed: int) -> Image.Image:
    rng = np.random.default_rng(seed)
    base = np.array(INK_DEEP if dark else PAPER, dtype=np.float32)

    # 大尺度不均匀纸色
    cw, ch = max(2, w // 36), max(2, h // 36)
    low = rng.normal(0, 1, (ch, cw)).astype(np.float32)
    low_img = Image.fromarray(np.clip(128 + low * 42, 0, 255).astype(np.uint8))
    low_big = np.asarray(low_img.resize((w, h), Image.Resampling.BICUBIC), dtype=np.float32) - 128

    # 细颗粒
    fine = rng.normal(0, 1, (h, w)).astype(np.float32)

    # 细纤维：轻轻画一些短横线
    fib_img = Image.new("L", (w, h), 128)
    fd = ImageDraw.Draw(fib_img)
    for _ in range(max(80, (w * h) // 9000)):
        x = rng.integers(0, w)
        y = rng.integers(0, h)
        length = rng.integers(20, 160)
        angle = rng.normal(0, 0.10)
        x2 = x + length * math.cos(angle)
        y2 = y + length * math.sin(angle)
        fd.line([(x, y), (x2, y2)], fill=int(128 + rng.normal(0, 9)), width=1)
    fib_img = fib_img.filter(ImageFilter.GaussianBlur(0.65))
    fib = np.asarray(fib_img, dtype=np.float32) - 128

    arr = base[None, None, :] + (low_big * 0.035 + fine * 0.95 + fib * 0.34)[:, :, None]

    # 轻微暗角，像镜头下的纸
    yy, xx = np.mgrid[0:h, 0:w].astype(np.float32)
    nx = (xx / w - 0.5) * 2
    ny = (yy / h - 0.5) * 2
    r = np.sqrt(nx * nx + ny * ny)
    vig = 1 - np.clip((r - 0.45) / 1.0, 0, 1) * (0.16 if not dark else 0.22)
    arr *= vig[..., None]

    return Image.fromarray(np.clip(arr, 0, 255).astype(np.uint8), "RGB")


def extract_whale(light_source: bool) -> Image.Image:
    """从品牌头像中提取透明鲸鱼：浅底版得到深墨鲸鱼，深底版得到米白鲸鱼。"""
    path = (
        BRAND_DIR / "02-light" / "youjinglai-light-avatar.png"
        if light_source
        else BRAND_DIR / "03-dark" / "youjinglai-dark-avatar.png"
    )
    rgb = np.asarray(Image.open(path).convert("RGB")).astype(np.float32)
    lum = rgb.mean(axis=2)
    if light_source:
        alpha = np.clip((225 - lum) / (225 - 40), 0, 1)
    else:
        alpha = np.clip((lum - 45) / (205 - 45), 0, 1)

    # 去掉圆角卡片外部/边缘
    h, w = lum.shape
    keep = np.zeros_like(alpha)
    keep[int(h * 0.08) : int(h * 0.92), int(w * 0.08) : int(w * 0.92)] = 1
    alpha *= keep
    alpha[alpha < 0.15] = 0

    ys, xs = np.where(alpha > 0.08)
    margin = 16
    x0, y0 = max(0, int(xs.min()) - margin), max(0, int(ys.min()) - margin)
    x1, y1 = min(w, int(xs.max()) + margin), min(h, int(ys.max()) + margin)

    rgba = np.dstack(
        [
            rgb.astype(np.uint8),
            np.clip(alpha * 255, 0, 255).astype(np.uint8),
        ]
    )
    return Image.fromarray(rgba[y0:y1, x0:x1], "RGBA")


def make_ink_noise(w: int, h: int, seed: int) -> np.ndarray:
    rng = np.random.default_rng(seed)
    ch, cw = max(2, h // 22), max(2, w // 22)
    low = rng.normal(0, 1, (ch, cw)).astype(np.float32)
    low_img = Image.fromarray(np.clip(128 + low * 50, 0, 255).astype(np.uint8))
    low_big = np.asarray(low_img.resize((w, h), Image.Resampling.BICUBIC), dtype=np.float32)
    no = (low_big - 128) / 50
    fine = rng.normal(0, 1, (h, w)).astype(np.float32)
    no = no * 0.75 + fine * 0.25
    return np.clip(no, -1.5, 1.5)


def ink_mask(
    w: int,
    h: int,
    center: tuple[float, float],
    radius: float,
    noise: np.ndarray,
    feather: float | None = None,
    peak: float = 1.0,
) -> Image.Image:
    if radius <= 0:
        return Image.new("L", (w, h), 0)
    sw, sh = w // 2, h // 2
    if noise.shape != (sh, sw):
        noise = np.asarray(
            Image.fromarray(((noise + 1.5) / 3 * 255).astype(np.uint8)).resize(
                (sw, sh), Image.Resampling.BILINEAR
            ),
            dtype=np.float32,
        )
        noise = noise / 255 * 3 - 1.5

    yy, xx = np.mgrid[0:sh, 0:sw].astype(np.float32)
    cx, cy = center[0] * sw / w, center[1] * sh / h
    dist = np.hypot(xx - cx, yy - cy)
    r = radius * sw / w
    if feather is None:
        feather = max(6.0, r * 0.20)
    ragged = noise * max(2.0, r * 0.11)
    a = np.clip((r + ragged - dist) / max(1.0, feather), 0, 1)
    a = a * a * (3 - 2 * a) * peak
    im = Image.fromarray(np.clip(a * 255, 0, 255).astype(np.uint8), "L")
    im = im.filter(ImageFilter.GaussianBlur(1.2))
    return im.resize((w, h), Image.Resampling.BILINEAR)


def paste_ink_bloom(
    base: Image.Image,
    center: tuple[float, float],
    radius: float,
    noise: np.ndarray,
    alpha: float = 1.0,
    color: tuple[int, int, int] = INK,
) -> None:
    if radius <= 0 or alpha <= 0:
        return
    m = ink_mask(base.width, base.height, center, radius, noise, peak=alpha)
    overlay = Image.new("RGBA", base.size, (*color, 255))
    overlay.putalpha(m)
    base.paste(overlay, (0, 0), overlay)


def paste_ink_drop(
    base: Image.Image,
    center: tuple[float, float],
    y: float,
    size: float,
    alpha: float = 1.0,
) -> None:
    if alpha <= 0:
        return
    overlay = Image.new("RGBA", base.size, (0, 0, 0, 0))
    d = ImageDraw.Draw(overlay)
    cx = center[0]
    w = size * 0.42
    h = size
    # 水滴主体 + 上方的细尾
    d.ellipse([cx - w / 2, y - h / 2, cx + w / 2, y + h / 2], fill=(*INK, int(255 * alpha)))
    d.polygon(
        [(cx - w * 0.04, y - h * 0.65), (cx, y - h * 1.35), (cx + w * 0.04, y - h * 0.65)],
        fill=(*INK, int(235 * alpha)),
    )
    overlay = overlay.filter(ImageFilter.GaussianBlur(0.75))
    base.paste(overlay, (0, 0), overlay)


def paste_sprite(
    base: Image.Image,
    sprite: Image.Image,
    center: tuple[float, float],
    width: float,
    rotation: float = 0.0,
    opacity: float = 1.0,
) -> None:
    if opacity <= 0.001 or width <= 1:
        return
    ratio = sprite.height / sprite.width
    size = (max(1, int(round(width))), max(1, int(round(width * ratio))))
    im = sprite.resize(size, Image.Resampling.LANCZOS)
    if abs(rotation) > 0.05:
        im = im.rotate(rotation, resample=Image.Resampling.BICUBIC, expand=True)
    if opacity < 0.999:
        a = im.getchannel("A").point(lambda v: int(v * opacity))
        im.putalpha(a)
    x = int(round(center[0] - im.width / 2))
    y = int(round(center[1] - im.height / 2))
    base.paste(im, (x, y), im)


def paper_crop(paper: Image.Image, size: tuple[int, int], t: float, duration: float, zoom: float = 1.0) -> Image.Image:
    w, h = size
    # 缓慢平移 + 极轻微缩放：从大纸面里取景
    max_dx = max(0, paper.width - w)
    max_dy = max(0, paper.height - h)
    u = t / max(duration, 0.001)
    dx = max_dx * (0.30 + 0.35 * u)
    dy = max_dy * (0.35 + 0.25 * u)
    if zoom > 1.0001:
        cw = min(paper.width, int(w * zoom))
        ch = min(paper.height, int(h * zoom))
        # 以画面中心为缩放中心
        cx = dx + w / 2
        cy = dy + h / 2
        dx = max(0, min(paper.width - cw, cx - cw / 2))
        dy = max(0, min(paper.height - ch, cy - ch / 2))
        return paper.crop((int(dx), int(dy), int(dx + cw), int(dy + ch))).resize((w, h), Image.Resampling.BICUBIC)
    return paper.crop((int(dx), int(dy), int(dx + w), int(dy + h)))


def draw_drop_ripple(base: Image.Image, center: tuple[float, float], progress: float) -> None:
    if progress <= 0 or progress >= 1:
        return
    overlay = Image.new("RGBA", base.size, (0, 0, 0, 0))
    d = ImageDraw.Draw(overlay)
    r = 70 + 180 * ease_out(progress)
    a = int(95 * (1 - progress))
    for i, k in enumerate((1.0, 0.72, 0.48)):
        rr = r * k
        d.ellipse(
            [center[0] - rr, center[1] - rr * 0.42, center[0] + rr, center[1] + rr * 0.42],
            outline=(*INK, max(0, a - i * 12)),
            width=2,
        )
    overlay = overlay.filter(ImageFilter.GaussianBlur(1.2))
    base.paste(overlay, (0, 0), overlay)


def draw_symbols(base: Image.Image, t: float, w: int, h: int, scale_whale: float, specs: list[tuple[str, float, float, float, float, float]]) -> None:
    """在鲸鱼周围画淡墨符号。specs: (kind, start, end, x, y, size)。"""
    overlay = Image.new("RGBA", base.size, (0, 0, 0, 0))
    d = ImageDraw.Draw(overlay)
    ink_a = 125

    def fade(start: float, end: float) -> float:
        if t <= start or t >= end:
            return 0.0
        mid = (start + end) / 2
        if t < mid:
            return (t - start) / (mid - start)
        return (end - t) / (end - mid)

    for kind, start, end, x, y, size in specs:
        f = fade(start, end)
        if f <= 0:
            continue
        a = int(ink_a * f)
        cx, cy, s = x * w, y * h, size * min(w, h)
        if kind == "brace":
            # 用宋体花括号做淡墨符号，避免把花括号画成两根竖线
            brace_font = get_font(FONT_SONGTI, max(24, int(s * 1.05)))
            for ch, sign in (("{", -1), ("}", 1)):
                bb = d.textbbox((0, 0), ch, font=brace_font)
                tw, th = bb[2] - bb[0], bb[3] - bb[1]
                px = cx + sign * s * 0.72 - tw / 2 - bb[0]
                py = cy - th / 2 - bb[1]
                d.text((px, py), ch, font=brace_font, fill=(*INK, a))
        elif kind == "ripple":
            for i in range(3):
                rr = s * (0.38 + 0.28 * i)
                d.ellipse(
                    [cx - rr, cy - rr * 0.50, cx + rr, cy + rr * 0.50],
                    outline=(*INK, max(0, a - i * 25)),
                    width=max(2, int(s * 0.035)),
                )
        elif kind == "pad":
            # 手柄按键弧线 + 两点
            box = [cx - s * 0.75, cy - s * 0.42, cx + s * 0.75, cy + s * 0.42]
            d.arc(box, 195, 345, fill=(*INK, a), width=max(2, int(s * 0.06)))
            d.ellipse([cx - s * 0.42, cy - s * 0.18, cx - s * 0.27, cy - s * 0.03], fill=(*INK, a))
            d.ellipse([cx + s * 0.28, cy - s * 0.18, cx + s * 0.43, cy - s * 0.03], fill=(*INK, a))

    overlay = overlay.filter(ImageFilter.GaussianBlur(0.9))
    base.paste(overlay, (0, 0), overlay)


def draw_spaced_text(
    base: Image.Image,
    text: str,
    center_x: float,
    y: float,
    font: ImageFont.FreeTypeFont,
    color: tuple[int, int, int],
    opacity: float,
    spacing: float = 0.0,
) -> None:
    if opacity <= 0:
        return
    overlay = Image.new("RGBA", base.size, (0, 0, 0, 0))
    d = ImageDraw.Draw(overlay)
    widths = [d.textlength(ch, font=font) for ch in text]
    total = sum(widths) + spacing * max(0, len(text) - 1)
    x = center_x - total / 2
    for ch, cw in zip(text, widths):
        d.text((x, y), ch, font=font, fill=(*color, int(255 * opacity)))
        x += cw + spacing
    base.paste(overlay, (0, 0), overlay)


class Assets:
    def __init__(self) -> None:
        self.whale_dark = extract_whale(True)
        self.whale_light = extract_whale(False)
        self.promo_cover = Image.open(VIDEO_DIR / "promo-cover.png").convert("RGB")
        self.dark_vertical = Image.open(
            BRAND_DIR / "03-dark" / "youjinglai-dark-vertical.png"
        ).convert("RGB")
        # 16:9 纸面取景底图；9:16 额外一张
        self.paper_wide = make_paper(2300, 1290, False, 11)
        self.paper_tall = make_paper(1400, 2220, False, 12)
        self.noise_wide = make_ink_noise(1920 // 2, 1080 // 2, 21)
        self.noise_tall = make_ink_noise(1080 // 2, 1920 // 2, 22)

        self.tagline_font_wide = ImageFont.truetype(str(FONT_SONGTI), 30)
        self.tagline_font_tall = ImageFont.truetype(str(FONT_SONGTI), 34)
        self.cover_crop = ImageOps.fit(
            self.promo_cover, (1920, 1080), method=Image.Resampling.LANCZOS, centering=(0.5, 0.5)
        )
        self.vertical_fit = ImageOps.fit(
            self.dark_vertical, (1080, 1920), method=Image.Resampling.LANCZOS, centering=(0.5, 0.5)
        )


def render_wide(t: float, A: Assets) -> Image.Image:
    W, H = 1920, 1080
    paper_shot_end = 21.4
    final_start = 21.4
    # 0-21.4：宣纸场景；19.6 后墨色扩散过渡到品牌定格
    if t < final_start:
        base = paper_crop(A.paper_wide, (W, H), t, 21.4, zoom=1.0).convert("RGBA")
        # 镜头一：墨滴落纸
        drop_start, impact = 0.55, 1.15
        if t > drop_start and t < impact:
            p = (t - drop_start) / (impact - drop_start)
            y = lerp(-120, H * 0.52, ease_in_out(p))
            paste_ink_drop(base, (W * 0.5, 0), y, size=lerp(34, 42, p))
        # 墨晕：落纸后扩散；镜二开始时淡出
        if t > impact:
            p = (t - impact) / (4.2 - impact)
            radius = 12 + 500 * ease_out(min(1.0, p))
            fade = 1.0
            if t > 4.2:
                fade = max(0.0, 1 - (t - 4.2) / 2.4)
            paste_ink_bloom(base, (W * 0.5, H * 0.52), radius, A.noise_wide, alpha=fade)
        if impact < t < impact + 0.55:
            draw_drop_ripple(base, (W * 0.5, H * 0.52), (t - impact) / 0.55)

        # 鲸鱼：4.2s 起从墨迹中成形，9-14 向右游，14-19 周围出现符号，19 后跃起
        if 4.2 <= t <= 20.4:
            if t < 9.0:
                u = (t - 4.2) / 4.8
                cx = lerp(W * 0.49, W * 0.53, ease_in_out(u))
                cy = H * 0.52 + math.sin(t * 1.05) * H * 0.007
                width = W * 0.44 * lerp(0.86, 1.0, ease_out((t - 4.2) / 2.3))
                rot = math.sin(t * 0.85) * 1.2
                opacity = ease_in_out((t - 4.25) / 2.0)
            elif t < 14.0:
                u = (t - 9.0) / 5.0
                cx = lerp(W * 0.53, W * 0.66, ease_in_out(u))
                cy = H * 0.52 + math.sin(t * 1.0) * H * 0.007
                width = W * 0.44
                rot = math.sin(t * 0.9) * 1.4
                opacity = 1.0
            elif t < 19.0:
                u = (t - 14.0) / 5.0
                cx = lerp(W * 0.64, W * 0.58, ease_in_out(u))
                cy = H * 0.52 + math.sin(t * 1.0) * H * 0.007
                width = W * 0.44
                rot = math.sin(t * 0.9) * 1.1
                opacity = 1.0
            else:
                u = (t - 19.0) / 1.4
                cx = lerp(W * 0.58, W * 0.42, ease_in_out(u))
                cy = lerp(H * 0.52, H * 0.38, ease_in_out(u))
                width = W * lerp(0.44, 0.50, ease_in_out(u))
                rot = -6 * ease_in_out(u) + math.sin(t * 1.1) * 2
                opacity = 1.0
            paste_sprite(base, A.whale_dark, (cx, cy), width, rotation=rot, opacity=opacity)

        # 镜四符号
        if 14.0 <= t <= 19.0:
            draw_symbols(
                base,
                t,
                W,
                H,
                0.0,
                [
                    ("brace", 14.55, 16.25, 0.55, 0.42, 0.26),
                    ("ripple", 15.45, 17.25, 0.26, 0.67, 0.24),
                    ("pad", 16.45, 18.15, 0.75, 0.61, 0.24),
                ],
            )

        # 镜五：墨色扩散，逐渐露出品牌定格
        if t > 19.55:
            p = (t - 19.55) / (final_start - 19.55)
            r = (W * 1.05) * ease_in_out(p)
            mask = ink_mask(W, H, (W * 0.48, H * 0.50), r, A.noise_wide, feather=70, peak=1.0)
            final_frame = render_final_wide(t, A)
            base = Image.composite(final_frame, base, mask)
        if t > 20.3:
            # 跃起残留的淡墨散点
            pass
        return base.convert("RGB")

    return render_final_wide(t, A)


def render_final_wide(t: float, A: Assets) -> Image.Image:
    W, H = 1920, 1080
    # 极缓推近 1.0 -> 1.035
    zoom = 1.0 + 0.035 * ease_in_out((t - 21.4) / 8.6)
    cw = int(A.cover_crop.width / zoom)
    ch = int(A.cover_crop.height / zoom)
    x0 = (A.cover_crop.width - cw) // 2
    y0 = (A.cover_crop.height - ch) // 2
    frame = A.cover_crop.crop((x0, y0, x0 + cw, y0 + ch)).resize(
        (W, H), Image.Resampling.BICUBIC
    ).convert("RGBA")
    # 有鲸来，有将来
    tag_op = ease_in_out((t - 24.8) / 1.3) * (1 - ease_in_out((t - 28.4) / 0.8))
    if tag_op > 0:
        draw_spaced_text(
            frame,
            "有鲸来，有将来",
            W * 0.5,
            H * 0.912,
            A.tagline_font_wide,
            PAPER_LIGHT,
            tag_op,
            spacing=14,
        )
    # 最后淡出到深墨蓝
    fade = ease_in_out((t - 28.8) / 1.2)
    if fade > 0:
        solid = Image.new("RGBA", (W, H), (*INK_DEEP, 255))
        frame = Image.blend(frame, solid, fade)
    return frame.convert("RGB")


def render_tall(t: float, A: Assets) -> Image.Image:
    W, H = 1080, 1920
    final_start = 9.9
    if t < final_start:
        base = paper_crop(A.paper_tall, (W, H), t, 9.9, zoom=1.0).convert("RGBA")
        drop_start, impact = 0.18, 0.72
        if t > drop_start and t < impact:
            p = (t - drop_start) / (impact - drop_start)
            y = lerp(-130, H * 0.45, ease_in_out(p))
            paste_ink_drop(base, (W * 0.5, 0), y, size=lerp(36, 44, p))
        if t > impact:
            p = (t - impact) / (2.5 - impact)
            radius = 14 + 520 * ease_out(min(1.0, p))
            fade = 1.0
            if t > 2.5:
                fade = max(0.0, 1 - (t - 2.5) / 2.1)
            paste_ink_bloom(base, (W * 0.5, H * 0.45), radius, A.noise_tall, alpha=fade)
        if impact < t < impact + 0.5:
            draw_drop_ripple(base, (W * 0.5, H * 0.45), (t - impact) / 0.5)

        if t >= 1.85:
            if t < 5.0:
                u = (t - 1.85) / 3.15
                cx = lerp(W * 0.48, W * 0.52, ease_in_out(u))
                cy = H * 0.45 + math.sin(t * 1.0) * H * 0.006
                width = W * 0.76 * lerp(0.86, 1.0, ease_out((t - 1.85) / 2.0))
                rot = math.sin(t * 0.9) * 1.2
                opacity = ease_in_out((t - 1.9) / 1.8)
            elif t < 8.3:
                u = (t - 5.0) / 3.3
                cx = lerp(W * 0.50, W * 0.56, ease_in_out(u))
                cy = H * 0.45 + math.sin(t * 1.0) * H * 0.006
                width = W * 0.76
                rot = math.sin(t * 0.95) * 1.3
                opacity = 1.0
            else:
                u = (t - 8.3) / 1.4
                cx = lerp(W * 0.56, W * 0.40, ease_in_out(u))
                cy = lerp(H * 0.45, H * 0.33, ease_in_out(u))
                width = W * lerp(0.76, 0.84, ease_in_out(u))
                rot = -6 * ease_in_out(u) + math.sin(t * 1.1) * 2
                opacity = 1.0
            paste_sprite(base, A.whale_dark, (cx, cy), width, rotation=rot, opacity=opacity)

        if 5.0 <= t <= 8.8:
            draw_symbols(
                base,
                t,
                W,
                H,
                0.0,
                [
                    ("brace", 5.25, 7.0, 0.5, 0.34, 0.24),
                    ("ripple", 5.9, 7.7, 0.24, 0.61, 0.25),
                    ("pad", 6.6, 8.3, 0.77, 0.58, 0.25),
                ],
            )

        if t > 8.25:
            p = (t - 8.25) / (final_start - 8.25)
            r = (W * 1.35) * ease_in_out(p)
            mask = ink_mask(W, H, (W * 0.5, H * 0.45), r, A.noise_tall, feather=65, peak=1.0)
            final_frame = render_final_tall(t, A)
            base = Image.composite(final_frame, base, mask)
        return base.convert("RGB")

    return render_final_tall(t, A)


def render_final_tall(t: float, A: Assets) -> Image.Image:
    W, H = 1080, 1920
    zoom = 1.0 + 0.03 * ease_in_out((t - 9.9) / 5.1)
    cw = int(A.vertical_fit.width / zoom)
    ch = int(A.vertical_fit.height / zoom)
    x0 = (A.vertical_fit.width - cw) // 8
    y0 = (A.vertical_fit.height - ch) // 8
    frame = A.vertical_fit.crop((x0, y0, x0 + cw, y0 + ch)).resize(
        (W, H), Image.Resampling.BICUBIC
    ).convert("RGBA")
    tag_op = ease_in_out((t - 11.2) / 1.1) * (1 - ease_in_out((t - 13.7) / 0.6))
    if tag_op > 0:
        draw_spaced_text(
            frame,
            "有鲸来，有将来",
            W * 0.5,
            H * 0.905,
            A.tagline_font_tall,
            PAPER_LIGHT,
            tag_op,
            spacing=12,
        )
    fade = ease_in_out((t - 14.0) / 1.0)
    if fade > 0:
        solid = Image.new("RGBA", (W, H), (*INK_DEEP, 255))
        frame = Image.blend(frame, solid, fade)
    return frame.convert("RGB")


def render_preview(A: Assets) -> None:
    tmp = Path(tempfile.mkdtemp(prefix="yjl-preview-"))
    for name, fn, t, size in [
        ("wide-ink", render_wide, 2.5, (1920, 1080)),
        ("wide-whale", render_wide, 8.0, (1920, 1080)),
        ("wide-symbols", render_wide, 16.5, (1920, 1080)),
        ("wide-final", render_wide, 26.0, (1920, 1080)),
        ("tall-ink", render_tall, 1.6, (1080, 1920)),
        ("tall-whale", render_tall, 5.5, (1080, 1920)),
        ("tall-symbols", render_tall, 6.9, (1080, 1920)),
        ("tall-final", render_tall, 12.0, (1080, 1920)),
    ]:
        img = fn(t, A)
        p = tmp / f"{name}.png"
        img.save(p)
        print(p)


# ---------------------------------------------------------------------------
# 旁白、音乐与最终编码
# ---------------------------------------------------------------------------


def synthesize_narration(workdir: Path) -> dict[str, np.ndarray]:
    """用 Windows 自带 Huihui 中文语音生成旁白，并裁掉首尾静音。"""
    lines = [
        ("line1", "在一切开始之前，先有一滴墨。", -1),
        ("line2", "它游过留白，就有了模样。", -1),
        ("line3", "我们相信，好故事是游出来的。", -1),
        ("line4", "有时是一段代码，有时是一个世界。", -1),
        ("line5", "有鲸来。", -2),
        ("line6", "有鲸来，有将来。", -2),
        ("line7", "一滴墨，游成了鲸。", -1),
    ]
    ps_lines = [
        "Add-Type -AssemblyName System.Speech",
        "$ErrorActionPreference = 'Stop'",
        f"$dir = '{workdir}'",
    ]
    for name, text, rate in lines:
        ps_lines += [
            "$s = New-Object System.Speech.Synthesis.SpeechSynthesizer",
            "$s.SelectVoice('Microsoft Huihui Desktop')",
            f"$s.Rate = {rate}",
            "$s.Volume = 100",
            f"$s.SetOutputToWaveFile((Join-Path $dir '{name}.wav'))",
            f"$s.Speak('{text}')",
            "$s.Dispose()",
        ]
    ps1 = workdir / "sapi.ps1"
    ps1.write_text("\n".join(ps_lines), encoding="utf-8-sig")
    subprocess.run(
        ["powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", str(ps1)],
        check=True,
    )

    out: dict[str, np.ndarray] = {}
    for name, text, _ in lines:
        raw, sr = read_wav(workdir / f"{name}.wav")
        raw = trim_silence(raw, sr)
        raw = resample(raw, sr, 48000)
        raw = normalize_peak(raw, 0.72)
        raw = voice_reverb(raw, 48000)
        out[name] = raw
        print(f"旁白 {name}: {len(raw) / 48000:.2f}s  {text}")
    return out


def read_wav(path: Path) -> tuple[np.ndarray, int]:
    with wave.open(str(path), "rb") as wf:
        fs = wf.getframerate()
        ch = wf.getnchannels()
        width = wf.getsampwidth()
        data = wf.readframes(wf.getnframes())
    if width != 2:
        raise ValueError(f"unsupported wav sample width {width}")
    arr = np.frombuffer(data, dtype=np.int16).astype(np.float32) / 32768.0
    if ch > 1:
        arr = arr.reshape(-1, ch).mean(axis=1)
    return arr, fs


def trim_silence(x: np.ndarray, fs: int, threshold: float = 0.012, pad: float = 0.06) -> np.ndarray:
    idx = np.where(np.abs(x) > threshold)[0]
    if len(idx) == 0:
        return x
    a = max(0, int(idx[0] - pad * fs))
    b = min(len(x), int(idx[-1] + pad * fs))
    return x[a:b]


def resample(x: np.ndarray, fs_in: int, fs_out: int) -> np.ndarray:
    if fs_in == fs_out:
        return x
    n = max(1, int(round(len(x) * fs_out / fs_in)))
    xin = np.linspace(0, 1, len(x), endpoint=False)
    xout = np.linspace(0, 1, n, endpoint=False)
    return np.interp(xout, xin, x).astype(np.float32)


def normalize_peak(x: np.ndarray, peak: float) -> np.ndarray:
    m = float(np.max(np.abs(x))) if len(x) else 0.0
    if m <= 1e-8:
        return x
    return (x / m * peak).astype(np.float32)


def voice_reverb(x: np.ndarray, fs: int) -> np.ndarray:
    y = x.copy()
    for delay, gain in ((0.035, 0.18), (0.075, 0.12), (0.14, 0.07), (0.23, 0.04)):
        d = int(delay * fs)
        if d < len(y):
            y[d:] += gain * x[:-d]
    # 轻微低切，去掉直流
    y -= y.mean()
    return normalize_peak(y, 0.82)


def fft_filter(x: np.ndarray, fs: int, low: float, high: float) -> np.ndarray:
    n = len(x)
    spec = np.fft.rfft(x)
    freqs = np.fft.rfftfreq(n, 1 / fs)
    mask = np.ones_like(freqs)
    if low > 0:
        mask *= np.clip((freqs - low * 0.7) / (low * 0.3), 0, 1)
    if high < fs / 2:
        mask *= np.clip((high * 1.15 - freqs) / (high * 0.15), 0, 1)
    return np.fft.irfft(spec * mask, n).astype(np.float32)


def get_notes(duration: float, kind: str) -> list[tuple[float, float, float]]:
    # (time, freq, amp)
    wide = [
        (0.65, 146.83, 0.24),
        (2.35, 220.00, 0.17),
        (4.45, 174.61, 0.17),
        (6.15, 293.66, 0.12),
        (8.85, 196.00, 0.17),
        (10.55, 220.00, 0.14),
        (12.25, 293.66, 0.11),
        (14.15, 349.23, 0.12),
        (15.95, 261.63, 0.14),
        (18.25, 220.00, 0.16),
        (19.30, 110.00, 0.22),
        (21.00, 293.66, 0.18),
        (22.60, 220.00, 0.14),
        (24.60, 146.83, 0.20),
        (26.20, 220.00, 0.14),
        (27.80, 293.66, 0.12),
        (29.00, 146.83, 0.14),
    ]
    tall = [
        (0.45, 146.83, 0.24),
        (1.75, 220.00, 0.17),
        (3.15, 293.66, 0.12),
        (4.75, 174.61, 0.17),
        (6.05, 196.00, 0.17),
        (7.25, 220.00, 0.15),
        (8.55, 261.63, 0.14),
        (9.35, 110.00, 0.22),
        (10.55, 220.00, 0.18),
        (11.80, 293.66, 0.13),
        (13.00, 220.00, 0.14),
        (14.05, 146.83, 0.16),
    ]
    return [(t, f, a) for t, f, a in (wide if kind == "wide" else tall) if t < duration]


def make_bgm(duration: float, kind: str, seed: int) -> np.ndarray:
    fs = 48000
    n = int(round(duration * fs))
    t = np.arange(n, dtype=np.float32) / fs
    rng = np.random.default_rng(seed)
    # 立体声左右
    left = np.zeros(n, dtype=np.float32)
    right = np.zeros(n, dtype=np.float32)

    # 低频铺底：D2 / A2，极缓呼吸
    lfo = 0.65 + 0.35 * np.sin(2 * np.pi * 0.055 * t + 0.4)
    drone = (
        0.020 * np.sin(2 * np.pi * 73.42 * t + 0.12 * np.sin(2 * np.pi * 0.09 * t))
        + 0.013 * np.sin(2 * np.pi * 110.0 * t + 1.3)
        + 0.009 * np.sin(2 * np.pi * 146.83 * t + 0.7)
    ) * lfo
    left += drone
    right += drone * 0.98

    # 纸面与远处的空气感
    air_l = fft_filter(rng.normal(0, 1, n).astype(np.float32), fs, 70, 900)
    air_r = fft_filter(rng.normal(0, 1, n).astype(np.float32), fs, 70, 900)
    swell = 0.55 + 0.45 * np.sin(2 * np.pi * 0.035 * t + 1.1)
    left += air_l * swell * 0.012
    right += air_r * swell * 0.012

    # 古琴感的拨弦
    for nt, freq, amp in get_notes(duration, kind):
        dur = min(4.8, duration - nt)
        if dur <= 0:
            continue
        note = pluck(freq, dur, fs, rng)
        pan = rng.uniform(-0.32, 0.32)
        gl = amp * (1 - pan) * 0.5
        gr = amp * (1 + pan) * 0.5
        i0 = int(nt * fs)
        i1 = min(n, i0 + len(note))
        left[i0:i1] += note[: i1 - i0] * gl
        right[i0:i1] += note[: i1 - i0] * gr

    # 落墨 / 水滴
    impact = 1.15 if kind == "wide" else 0.72
    drop = water_drop(fs, 0.9, 1450, rng)
    i0 = int(impact * fs)
    i1 = min(n, i0 + len(drop))
    if i1 > i0:
        left[i0:i1] += drop[: i1 - i0] * 0.16
        right[i0:i1] += drop[: i1 - i0] * 0.14

    # 品牌转场重音（低沉、克制）
    boom_t = 20.85 if kind == "wide" else 9.45
    boom = low_boom(fs, 2.4, 55.0, rng)
    i0 = int(boom_t * fs)
    i1 = min(n, i0 + len(boom))
    if i1 > i0:
        left[i0:i1] += boom[: i1 - i0] * 0.4
        right[i0:i1] += boom[: i1 - i0] * 0.4

    # 混响
    left, right = reverb_stereo(left, right, fs, rng)

    # 起止淡入淡出
    fin = min(n, int(1.2 * fs))
    left[:fin] *= np.linspace(0, 1, fin, dtype=np.float32)
    right[:fin] *= np.linspace(0, 1, fin, dtype=np.float32)
    fout = min(n, int(2.2 * fs))
    left[-fout:] *= np.linspace(1, 0, fout, dtype=np.float32)
    right[-fout:] *= np.linspace(1, 0, fout, dtype=np.float32)

    stereo = np.stack([left, right], axis=1)
    return normalize_peak(stereo.reshape(-1), 0.28).reshape(-1, 2)


def pluck(freq: float, dur: float, fs: int, rng: np.random.Generator) -> np.ndarray:
    n = int(dur * fs)
    t = np.arange(n, dtype=np.float32) / fs
    # 轻微滑音与泛音，模拟拨弦
    f = freq * (1 + 0.0025 * np.exp(-t * 7))
    phase = 2 * np.pi * np.cumsum(f) / fs
    sig = np.zeros(n, dtype=np.float32)
    for h, amp, decay in ((1, 1.0, 0.9), (2, 0.36, 1.4), (3, 0.18, 2.0), (4, 0.10, 2.6), (5, 0.05, 3.2)):
        sig += (
            amp
            * np.sin(phase * h + rng.uniform(0, 2 * np.pi))
            * np.exp(-t * decay)
        )
    env = (1 - np.exp(-t * 180)) * np.exp(-t * 0.45)
    bow = rng.normal(0, 1, n).astype(np.float32) * np.exp(-t * 85) * 0.018
    return (sig * env + bow).astype(np.float32)


def water_drop(fs: int, dur: float, base: float, rng: np.random.Generator) -> np.ndarray:
    n = int(dur * fs)
    t = np.arange(n, dtype=np.float32) / fs
    f = base * (1 + 0.22 * np.exp(-t * 26))
    phase = 2 * np.pi * np.cumsum(f) / fs
    env = np.exp(-t * 17) * (1 - np.exp(-t * 300))
    tone = (
        np.sin(phase) * 0.7
        + np.sin(phase * 1.71 + 0.3) * 0.22
        + np.sin(phase * 2.37 + 1.1) * 0.08
    )
    return (tone * env).astype(np.float32)


def low_boom(fs: int, dur: float, freq: float, rng: np.random.Generator) -> np.ndarray:
    n = int(dur * fs)
    t = np.arange(n, dtype=np.float32) / fs
    env = (1 - np.exp(-t * 60)) * np.exp(-t * 1.9)
    f = freq * (1 - 0.15 * np.clip(t / 1.5, 0, 1))
    phase = 2 * np.pi * np.cumsum(f) / fs
    body = np.sin(phase) * 0.75 + np.sin(phase * 2 + 0.2) * 0.12
    noise = fft_filter(rng.normal(0, 1, n).astype(np.float32), fs, 30, 180)
    return ((body + noise * 0.18) * env).astype(np.float32)


def reverb_stereo(
    left: np.ndarray, right: np.ndarray, fs: int, rng: np.random.Generator
) -> tuple[np.ndarray, np.ndarray]:
    seconds = 1.8
    n = int(seconds * fs)
    t = np.arange(n, dtype=np.float32) / fs
    ir_l = rng.normal(0, 1, n).astype(np.float32) * np.exp(-t * 3.6)
    ir_r = rng.normal(0, 1, n).astype(np.float32) * np.exp(-t * 3.6)
    ir_l = fft_filter(ir_l, fs, 0, 4200)
    ir_r = fft_filter(ir_r, fs, 0, 4200)
    ir_l /= max(1e-8, float(np.sqrt(np.sum(ir_l**2))))
    ir_r /= max(1e-8, float(np.sqrt(np.sum(ir_r**2))))

    def conv(x: np.ndarray, ir: np.ndarray) -> np.ndarray:
        nfft = 1 << (len(x) + len(ir) - 1).bit_length()
        y = np.fft.irfft(np.fft.rfft(x, nfft) * np.fft.rfft(ir, nfft), nfft)
        return y[: len(x)].astype(np.float32)

    mix = 0.26
    return left * (1 - mix) + conv(left, ir_l) * mix, right * (1 - mix) + conv(right, ir_r) * mix


def mix_audio(
    duration: float,
    kind: str,
    narration: dict[str, np.ndarray],
    placements: list[tuple[str, float]],
    bgm_seed: int,
    out_path: Path,
) -> None:
    fs = 48000
    n = int(round(duration * fs))
    bgm = make_bgm(duration, kind, bgm_seed)
    if len(bgm) < n:
        bgm = np.pad(bgm, ((0, n - len(bgm)), (0, 0)))
    mix = bgm[:n].copy()
    for name, start in placements:
        voice = narration[name]
        i0 = int(round(start * fs))
        i1 = min(n, i0 + len(voice))
        if i1 <= i0:
            continue
        seg = voice[: i1 - i0] * 0.92
        mix[i0:i1, 0] += seg
        mix[i0:i1, 1] += seg
    mix = normalize_peak(mix.reshape(-1), 0.92).reshape(-1, 2)
    write_wav(out_path, mix, fs)


def write_wav(path: Path, stereo: np.ndarray, fs: int) -> None:
    data = np.clip(stereo * 32767.0, -32768, 32767).astype(np.int16)
    with wave.open(str(path), "wb") as wf:
        wf.setnchannels(2)
        wf.setsampwidth(2)
        wf.setframerate(fs)
        wf.writeframes(data.tobytes())


def encode_video(
    writer,
    width: int,
    height: int,
    fps: int,
    duration: float,
    audio: Path,
    out_path: Path,
    label: str,
) -> None:
    cmd = [
        FFMPEG,
        "-y",
        "-hide_banner",
        "-loglevel",
        "error",
        "-f",
        "rawvideo",
        "-pix_fmt",
        "rgb24",
        "-s",
        f"{width}x{height}",
        "-r",
        str(fps),
        "-i",
        "-",
        "-i",
        str(audio),
        "-c:v",
        "libx264",
        "-preset",
        "medium",
        "-crf",
        "18",
        "-pix_fmt",
        "yuv420p",
        "-movflags",
        "+faststart",
        "-c:a",
        "aac",
        "-b:a",
        "192k",
        "-shortest",
        str(out_path),
    ]
    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE)
    assert proc.stdin is not None
    total = int(round(duration * fps))
    for i in range(total):
        t = i / fps
        frame = writer(t)
        proc.stdin.write(frame.tobytes())
        if (i + 1) % 150 == 0:
            print(f"  {label}: {i + 1}/{total} 帧")
    proc.stdin.close()
    code = proc.wait()
    if code != 0:
        raise RuntimeError(f"ffmpeg failed for {label}: exit {code}")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--preview", action="store_true")
    args = ap.parse_args()
    A = Assets()
    if args.preview:
        render_preview(A)
        return
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(prefix="yjl-render-") as td:
        work = Path(td)
        narration = synthesize_narration(work)

        wide_audio = work / "wide.wav"
        mix_audio(
            30.0,
            "wide",
            narration,
            [
                ("line1", 0.45),
                ("line2", 4.65),
                ("line3", 9.25),
                ("line4", 14.15),
                ("line5", 21.15),
                ("line6", 25.05),
            ],
            bgm_seed=101,
            out_path=wide_audio,
        )
        tall_audio = work / "tall.wav"
        mix_audio(
            15.0,
            "tall",
            narration,
            [
                ("line7", 0.85),
                ("line4", 5.05),
                ("line5", 11.15),
            ],
            bgm_seed=202,
            out_path=tall_audio,
        )

        wide_mp4 = OUT_DIR / "youjinglai-30s-main-16x9-1080p.mp4"
        tall_mp4 = OUT_DIR / "youjinglai-15s-social-9x16-1080p.mp4"
        print("渲染 30 秒横版...")
        encode_video(
            lambda t: render_wide(t, A),
            1920,
            1080,
            FPS,
            30.0,
            wide_audio,
            wide_mp4,
            "30s-main",
        )
        print("渲染 15 秒竖版...")
        encode_video(
            lambda t: render_tall(t, A),
            1080,
            1920,
            FPS,
            15.0,
            tall_audio,
            tall_mp4,
            "15s-social",
        )

        # 封面仍
        render_wide(26.0, A).save(OUT_DIR / "youjinglai-30s-poster.jpg", quality=92)
        render_tall(12.0, A).save(OUT_DIR / "youjinglai-15s-poster.jpg", quality=92)
        print("完成：")
        for p in (wide_mp4, tall_mp4):
            print(f"  {p}  ({p.stat().st_size / 1024 / 1024:.1f} MB)")


if __name__ == "__main__":
    main()
