# 前端配置说明

## 客户端运行模式

客户端模式由 `config/client-mode.ts` 在构建期校验，并在 `vite.config.ts` 中把 `@runtime/*` 静态解析到对应实现：

| Vite mode     | `.env` 文件    | `VITE_LIBRIKIT_CLIENT_MODE` | `@runtime/*` 解析目标 | 说明                                                   |
| ------------- | -------------- | --------------------------- | --------------------- | ------------------------------------------------------ |
| `development` | `.env`         | `wails`                     | `src/api/wails/*`     | `wails3 dev` 桌面开发，禁止打包或回退到 Preview 数据   |
| `production`  | `.env`         | `wails`                     | `src/api/wails/*`     | `wails3 build` 正式构建，完全排除 `src/api/preview/**` |
| `preview`     | `.env.preview` | `preview`                   | `src/api/preview/*`   | `pnpm dev:preview` 浏览器预览，使用内存模拟数据        |
| `test`        | -              | `preview`                   | `src/api/preview/*`   | `vp test run` 单元测试默认绑定                         |

### Fail-Closed 校验规则

- `viteMode === 'preview'` 时必须显式配置 `VITE_LIBRIKIT_CLIENT_MODE=preview`，否则启动直接报错。
- 非 `preview` 模式（`development` / `production`）下传入 `VITE_LIBRIKIT_CLIENT_MODE=preview` 直接报错，防止预览模拟数据混入桌面构建产物。
- 构建依赖检查保证两套实现隔离；桌面不包含预览数据，浏览器预览不加载 Wails runtime 或生成绑定。调用失败不切换实现。

## 开发服务端口

`vite.config.ts` 默认使用 `9245` 端口并监听 `'::'`（IPv4/IPv6 双栈），可通过环境变量 `WAILS_VITE_PORT` 覆盖：

```bash
WAILS_VITE_PORT=9245 wails3 dev
```
