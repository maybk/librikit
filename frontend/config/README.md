# 前端构建期配置 (`frontend/config`)

维护 Vite 构建期的客户端运行模式解析与生产/预览边界静态守卫，不进入浏览器运行时业务包。

## 目录结构

- `client-mode.ts`：解析并 Fail-Closed 校验 `VITE_LIBRIKIT_CLIENT_MODE`（`development` 与 `production` 仅允许绑定 `wails`，仅显式 `preview` 绑定内存预览适配器）。
- `runtime-boundary.ts`：Rollup/Vite 模块解析守卫，拦截正式桌面构建导入 `src/api/preview/*` 或预览构建导入 `src/api/wails/*`、`@bindings/*`、`@wailsio/runtime`。

## 开发规范

- **构建期纯模块**：仅允许包含 Node/Vite 构建期纯函数与类型，严禁依赖 Vue、Pinia、浏览器 DOM 或 Wails 运行时。
- **可测试性**：所有校验函数保持纯函数签名，直接由 `tests/unit/clientMode.spec.ts` 与 `tests/architecture/runtimeBoundary.spec.ts` 覆盖验证。
