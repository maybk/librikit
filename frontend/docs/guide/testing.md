# 前端测试

测试位于 `frontend/tests/`，使用 Vite+ 内置的 Vitest（从 `vite-plus/test` 导入）。套件拆分为轻量的 `unit` 项目（仅加载 `tests/setup/language.ts`，`architecture.spec.ts` 在 Node 环境执行静态分析）与完整的 `integration` 项目（加载 `tests/setup/language.ts` 与 `tests/setup.ts`，装配 Pinia、Router 与内存预览工作区）。

## 目录结构

- `architecture/`：分层依赖方向、纯模块零框架依赖、`api` / `stores` 无环、类型模块零运行时代码、`src/` 无中文硬编码、单文件行数与职责命名守卫，以及正式 / 预览运行时隔离检查。
- `unit/`：格式化、时间、列表、语言解析、客户端模式、首屏主题引导、发布地址与语义色常量、本地存储校验及双语词典占位符契约测试。
- `api/`：Wails 窗口适配器与预览实现测试。
- `stores/`：外观主题投影与两阶段版本更新流测试。
- `composables/`：全局快捷键、复制反馈、共享时钟与组合式函数测试。
- `components/`：设计系统基座与通用复合组件、三端标题栏与通知浮层测试。
- `views/`：设置分区与关于页等顶层页面的用户交互流程测试。

## 编写原则

1. 按用户行为、公开文本和 `data-testid` 断言，避免依赖组件私有状态或临时样式。
2. 用例间通过 `tests/setup.ts` 自动重置 Pinia、路由与预览状态，订阅与监听及时清理，不依赖执行顺序。
3. 异步交互与懒加载路由等待 Promise、`vi.waitFor` 或 Vue 更新，不使用固定长延时。
4. 缺陷先补失败复现，再完成修复。
5. 原生窗口拖拽、Snap Layout、全屏动画与提权弹窗须在目标平台真机验收。

## 运行

```bash
vp test run
vp test run --project unit
vp test run tests/components/DesktopChrome.spec.ts
vp check && vp run build
```
