# 有鲸来品牌宣传片成片

基于 `resources/video` 中的 AI 分镜素材、`resources/video/有鲸来宣传片提示词.md` 与 `resources/brand-kit/Youjinglai-Brand-Kit` 制作。

## 成片

| 文件 | 规格 | 用途 |
| --- | --- | --- |
| `youjinglai-30s-main-16x9-2k.mp4` | 30s / 2560×1440 / 24fps / H.264 + AAC | 30 秒主片（2K 首选） |
| `youjinglai-30s-main-16x9-1080p.mp4` | 30s / 1920×1080 / 24fps / H.264 + AAC | 30 秒主片（1080p 兼容） |
| `youjinglai-15s-social-9x16-1080p.mp4` | 15s / 1080×1920 / 30fps / H.264 + AAC | 15 秒社媒精简版 |
| `youjinglai-30s-poster.jpg` | 2560×1440 | 主片封面 |
| `youjinglai-15s-poster.jpg` | 1080×1920 | 社媒版封面 |

## 30 秒主片时间线（16:9）

30 秒主片由 `shot-01-inkdrop.mp4`、`shot-02-born.mp4`、`shot-03-swim.mp4`、`brand-promo.mp4` 四段 AI 分镜素材汇编而成，使用 0.25–0.55s 叠化衔接。下列时间为各段起始时间，叠化期间两段会短暂重叠。

| 时间 | 画面 | 旁白 |
| --- | --- | --- |
| 0–4.92s | 墨滴落纸，墨晕向外渗化 | 在一切开始之前，先有一滴墨。 |
| 4.92–9.84s | 散墨汇聚，水墨鲸鱼从纸中成形 | 它游过留白，就有了模样。 |
| 9.84–14.76s | 鲸鱼在宣纸留白中游动，穿山甲、海马、水母、树懒隐约出现 | 我们相信，好故事是游出来的。 |
| 14.76–19.21s | 鲸鱼继续游动；花括号、波纹、手柄按键弧线依次出现 | 有时是一段代码，有时是一个世界。 |
| 19.21–24.05s | 墨色转场至深墨蓝品牌画面，鲸鱼与「有鲸来 / INKWHALE」出现 | 有鲸来。 |
| 24.05–30s | 品牌定格极缓推近，叠加「有鲸来，有将来」，最后淡出至深墨蓝 | 有鲸来，有将来。 |

## 15 秒社媒版时间线（9:16）

15 秒版目前仍为程序化生成的上一版成片，未随 30 秒主片改用 AI 分镜素材。

| 时间 | 画面 | 旁白 |
| --- | --- | --- |
| 0–5s | 落墨、晕染、收拢成鲸 | 一滴墨，游成了鲸。 |
| 5–10s | 鲸鱼游动，淡墨符号依次出现，墨色吞染过渡到深墨蓝 | 有时是一段代码，有时是一个世界。 |
| 10–15s | 深墨蓝品牌定格 + 「有鲸来，有将来」，最后 1 秒淡出 | 有鲸来。 |

## 制作说明

- 30 秒主片的鲸鱼画面直接取自 AI 分镜视频，不再使用静态品牌图平移或程序化鲸鱼变形；鲸鱼的身体、尾鳍、游动路径和纸面墨韵均由分镜素材本身呈现。
- 镜 4 复用 `shot-03-swim.mp4` 尾部片段，做 1.25× 慢放和轻微推近，并叠加淡墨花括号、波纹、手柄按键弧线；镜 5/6 使用 `brand-promo.mp4`，最后一帧做极缓推近与「有鲸来，有将来」叠加，末尾淡出至深墨蓝。
- 旁白使用 Windows 自带中文语音 `Microsoft Huihui Desktop`，配乐与水滴、转场音效为程序化合成（五声音阶拨弦 + 低频铺底 + 环境噪声）。
- 30 秒主片为 16:9 / 2K（2560×1440），同时导出 1080p 兼容版；15 秒社媒版为 9:16 / 1080p；均输出 H.264 + AAC。
- 原始 4 段 AI 分镜素材保留在 `resources/video/`，没有把分镜素材音轨混入成片；最终成片统一使用旁白与程序化配乐。

## 重新生成

依赖 Python（Pillow、NumPy）、Windows SAPI 中文语音和 ffmpeg；默认 ffmpeg 路径为 `C:\ProgramData\ScreenToGif\ffmpeg.exe`，可用环境变量 `FFMPEG` 覆盖。

重新生成 30 秒主片（同时导出 2K、1080p 与封面）：

```bash
python resources/video/assemble_youjinglai_30s.py
```

保留临时分段以便检查：

```bash
python resources/video/assemble_youjinglai_30s.py --keep
```

只重新生成 15 秒竖版（不会改动 30 秒主片）：

```bash
python resources/video/render_youjinglai_promo.py --tall-only
```

> 备注：`resources/brand-kit` 与 `resources/merch` 为品牌原始素材，体积较大；如需提交到 Git，建议使用 Git LFS 或发布到独立的素材仓库。30 秒主片依赖 `resources/video/` 下的 4 段 AI 分镜视频，重新生成前请确认这些素材存在。
