# 前端开发与构建

## 环境与安装

- Node.js `>= 26.5.0`、pnpm `^12.18.0`、Vite+（`vp`）以及与 `@wailsio/runtime` 版本一致的 Wails v3 CLI。

```bash
pnpm install --frozen-lockfile
```

## 运行与检查

完整桌面开发在仓库根目录执行 `wails3 dev`（加载 `.env` 中的 `VITE_LIBRIKIT_CLIENT_MODE=wails`，绑定 `src/api/wails/*`）。`vite.config.ts` 将 `server.host` 设为 `'::'`（IPv4/IPv6 双栈），兼容 Wails 在 macOS 上的 `localhost`（`::1`）健康检查与 `127.0.0.1` 资产代理。

仅调试浏览器布局时，在 `frontend/` 执行 `pnpm run dev:preview`（加载 `.env.preview` 中的 `VITE_LIBRIKIT_CLIENT_MODE=preview`，绑定 `src/api/preview/*`，不会进入正式构建产物）。

在 `frontend/` 执行检查与构建（未安装全局 `vp` 时加 `pnpm exec` 前缀）：

```bash
vp check          # Oxfmt 格式检查 + Oxlint 静态检查 + tsgolint 类型检查
vp check --fix    # 自动格式化并修复 Lint 问题
vp test run       # 运行 Vitest 单元测试
vp run build      # 执行 vue-tsc -b 与生产构建（严格校验 wails 模式，排除 preview 数据）
```

## 契约与功能接入

1. Go `internal/api` 公开方法或 DTO 变更后，在仓库根目录重新生成绑定：
   ```bash
   wails3 generate bindings -clean=true -ts -i
   ```
2. 共享模型放 `src/types/`，能力接口放 `src/api/ports.ts`；分别维护正式与预览实现，由 Store 暴露状态与动作。
3. 页面装配放入 `src/views/`，领域组件放入 `src/components/<domain>/`，跨领域复合组件放入 `src/components/common/`，无业务/无词典基座组件放入 `src/components/base/`；`src/components/ui/` 通过 `pnpm dlx shadcn-vue@latest add <component> --yes --overwrite` 同步官方原语（保持 `from '@/lib/utils'` 导入且不改动 `src/styles/index.css`）。
4. 涉及 `bindings/`、窗口配置或内嵌资源的改动，在仓库根目录额外执行 `wails3 build` 验证完整编译。
