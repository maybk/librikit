// Package libricore 定义 LibriKit 纯 Go 文本与章节处理内核的公共数据契约、诊断与结构化错误。
//
// 架构红线：libricore 及其全部子包严禁导入 librikit/internal/** 或 Wails，
// 也不得读写桌面端应用配置；所有参数由调用方显式传入。
package libricore
