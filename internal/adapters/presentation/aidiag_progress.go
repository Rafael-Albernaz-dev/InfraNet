package presentation

import (
	"slices"
	"time"

	"infradesktop/internal/adapters/aidiag"
)

type AIAskStep struct {
	aidiag.Progress
	ElapsedMS int64 `json:"elapsed_ms"`
	started   time.Time
}

func copyAIJob(entry *aiRunningJob) *AIAskJob {
	job := entry.job
	job.Steps = slices.Clone(job.Steps)
	if job.State == "RUNNING" {
		job.ElapsedSec = int(time.Since(entry.started).Seconds())
	}
	return &job
}

func (a *App) updateAIProgress(id string, progress aidiag.Progress) {
	a.aiDiag.mu.Lock()
	defer a.aiDiag.mu.Unlock()
	entry := a.aiDiag.jobs[id]
	if entry == nil || entry.job.State != "RUNNING" {
		return
	}
	if progress.Thought != "" {
		if entry.job.Thought == "" {
			entry.job.Thought = progress.Thought
		} else if len(entry.job.Thought)+len(progress.Thought) < 4096 {
			entry.job.Thought += "\n" + progress.Thought
		}
		return
	}
	steps := entry.job.Steps
	for i := len(steps) - 1; i >= 0; i-- {
		step := &steps[i]
		if step.Phase != progress.Phase || (progress.Phase == aidiag.PhaseTool && !progress.Done) {
			continue
		}
		if !step.Done && progress.Done {
			step.Done = true
			if step.Target == "" {
				step.Target = progress.Target
			}
			step.ElapsedMS = time.Since(step.started).Milliseconds()
		}
		return
	}
	entry.job.Steps = append(steps, AIAskStep{Progress: progress, started: time.Now()})
}
