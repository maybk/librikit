# 开发与构建

## 环境要求

| 组件 | 要求 |
| --- | --- |
| Go | `>= 1.27.4` |
| Wails CLI | Wails v3，版本与 `go.mod` 及 `frontend/package.json` 中的 `@wailsio/runtime` 保持一致 |
| Node.js / pnpm / Vite+ | Node.js `>= 26.5.0`，使用 `pnpm` 与内置 `vite-plus` (`vp`) 工具链 |
| 静态与漏洞扫描（可选） | `golangci-lint` v2、`govulncheck`（未预装时由 `wails3 task lint` / `check:go` / `check` 自动通过 `go run` 执行） |
| 操作系统 | Windows `10/11`、macOS `13.3+`（需 Xcode Command Line Tools）或 Linux（需 `GTK4` / `WebKitGTK 6.0`） |

## 本地开发

首次检出仓库后安装前端依赖：

```bash
pnpm --dir frontend install --frozen-lockfile
```

在仓库根目录启动完整桌面开发环境：

```bash
wails3 dev
```

单独启动前端浏览器预览（仅调试界面布局与样式）：

```bash
pnpm --dir frontend run dev:preview
```

## 格式、分析与测试

日常检查统一通过 `wails3 task` 执行：

```bash
wails3 task fmt             # 格式化全部 Go 与前端源码
wails3 task lint            # 前端检查 + go vet + golangci-lint v2 + govulncheck
wails3 task test            # 前端单测 + Go 竞态单测
wails3 task check           # 完整质量门禁（格式、扫描、单测、前端构建、发布契约与空白检查）
wails3 task check:frontend  # 仅前端质量门禁（格式、扫描、类型检查、单测与生产构建）
wails3 task check:go        # 仅 Go 质量门禁（gofmt、go vet、golangci-lint v2、govulncheck 与竞态单测）
```

按需采样 10 MiB / 200 MiB TXT 流水线性能基准：

```bash
go test ./libricore/pipeline -run '^$' -bench '^BenchmarkDocumentPipeline$' -benchmem -benchtime=1x
```

## 平台文件命名

文件名表达包内职责，同一职责使用相同基名，原生实现以 `_darwin.go`、`_linux.go`、`_windows.go` 结尾；仅在三端底层系统调用或平台入口不统一时按平台后缀拆分：`_unix.go` 表示 Unix 共用实现，`_purego.go` 表示无 CGO 纯 Go 动态库桥接实现，`_other.go` 表示其他平台的默认实现，`_unsupported.go` 表示不支持的平台入口。

## 绑定生成与桌面构建

当 `internal/api` 的导出方法或数据结构发生变化时，重新生成前端 TypeScript 绑定：

```bash
wails3 generate bindings -clean=true -ts -i
```

构建当前宿主机架构的生产二进制或应用包：

```bash
wails3 build
wails3 package
```

## 交付检查

1. **架构与文件边界红线**：确认 `libricore/**` 未导入 `librikit/internal/**` 或 Wails，仅 `internal/api` 与 `internal/app` 导入 Wails，`internal/redact` 零内部依赖，`internal/logging` 仅依赖 Go 标准库与 `internal/redact`，`internal/api` 未直接执行文件 I/O；手写 Go 文件满足单文件行数上限（源码 `<= 500` 行、测试 `<= 800` 行）与职责命名门禁。
2. **全量质量门禁**：运行 `wails3 task check`（覆盖格式、静态与漏洞扫描、前后端单测、前端构建、发布契约与空白检查）。
3. **绑定、窗口或构建改动**：运行 `wails3 build` 确认桌面程序与内嵌前端资源完整编译通过。
4. **配置、目录、命令或用户可见变化**：同步更新 `README.md`、`docs/guide/*`、对应目录 `README.md` 或 `CHANGELOG.md` 顶部的 `未发布` 段落。
