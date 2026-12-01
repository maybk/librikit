<div align="center">

<img src="build/appicon.png" alt="LibriKit Logo" width="108">

# LibriKit

<p>
  <strong>面向书籍与长篇文本的桌面工作台</strong><br>
  提供书籍整理、章节识别与阅读校对、文本清洗切分、多文件合并及批量处理，改动实时预览，支持 macOS、Windows 与 Linux
</p>

![Go](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)
![Wails](https://img.shields.io/badge/Wails-v3-DF0000?logo=go&logoColor=white)
![Vue](https://img.shields.io/badge/Vue-3.5+-4FC08D?logo=vuedotjs&logoColor=white)
![TypeScript](https://img.shields.io/badge/TypeScript-6.0+-3178C6?logo=typescript&logoColor=white)
![Vite+](https://img.shields.io/badge/Vite+-1.8+-646CFF?logo=vite&logoColor=white)
![macOS](https://img.shields.io/badge/macOS-13.3+-000000?logo=apple&logoColor=white)
![Windows](https://img.shields.io/badge/Windows-10%2F11-0078D6?logo=windows&logoColor=white)
![Linux](https://img.shields.io/badge/Linux-GTK4-FCC624?logo=linux&logoColor=black)

</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="screenshot/Screenshot_2.png">
    <source media="(prefers-color-scheme: light)" srcset="screenshot/Screenshot_1.png">
    <img src="screenshot/Screenshot_1.png" alt="LibriKit 工作台章节识别与阅读校对">
  </picture>
</p>

<details>
  <summary>查看更多界面截图</summary>
  <img src="screenshot/Screenshot_3.png" alt="LibriKit 全部书籍大厅">
  <img src="screenshot/Screenshot_4.png" alt="LibriKit 文本清洗对比与规则面板">
  <img src="screenshot/Screenshot_5.png" alt="LibriKit 多文件合卷成书">
  <img src="screenshot/Screenshot_6.png" alt="LibriKit 预设库与实时规则测试">
</details>

---

## 📦 下载与安装

### 包管理器安装

**Homebrew（macOS / Linux）**

```bash
brew install --cask maybk/tap/librikit
```

**Scoop（Windows）**

```powershell
scoop bucket add maybk https://github.com/maybk/homebrew-tap
scoop install maybk/librikit
```

<!-- WinGet 官方源 PR 待合入后启用
**WinGet（Windows）**

```powershell
winget install maybk.LibriKit
```
-->

### 手动下载

预编译安装包与 `SHA256SUMS.txt` 校验文件可从 [GitHub Releases](https://github.com/maybk/librikit/releases) 下载（安装后支持在应用内检查并一键更新）：

- **macOS**：`Universal` / `arm64` / `amd64`（`.dmg`）
- **Windows**：`amd64` / `arm64`（`-setup.exe` 安装程序、`.zip` 便携包）
- **Linux**：`amd64` / `arm64`（`.deb`、`.rpm`、`.tar.gz`）

macOS 手动安装 `.dmg` 后若提示无法验证开发者，可执行：

```bash
xattr -dr com.apple.quarantine "/Applications/LibriKit.app"
```

## ✨ 功能特性

### 🎯 核心功能

- **书库管理与书目整理** - 拖入单本、多本文件或目录直接导入书库并保存副本，不修改原文件；自动整理书名作者、归类题材与检索编辑，删书前提供确认保护
- **章节识别、编辑与目录校对** - 自动检测编码与多级目录，支持阅读/文本/编辑三模式与自动保存、目录右键删章、书内回收站恢复、合章拆章与结构诊断
- **文本清洗与实时预览** - 支持清洗对比与一键应用清洗、章节过滤、多种切分模式、独立目录（TOC）生成与命名模板，改动实时预览输出结构
- **多文件合卷成书** - 拖入多个文件或目录自动自然排序、拖拽调序、逐文件覆盖编码并预览标题注入，一键合卷并转入工作台精校
- **预设库与批量流水线** - 统一管理识别规则、清洗方案、命名模板与处理配方，支持规则实时测试、Legado 规则导入导出及并发批处理

### 🎨 用户体验

- **融合顶栏标签切换** - 在全部书籍大厅与当前打开的书籍间无缝切换，完整保留校对会话状态
- **专注阅读与可收起面板** - 原文与阅读排版一键切换，右侧处理步骤面板支持折叠收起，大小窗口皆可从容校对
- **任务中心与产物定位** - 集中追踪导出与批量任务进度，支持随时取消、失败重试与一键在文件管理器中定位输出文件
- **原生桌面与多主题体验** - 三端融合标题栏、浅色/深色主题与多套主题色、中英文实时切换、系统托盘常驻与应用内一键更新

### 🔧 技术特性

- **原生 Go 确定性内核** - 内置自包含的 `libricore` 文本处理引擎，零外部运行依赖，相同输入与规则始终输出一致结果
- **零拷贝与流式处理** - UTF-8 大文件原地建索引不复制，非 UTF-8 仅流式转码一次，大文本加载与参数重算保持低内存高响应
- **沙箱写入与原书保护** - 严格只读原书、绝不静默覆盖源文件；所有导出经受限目录沙箱暂存并原子落盘，防范路径穿越与半写入
- **本地处理与日志脱敏** - 文本解析、校对与导出默认在本机执行，配置与日志保存于 `~/.librikit/` 并自动遮蔽路径中的用户名等敏感信息

## 🖥️ 支持平台

- **macOS** - macOS 13.3（Ventura）及以上，提供 `Universal`、`arm64`（Apple Silicon）与 `amd64`（Intel）安装包
- **Windows** - Windows 10 / 11，提供 `amd64`（x64）与 `arm64` 安装程序及便携包
- **Linux** - 基于 `GTK4` + `WebKitGTK 6.0` 的主流发行版（`amd64` / `arm64`，提供 `.deb`、`.rpm` 与 `.tar.gz` 安装包）

## 🚀 快速开始

本地开发需要 Go 1.27+、Node.js 26.5+、pnpm 以及 [Wails v3 CLI](https://v3.wails.io/quick-start/installation/)：

```bash
pnpm --dir frontend install --frozen-lockfile
wails3 dev
```

## 🏗️ 技术架构

### 核心技术栈

- **Wails v3** - 跨平台桌面应用框架
- **Go 1.27+** - 纯 Go 文本处理内核 `libricore` 与桌面宿主服务
- **Vue 3.5 + TypeScript 6.0 + Tailwind CSS v4 + Vite+** - 桌面工作台界面

```text
Vue 前端 -> Wails bindings -> internal/api -> internal/service -> libricore
```

## 📚 项目文档

- [项目概览与目录结构](./docs/guide/overview.md)
- [设计语言与页面布局规范](./docs/guide/design-system.md)
- [配置说明](./docs/guide/configuration.md)
- [开发与构建](./docs/guide/development.md)
- [发布指南](./docs/guide/release.md)
- [更新日志](./CHANGELOG.md)

## ⚠️ 免责声明

1. **合规使用** - 请仅在遵守当地法律法规及版权规定的前提下处理您拥有合法权限的书籍与文档。
2. **数据隐私** - 文本解析与导出默认在本机完成，配置、预设与运行日志保存于 `~/.librikit/`，不会主动向外部服务器上传文档或用户数据。
3. **使用风险** - 建议在批量处理重要文稿前做好原文件备份；因误操作或覆盖策略设置导致的任何直接或间接损失，开发者不承担责任。

---

<div align="center">
  <p>如果这个项目对您有帮助，请给个 ⭐️ 支持一下！</p>
</div>

[![Star History Chart](https://api.star-history.com/svg?repos=maybk/librikit&type=Date)](https://www.star-history.com/#maybk/librikit&Date)
