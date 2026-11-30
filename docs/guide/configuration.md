# 配置说明

## 本地数据目录

LibriKit 将本地设置、预设与配方、临时缓存与运行日志保存在用户主目录下的 `~/.librikit/`：

```text
~/.librikit/
├── settings.json              # 通用、默认输出与外观设置
├── books/                     # 受管书库（每书独立目录，含 book.json、outline.json、recipe.json、raw/、chapters/、baselines/ 与 trash/）
├── state/
│   └── output-dirs.json       # 近期输出根目录记录（用于目标目录权限边界校验）
├── tasks.json                 # 任务历史记录（最多保留 500 条终态记录）
├── presets/                   # 用户预设与内置预设启停覆盖
├── cache/                     # 临时导出快照与转码缓存（启动时自动清理超过 24 小时的残留）
└── logs/
    └── librikit.log           # 结构化运行日志（按大小自动轮转）
```

配置文件通过同目录临时文件原子写入，权限仅限当前用户读写（Unix `0600` / Windows Protected DACL）；启动时若检测到 `settings.json` 损坏，会自动备份为 `settings.json.corrupt-<timestamp>` 并恢复默认设置。

## 应用设置模型 (`settings.json`)

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| 界面语言 (`language`) | `system` | `system`（跟随系统）、`zh-CN`（简体中文）、`en-US`（English） |
| 关闭窗口 (`closeAction`) | `tray` | `tray`（最小化到托盘）或 `quit`（直接退出） |
| 输出目录 (`defaultOutput`) | `{ mode: "beside" }` | `beside`（源文件同目录）或 `custom`（自定义目录） |
| 冲突策略 (`conflict`) | `rename` | `rename`（自动重命名）或 `overwrite`（覆盖已有文件） |
| 默认配方 (`defaultRecipe`) | `builtin:default` | 打开文件或批量处理时默认选用的配方 ID |
| 并发任务数 (`taskConcurrency`) | `2` | 并发执行的后台任务数（`1..4`） |
| 外观模式 (`theme`) | `system` | `system`（跟随系统）、`light`（浅色）、`dark`（深色） |
| 品牌主题色 (`accent`) | `kit` | `kit`（深钴蓝）、`pine`（松烟青）、`ink`（素墨） |
| 自动检查更新 (`autoCheckUpdate`) | `true` | 启动后静默检查 GitHub 最新正式版本 |
| 已跳过更新版本 (`skippedUpdateVersion`) | `""` | 已忽略的更新版本号（抑制红点与托盘新版本提示，保留手动更新入口） |
| 调试日志 (`debugLogging`) | `false` | 实时切换日志级别至 `DEBUG`（不记录正文内容） |

## 日志与脱敏

桌面端采用统一结构化脱敏日志（`internal/logging` + `internal/redact`），默认记录 `INFO` 及以上事件；开启「设置 → 通用 → 调试日志」可实时切换为 `DEBUG`。日志写入前自动遮蔽路径中的用户名与凭据，可在「设置 → 通用 → 日志与诊断」打开本地日志目录，或在「设置 → 关于」查看并复制数据目录路径。

## 处理限制与行为说明

- 单文件默认支持最大 2 GB、800 万行；Markdown 语法解析支持最大 64 MB 或 100 万行，超出时建议拆分或转为 TXT 处理。
- 受管书库单章编辑上限为 512 KB 或 10,000 行；超过阈值时可切换至「文本」模式按行拆章或重新调整识别规则后再编辑。
- 预览展示计划文件名；使用「自动编号避让」时，正式导出遇到同名文件会自动顺延编号，Markdown 独立目录同步指向实际生成的文件。
- 后台任务按提交时的受管书籍快照（或批处理源文件状态）隔离执行；导出目标路径禁止落入 `~/.librikit/books/` 受管书库目录。
