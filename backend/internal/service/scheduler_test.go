package service

import (
	"context"
	"testing"
	"time"
)

func TestEveryAfterReportsInitialDelay(t *testing.T) {
	s := NewScheduler()
	s.EveryAfter(time.Hour, 30*time.Minute, "delayed", func(context.Context) error { return nil })
	// 任务列表需要在 Run 之前可见；这里通过 Status 读取已注册任务。
	got := s.Status()
	if len(got) != 1 || got[0].InitialDelay != 30*time.Minute || got[0].Interval != time.Hour {
		t.Fatalf("status = %+v", got)
	}
}

func TestEveryStillRunsImmediately(t *testing.T) {
	s := NewScheduler()
	ran := make(chan struct{}, 1)
	s.Every(24*time.Hour, "immediate", func(context.Context) error {
		ran <- struct{}{}
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	select {
	case <-ran:
		cancel()
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("task registered with Every did not run at startup")
	}
	<-done
}

func TestEveryAfterWaitsBeforeFirstRun(t *testing.T) {
	s := NewScheduler()
	ran := make(chan struct{}, 1)
	s.EveryAfter(24*time.Hour, 200*time.Millisecond, "delayed", func(context.Context) error {
		ran <- struct{}{}
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	select {
	case <-ran:
		cancel()
		t.Fatal("delayed task ran before its initial delay")
	case <-time.After(80 * time.Millisecond):
	}
	select {
	case <-ran:
		cancel()
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("delayed task did not run after its initial delay")
	}
	<-done
}
