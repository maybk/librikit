# 发布指南

LibriKit 使用 GitHub Actions 统一编排 Rolling 预发布与正式版本发布；包管理器清单由 [`maybk/homebrew-tap`](https://github.com/maybk/homebrew-tap) 统一维护与同步。

## 相关文件

- [`ci.yml`](../../.github/workflows/ci.yml)：`main` 分支推送与 Pull Request 的三端质量与安全门禁，同时供发布工作流复用
- [`release-assets.yml`](../../.github/workflows/release-assets.yml)：正式版与 Rolling 共用的跨平台打包流水线（macOS / Windows / Linux）
- [`rolling.yml`](../../.github/workflows/rolling.yml)：每日定时或手动按需构建 `main` 分支 Rolling 预发布
- [`release.yml`](../../.github/workflows/release.yml)：`v*` 版本标签触发的正式 GitHub Release 发布、过期 Rolling 清理与 `maybk/homebrew-tap` 同步触发
- [`package_macos_dmg.sh`](../../scripts/package_macos_dmg.sh) 与 [`build/darwin/dmg/settings.py`](../../build/darwin/dmg/settings.py)：使用 `dmgbuild` 直接写入 `.DS_Store`、`Applications` 拖拽快捷方式、Retina `@1x/@2x` 引导背景图与卷标图标
- [`verify_macos_bundle.sh`](../../scripts/verify_macos_bundle.sh)：校验 macOS `.app` 清单、架构切片与目标系统版本
- [`smoke_windows_installer.ps1`](../../scripts/smoke_windows_installer.ps1)：校验 Windows NSIS 安装器静默安装、升级清理与卸载生命周期
- [`extract_pending_version.sh`](../../scripts/extract_pending_version.sh)：读取并校验 `CHANGELOG.md` 顶部唯一的待发布版本
- [`extract_release_notes.sh`](../../scripts/extract_release_notes.sh)：从 `CHANGELOG.md` 提取指定版本的更新内容
- [`render_release_notes.sh`](../../scripts/render_release_notes.sh)：渲染正式版与 Rolling 预发布的 GitHub Release 说明与三端下载表
- [`prepare_release.sh`](../../scripts/prepare_release.sh)：一键同步 `build/config.yml` 与 `CHANGELOG.md` 版本段落
- [`build/config.yml`](../../build/config.yml)：应用版本号唯一权威来源（`info.version`）
- [`CHANGELOG.md`](../../CHANGELOG.md)：正式版本与待发布版本更新记录

## 版本号管理

应用版本号统一在 `build/config.yml` 的 `info.version` 中维护：

- 桌面进程启动时直接从内嵌的 `build/config.yml` 读取版本号暴露给前端与「设置 → 关于」。
- 跨平台发布打包时自动运行 `wails3 task common:update:build-assets`，将 `build/config.yml` 中的版本号同步至 macOS `Info.plist`、Windows `info.json` / `wails_tools.nsh` / `manifest`、Linux `nfpm.yaml` 等平台清单。

## 本地打包构建

### macOS（支持 `arm64`、`amd64` 独立包与 `universal` 通用包）

```bash
# 打包 Apple Silicon (arm64) 独立应用包 -> bin/librikit-darwin-arm64.app
wails3 task darwin:package:arm64

# 打包 Intel (amd64 / x86_64) 独立应用包 -> bin/librikit-darwin-amd64.app
wails3 task darwin:package:amd64

# 打包双架构合一通用包 (Universal Binary) -> bin/librikit.app
wails3 task darwin:package:universal

# 打包当前架构的 DMG 安装包 -> bin/librikit.dmg
wails3 task darwin:package:dmg
```

构建完成后可通过 `lipo` 验证主程序架构：

```bash
lipo -archs bin/librikit.app/Contents/MacOS/librikit
```

本地打包默认对 `.app` 执行 ad-hoc 签名。未经 Apple Developer ID 签名与公证的分发包在首次下载打开时，可执行以下命令移除隔离属性：

```bash
xattr -dr com.apple.quarantine "/Applications/LibriKit.app"
```

### Windows（支持 `amd64` 与 `arm64` 独立构建及安装器）

```powershell
# 分别编译或打包 Windows amd64 与 arm64
wails3 task windows:build:amd64
wails3 task windows:build:arm64
wails3 task windows:package:amd64
wails3 task windows:package:arm64
```

### Linux（支持 `amd64` 与 `arm64`）

```bash
# 编译当前宿主架构的 bin/librikit
wails3 task linux:build

# 生成 .deb 安装包 -> bin/librikit.deb
wails3 task linux:create:deb

# 生成 .rpm 安装包 -> bin/librikit.rpm
wails3 task linux:create:rpm
```

## 自动化发布

普通 CI 同时作为 Rolling 和正式发布的质量门禁。Ubuntu 校验与 Linux 发行包固定在 `ubuntu-24.04` 构建，保持动态库运行基线一致。

- `ci.yml` 在 `main` push 和 Pull Request 上运行 Linux 全量门禁（前端、三端交叉 `go vet`、`golangci-lint` v2、`govulncheck`、竞态测试、编译与契约检查）、macOS / Windows 原生 Go 竞态测试及跨 Job 产物回环校验；被 Release / Rolling 复用时自动跳过与打包阶段重复的跨端测试，全程仅使用 `contents: read` 权限。
- `release-assets.yml` 拆分为 6 个并行 Job：macOS 使用 2 个 `macos-latest` Job，分别负责 `arm64` 构建与静态分析、竞态测试，以及 `amd64` / `universal` 共享构建打包；Windows `amd64` 与 `arm64` 分别在 `windows-latest` 与 `windows-11-arm` 原生构建、执行测试并通过 `smoke_windows_installer.ps1` 校验 NSIS 安装、升级与卸载；Linux `amd64` 与 `arm64` 分别在 `ubuntu-24.04` 与 `ubuntu-24.04-arm` 原生构建、执行竞态测试并通过 `xvfb` 验证应用启动。
- `rolling.yml` 每日 `05:17`（UTC+8）定时运行，也支持在 `main` 分支手动触发（可选 `force` 强制重打）。工作流取 `origin/main` 最新提交，复用已通过的 push CI（未通过或无记录时先运行 `ci.yml`），基于 `CHANGELOG.md` 顶部的 `## [x.y.z] - 未发布` 将内嵌版本构建为 `<version>-pre` 并发布至 `v<version>-pre`（资产命名为 `librikit-<version>-rolling-<12位SHA>-<platform>`）。
- `release.yml` 仅由 `vMAJOR.MINOR.PATCH` 标签触发（排除 `*-*` 预发布标签），要求标签版本与 `build/config.yml` 及带日期的 `CHANGELOG.md` 版本段落一致，且标签提交已包含在 `main` 分支中。
- 自动发布产物为 13 个平台安装包加 `SHA256SUMS.txt`（共 14 个文件）：
  - `librikit-<version>-macos-universal.dmg`
  - `librikit-<version>-macos-arm64.dmg`
  - `librikit-<version>-macos-amd64.dmg`
  - `librikit-<version>-windows-amd64-setup.exe`
  - `librikit-<version>-windows-amd64.zip`
  - `librikit-<version>-windows-arm64-setup.exe`
  - `librikit-<version>-windows-arm64.zip`
  - `librikit-<version>-linux-amd64.tar.gz`
  - `librikit-<version>-linux-amd64.deb`
  - `librikit-<version>-linux-amd64.rpm`
  - `librikit-<version>-linux-arm64.tar.gz`
  - `librikit-<version>-linux-arm64.deb`
  - `librikit-<version>-linux-arm64.rpm`
  - `SHA256SUMS.txt`

## 发布新版本

1. 同步版本配置与更新日志：
   ```bash
   wails3 task release:prepare
   ```
2. 运行全量本地检查：
   ```bash
   wails3 task check
   ```
3. 提交版本变更、创建附注标签并原子推送 `main` 与标签：
   ```bash
   version="$(sed -n 's/^[[:space:]]*version:[[:space:]]*"\([^"]*\)".*/\1/p' build/config.yml | head -n 1)"
   git commit -m "chore(release): v$version" -- build/config.yml CHANGELOG.md
   git tag -a "v$version" -m "LibriKit v$version"
   git push --atomic origin main "v$version"
   ```
4. 正式版公开后，`release.yml` 会通过 `workflow_dispatch` 自动触发 [`maybk/homebrew-tap`](https://github.com/maybk/homebrew-tap) 同步 Homebrew Cask、Scoop Bucket 与 WinGet 清单；如需手动同步，可执行：
   ```bash
   gh workflow run sync.yml -R maybk/homebrew-tap --ref main -f app=librikit
   ```

## 跨仓同步凭据

`release.yml` 仅向 `maybk/homebrew-tap` 发送 `workflow_dispatch` 触发信号，仅需目标仓库 `Actions: write` 权限（不需 `Contents: write`）；未配置时自动跳过，不影响正式版发布（完整架构与 App 创建见 [`homebrew-tap` 维护指南](https://github.com/maybk/homebrew-tap/blob/main/docs/guide/maintenance.md)）：

- **GitHub App（推荐，优先使用）**：配置仓库变量 `TAP_DISPATCH_APP_CLIENT_ID` 与密钥 `TAP_DISPATCH_APP_PRIVATE_KEY`。
- **Fine-grained PAT（备选）**：配置仓库密钥 `TAP_DISPATCH_TOKEN`。
