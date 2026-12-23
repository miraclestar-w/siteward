# SiteWard 品牌与界面设计规范（BRAND KIT）

本规范定义 **SiteWard** 职场与机房基础设施治理平台的统一视觉语言，确保控制台应用、系统门户（`/welcome`）与后续扩展视图保持一致的工程识别度。

---

## 1. 品牌标识与 Logo

- **名称**：**SiteWard**
- **含义**：Site（多城市职场与弱电间）+ Ward（标准护栏、风险预警与基础设施守卫）。
- **几何规范**：`0px` 锐角矩形外框代表标准 19 英寸机柜轮廓；内部非对称 U 位槽口形成紧凑结构；右上角保留一格 `#c8303a` 脉冲信标位，象征实时状态守卫。

### 标准深底反白主标识（用于 `#0a0a0c` 背景）

```xml
<svg width="36" height="36" viewBox="0 0 36 36" fill="none" xmlns="http://www.w3.org/2000/svg">
  <rect width="36" height="36" fill="#faf8f9" />
  <rect x="6" y="7" width="14" height="5" fill="#0a0a0c" />
  <rect x="22" y="7" width="8" height="5" fill="#c8303a" />
  <rect x="6" y="15" width="24" height="5" fill="#0a0a0c" />
  <rect x="6" y="23" width="10" height="6" fill="#0a0a0c" />
  <rect x="19" y="23" width="11" height="6" fill="#0a0a0c" />
</svg>
```

### 浅底反色标识（用于 `#efedef` 浅色区域）

```xml
<svg width="36" height="36" viewBox="0 0 36 36" fill="none" xmlns="http://www.w3.org/2000/svg">
  <rect width="36" height="36" fill="#040404" />
  <rect x="6" y="7" width="14" height="5" fill="#efedef" />
  <rect x="22" y="7" width="8" height="5" fill="#c8303a" />
  <rect x="6" y="15" width="24" height="5" fill="#efedef" />
  <rect x="6" y="23" width="10" height="6" fill="#efedef" />
  <rect x="19" y="23" width="11" height="6" fill="#efedef" />
</svg>
```

---

## 2. 色彩系统（严格对比度 ≥ WCAG AA / APCA Lc 75）

| 用途 | Token / 色值 | 使用约束 |
| :--- | :--- | :--- |
| 页面主底色 | `#0a0a0c` | 全局深色基底，区块间不做频繁换底交替 |
| 抬升卡片表面 | `#121315` | 卡片、表格容器、侧栏分组块 |
| 次级控件与输入框 | `#16161a` | 主操作按钮底色、子卡片、输入槽 |
| 细线边框 | `#222325` | 1px 实体描边（禁用虚线与大阴影堆叠） |
| 主文字 | `#faf8f9` | 标题、核心数值、激活导航 |
| 次级正文 | `#e5e5e4` | 段落正文、列表项说明 |
| 辅助文字 | `#d6d6d5` | 门户说明与次要指标标注 |
| 反色横幅 | `#efedef` / `#040404` | 收尾区块专属高对比反色条 |
| 品牌辉光 | `#c8303a` | **仅用作关键浏览器框背后的径向柔光**与 Logo 脉冲块，禁止铺满按钮与正文 |

### 状态色规范（仅在控制台内部业务数据与状态灯出现）

- 正常 / 在线：`#10b981`（Emerald）
- 警告 / 高风险 / 偏高：`#f59e0b`（Amber）
- 严重 / 逾期 / 伪双电 / 漏水：`#f43f5e`（Rose）
- 离线 / 未接入：`#64748b`（Slate）

---

## 3. 字体与排版尺度

- **唯一西文字体**：`Host Grotesk`（字重 `400` / `500` / `600`），中文回退 `"PingFang SC", -apple-system, BlinkMacSystemFont, sans-serif`。
- **展示大标题**：桌面端 `72~74px`（字重 `500`，行高 `1.03`，字距 `-0.03em`，禁用渐变字或局部变色强调）；移动端 `46~56px`。
- **区块标题**：`34~42px`（字重 `500`）。
- **正文基准**：`16px`；数字与表格列强制开启 `font-variant-numeric: tabular-nums`。

---

## 4. 形状与间距原则

- **锐角系统**：卡片（`.dcim-card`）、子卡片（`.dcim-subcard`）、按钮与徽章统一采用 **`0px` 直角**，保持工程图纸般的硬朗边界。
- **容器与留白**：门户最大内容宽 `1376px`（两侧边距 `24px`）；区块间距疏朗，桌面端顶部 `112~128px`、底部 `85px`。
