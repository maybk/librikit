# 本地数据目录布局与持久化设计指南

本文沉淀一套面向跨平台本地应用（桌面端 / CLI，覆盖 macOS / Windows / Linux）的内部文件布局、崩溃一致性与生命周期管理参考规范。设计吸收了 XDG Base Directory Specification（v0.8）、macOS / Windows 官方目录约定、`CACHEDIR.TAG` 规范及文件系统崩溃一致性研究，同时可直接复用于其他本地优先项目；LibriKit 的具体目录清单与配置项见 [`configuration.md`](./configuration.md)。

---

## 1. 核心原则

1. **按价值与生命周期分域**：将用户配置、不可再生资产、内部运行状态、瞬态临时文件与运行日志彻底隔离，避免高价值数据与易失临时文件混杂。
2. **业务目录保持纯净**：正式数据目录只存放已发布的有效实体；构造暂存、事务日志与临界区备份全部下沉到独立域，不产生 `.tmp` / `.staging` / `.backup` 杂物。
3. **同卷原子与故障自愈**：临时工作区与持久化数据位于同一挂载卷，确保原子 `rename` 与硬链接零拷贝可用；所有关键写盘具备崩溃后按磁盘实态自愈的能力。
4. **确定性清理而非时间猜测**：用进程级临时沙箱与引用集合替代粗粒度 TTL 定时清理，兼顾快速回收空间与并发安全。
5. **默认私有与防逃逸**：内部数据仅当前用户可读写；所有路径段标识符采用白名单校验，所有读写与清理操作拒绝跟随符号链接或重解析点。

---

## 2. 根路径选型：OS 原生分域 vs 单根集中

选择数据根目录前，先区分**应用内部数据**（配置、受管库、索引、缓存、日志）与**用户显式文档**（导出成品，应由用户决定路径）。应用内部数据有两种主流顶层方案：

| 维度 | OS 原生分域（XDG / Library / AppData） | 单根集中（如 `~/.<app>/`） |
| :--- | :--- | :--- |
| **Linux** | `$XDG_CONFIG_HOME` / `$XDG_DATA_HOME` / `$XDG_STATE_HOME` / `$XDG_CACHE_HOME` | `~/.<app>/` 内部分五域 |
| **macOS** | `~/Library/Application Support` / `Caches` / `Logs` | `~/.<app>/` 内部分五域 |
| **Windows** | `%APPDATA%`（漫游配置） / `%LOCALAPPDATA%`（本地数据与缓存） | `%USERPROFILE%\.<app>\` 内部分五域 |
| **优势** | 贴合系统备份排除（如 macOS `Caches`）、企业漫游策略与商店沙箱（App Store / Flatpak） | 三端路径心智统一、支持整包备份/迁移、保证临时区与数据区**同卷**（可原子 `rename` 与硬链接） |
| **代价** | 同一应用分散在 3–4 个隐藏目录；系统 `/tmp` 或独立缓存盘常与数据异卷 | 需由应用自行维护内部分域、临时目录回收、目录权限与备份/索引排除 |
| **适用场景** | 强沙箱分发应用、需区分 Windows 域漫游与本地缓存的应用 | 跨平台开发工具、知识库/文库工作台、需大文件同卷原子替换或一键「打开数据目录」的应用 |

> **关键结论**：顶层选型取决于分发形态与同卷要求，但**内部五域语义划分**在两种方案下完全通用——采用 OS 原生分域时，将五域分别映射到各平台标准目录即可；采用单根集中时，在根目录下建立以下五域子目录。

---

## 3. 通用五域目录模型

参考 XDG v0.8 将易变状态（`state`）从高价值数据（`data`）中拆分的实践，并结合桌面应用「一键打开日志排错」的高频诉求，推荐采用五域结构：

```text
<app-root>/
├── config/                    # 用户配置与预设（低频变更、可人工阅读/备份/跨机同步）
│   ├── settings.json
│   └── presets/
├── data/                      # 核心不可再生业务资产（LibriKit 中具名为 books/）
│   └── <entityId>/            # 每实体独立子目录；仅含正式已发布内容，可选子目录按需懒创建
├── state/                     # 跨重启保留但非核心资产的内部运行状态（不应跨机盲目同步）
│   ├── <queue>/
│   │   ├── index.json         # 轻量摘要索引（供启动与列表 O(1) 读取）
│   │   └── items/<id>.json    # 单条完整详情（按需锁外读写）
│   ├── snapshots/             # 后台任务冻结快照（优先同卷硬链接，终态即删）
│   ├── journals/              # 目录级原子替换 WAL 与临界区旧版本备份
│   └── recent-*.json          # 近期路径、窗口状态等辅助索引
├── tmp/                       # 可随时丢弃的瞬态工作区（与 data/ 同卷，避免 /tmp 异卷或 tmpfs 爆满）
│   └── run-<runId>/           # 按进程实例隔离（UUIDv7 等唯一标识）
│       ├── scratch/           # 编解码、合并等瞬态中间文件
│       └── staging/           # 新实体或替换版本的完整构建暂存目录
└── logs/                      # 结构化脱敏运行日志（按大小自动轮转）
    └── <app>.log
```

### 五域治理矩阵

| 域 | 典型内容 | 可跨机同步 / 备份 | 删空后影响 | 清理策略 |
| :--- | :--- | :--- | :--- | :--- |
| `config/` | 设置、自定义规则、配方预设 | 强烈建议备份/同步 | 回退默认设置 | 仅用户触发；损坏时带时间戳备份并重置 |
| `data/` | 受管实体、不可变原件归档、编辑正文 | 强烈建议备份 | **数据丢失** | 仅用户显式删除；空可选子目录（如 `trash/`、`baselines/`）懒创建、清空即删 |
| `state/` | 队列索引与详情、活跃快照、替换 WAL | 可选（通常仅本机有效） | 丢失历史记录与断点 | 有界历史裁剪 + 启动先恢复 WAL 后清扫孤儿 |
| `tmp/` | 转码缓存、导出/替换构建暂存 | **禁止备份** | 无影响（非运行期） | 进程优雅退出即删自身 `run-<runId>`；启动立即清扫历史 `run-*` |
| `logs/` | 诊断与错误日志 | **无需备份** | 无影响 | 固定单文件大小与轮转份数上限 |

**实体目录设计建议（`data/<entityId>/`）**：

- **原件不可变并保留语义后缀**：归档源文件放入只读语义目录（如 `raw/original.<ext>`）并记录校验和，绝不原地覆写外部用户文件。
- **元数据与大内容分离**：列表摘要与结构索引存于小型 JSON，大体积正文或二进制块按子项独立存储，避免单次局部编辑触发全实体重写。
- **可选子目录按需懒创建**：回收站（`trash/`）、差异基线（`baselines/`）等仅在首次产生数据时创建，清空后移除空目录，减少 inode 与目录扫描噪声。

---

## 4. 生命周期、启动恢复与退出顺序

当目录布局引入事务日志、活跃快照与进程临时区时，**操作顺序本身就是正确性契约**。

### 启动恢复顺序（不可颠倒）

```mermaid
flowchart LR
    A["1. 初始化五域与权限"] --> B["2. 恢复 WAL 与加载状态索引"]
    B --> C["3. 清理孤儿快照与历史 tmp/run-*"]
    C --> D["4. 启动后台任务调度器"]
```

1. **先恢复 WAL，再清扫 `tmp/run-*`**：未完成的目录替换事务可能引用旧进程 `tmp/run-<old>/staging/` 状态；必须先完成全部 journal 自愈，再删除旧 `run-*` 目录。
2. **损坏降级时保留现场**：若状态索引（如 `index.json`）损坏被备份或加载失败，**不得**执行孤儿详情与孤儿快照清扫，防止误删尚可排查恢复的数据。
3. **构造期保护（In-Flight Guard）**：若启动清理在后台协程异步运行，与用户并发提交的新任务之间须通过内存引用表保护正在冻结中的快照，避免误删“尚未写入索引”的新快照。
4. **优雅退出门禁**：退出时必须先停止并等待全部后台 worker 安全排空，**确认排空成功后再删除当前进程的 `tmp/run-<runId>/`**；若关闭超时仍有 worker 运行，保留目录交由下次启动清理，防止运行时脚下抽板。

---

## 5. 崩溃一致性与持久化模式

文件系统研究（Pillai et al., OSDI '14）表明，不同文件系统对未显式刷盘的写操作重排行为差异极大。本地应用只需稳定复用以下三种模式即可覆盖绝大多数场景：

### 5.1 单文件原子写

严禁使用 `O_TRUNC` 或原地覆盖写入配置、索引与元数据，统一采用：

```text
同目录创建临时文件 -> 顺序写入 -> Sync 文件数据 -> 关闭句柄 -> 收紧权限 -> 原子重命名覆盖 -> Sync 父目录
```

- **Windows 差异**：使用 `MoveFileExW(MOVEFILE_REPLACE_EXISTING | MOVEFILE_WRITE_THROUGH)` 并配瞬时占用退避重试（应对杀毒软件/索引器短锁）；在重命名前收紧目标权限可消除权限暴露窗口；Windows 上对只读目录句柄调用 `FlushFileBuffers` 会返回 `ERROR_ACCESS_DENIED`，持久性由 `WRITE_THROUGH` 保障。
- **损坏容错**：读取设置、索引等单一 JSON 时强制校验字节上限并剥离 UTF-8 BOM；解析失败或超限时重命名为 `*.corrupt-<timestamp>` 保留现场，不静默丢弃。

### 5.2 目录级原子替换（跨目录同卷 WAL）

POSIX `rename` 无法直接用非空目录原子替换非空目标目录，且业务目录内不应散落临时副本。推荐将构建暂存置于 `tmp/run-<runId>/staging/`，将事务日志与临界区旧目录备份置于 `state/journals/`：

1. **`prepared`**：在 `journals/` 原子写入 journal，记录 `target`、`staged`、`backup` 路径。
2. **`backed_up`**：将现有 `target` 原子重命名至 `journals/<id>.backup-<uuid>`，更新 journal。
3. **发布切换**：将 `staged` 原子重命名至 `target`，随后更新 journal 为 `published`。
4. **收尾清理**：删除 `backup` 与 journal；自步骤 3 成功后清理失败仅保留 journal 待下次启动收尾，绝不回滚已发布事实。
5. **自愈恢复**：启动时根据 `(target, staged, backup)` 存在组合自动回滚或收尾；**恢复逻辑严格校验 `target` 与 `backup` 位于受管目录内，且永不删除 `journal.Staged`**（防篡改 journal 诱导越界删除；旧 staging 统一由 `tmp/run-*` 清理回收）。

### 5.3 索引与详情分离（防写放大）

当队列历史或对象集合随时间增长（数百至上千条）时，将全部大对象塞入单一 JSON 会导致每次状态变更都全量序列化。标准解法为**目录索引 + 单条详情文件**：

- **轻量索引（`index.json`）**：仅存列表渲染、排序、状态机与活跃快照引用所需字段，支持启动一次性加载。
- **单条详情（`items/<id>.json`）**：存完整配方、大数组产物列表等重字段，打开详情或执行任务时在**全局锁外**按需读写。
- **写入与淘汰顺序**：
  - 提交：`先写 items/<id>.json -> 再加锁原子更新 index.json`（更新失败则回滚删除刚写的详情）。
  - 删除/裁剪：`先原子更新 index.json -> 再异步删除对应 items/<id>.json`。
  - 并发防复活：若存在失败详情的后台补写队列，写盘后须二次确认记录仍存在于索引，若已被并发删除则立即清理写回文件。
- **同卷硬链接冻结**：当所有文件更新均遵循“临时文件原子替换、绝不原地修改”不变量时，冻结后台任务快照可直接优先使用同卷硬链接（跨卷自动回退流式复制），实现近零 I/O 冻结隔离。

---

## 6. 跨平台安全、权限与排除约定

| 关注点 | macOS / Linux | Windows | 通用约束 |
| :--- | :--- | :--- | :--- |
| **私有权限** | 目录 `0700`、文件 `0600`（句柄级 `fchmod` 防竞态） | 对目录/文件设置可继承 Protected DACL（仅当前用户与 SYSTEM） | 暂存根目录设置一次可继承私有权限，避免批量小文件逐个重写 ACL |
| **防符号链接逃逸** | 打开文件用 `O_NOFOLLOW`，扫描目录前 `Lstat` 拒绝 `ModeSymlink` | 打开/扫描前拒绝 `FILE_ATTRIBUTE_REPARSE_POINT` | 清理目录与读取受管文件前一律确认目标为常规目录/常规文件 |
| **标识符安全** | 严格校验路径段 | 额外防范保留设备名与反斜杠 | 受管 ID 统一白名单 `[A-Za-z0-9_-]`（禁 `.`、`..`、`/`、`\` 与前导点） |
| **大小写语义** | macOS 默认不区分大小写；Linux 区分大小写 | 默认不区分大小写 | 路径归属与重叠判定在 macOS / Windows 上折叠大小写，Linux 保持精确匹配 |
| **系统索引排除** | Linux 点目录默认被忽略；现代 macOS 上 `.metadata_never_index` 对普通子目录无效，避免写入无意义空文件 | 对数据目录幂等设置 `FILE_ATTRIBUTE_NOT_CONTENT_INDEXED`（NTFS 自动继承） | 避免搜索索引器扫描内部碎片文件并引发文件锁争用 |
| **备份工具排除** | `tmp/` 或独立 `cache/` 目录根可放置标准 `CACHEDIR.TAG`；macOS 亦可用 `NSURLIsExcludedFromBackupKey` | `CACHEDIR.TAG` 被跨平台备份工具（Borg / Restic / tar 等）通用识别 | 仅标记真正可丢弃的 `tmp/` 或 `cache/`，**绝不**标记 `config/` 或 `data/` |

> **`CACHEDIR.TAG` 标准格式**（Bryan Ford, v0.6）：在可丢弃缓存/临时目录根创建普通文件 `CACHEDIR.TAG`，其前 43 字节必须精确为：
> ```text
> Signature: 8a477f597d28d172789f06886806bc55
> ```
> 其后可附 `#` 开头的 UTF-8 注释说明；切勿使用符号链接。

---

## 7. 新项目落地自查清单

在任意本地应用启动存储层设计前，可按以下清单快速核对：

- [ ] **路径唯一来源**：全部目录与文件路径收口到单一 `paths` 模块，业务代码零硬编码拼接。
- [ ] **五域边界清晰**：配置、资产、状态、临时、日志分目录存放，高价值域内零临时杂物。
- [ ] **写入全部原子化**：核心 JSON 与元数据均走临时文件 + 刷盘 + 权限收紧 + 原子替换；目录级重建走独立 WAL。
- [ ] **启动顺序安全**：先恢复 WAL，再加载索引，再按引用集合清扫孤儿与历史 `run-*`，损坏备份时保留现场。
- [ ] **大对象不阻塞列表**：高频状态列表与大体积详情分离存储，详情 I/O 在锁外按需执行并设有界大小上限。
- [ ] **三端边界闭环**：Windows 重试退避与免索引属性、macOS/Windows 路径大小写折叠、防符号链接/路径穿越与导出目标禁入受管数据域均有回归测试。

---

## 8. 在 LibriKit 中的映射与参考资料

### LibriKit 对应实现

| 通用模型 | LibriKit 路径 | 职责模块 |
| :--- | :--- | :--- |
| `config/` | `~/.librikit/config/`（`settings.json`、`presets/`） | [`internal/settings`](../../internal/settings/README.md)、[`internal/preset`](../../internal/preset/README.md) |
| `data/` | `~/.librikit/books/<bookId>/` | [`internal/library`](../../internal/library/README.md) |
| `state/` | `~/.librikit/state/`（`tasks/`、`snapshots/`、`journals/`、`output-dirs.json`） | [`internal/task`](../../internal/task/README.md)、[`internal/storage`](../../internal/storage/README.md) |
| `tmp/` | `~/.librikit/tmp/`（`CACHEDIR.TAG` 与 `run-<runId>/{scratch,staging}/`） | [`internal/service`](../../internal/service/README.md)、[`internal/library`](../../internal/library/README.md) |
| `logs/` | `~/.librikit/logs/librikit.log` | [`internal/logging`](../../internal/logging/README.md) |

### 权威规范与参考研究

- **XDG Base Directory Specification (v0.8)** — freedesktop.org：[specifications.freedesktop.org/basedir/latest](https://specifications.freedesktop.org/basedir/latest/)（确立 `config` / `data` / `state` / `cache` / `runtime` 五类语义边界）
- **Cache Directory Tagging Specification (v0.6)** — Bryan Ford：[bford.info/cachedir](https://bford.info/cachedir/)（跨工具 `CACHEDIR.TAG` 43 字节签名备份排除约定）
- **Apple File System Programming Guide / iCloud Backup Optimization** — Apple Developer：[File System Basics](https://developer.apple.com/library/archive/documentation/FileManagement/Conceptual/FileSystemProgrammingGuide/FileSystemOverview/FileSystemOverview.html)（`Application Support`、`Caches` 与 `NSURLIsExcludedFromBackupKey` 约定）
- **Windows Known Folders (`KNOWNFOLDERID`)** — Microsoft Learn：[learn.microsoft.com/windows/win32/shell/knownfolderid](https://learn.microsoft.com/en-us/windows/win32/shell/knownfolderid)（`RoamingAppData` 与 `LocalAppData` 分界）
- **All File Systems Are Not Created Equal (OSDI '14)** — Pillai et al.：[USENIX OSDI '14 Paper](https://www.usenix.org/system/files/conference/osdi14/osdi14-paper-pillai.pdf) 与 Dan Luu 总结 [Files are hard](https://danluu.com/file-consistency/)（跨文件系统崩溃一致性、目录 `fsync` 与回滚/重做日志协议）
- **Atomic Commit & WAL in SQLite** — SQLite Documentation：[sqlite.org/atomiccommit.html](https://sqlite.org/atomiccommit.html)（日志提交与崩溃自愈思想）
