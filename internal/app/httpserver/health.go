package httpserver

import (
	"context"
	"net/http"
	"time"

	"github.com/dujiao-next/internal/cache"
	"github.com/dujiao-next/internal/platform/database/gormdb"

	"github.com/gin-gonic/gin"
)

// pingFunc 是依赖探活的最小抽象：返回 nil 表示依赖可用。
type pingFunc func(ctx context.Context) error

// readinessProbeTimeout 限制单次就绪探测的总耗时，避免依赖半死时探针长时间挂起。
const readinessProbeTimeout = 2 * time.Second

// newReadinessHandler 构造 /readyz 就绪处理器。
//
// 与 /health（liveness，只证明进程在监听）不同，/readyz 会实际探活依赖：
//   - dbPing 为 nil 视为数据库未接入（就绪失败，返回 503）——本应用离不开数据库；
//   - redisPing 为 nil 视为 Redis 未启用（不算失败，标注 disabled 供运维辨认）；
//   - 任一必需依赖探活报错，整体返回 503 + status=degraded，便于负载均衡/容器把流量摘掉。
//
// 之所以单独提供 /readyz 而不改 /health：docker-compose healthcheck 与既有部署脚本
// 都打 /health，把依赖失败塞进 /health 会让依赖短暂抖动时容器被反复判 unhealthy/重启。
func newReadinessHandler(dbPing, redisPing pingFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), readinessProbeTimeout)
		defer cancel()

		checks := gin.H{}
		ready := true

		if dbPing == nil {
			checks["database"] = "unconfigured"
			ready = false
		} else if err := dbPing(ctx); err != nil {
			checks["database"] = "error"
			ready = false
		} else {
			checks["database"] = "ok"
		}

		if redisPing == nil {
			checks["redis"] = "disabled"
		} else if err := redisPing(ctx); err != nil {
			checks["redis"] = "error"
			ready = false
		} else {
			checks["redis"] = "ok"
		}

		status := http.StatusOK
		overall := "ok"
		if !ready {
			status = http.StatusServiceUnavailable
			overall = "degraded"
		}
		c.JSON(status, gin.H{"status": overall, "checks": checks})
	}
}

// readinessDBPinger 返回对全局数据库连接的探活函数；连接未初始化时返回 nil。
func readinessDBPinger() pingFunc {
	if gormdb.DB == nil {
		return nil
	}
	sqlDB, err := gormdb.DB.DB()
	if err != nil {
		return nil
	}
	return func(ctx context.Context) error {
		return sqlDB.PingContext(ctx)
	}
}

// readinessRedisPinger 返回对全局 Redis 客户端的探活函数；Redis 未启用时返回 nil。
func readinessRedisPinger() pingFunc {
	client := cache.Client()
	if client == nil {
		return nil
	}
	return func(ctx context.Context) error {
		return client.Ping(ctx).Err()
	}
}
