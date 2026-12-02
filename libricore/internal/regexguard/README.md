# libricore/internal/regexguard

内核统一安全正则编译与匹配护栏子包，限制模式复杂度、匹配长度与超长行截断。

## 目录结构

- `regexguard.go`：安全正则编译封装、模式长度与特性护栏及有界单行匹配辅助。

## 边界约定

- 仅依赖 `libricore` 与 Go 标准库，仅供 `libricore` 内部子包使用。
