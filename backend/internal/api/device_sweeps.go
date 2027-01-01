package api

import (
	"context"
	"time"

	"goboard/internal/device"
	"goboard/internal/service"
)

// deviceSweepTask 是设备清理任务的注册参数。
type deviceSweepTask struct {
	name  string
	delay time.Duration
	run   func(context.Context) error
}

// deviceSweeps 返回两项会释放旧设备的周期任务。迁移站点保留 v3board 的设备
// 在线/空闲状态：任务仍然保留，但第一次执行推迟一个周期，避免服务启动瞬间
// 按 GoBoard 的会话表把旧设备判为退出。非迁移站点保持原来的启动即执行。
func deviceSweeps(devices *device.Service, migration bool) []deviceSweepTask {
	delay := time.Duration(0)
	if migration {
		delay = time.Hour
	}
	return []deviceSweepTask{
		{name: "释放会话过期的设备", delay: delay, run: devices.SweepExpiredSessions},
		{name: "释放长时间未活跃的设备", delay: delay, run: devices.SweepIdle},
	}
}

// registerDeviceSweeps 把设备清理任务注册到 scheduler。
func registerDeviceSweeps(scheduler *service.Scheduler, devices *device.Service, migration bool) {
	for _, task := range deviceSweeps(devices, migration) {
		scheduler.EveryAfter(time.Hour, task.delay, task.name, task.run)
	}
}
