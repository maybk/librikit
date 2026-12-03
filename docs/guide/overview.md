# 项目概览与目录结构

LibriKit 是基于 Wails v3、Go 与 Vue 3 + TypeScript + Vite+ 构建的跨平台（macOS / Windows / Linux）书籍与长篇文本桌面工作台，提供书籍整理、章节识别与阅读校对、文本清洗切分、多文件合并及批量处理，内置纯 Go 文本处理内核 `libricore`。

## 架构

```text
Vue 前端 -> Wails bindings -> internal/api -> internal/service -> libricore
```

| 模块 | 职责 | 边界约束 |
| --- | --- | --- |
| [`frontend/src`](../../frontend/src/README.md) | 桌面工作台界面、Pinia 状态管理、Vue Router 路由、双语词典与设置页面 | 不直接读写本地文件，不直接调用 Wails 绑定 |
| [`internal/app`](../../internal/app/README.md) | 应用启动装配、静态资源 CSP 响应头中间件、主窗口与独立更新窗口、系统菜单栏、系统托盘、文件拖放与事件桥接 | 不承载文本处理或配置校验逻辑 |
| [`internal/api`](../../internal/api/README.md) | 暴露给前端的 Wails 服务薄适配层 | 负责参数转发、系统对话框调起与外部链接白名单校验 |
| [`internal/service`](../../internal/service/README.md) | 桌面用例编排、启动恢复与临时/快照清理，协同书库、设置、会话、任务与预设 | 不导入 Wails |
| [`internal/library`](../../internal/library/README.md) | 受管书库目录存储、按章文本持久化、目录编辑/拆并/删章回收站、全书清洗与导出快照冻结 | 不导入 Wails |
| [`internal/session`](../../internal/session/README.md) | 活跃书籍会话与输出计划缓存管理、LRU 淘汰与防抖取消 | 不导入 Wails |
| [`internal/task`](../../internal/task/README.md) | 1..4 并发任务队列、五态状态机、受管书库冻结导出快照、索引/详情分离持久化与节流进度推送 | 不导入 Wails |
| [`internal/preset`](../../internal/preset/README.md) | 四类预设管理、内置只读覆盖、引用完整性检查、规则实时测试与导入导出 | 不导入 Wails |
| [`internal/settings`](../../internal/settings/README.md) | 应用偏好设置（`config/settings.json`）模型、校验、原子持久化与损坏备份恢复 | 仅依赖 `storage` 与 `apperr` |
| [`internal/platform`](../../internal/platform/README.md) | 三端打开目录、在文件管理器中显示与默认程序打开 | 不依赖 Wails |
| [`internal/apperr`](../../internal/apperr/README.md) | 桌面端统一结构化错误契约（错误码、细分原因与参数） | 汇总内核错误码与外层业务错误码，不包含多语言词典 |
| [`internal/i18n`](../../internal/i18n/README.md) | 三端系统语言探测、后端双语词典与出站错误/托盘本地化 | 在后端出站边界填充本地化文本，不与前端共享词典文件 |
| [`internal/logging`](../../internal/logging/README.md) | 统一结构化脱敏 `slog.Handler`、动态日志级别与防符号链接轮转写入 | 仅依赖 Go 标准库与 `internal/redact` |
| [`internal/redact`](../../internal/redact/README.md) | 结构化键值、JSON、HTTP 认证头、URI 凭据与三端用户路径敏感信息脱敏 | 零内部依赖 |
| [`internal/storage`](../../internal/storage/README.md) | `~/.librikit` 五域目录布局、私有原子写入、跨目录原子替换、三端权限收紧与日志有界读取 | 仅依赖标准库、`golang.org/x/sys` 与 `internal/redact` |
| [`internal/update`](../../internal/update/README.md) | 官方版本更新检查、安装形态识别、镜像加速下载、SHA-256 校验与三端自更新 | 严格校验官方白名单，Scoop、Linux 系统包及只读路径仅引导手动下载 |
| [`libricore`](../../libricore/README.md) | 纯 Go 章节感知长文本处理内核 | 严禁引用 `librikit/internal/**` 或 Wails |

## 目录结构

```text
librikit/
├── main.go                    # Wails 桌面应用入口
├── libricore/                 # 独立纯 Go 章节感知长文本处理内核
├── internal/
│   ├── api/                   # Wails 绑定服务（Settings / System / Update / Workbench / Merge / Task / Preset）
│   ├── app/                   # 窗口配置、系统托盘与生命周期装配
│   ├── apperr/                # 桌面端统一结构化错误契约
│   ├── i18n/                  # 三端系统语言探测与后端多语言词典
│   ├── library/               # 受管书库归档、按章编辑、回收站与全书清洗持久化
│   ├── logging/               # 结构化脱敏日志与跨平台轮转写入器
│   ├── platform/              # 三端目录打开与文件定位封装
│   ├── preset/                # 四类预设库、规则测试与导入导出
│   ├── redact/                # 零依赖敏感信息脱敏器
│   ├── service/               # 应用初始化、设置、会话、任务与系统服务编排
│   ├── session/               # 工作台会话管理与校对状态维护
│   ├── settings/              # 设置持久化与校验
│   ├── storage/               # 目录路径、私有原子写入、权限收紧与日志读取
│   ├── task/                  # 并发任务调度与历史持久化
│   └── update/                # 版本检查、SHA-256 校验与应用内自更新
├── assets/
│   ├── brand/                 # 品牌母版与图标生成参数
│   └── icons/                 # 窗口与三端托盘内嵌图标
├── frontend/                  # Vue 3 + TypeScript + Vite+ 前端工程
├── build/                     # Wails 构建配置、平台图标与打包脚本
├── scripts/                   # 构建打包、版本发布与 CI 回归测试脚本
├── docs/                      # 架构、配置、设计、交互、开发与发布指南
├── CHANGELOG.md               # 版本更新日志
├── .golangci.yml              # Go 静态分析与安全扫描配置
└── Taskfile.yml               # 根级开发、检查与打包任务入口
```
