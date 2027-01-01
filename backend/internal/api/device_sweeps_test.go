package api

import (
	"testing"
	"time"
)

func TestDeviceSweepsRespectV3BoardMigration(t *testing.T) {
	want := time.Duration(0)
	for _, task := range deviceSweeps(nil, false) {
		if task.delay != want {
			t.Fatalf("normal boot task %q delay = %v, want 0", task.name, task.delay)
		}
	}
	for _, task := range deviceSweeps(nil, true) {
		if task.delay != time.Hour {
			t.Fatalf("v3board migration task %q delay = %v, want 1h", task.name, task.delay)
		}
	}
}
