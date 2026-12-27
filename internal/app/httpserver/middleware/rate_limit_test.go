package middleware

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/crypto"
	channelclientapp "github.com/dujiao-next/internal/modules/channelclient/application"
	channelclientdomain "github.com/dujiao-next/internal/modules/channelclient/domain"
	"github.com/dujiao-next/internal/upstream"
)

func TestKeyByIPAndJSONField(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/auth", strings.NewReader(`{"email":" Test@Example.com "}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.RemoteAddr = "1.2.3.4:5678"

	key := KeyByIPAndJSONField("email")(c)
	if key != "test@example.com|1.2.3.4" {
		t.Fatalf("key want test@example.com|1.2.3.4 got %s", key)
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		t.Fatalf("read body after key extraction failed: %v", err)
	}
	if !strings.Contains(string(body), "Test@Example.com") {
		t.Fatalf("request body should be restored after reading field")
	}
}

func TestRateLimitMiddlewareWithoutClient(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(RateLimitMiddleware(nil, RateLimitRule{WindowSeconds: 60, MaxRequests: 1}, KeyByIP))
	r.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status want 200 got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("expected handler response body, got %s", w.Body.String())
	}

	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/ping", nil)
	r.ServeHTTP(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("second request must be limited even without Redis: status want 429 got %d", w.Code)
	}
}

func TestLocalRateLimiterCapacityDoesNotEvictLiveEntries(t *testing.T) {
	now := time.Now()
	limiter := &localRateLimiter{entries: make(map[string]localRateLimitEntry, localRateLimitMaxEntries)}
	for i := 0; i < localRateLimitMaxEntries; i++ {
		limiter.entries[fmt.Sprintf("live-%d", i)] = localRateLimitEntry{
			count:     1,
			expiresAt: now.Add(10 * time.Minute),
		}
	}

	rule := RateLimitRule{WindowSeconds: 60, MaxRequests: 5}
	count, _, warned := limiter.increment("new-key", rule, now)
	if count <= int64(rule.MaxRequests) {
		t.Fatalf("new key must fail closed when local limiter is at capacity, count=%d", count)
	}
	if !warned {
		t.Fatal("first capacity rejection must request an operator warning")
	}
	_, _, warned = limiter.increment("another-new-key", rule, now.Add(time.Second))
	if warned {
		t.Fatal("capacity warning must be throttled")
	}
	_, _, warned = limiter.increment("later-new-key", rule, now.Add(localRateLimitWarningInterval))
	if !warned {
		t.Fatal("capacity warning should be emitted again after the throttle interval")
	}
	if len(limiter.entries) != localRateLimitMaxEntries {
		t.Fatalf("live entry count changed: got %d want %d", len(limiter.entries), localRateLimitMaxEntries)
	}
	if _, ok := limiter.entries["live-0"]; !ok {
		t.Fatal("capacity handling must not evict live counters")
	}
	if _, ok := limiter.entries["new-key"]; ok {
		t.Fatal("rejected new key must not be stored")
	}
}

func TestLocalRateLimiterPurgesExpiredEntriesBeforeRejectingNewKey(t *testing.T) {
	now := time.Now()
	limiter := &localRateLimiter{entries: make(map[string]localRateLimitEntry, localRateLimitMaxEntries)}
	for i := 0; i < localRateLimitMaxEntries; i++ {
		expiresAt := now.Add(time.Minute)
		if i == 0 {
			expiresAt = now.Add(-time.Second)
		}
		limiter.entries[fmt.Sprintf("entry-%d", i)] = localRateLimitEntry{
			count:     1,
			expiresAt: expiresAt,
		}
	}

	count, _, warned := limiter.increment("new-key", RateLimitRule{WindowSeconds: 60, MaxRequests: 5}, now)
	if count != 1 {
		t.Fatalf("new key count = %d, want 1 after expired entry cleanup", count)
	}
	if warned {
		t.Fatal("successful expired-entry cleanup must not emit a capacity warning")
	}
	if _, ok := limiter.entries["new-key"]; !ok {
		t.Fatal("new key should be stored after expired entry cleanup")
	}
	if _, ok := limiter.entries["entry-0"]; ok {
		t.Fatal("expired entry should be removed")
	}
}

func TestRateLimitMiddlewareFallsBackLocallyWhenRedisIsUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve local address: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close reserved address: %v", err)
	}
	client := redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  50 * time.Millisecond,
		ReadTimeout:  50 * time.Millisecond,
		WriteTimeout: 50 * time.Millisecond,
		MaxRetries:   -1,
	})
	t.Cleanup(func() { _ = client.Close() })

	r := gin.New()
	r.Use(RateLimitMiddleware(client, RateLimitRule{
		Prefix:        "redis-fallback-test",
		WindowSeconds: 60,
		MaxRequests:   1,
	}, KeyByIP))
	r.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	first := httptest.NewRecorder()
	r.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first fallback request status = %d, want 200", first.Code)
	}

	second := httptest.NewRecorder()
	r.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second fallback request status = %d, want 429", second.Code)
	}
}

func TestToInt64(t *testing.T) {
	cases := []struct {
		name  string
		input interface{}
		want  int64
		ok    bool
	}{
		{name: "int64", input: int64(10), want: 10, ok: true},
		{name: "int", input: int(11), want: 11, ok: true},
		{name: "uint8", input: uint8(12), want: 12, ok: true},
		{name: "float64", input: float64(13.9), want: 13, ok: true},
		{name: "string", input: "bad", want: 0, ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := toInt64(tc.input)
			if ok != tc.ok {
				t.Fatalf("ok want %v got %v", tc.ok, ok)
			}
			if got != tc.want {
				t.Fatalf("value want %d got %d", tc.want, got)
			}
		})
	}
}

type channelHeaderTestStore struct {
	client *channelclientdomain.Client
}

func (s *channelHeaderTestStore) Create(*channelclientdomain.Client) error { return nil }
func (s *channelHeaderTestStore) FindByID(uint) (*channelclientdomain.Client, error) {
	return s.client, nil
}
func (s *channelHeaderTestStore) FindByChannelKey(string) (*channelclientdomain.Client, error) {
	return s.client, nil
}
func (s *channelHeaderTestStore) FindActiveByChannelType(string) (*channelclientdomain.Client, error) {
	return s.client, nil
}
func (s *channelHeaderTestStore) FindAll() ([]channelclientdomain.Client, error) { return nil, nil }
func (s *channelHeaderTestStore) Update(*channelclientdomain.Client) error       { return nil }
func (s *channelHeaderTestStore) UpdateLastUsed(uint, time.Time) error           { return nil }
func (s *channelHeaderTestStore) Delete(uint, time.Time) error                   { return nil }

func TestChannelAuthWireHeaderNames(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// 线协议头名必须与对外公告的 MxAI-* 一致，不能退回 Dujiao-Next-*。
	if channelHeaderKey != "MxAI-Channel-Key" ||
		channelHeaderTimestamp != "MxAI-Channel-Timestamp" ||
		channelHeaderSignature != "MxAI-Channel-Signature" {
		t.Fatalf("unexpected channel header constants: key=%q timestamp=%q signature=%q",
			channelHeaderKey, channelHeaderTimestamp, channelHeaderSignature)
	}

	const (
		appSecret   = "test-app-secret"
		channelKey  = "test-channel-key"
		plainSecret = "test-channel-secret"
		path        = "/api/v1/channel/ping"
	)
	encKey := crypto.DeriveKey(appSecret)
	encryptedSecret, err := crypto.Encrypt(encKey, plainSecret)
	if err != nil {
		t.Fatalf("encrypt channel secret: %v", err)
	}
	client := &channelclientdomain.Client{
		ID:            1,
		ChannelKey:    channelKey,
		ChannelSecret: encryptedSecret,
		Status:        1,
	}
	svc := channelclientapp.NewService(&channelHeaderTestStore{client: client}, appSecret)

	r := gin.New()
	r.Use(ChannelAPIAuthMiddleware(&container.Container{ChannelClientService: svc}))
	r.POST(path, func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	body := `{"hello":"world"}`
	newRequest := func() *http.Request {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		return req
	}

	ts := time.Now().Unix()
	tsStr := strconv.FormatInt(ts, 10)
	sig := upstream.Sign(plainSecret, http.MethodPost, path, ts, []byte(body))

	// 新头名 + 合法签名：鉴权通过。
	req := newRequest()
	req.Header.Set("MxAI-Channel-Key", channelKey)
	req.Header.Set("MxAI-Channel-Timestamp", tsStr)
	req.Header.Set("MxAI-Channel-Signature", sig)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("signed request with MxAI-Channel-* headers: status want 200 got %d body=%s", w.Code, w.Body.String())
	}

	// 旧头名：必须被当作缺头拒绝，不能继续有效。
	req = newRequest()
	req.Header.Set("Dujiao-Next-Channel-Key", channelKey)
	req.Header.Set("Dujiao-Next-Channel-Timestamp", tsStr)
	req.Header.Set("Dujiao-Next-Channel-Signature", sig)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("request with retired Dujiao-Next-Channel-* headers: status want 401 got %d", w.Code)
	}

	// 新旧混用：同样必须被拒绝。
	req = newRequest()
	req.Header.Set("MxAI-Channel-Key", channelKey)
	req.Header.Set("Dujiao-Next-Channel-Timestamp", tsStr)
	req.Header.Set("Dujiao-Next-Channel-Signature", sig)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("request with mixed old/new channel headers: status want 401 got %d", w.Code)
	}
}

func TestRateLimitKeysUseMxAIHeaderNames(t *testing.T) {
	gin.SetMode(gin.TestMode)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.RemoteAddr = "1.2.3.4:5678"
	c.Request.Header.Set("MxAI-Api-Key", "new-api-key")
	if got := KeyByUpstreamApiKey(c); got != "1.2.3.4|new-api-key" {
		t.Fatalf("KeyByUpstreamApiKey with MxAI-Api-Key: got %q", got)
	}
	if got := KeyByIPAndHeader("MxAI-Channel-Key")(c); got != "1.2.3.4" {
		t.Fatalf("KeyByIPAndHeader(MxAI-Channel-Key) without header: got %q", got)
	}

	c2, _ := gin.CreateTestContext(httptest.NewRecorder())
	c2.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c2.Request.RemoteAddr = "1.2.3.4:5678"
	c2.Request.Header.Set("Dujiao-Next-Api-Key", "old-api-key")
	c2.Request.Header.Set("Dujiao-Next-Channel-Key", "old-channel-key")
	if got := KeyByUpstreamApiKey(c2); got != "1.2.3.4" {
		t.Fatalf("KeyByUpstreamApiKey must ignore retired Dujiao-Next-Api-Key: got %q", got)
	}
	if got := KeyByIPAndHeader("MxAI-Channel-Key")(c2); got != "1.2.3.4" {
		t.Fatalf("channel rate-limit key must ignore retired Dujiao-Next-Channel-Key: got %q", got)
	}
}
