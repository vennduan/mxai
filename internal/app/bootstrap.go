package app

import (
	"errors"
	"fmt"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/app/httpserver"
	"github.com/dujiao-next/internal/app/jobs"
	jobconsumer "github.com/dujiao-next/internal/app/jobs/consumer"
	"github.com/dujiao-next/internal/app/paymentcheck"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/logger"
)

// BuildRunner 构建服务运行器
func BuildRunner(cfg *config.Config, mode string) (*Runner, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}

	dependencies, err := container.NewContainer(cfg)
	if err != nil {
		return nil, err
	}

	// 支付渠道启动自检：此时数据库已迁移可读，配置错误在启动路径上直接失败（main 会 Fatalf），
	// 避免 PayPal 漏配连沙箱、OKPay 漏配按 1:1 错价这类静默兜底上线。
	if problems := paymentcheck.CheckEnabledChannels(dependencies.PaymentService, dependencies.PaymentProviderRegistry, dependencies.SettingService); len(problems) > 0 {
		return nil, fmt.Errorf("支付渠道启动自检失败: %w", errors.Join(problems...))
	}

	var services []Service

	// 初始化 HTTP 服务
	if mode == ModeAll || mode == ModeAPI {
		engine := httpserver.SetupRouter(cfg, dependencies)
		addr := cfg.Server.Host + ":" + cfg.Server.Port
		httpService := NewHTTPService(addr, engine)
		services = append(services, httpService)
	}

	// 初始化 Worker 服务
	if mode == ModeAll || mode == ModeWorker {
		consumer := jobconsumer.New(dependencies)
		workerService, err := jobs.NewService(&cfg.Queue, consumer)
		if err != nil {
			// release 模式下 StdLogger 写 logs/app.log，stderr 看不到这条；
			// 这里补一条结构化日志（含配置键名与键值），保证运维能在日志里搜到根因。
			logger.Errorw("worker_init_failed",
				"mode", mode,
				"queue.enabled", cfg.Queue.Enabled,
				"hint", "asynq worker needs Redis; set queue.enabled=true and start Redis, or run with -mode all",
				"error", err,
			)
			return nil, err
		}
		services = append(services, workerService)
	}

	// 如果没有服务被启动（例如模式错误或配置导致都没起），应该报错或至少打日志
	if len(services) == 0 {
		return nil, errors.New("no services initialized (check mode and config)")
	}

	return NewRunner(services...), nil
}

// Run 应用启动入口
func Run(opts Options) error {
	opts = normalizeOptions(opts)
	if opts.Config == nil {
		return errors.New("config is nil")
	}

	runner, err := BuildRunner(opts.Config, opts.Mode)
	if err != nil {
		return err
	}

	addr := opts.Config.Server.Host + ":" + opts.Config.Server.Port
	opts.Logger.Infow("app_start", "addr", addr, "mode", opts.Mode)
	return RunWithOptions(runner, opts)
}
