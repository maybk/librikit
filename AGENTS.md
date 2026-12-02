# LibriKit

LibriKit 是基于 Wails v3、Go 与 Vue 3 + TypeScript + Vite+ 构建的跨平台（macOS / Windows / Linux）书籍与长篇文本桌面工作台，提供书籍整理、章节识别与阅读校对、文本清洗切分、多文件合并及批量处理，内置纯 Go 文本处理内核 `libricore`。

## 架构与模块边界

依赖方向固定为：

- 桌面进程：`main.go -> internal/app -> Vue 前端 <-> Wails bindings -> internal/api -> internal/service -> internal/library | internal/session | internal/task | internal/preset | internal/settings | internal/platform | internal/storage | internal/logging | internal/redact | internal/apperr | internal/i18n | internal/update | libricore`
- 独立处理内核：`libricore/**` **严禁**引用 `librikit/internal/**` 或 Wails；支持独立导入和跨平台编译。
- Wails 边界：仅 `internal/app` 与 `internal/api` 可导入 `github.com/wailsapp/wails/v3/...`，其他 `internal/*` 包与 `libricore/**` 严禁依赖 Wails。

各模块职责：

- `libricore`：纯 Go 章节感知长文本处理内核，涵盖文档建模、编码识别与行索引、章节大纲与诊断、处理方案（`Recipe`）、文本清洗、过滤、切分、合并、格式编解码、命名、沙箱原子发布与统一流水线子包。
- `internal/apperr`：桌面端统一结构化错误契约，汇总内核错误码与外层业务错误码。
- `internal/i18n`：三端系统语言探测与后端多语言词典，在出站边界将错误、系统托盘与原生对话框标题渲染为本地化文本。
- `internal/logging`：结构化脱敏 `slog.Handler`、动态日志级别控制与跨平台防符号链接轮转写入器（仅依赖标准库与 `internal/redact`）。
- `internal/redact`：零内部依赖的结构化键值、JSON、HTTP 头、URI 与用户路径敏感信息脱敏。
- `internal/storage`：统一管理 `~/.librikit` 目录路径、私有原子写入、目录原子替换、三端文件权限收紧、防符号链接有界读取与跨轮转日志脱敏读取。
- `internal/library`：受管书库（`~/.librikit/books/<bookId>/`）导入归档、按章文本持久化、目录改名/拆章/并章/删章回收站、全书清洗落盘、受影响检查重切与导出快照冻结。
- `internal/platform`：三端目录打开、文件定位（Reveal）与默认程序打开封装，不依赖 Wails。
- `internal/settings`：应用通用与外观设置（`settings.json`）的校验、原子读写与损坏备份恢复。
- `internal/session`：活跃书籍会话与输出规划预览缓存管理（LRU 淘汰与并发取消）。
- `internal/task`：1..4 并发任务队列、五态状态机、持久化历史与节流进度推送。
- `internal/preset`：四类预设管理、内置只读覆盖、引用完整性检查、规则实时测试与导入导出。
- `internal/update`：官方版本更新检查、镜像加速下载、SHA-256 校验、三端原地自更新回滚与重启交接。
- `internal/service`：桌面端应用编排，协调启动初始化、缓存清理、设置、会话、任务、预设、目录操作与退出流程。
- `internal/api`：Wails 服务薄适配层，仅做参数转发与跨包编排；领域逻辑与文件 I/O 下沉至对应 `internal/*` 子包。
- `main.go` 与 `internal/app`：应用装配、三端融合标题栏窗口、固定托盘常驻、单实例拉起、文件拖放与全局事件推送。

## 常用命令

在项目根目录执行：

```bash
pnpm --dir frontend install --frozen-lockfile
wails3 task fmt              # 格式化全部 Go 与前端源码
wails3 task lint             # 前端检查 + go vet + golangci-lint v2 + govulncheck
wails3 task test             # 前端单测 + Go 竞态单测
wails3 task check            # 完整本地门禁（格式、扫描、单测、前端构建、发布契约与空白检查）
wails3 task check:frontend   # 仅前端门禁（格式、扫描、类型检查、单测与构建）
wails3 task check:go         # 仅 Go 门禁（gofmt、go vet、golangci-lint v2、govulncheck 与竞态单测）
wails3 task release:prepare  # 同步 build/config.yml 与 CHANGELOG.md 准备正式发版
```

## 修改与安全规则

1. 未经明确要求，不执行 `git commit`、`git push`、切换分支或改写 Git 历史；保留现有改动，不顺带重构无关代码。
2. 禁止硬编码或泄露任何敏感凭据；本机日志强制遮蔽凭据与路径中的用户名。
3. 持久化文件（设置、预设、任务历史与导出文本）必须使用原子写盘，防止半写入或静默覆盖；单文件与批处理输出必须校验路径穿越与覆盖策略。
4. 三端（macOS / Windows / Linux）保持对等完整实现；跨平台逻辑通过可移植测试与交叉编译静态验证，原生 GUI 与文件系统行为通过真机验收。
5. 应用版本号以 `build/config.yml` 中的 `info.version` 为唯一权威来源，打包时由 `wails3 task common:update:build-assets` 同步至各平台清单。
6. 保留 `build/` 下 Wails 官方模板预留目录与任务。
7. 修复缺陷需先补充复现测试，完成后运行 `go test -race ./...` 与 `go vet ./...`；涉及 Wails 绑定、窗口或构建配置变更时须运行 `wails3 build`。
8. 仅对 `main.go`、`internal/`、`libricore/` 下的 `.go` 设行数上限：源码 `<= 500` 行，`*_test.go` `<= 800` 行（豁免 `// Code generated ... DO NOT EDIT.` 生成文件与 `testdata/`；其余目录与后缀不限）。超限时同包按职责拆分，测试按场景拆分并将大夹具迁入 `testdata/`；不额外拆包或加无意义 `interface`，禁止删注释、压行或使用无语义命名（如 `extra_test.go`、`*_2.go`）。

## 文档维护

- `README.md` 只保留项目入口、下载安装、功能特性、支持平台、快速开始、技术架构、文档链接与免责声明。
- 稳定架构、配置、开发和发版说明放在 `docs/guide/`，排错过程和阶段性方案不写入长期指南。
- 目录 `README.md` 遵循单层局部索引原则：仅列出直接文件与子目录（每项独立成行、不跨层展开、不列测试文件），简述职责、边界与开发规范，不枚举具体函数、方法或常量名（核心契约、协议机制与通用约定除外）；专属验证按需补充，前端通用命令集中维护在入口 README 与开发、测试指南。
- 修改配置规则、目录职责、安全边界、命令或构建产物时，同步更新 `docs/guide/*` 与对应目录 `README.md`。
- 每次完成用户可见的新增、变更或修复时，同步更新 `CHANGELOG.md` 顶部的待发布版本（`## [X.Y.Z] - 未发布`）；只记录相对上一正式版的最终净变化，不记录中间调试过程。
- 未明确要求正式发布时，只维护待发布版本，不修改正式版本号、正式日期和已发布版本，也不创建标签或 Release。
