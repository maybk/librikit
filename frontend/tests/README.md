# 前端测试套件 (`frontend/tests`)

存放前端纯函数单测、Pinia Store 测试、Composable 测试、组件/视图集成测试与架构静态守卫测试。

## 目录结构

- `setup.ts`：集成测试环境初始化入口（装配 Pinia、Router、Preview 内存工作区与引擎事件订阅）。
- `setup/`：基础测试环境初始化目录（设置默认多语言环境）。
- `fixtures/`：测试共用的工作区、节点、规则与连接构造夹具。
- `unit/`：面向 `utils/`、`domain/`、`validate/`、`constants/`、`presentation/` 的轻量纯函数单元测试。
- `stores/`：面向 `src/stores/*` 状态流转、写操作回执、设置队列与并发竞态的测试。
- `composables/`：面向 `src/composables/*` 表单草稿、快捷键与相对时间时钟的测试。
- `components/`：面向通用组件、弹窗表单与桌面标题栏的组件交互测试。
- `views/`：面向顶层路由视图端到端用户操作流程的集成测试。
- `api/`：面向 Wails DTO 映射器与 Preview 归档导出的契约测试。
- `architecture/`：前端目录分层、单向依赖、单文件行数与职责命名守卫、无中文硬编码、双语词典键一致性及运行模式边界的静态门禁测试。

## 开发规范

- **分层挂载**：纯函数与架构静态门禁测试放入 `unit/` 与 `architecture/`（`unit` 项目仅加载轻量词典初始化 `setup/language.ts`，其中 `architecture.spec.ts` 通过 `@vitest-environment node` 在 Node 下直接扫描文件系统），涉及 Store、Router 或组件的集成测试放入对应目录（`integration` 项目额外加载 `setup.ts`）。
- **用例隔离**：每个测试用例须基于独立的 Pinia 实例与重置后的内存工作区运行，结束时清理定时器、事件监听与 DOM 挂载。
