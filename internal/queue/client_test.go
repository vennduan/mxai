package queue

import (
	"testing"

	"github.com/dujiao-next/internal/config"
	"github.com/hibiken/asynq"
)

// queueOf 从 asynq 选项里取出队列名，模拟 asynq 解析投递选项的逻辑。
func queueOf(t *testing.T, opts ...asynq.Option) string {
	t.Helper()
	for _, opt := range opts {
		if opt.Type() == asynq.QueueOpt {
			return opt.Value().(string)
		}
	}
	t.Fatalf("no queue option in %v", opts)
	return ""
}

// TestTaskQueueMapping 断言任务类型到队列的归属：履约与回调走 critical，其余走 default。
func TestTaskQueueMapping(t *testing.T) {
	cases := []struct {
		taskType string
		want     string
	}{
		{TaskOrderAutoFulfill, CriticalQueue},
		{TaskDownstreamCallback, CriticalQueue},
		{TaskOrderStatusEmail, DefaultQueue},
		{TaskNotificationDispatch, DefaultQueue},
		{TaskReconciliationRun, DefaultQueue},
		{TaskOrderTimeoutCancel, DefaultQueue},
	}
	for _, c := range cases {
		if got := taskQueue(c.taskType); got != c.want {
			t.Errorf("taskQueue(%q) = %q, want %q", c.taskType, got, c.want)
		}
	}
}

// TestQueueOptionForDelivery 直接断言投递选项里的队列名，覆盖关键与普通两条路径。
func TestQueueOptionForDelivery(t *testing.T) {
	if got := queueOf(t, queueOptionFor(TaskOrderAutoFulfill)); got != CriticalQueue {
		t.Errorf("fulfillment task queue = %q, want %q", got, CriticalQueue)
	}
	if got := queueOf(t, queueOptionFor(TaskDownstreamCallback)); got != CriticalQueue {
		t.Errorf("downstream callback task queue = %q, want %q", got, CriticalQueue)
	}
	if got := queueOf(t, queueOptionFor(TaskOrderStatusEmail)); got != DefaultQueue {
		t.Errorf("status email task queue = %q, want %q", got, DefaultQueue)
	}
}

// TestBuildServerConfigDeclaresBothQueues 断言 server 侧始终声明 critical / default 两队列且权重有值。
func TestBuildServerConfigDeclaresBothQueues(t *testing.T) {
	_, cfg := BuildServerConfig(nil)
	assertTwoQueues(t, cfg)

	// 旧配置只写 default 时，仍须保留 critical，否则关键任务无人消费。
	_, cfg = BuildServerConfig(&config.QueueConfig{Queues: map[string]int{DefaultQueue: 10}})
	assertTwoQueues(t, cfg)
	if cfg.Queues[DefaultQueue] != 10 {
		t.Errorf("default weight = %d, want 10", cfg.Queues[DefaultQueue])
	}

	// 显式配置两档权重应被采用，且 critical 权重高于 default。
	_, cfg = BuildServerConfig(&config.QueueConfig{Queues: map[string]int{CriticalQueue: 8, DefaultQueue: 2}})
	assertTwoQueues(t, cfg)
	if cfg.Queues[CriticalQueue] != 8 || cfg.Queues[DefaultQueue] != 2 {
		t.Errorf("weights = %v, want critical:8 default:2", cfg.Queues)
	}

	// 旧配置显式写出 critical < default（如线上沿用的 default:10 / critical:5）时，
	// 必须把钱路权重抬到 default 之上，且 default 原样保留。
	_, cfg = BuildServerConfig(&config.QueueConfig{Queues: map[string]int{DefaultQueue: 10, CriticalQueue: 5}})
	assertTwoQueues(t, cfg)
	if cfg.Queues[DefaultQueue] != 10 {
		t.Errorf("default weight = %d, want 10", cfg.Queues[DefaultQueue])
	}
	if cfg.Queues[CriticalQueue] != 20 {
		t.Errorf("critical weight = %d, want 20 (default*2)", cfg.Queues[CriticalQueue])
	}
}

func assertTwoQueues(t *testing.T, cfg asynq.Config) {
	t.Helper()
	cw, ok := cfg.Queues[CriticalQueue]
	if !ok || cw <= 0 {
		t.Errorf("critical queue weight = %d (present=%v), want > 0", cw, ok)
	}
	dw, ok := cfg.Queues[DefaultQueue]
	if !ok || dw <= 0 {
		t.Errorf("default queue weight = %d (present=%v), want > 0", dw, ok)
	}
	if cw <= dw {
		t.Errorf("critical weight %d should exceed default weight %d", cw, dw)
	}
}
