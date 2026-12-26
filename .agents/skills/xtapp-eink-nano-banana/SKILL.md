---
name: xtapp-eink-nano-banana
description: Generate X4 Classic (480x800, 1-bit monochrome e-ink) illustrations, UI icons, lockscreen art, and store promo assets using Nano Banana (image-generator) and convert them to fast 1-bit transparent PNGs.
---

# XTApp X4 Classic 墨水屏 Nano Banana 美术生成指南

本 Skill 规范 **X4 Classic（480×800、2 阶黑白墨水屏、无触控）** 在使用 `image-generator`（Nano Banana）生成美术资源时的提示词规范、禁用词与 1-bit 后处理流程。

## 1. 硬件与渲染硬约束（决定 Prompt 写法）

1. **设备上只有纯黑（15）与纯白（0）两阶**：中间灰会被直接阈值截断或变成脏噪点；半透明边缘（<50% 不透明）会被丢弃或产生锯齿白边。
2. **原尺寸 1-bit PNG 最快**：`g:image` 在不缩放、不旋转、不加 `radius` 时仅耗时约 **20 ms**；任何缩放或 4/16 阶灰图都会跳升到 **350–450 ms**。因此先按**目标像素尺寸**整理 PNG，绘制时不再传 `w` / `h`。
3. **透明通道复用黑白**：UI 内小图标与插画导出为「纯黑 `#000000` 墨迹 + 透明底（Alpha 0/255）」，运行时即可通过 `{ color = 15 }` 或 `{ color = 0 }` 直接适应白底卡与反黑卡。
4. **两条审美底线（「设备上克制，商店里丰富」）**：
   - **设备内画面（插画 / 徽标 / 桌面图标）**：木刻版画 / 极简几何剪影，零渐变、零灰阶、零投影、留白充足。
   - **商店宣传物料（512×512 图标 / 1200×675 封面）**：允许彩色、3D 拟物光影、桌面实景。

---

## 2. Prompt 模板（按素材类别）

### A. 墨水屏状态插画（待机 / 空状态 / 异常 / 锁屏）
适用尺寸：`160×120` ～ `220×180`（局部插画），或 `400×240`（锁屏主图）。

```text
Generate a minimalist monochrome woodcut / linocut e-ink illustration for a "<SCENE_NAME>" screen on a 480x800 black-and-white e-reader.
Subject: <SUBJECT_DESCRIPTION>.
Style: Pure stark black (#000000) bold clean linework and solid ink shapes on a completely flat pure white (#FFFFFF) background. High contrast e-ink woodcut aesthetic, generous white negative space, NO gray gradients, NO soft shadows, NO halftones, NO stippling noise, NO text.
```

### B. UI 迷你徽标 / 状态图标（`24×24` ～ `36×36`）
适用场景：顶栏品牌图标、卡片徽章，需缩放后仍可辨识。

```text
Generate a tiny minimalist 1-bit monochrome emblem icon for an e-ink app UI.
Subject: <SIMPLE_SILHOUETTE>, ultra-legible even when scaled down to 26x26 pixels.
Style: Pure black (#000000) solid geometric silhouette on a completely flat pure white (#FFFFFF) background. Thick simple strokes, zero fine interior details, zero gray, zero gradients, centered with small margin.
```

### C. 设备端桌面图标 `app_icon_s`（`88×88`）与 `app_icon_l`（`200×150`）
规则：宿主会裁掉四角圆角（`radius=16`）并描黑边，四周必须留足空白，背景保留纯白（`#FFFFFF` 不透明）。

```text
Generate a minimalist 1-bit monochrome app icon illustration for an e-ink device launcher.
Subject: <ICON_SUBJECT>, centered with generous white padding around all four sides so it fits neatly inside an 88x88 rounded-square frame.
Style: Pure stark black (#000000) ink on a completely flat pure white (#FFFFFF) background. Bold crisp vector/woodcut silhouette, zero gray shading, zero gradients, zero text.
```

### D. 商店彩色拟物图标（`512×512`，仅商店上架用）
```text
Generate a 512x512 square skeuomorphic 3D app icon for an e-ink developer dashboard app.
Subject: <ICON_SUBJECT> viewed from a 45-degree isometric top-down angle, rendered as a tactile matte physical desk miniature with warm off-white, charcoal ink, and subtle terracotta accents.
Style: Clean studio product lighting, soft realistic shadows, centered on a soft warm-cream background, minimalist hardware craft aesthetic, NO text, NO letters.
```

### E. 商店封面 / 宣传横幅（`1200×675`，16:9，仅商店用）
注意五条规范：构图偏上、无正面人脸、画质清晰、不堆长字、合规内容。

```text
Generate a 16:9 widescreen minimal editorial product photograph for an e-ink companion app cover.
Subject: A sleek matte-black pocket e-ink reader resting on a clean warm oak and linen desk beside a compact mechanical keyboard and ceramic coffee mug, viewed from an elevated 3/4 angle with main elements positioned cleanly in the upper-center area.
Style: Soft natural morning window light, calm focused developer workspace mood, clean uncluttered background, NO human faces, NO readable distorted text.
```

---

## 3. 后处理管线（转为设备端 1-bit PNG）

`image-generator` 产出为 JPG，接入 `xtapp/app/assets/` 前必须经过精确裁剪、定寸缩放与二值化：

1. **去白边裁剪**：按亮度阈值 `< 240` 计算非白像素包围盒并保留适当 `pad`。
2. **等比缩放到目标像素**：用 `LANCZOS` 缩放到目标画布尺寸（避免设备端运行期缩放）。
3. **硬阈值二值化**：
   - 设备端透明素材（`brand_bird`、`illust_*`）：灰度 `< 175~195` 输出 `(0, 0, 0, 255)`，其余输出 `(0, 0, 0, 0)`，存为 RGBA PNG。
   - 设备端图标（`app_icon_s` `88×88`、`app_icon_l` `200×150`）：灰度 `< 175` 输出 `0`，其余 `255`，存为 `L` 模式不透明纯黑白 PNG。
4. **验证清单**：
   - `read_file` 目视检查二值化 PNG 无断线/脏点；
   - 文件名符合 `[A-Za-z0-9_-]{1,23}.png` 且加入 `manifest.json` 的 `preload_assets`；
   - 通过 `make xtapp-preview` 推入 `x4_classic` 模拟器截图验收。
