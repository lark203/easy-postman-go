# 有鲸来品牌宣传片成片

基于 `resources/brand-kit/Youjinglai-Brand-Kit`、`resources/merch` 与 `resources/video/有鲸来宣传片提示词.md` 制作。

## 成片

| 文件 | 规格 | 用途 |
| --- | --- | --- |
| `youjinglai-30s-main-16x9-1080p.mp4` | 30s / 1920×1080 / 30fps / H.264 + AAC | 30 秒主片 |
| `youjinglai-15s-social-9x16-1080p.mp4` | 15s / 1080×1920 / 30fps / H.264 + AAC | 15 秒社媒精简版 |
| `youjinglai-30s-poster.jpg` | 1920×1080 | 主片封面 |
| `youjinglai-15s-poster.jpg` | 1080×1920 | 社媒版封面 |

## 时间线

### 30 秒主片（16:9）

| 时间 | 画面 | 旁白 |
| --- | --- | --- |
| 0–4.2s | 墨滴落纸、宣纸晕染 | 在一切开始之前，先有一滴墨。 |
| 4.2–9s | 墨迹收拢成水墨鲸鱼，鲸鱼睁眼、尾鳍轻扬 | 它游过留白，就有了模样。 |
| 9–14s | 鲸鱼向右游过留白，纸面缓慢跟移 | 我们相信，好故事是游出来的。 |
| 14–19s | 鲸鱼继续前游，淡墨花括号 / 波纹 / 手柄弧线依次出现 | 有时是一段代码，有时是一个世界。 |
| 19–24s | 鲸鱼跃起，墨色扩散，过渡到深墨蓝品牌定格 | 有鲸来。 |
| 24–30s | 品牌定格、极缓推近，叠加「有鲸来，有将来」，最后淡出 | 有鲸来，有将来。 |

### 15 秒社媒版（9:16）

| 时间 | 画面 | 旁白 |
| --- | --- | --- |
| 0–5s | 落墨、晕染、收拢成鲸（约 0.2s 墨滴入画，2 秒内形成视觉钩子） | 一滴墨，游成了鲸。 |
| 5–10s | 鲸鱼游动，淡墨符号依次出现，墨色吞染过渡到深墨蓝 | 有时是一段代码，有时是一个世界。 |
| 10–15s | 深墨蓝品牌定格 + 「有鲸来，有将来」，最后 1 秒淡出 | 有鲸来。 |

## 制作说明

- 画面使用品牌规范内的宣纸米白 `#F0E7D5`、墨蓝 `#143849`、深墨蓝 `#0D273B`，鲸鱼取自品牌头像的透明化素材，定格使用 `promo-cover.png` / `youjinglai-dark-vertical.png`。
- 墨滴、墨晕、墨色转场与符号由 Python + Pillow/NumPy 逐帧绘制；旁白使用 Windows 自带中文语音 `Microsoft Huihui Desktop` 并加轻微混响；配乐与水滴、转场音效为程序化合成（五声音阶拨弦 + 低频铺底 + 环境噪声）。
- 30 秒主片采用 16:9 / 1080p，15 秒社媒版采用 9:16 / 1080p；两个版本均输出 H.264 + AAC，可直接上传视频号、抖音、小红书、B 站或官网。

## 重新生成

依赖 Python（Pillow、NumPy）、Windows SAPI 中文语音和 ffmpeg；默认 ffmpeg 路径为 `C:\ProgramData\ScreenToGif\ffmpeg.exe`，可用环境变量 `FFMPEG` 覆盖：

```bash
python resources/video/render_youjinglai_promo.py
```

只用预览画面调试：

```bash
python resources/video/render_youjinglai_promo.py --preview
```

> 备注：`resources/brand-kit` 与 `resources/merch` 为品牌原始素材，体积较大；如需提交到 Git，建议使用 Git LFS 或发布到独立的素材仓库。
