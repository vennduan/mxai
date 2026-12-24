package queue

import (
	"fmt"
	"strings"
	"time"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	"github.com/hibiken/asynq"
)

const (
	// DefaultQueue 默认队列名称，承载非关键异步任务。
	DefaultQueue = constants.QueueDefault
	// CriticalQueue 关键队列名称，承载履约与下游回调等需要优先处理的任务。
	CriticalQueue = constants.QueueCritical
)

// criticalTaskTypes 需要优先投递到 critical 队列的任务类型：履约与下游回调。
var criticalTaskTypes = map[string]struct{}{
	TaskOrderAutoFulfill:   {},
	TaskDownstreamCallback: {},
}

// taskQueue 返回任务类型应投递的队列名。
func taskQueue(taskType string) string {
	if _, ok := criticalTaskTypes[taskType]; ok {
		return CriticalQueue
	}
	return DefaultQueue
}

// queueOptionFor 生成任务类型对应的队列投递选项，供投递与测试复用。
func queueOptionFor(taskType string) asynq.Option {
	return asynq.Queue(taskQueue(taskType))
}

// Client 队列客户端封装
type Client struct {
	client  *asynq.Client
	enabled bool
}

// NewClient 创建队列客户端
func NewClient(cfg *config.QueueConfig) (*Client, error) {
	if cfg == nil || !cfg.Enabled {
		return &Client{enabled: false}, nil
	}
	opt := buildRedisOpt(cfg)
	client := asynq.NewClient(opt)
	return &Client{
		client:  client,
		enabled: true,
	}, nil
}

// Enabled 判断是否启用
func (c *Client) Enabled() bool {
	return c != nil && c.enabled && c.client != nil
}

// Close 关闭客户端
func (c *Client) Close() error {
	if c == nil || c.client == nil {
		return nil
	}
	return c.client.Close()
}

// EnqueueOrderStatusEmail 推送订单状态邮件任务
func (c *Client) EnqueueOrderStatusEmail(payload OrderStatusEmailPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewOrderStatusEmailTask(payload)
	if err != nil {
		return err
	}
	// 限制重试次数与保留期，避免 SMTP 长时间不可用时邮件任务堆积成雪崩；
	// 调用方可通过 opts 覆盖。
	options := append([]asynq.Option{
		queueOptionFor(TaskOrderStatusEmail),
		asynq.MaxRetry(3),
		asynq.Retention(24 * time.Hour),
	}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueWalletRechargeRefundEmail 使用与订单邮件相同的队列及重试策略推送充值退款通知。
func (c *Client) EnqueueWalletRechargeRefundEmail(payload WalletRechargeRefundEmailPayload) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewWalletRechargeRefundEmailTask(payload)
	if err != nil {
		return err
	}
	_, err = c.client.Enqueue(task, queueOptionFor(TaskWalletRechargeRefundEmail), asynq.MaxRetry(3), asynq.Retention(24*time.Hour),
		asynq.TaskID(fmt.Sprintf("wallet-recharge-refund-email:%d", payload.RefundID)))
	return err
}

// EnqueueOrderAutoFulfill 推送自动交付任务
func (c *Client) EnqueueOrderAutoFulfill(payload OrderAutoFulfillPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewOrderAutoFulfillTask(payload)
	if err != nil {
		return err
	}
	options := append([]asynq.Option{queueOptionFor(TaskOrderAutoFulfill)}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueAffiliateOrderPaid 推送佣金创建重试任务
func (c *Client) EnqueueAffiliateOrderPaid(payload AffiliateOrderPaidPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewAffiliateOrderPaidTask(payload)
	if err != nil {
		return err
	}
	options := append([]asynq.Option{queueOptionFor(TaskAffiliateOrderPaid)}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueOrderTimeoutCancel 推送订单超时取消任务
func (c *Client) EnqueueOrderTimeoutCancel(payload OrderTimeoutCancelPayload, delay time.Duration) error {
	if !c.Enabled() {
		return nil
	}
	if delay < 0 {
		delay = 0
	}
	task, err := NewOrderTimeoutCancelTask(payload)
	if err != nil {
		return err
	}
	options := []asynq.Option{queueOptionFor(TaskOrderTimeoutCancel), asynq.ProcessIn(delay)}
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueWalletRechargeExpire 推送钱包充值超时过期任务
func (c *Client) EnqueueWalletRechargeExpire(payload WalletRechargeExpirePayload, delay time.Duration) error {
	if !c.Enabled() {
		return nil
	}
	if delay < 0 {
		delay = 0
	}
	task, err := NewWalletRechargeExpireTask(payload)
	if err != nil {
		return err
	}
	options := []asynq.Option{queueOptionFor(TaskWalletRechargeExpire), asynq.ProcessIn(delay)}
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueNotificationDispatch 推送通知中心分发任务
func (c *Client) EnqueueNotificationDispatch(payload NotificationDispatchPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewNotificationDispatchTask(payload)
	if err != nil {
		return err
	}
	options := append([]asynq.Option{queueOptionFor(TaskNotificationDispatch)}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueProcurementSubmit 推送采购提交任务
func (c *Client) EnqueueProcurementSubmit(payload ProcurementSubmitPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewProcurementSubmitTask(payload)
	if err != nil {
		return err
	}
	// 采购单服务自行管理重试逻辑，asynq 仅处理瞬态错误（DB/Redis 不可达等）
	options := append([]asynq.Option{queueOptionFor(TaskProcurementSubmit), asynq.MaxRetry(3)}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueProcurementPollStatus 推送采购状态轮询任务
func (c *Client) EnqueueProcurementPollStatus(payload ProcurementPollStatusPayload, delay time.Duration) error {
	if !c.Enabled() {
		return nil
	}
	if delay < 0 {
		delay = 0
	}
	task, err := NewProcurementPollStatusTask(payload)
	if err != nil {
		return err
	}
	options := []asynq.Option{queueOptionFor(TaskProcurementPollStatus), asynq.ProcessIn(delay)}
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueDownstreamCallback 推送下游回调通知任务
func (c *Client) EnqueueDownstreamCallback(payload DownstreamCallbackPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewDownstreamCallbackTask(payload)
	if err != nil {
		return err
	}
	options := append([]asynq.Option{queueOptionFor(TaskDownstreamCallback)}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueReconciliationRun 入队对账执行任务
func (c *Client) EnqueueReconciliationRun(payload ReconciliationRunPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewReconciliationRunTask(payload)
	if err != nil {
		return err
	}
	options := append([]asynq.Option{queueOptionFor(TaskReconciliationRun)}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueBotNotify 入队 Bot 交付通知任务
func (c *Client) EnqueueBotNotify(payload BotNotifyPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewBotNotifyTask(payload)
	if err != nil {
		return err
	}
	options := append([]asynq.Option{queueOptionFor(TaskBotNotify), asynq.MaxRetry(5)}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// EnqueueTelegramBroadcast 入队 Telegram 群发任务。
func (c *Client) EnqueueTelegramBroadcast(payload TelegramBroadcastPayload, opts ...asynq.Option) error {
	if !c.Enabled() {
		return nil
	}
	task, err := NewTelegramBroadcastTask(payload)
	if err != nil {
		return err
	}
	options := append([]asynq.Option{queueOptionFor(TaskTelegramBroadcast), asynq.MaxRetry(3)}, opts...)
	_, err = c.client.Enqueue(task, options...)
	return err
}

// BuildServerConfig 生成队列服务配置
func BuildServerConfig(cfg *config.QueueConfig) (asynq.RedisClientOpt, asynq.Config) {
	opt := buildRedisOpt(cfg)
	concurrency := 10
	if cfg != nil && cfg.Concurrency > 0 {
		concurrency = cfg.Concurrency
	}
	// 始终声明 critical / default 两档队列，避免旧配置只写 default 时
	// 投到 critical 的履约/回调任务无人消费。权重为相对处理份额，critical 高于 default。
	queues := map[string]int{DefaultQueue: 3, CriticalQueue: 6}
	if cfg != nil && len(cfg.Queues) > 0 {
		_, criticalSet := cfg.Queues[CriticalQueue]
		for name, weight := range cfg.Queues {
			if weight > 0 {
				queues[name] = weight
			}
		}
		if !criticalSet {
			// 旧配置未声明 critical：补一个高于 default 的权重，保证关键任务可插队。
			queues[CriticalQueue] = queues[DefaultQueue] * 2
		}
	}
	// 不变式：只要两队列同时存在，critical 权重必须高于 default。否则旧配置（如 default:10 / critical:5）
	// 会把钱路（履约/回调）压到普通任务之下，比改造前更差。
	if dw, ok := queues[DefaultQueue]; ok {
		if cw, ok := queues[CriticalQueue]; ok && cw <= dw {
			queues[CriticalQueue] = dw * 2
			logger.Warnw("queue_critical_weight_bumped",
				"reason", "critical weight <= default; bumped to default*2",
				"configured_default", dw,
				"configured_critical", cw,
				"applied_critical", queues[CriticalQueue])
		}
	}
	return opt, asynq.Config{
		Concurrency: concurrency,
		Queues:      queues,
	}
}

func buildRedisOpt(cfg *config.QueueConfig) asynq.RedisClientOpt {
	host := "127.0.0.1"
	port := 6379
	password := ""
	db := 0
	if cfg != nil {
		if strings.TrimSpace(cfg.Host) != "" {
			host = strings.TrimSpace(cfg.Host)
		}
		if cfg.Port > 0 {
			port = cfg.Port
		}
		password = cfg.Password
		db = cfg.DB
	}
	return asynq.RedisClientOpt{
		Addr:     fmt.Sprintf("%s:%d", host, port),
		Password: password,
		DB:       db,
	}
}
