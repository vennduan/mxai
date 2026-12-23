// Package database 是 internal/platform/database 的测试包（只含测试文件）。
//
// 连接池断言放在这里而不是 internal/platform/database/gormdb 目录里：
// gormdb 目录有 Go 文件数预算（见 internal/architecture 的
// TestDatabaseBootstrapIsSeparatedFromPlatformConnection），加测试文件会突破预算。
package database

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/platform/database/gormdb"
)

// TestResolvePoolConfigSQLiteIgnoresConfiguredPool 断言 SQLite 分支不读配置里的
// 连接池两个值：单写库固定 1/1，配置成 100/50 也必须是 1/1。
func TestResolvePoolConfigSQLiteIgnoresConfiguredPool(t *testing.T) {
	cases := []struct {
		name   string
		driver string
		pool   config.DatabasePoolConfig
	}{
		{"未配置", "sqlite", config.DatabasePoolConfig{}},
		{"配置了 100/50", "sqlite", config.DatabasePoolConfig{MaxOpenConns: 100, MaxIdleConns: 50}},
		{"只配了 open", "sqlite", config.DatabasePoolConfig{MaxOpenConns: 100}},
		{"大小写与空格", " SQLite ", config.DatabasePoolConfig{MaxOpenConns: 100, MaxIdleConns: 50}},
		{"空 driver 等价 sqlite", "", config.DatabasePoolConfig{MaxOpenConns: 100, MaxIdleConns: 50}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := config.ResolvePoolConfig(tc.driver, tc.pool)
			if got.MaxOpenConns != config.SQLiteMaxOpenConns {
				t.Fatalf("sqlite max_open_conns = %d, want %d", got.MaxOpenConns, config.SQLiteMaxOpenConns)
			}
			if got.MaxIdleConns != config.SQLiteMaxIdleConns {
				t.Fatalf("sqlite max_idle_conns = %d, want %d", got.MaxIdleConns, config.SQLiteMaxIdleConns)
			}
		})
	}
}

// TestResolvePoolConfigPostgresDefaults 断言 PostgreSQL 分支的默认池大小。
func TestResolvePoolConfigPostgresDefaults(t *testing.T) {
	for _, driver := range []string{"postgres", "postgresql", " PostgreSQL "} {
		got := config.ResolvePoolConfig(driver, config.DatabasePoolConfig{})
		if got.MaxOpenConns != config.PostgresDefaultMaxOpenConns {
			t.Fatalf("postgres default max_open_conns = %d, want %d", got.MaxOpenConns, config.PostgresDefaultMaxOpenConns)
		}
		if got.MaxIdleConns != config.PostgresDefaultMaxIdleConns {
			t.Fatalf("postgres default max_idle_conns = %d, want %d", got.MaxIdleConns, config.PostgresDefaultMaxIdleConns)
		}
	}
	// 默认值写死在这里，配置面改了默认值时这条断言必须红。
	if config.PostgresDefaultMaxOpenConns != 25 || config.PostgresDefaultMaxIdleConns != 10 {
		t.Fatalf("postgres default pool changed: open=%d idle=%d, want 25/10",
			config.PostgresDefaultMaxOpenConns, config.PostgresDefaultMaxIdleConns)
	}
}

// TestResolvePoolConfigPostgresConfigured 断言配置面生效，以及 idle < open 的约束。
func TestResolvePoolConfigPostgresConfigured(t *testing.T) {
	cases := []struct {
		name     string
		pool     config.DatabasePoolConfig
		wantOpen int
		wantIdle int
	}{
		{"配置值 = 0（未设置）", config.DatabasePoolConfig{MaxOpenConns: config.PoolValueUnset, MaxIdleConns: config.PoolValueUnset}, config.PostgresDefaultMaxOpenConns, config.PostgresDefaultMaxIdleConns},
		{"配置值 = 1（sqlite 遗留写法，视为未显式配置）", config.DatabasePoolConfig{MaxOpenConns: 1, MaxIdleConns: 1}, config.PostgresDefaultMaxOpenConns, config.PostgresDefaultMaxIdleConns},
		{"只配了 open", config.DatabasePoolConfig{MaxOpenConns: 50, MaxIdleConns: 1}, 50, config.PostgresDefaultMaxIdleConns},
		{"只配了 idle", config.DatabasePoolConfig{MaxOpenConns: 1, MaxIdleConns: 20}, config.PostgresDefaultMaxOpenConns, 20},
		{"open 与 idle 都配", config.DatabasePoolConfig{MaxOpenConns: 40, MaxIdleConns: 15}, 40, 15},
		{"idle 等于 open 时收敛", config.DatabasePoolConfig{MaxOpenConns: 10, MaxIdleConns: 10}, 10, 9},
		{"idle 大于 open 时收敛", config.DatabasePoolConfig{MaxOpenConns: 10, MaxIdleConns: 20}, 10, 9},
		{"open 很小时 idle 收敛", config.DatabasePoolConfig{MaxOpenConns: 5, MaxIdleConns: 1}, 5, 4},
		{"open 为 2 时 idle 收敛", config.DatabasePoolConfig{MaxOpenConns: 2, MaxIdleConns: 1}, 2, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := config.ResolvePoolConfig("postgres", tc.pool)
			if got.MaxOpenConns != tc.wantOpen {
				t.Fatalf("max_open_conns = %d, want %d", got.MaxOpenConns, tc.wantOpen)
			}
			if got.MaxIdleConns != tc.wantIdle {
				t.Fatalf("max_idle_conns = %d, want %d", got.MaxIdleConns, tc.wantIdle)
			}
			if got.MaxIdleConns >= got.MaxOpenConns && got.MaxOpenConns > 0 {
				t.Fatalf("max_idle_conns (%d) must be less than max_open_conns (%d)", got.MaxIdleConns, got.MaxOpenConns)
			}
		})
	}
}

// TestShippedExampleConfigSQLiteKeepsSingleConnection 产物层 + 运行态断言：
// 拿仓库里 config.yml.example **原样**起进程（driver=sqlite），确认校正之后
// 落地的 sql.DB 连接池上限仍然是 1。
//
// 防的是「把 PG 的新默认也套用到 sqlite 分支」这个变异：那样这里会红成 25。
// 也防「默认值写成 0 ⇒ SQLite 从单连接变成 database/sql 的不限连接」：
// 那时 MaxOpenConnections 会是 0。
func TestShippedExampleConfigSQLiteKeepsSingleConnection(t *testing.T) {
	example := readExampleConfig(t)

	// example 原样的 driver 就是 sqlite，这里不替换任何东西。
	cfg := loadExampleConfig(t, example, "")
	if cfg.Database.Driver != "sqlite" {
		t.Fatalf("loaded driver = %q, want sqlite (config.yml 没被读到?)", cfg.Database.Driver)
	}
	// 用 Errorf 而不是 Fatalf：让运行态那条断言（MaxOpenConnections == 1）也能跑到，
	// 这样「把 PG 默认套用到 sqlite 分支」的变异会同时打红配置层和运行态两处。
	if cfg.Database.Pool.MaxOpenConns != 1 {
		t.Errorf("corrected sqlite max_open_conns = %d, want 1", cfg.Database.Pool.MaxOpenConns)
	}

	dsn := filepath.Join(t.TempDir(), "pool.db")
	if err := gormdb.InitDB(cfg.Database.Driver, dsn, gormdb.DBPoolConfig{
		MaxOpenConns: cfg.Database.Pool.MaxOpenConns,
		MaxIdleConns: cfg.Database.Pool.MaxIdleConns,
	}, "release"); err != nil {
		t.Fatalf("init sqlite db: %v", err)
	}
	sqlDB, err := gormdb.DB.DB()
	if err != nil {
		t.Fatalf("get sql.DB: %v", err)
	}
	// 关掉连接，否则 Windows 上临时目录里的 db 文件删不掉。
	t.Cleanup(func() { _ = sqlDB.Close() })

	stats := sqlDB.Stats()
	// 0 表示「不限连接数」——SQLite 单连接一旦变成不限，
	// 依赖「MaxOpenConns=1」的既有论证当场作废。
	if stats.MaxOpenConnections != 1 {
		t.Fatalf("sqlite MaxOpenConnections = %d, want 1 (0 would mean unlimited)", stats.MaxOpenConnections)
	}
}

// TestShippedExampleConfigPostgresTakesDriverDefault 产物层断言：
// 同一份 config.yml.example，只把 driver 换成 postgres（pool 段留空/未显式配置），
// 校正之后应拿到新的合理默认 25/10，不需要人工调大。
func TestShippedExampleConfigPostgresTakesDriverDefault(t *testing.T) {
	example := readExampleConfig(t)

	cfg := loadExampleConfig(t, example, "postgres")
	if cfg.Database.Driver != "postgres" {
		t.Fatalf("loaded driver = %q, want postgres (config.yml 没被读到?)", cfg.Database.Driver)
	}
	if cfg.Database.Pool.MaxOpenConns != config.PostgresDefaultMaxOpenConns {
		t.Fatalf("corrected postgres max_open_conns = %d, want %d", cfg.Database.Pool.MaxOpenConns, config.PostgresDefaultMaxOpenConns)
	}
	if cfg.Database.Pool.MaxIdleConns != config.PostgresDefaultMaxIdleConns {
		t.Fatalf("corrected postgres max_idle_conns = %d, want %d", cfg.Database.Pool.MaxIdleConns, config.PostgresDefaultMaxIdleConns)
	}
}

// TestPoolEnvOverrideWins 断言环境变量这一层的覆盖口仍然有效
// （viper AutomaticEnv，`.` → `_`，见 internal/config/config.go）。
func TestPoolEnvOverrideWins(t *testing.T) {
	example := readExampleConfig(t)

	t.Setenv("DATABASE_POOL_MAX_OPEN_CONNS", "77")
	t.Setenv("DATABASE_POOL_MAX_IDLE_CONNS", "33")

	cfg := loadExampleConfig(t, example, "postgres")
	if cfg.Database.Pool.MaxOpenConns != 77 {
		t.Fatalf("env DATABASE_POOL_MAX_OPEN_CONNS = %d, want 77", cfg.Database.Pool.MaxOpenConns)
	}
	if cfg.Database.Pool.MaxIdleConns != 33 {
		t.Fatalf("env DATABASE_POOL_MAX_IDLE_CONNS = %d, want 33", cfg.Database.Pool.MaxIdleConns)
	}
}

// readExampleConfig 读仓库根目录的 config.yml.example。
func readExampleConfig(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test source file")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	content, err := os.ReadFile(filepath.Join(root, "config.yml.example"))
	if err != nil {
		t.Fatalf("read config.yml.example: %v", err)
	}
	return string(content)
}

// loadExampleConfig 把 config.yml.example 原样写成工作目录里的 config.yml
// （driver 非空时只替换 driver 那一行），再用真实的 config.Load() 读一遍。
func loadExampleConfig(t *testing.T, example, driver string) *config.Config {
	t.Helper()
	viper.Reset()
	t.Cleanup(func() { viper.Reset() })

	dir := t.TempDir()
	lines := strings.Split(example, "\n")
	if driver != "" {
		replaced := false
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "driver:") {
				lines[i] = "  driver: " + driver
				replaced = true
				break
			}
		}
		if !replaced {
			t.Fatal("config.yml.example has no database.driver line")
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatalf("write config.yml: %v", err)
	}
	t.Chdir(dir)

	return config.Load()
}
