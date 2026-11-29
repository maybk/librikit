# libricore/publish

基于 Go `os.Root` 沙箱的两阶段原子发布子包，先暂存正文并 Sync，再按冲突策略逐个提交；支持后置产物（如按实际文件名生成的独立目录），确保路径不可穿越且永不覆盖源文件。

## 文件索引

- `publish.go`：`Execute`、`CheckSameAsInput`、`CleanStaleTempDirs` 与同源路径校验。
- `commit.go`：自动改名策略下的不覆盖提交（优先硬链接原子提交，不支持时经目录互斥锁降级改名）。
- `publish_test.go`：同源覆盖阻断、并发冲突改名、硬链接降级、路径穿越拦截、故障注入与残留清理测试。

## 边界约定

- 仅依赖 `libricore` 与 Go 标准库，三端完全统一、零平台特定代码。
