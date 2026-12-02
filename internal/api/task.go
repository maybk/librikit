package api

import (
	"context"

	"librikit/internal/service"
	"librikit/internal/task"
)

// TaskAPI 暴露给前端的任务列表、批量提交、取消、重试与清理接口。
type TaskAPI struct {
	svc *service.Service
}

// NewTaskAPI 创建任务队列 Wails 服务。
func NewTaskAPI(svc *service.Service) *TaskAPI {
	return &TaskAPI{svc: svc}
}

func (a *TaskAPI) List() ([]task.Summary, error) {
	return a.svc.ListTasks()
}

func (a *TaskAPI) Get(id string) (task.Record, error) {
	return a.svc.GetTask(id)
}

func (a *TaskAPI) SubmitBatch(req service.BatchSubmitRequest) ([]task.Summary, error) {
	return a.svc.SubmitBatchTasks(context.Background(), req)
}

func (a *TaskAPI) Cancel(id string) (task.Summary, error) {
	return a.svc.CancelTask(id)
}

func (a *TaskAPI) Retry(id string) (task.Summary, error) {
	return a.svc.RetryTask(id)
}

func (a *TaskAPI) Delete(id string) error {
	return a.svc.DeleteTask(id)
}

func (a *TaskAPI) ClearFinished() (int, error) {
	return a.svc.ClearFinishedTasks()
}
