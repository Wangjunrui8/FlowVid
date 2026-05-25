package main

import (
	"context"
	"time"
)

type TaskRunner struct {
	store       *Store
	ai          *AIHub
	objectStore *ObjectStore
}

func NewTaskRunner(store *Store, ai *AIHub, objectStore *ObjectStore) *TaskRunner {
	return &TaskRunner{store: store, ai: ai, objectStore: objectStore}
}

func (tr *TaskRunner) Enqueue(taskID string) {
	task, ok, err := tr.store.GetTask(taskID)
	if err != nil || !ok {
		return
	}
	task.Status = TaskQueued
	task.UpdatedAt = time.Now()
	_ = tr.store.UpdateTask(task)

	go func() {
		for {
			task, ok, err = tr.store.GetTask(taskID)
			if err != nil || !ok {
				return
			}
			if task.Status == TaskCancelled {
				return
			}
			if depsReady(tr.store, task.Input.Dependencies) {
				break
			}
			if depsFailed(tr.store, task.Input.Dependencies) {
				task.Status = TaskError
				task.Output = &TaskOutput{Summary: "依赖任务失败，终止执行。"}
				task.UpdatedAt = time.Now()
				_ = tr.store.UpdateTask(task)
				return
			}
			time.Sleep(200 * time.Millisecond)
		}

		task.Attempts++
		if task.Status == TaskCancelled {
			return
		}
		task.Status = TaskRunning
		task.UpdatedAt = time.Now()
		if err := tr.store.UpdateTask(task); err != nil {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		result, runErr := tr.ai.Run(ctx, task.Input)
		cancel()

		if runErr != nil {
			tr.handleFailure(task, runErr)
			return
		}

		latest, ok, err := tr.store.GetTask(taskID)
		if err == nil && ok && latest.Status == TaskCancelled {
			return
		}

		if result.Media != nil {
			if err := tr.persistGeneratedMedia(&task, result); err != nil {
				tr.handleFailure(task, err)
				return
			}
		} else {
			task.Output = &result.Output
		}

		task.Status = TaskSuccess
		task.UpdatedAt = time.Now()
		_ = tr.store.UpdateTask(task)
	}()
}

func (tr *TaskRunner) handleFailure(task Task, err error) {
	if task.Status == TaskCancelled {
		return
	}
	task.Status = TaskError
	task.Output = &TaskOutput{Summary: "任务失败：" + err.Error()}
	task.UpdatedAt = time.Now()
	_ = tr.store.UpdateTask(task)
	if task.Attempts < task.MaxAttempts {
		task.Status = TaskQueued
		task.UpdatedAt = time.Now()
		_ = tr.store.UpdateTask(task)
		time.AfterFunc(800*time.Millisecond, func() {
			tr.Enqueue(task.ID)
		})
	}
}

func (tr *TaskRunner) persistGeneratedMedia(task *Task, result AIResult) error {
	media := result.Media
	if media == nil {
		task.Output = &result.Output
		return nil
	}
	assetID := newID("asset")
	storagePath, url, err := tr.objectStore.Save(task.ProjectID, assetID, media.Extension, media.Content)
	if err != nil {
		return err
	}
	asset := Asset{
		ID:          assetID,
		ProjectID:   task.ProjectID,
		Name:        media.Name,
		Type:        media.Type,
		URL:         url,
		StoragePath: storagePath,
	}
	if _, err := tr.store.CreateAsset(asset); err != nil {
		return err
	}
	output := result.Output
	output.MediaURL = url
	task.Output = &output
	return nil
}

func depsReady(store *Store, deps []string) bool {
	if len(deps) == 0 {
		return true
	}
	for _, id := range deps {
		task, ok, err := store.GetTask(id)
		if err != nil || !ok {
			return false
		}
		if task.Status != TaskSuccess {
			return false
		}
	}
	return true
}

func depsFailed(store *Store, deps []string) bool {
	for _, id := range deps {
		task, ok, err := store.GetTask(id)
		if err != nil || !ok {
			continue
		}
		if task.Status == TaskError || task.Status == TaskCancelled {
			return true
		}
	}
	return false
}
