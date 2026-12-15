package otel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	otelapi "go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

// setup 造 provider 并装到全局：不经过 Init，因为 Init 只返回 Shutdown，
// 而 InMemoryExporter 在 Shutdown 时会清空已收集的 span。
func setup(t *testing.T, ratio float64) (*tracetest.InMemoryExporter, *sdktrace.TracerProvider) {
	t.Helper()
	exp := tracetest.NewInMemoryExporter()
	tp, err := NewProvider(context.Background(), Config{
		ServiceName: "core", ServiceVersion: "test", SampleRatio: ratio, Exporter: exp,
	})
	if err != nil {
		t.Fatalf("NewProvider failed: %v", err)
	}
	otelapi.SetTracerProvider(tp)
	otelapi.SetTextMapPropagator(propagator())
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	return exp, tp
}

func flush(t *testing.T, tp *sdktrace.TracerProvider) {
	t.Helper()
	if err := tp.ForceFlush(context.Background()); err != nil {
		t.Fatalf("ForceFlush failed: %v", err)
	}
}

func TestGinMiddlewareExportsSpanAndCorrelatesRequestID(t *testing.T) {
	exp, tp := setup(t, 1)

	r := gin.New()
	r.Use(GinMiddleware("core"))
	r.GET("/ping", func(c *gin.Context) { c.String(200, "pong") })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set(RequestIDHeader, "rid-123")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	flush(t, tp)

	traceHeader := rec.Header().Get(TraceIDHeader)
	if !regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(traceHeader) {
		t.Fatalf("响应必须回写 32 位 trace_id，got %q", traceHeader)
	}
	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("期望 1 个 server span，got %d", len(spans))
	}
	span := spans[0]
	if span.Name != "GET /ping" {
		t.Fatalf("span 名必须是 方法 + 路由，got %q", span.Name)
	}
	attrs := map[string]string{}
	for _, kv := range span.Attributes {
		attrs[string(kv.Key)] = kv.Value.String()
	}
	if attrs[attrRequestID] != "rid-123" {
		t.Fatalf("X-Request-ID 必须进 span 属性，got %v", attrs)
	}
	if attrs[attrStatus] != "200" {
		t.Fatalf("状态码必须进 span 属性，got %v", attrs)
	}
	if attrs["service.name"] != "core" {
		t.Fatalf("service.name 必须写进 span，got %v", attrs)
	}
	if span.SpanContext.TraceID().String() != traceHeader {
		t.Fatalf("响应头 trace_id 必须与 span 一致：%s vs %s", traceHeader, span.SpanContext.TraceID())
	}
}

func TestIncomingTraceparentIsParented(t *testing.T) {
	exp, tp := setup(t, 1)
	const parent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

	h := Handler("core")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
	}))
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("traceparent", parent)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	flush(t, tp)

	spans := exp.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("期望 1 个 span，got %d", len(spans))
	}
	if got := spans[0].SpanContext.TraceID().String(); got != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("入站 traceparent 必须成为父上下文，got trace_id=%s", got)
	}
	if rec.Header().Get(TraceIDHeader) == "" {
		t.Fatal("stdlib Handler 也必须回写 X-Trace-ID")
	}
}

func TestTransportInjectsTraceparent(t *testing.T) {
	_, tp := setup(t, 1)
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("traceparent")
		w.WriteHeader(200)
	}))
	defer srv.Close()

	ctx, span := otelapi.Tracer(tracerName).Start(context.Background(), "root")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: Transport{}}
	resp, err := client.Do(req)
	if err != nil {
		span.End()
		t.Fatal(err)
	}
	resp.Body.Close()
	traceID := span.SpanContext().TraceID().String()
	span.End()
	flush(t, tp)

	if !strings.Contains(got, traceID) {
		t.Fatalf("出站 traceparent 必须带当前 trace_id：header=%q want=%s", got, traceID)
	}
}

func TestUnsampledRootStillPropagatesTraceparent(t *testing.T) {
	exp, tp := setup(t, 0)
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("traceparent")
		w.WriteHeader(200)
	}))
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	client := &http.Client{Transport: Transport{}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	flush(t, tp)

	if !regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$`).MatchString(got) {
		t.Fatalf("采样率为 0 时也必须注入合法 traceparent（只是不导出），got %q", got)
	}
	if got := len(exp.GetSpans()); got != 0 {
		t.Fatalf("采样率为 0 时不得导出 span，got %d", got)
	}
}

func TestConfigFromEnv(t *testing.T) {
	t.Setenv("OTEL_SERVICE_NAME", "analysis")
	t.Setenv("OTEL_TRACES_SAMPLER_ARG", "0.2")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://tempo.observability.svc:4318")
	t.Setenv("OTEL_EXPORTER_OTLP_INSECURE", "true")

	cfg := ConfigFromEnv("fallback")
	if cfg.ServiceName != "analysis" || cfg.SampleRatio != 0.2 || !cfg.Insecure {
		t.Fatalf("环境变量未生效：%+v", cfg)
	}
	if cfg.Endpoint != "http://tempo.observability.svc:4318" {
		t.Fatalf("endpoint 未生效：%q", cfg.Endpoint)
	}

	t.Setenv("OTEL_TRACES_SAMPLER_ARG", "not-a-number")
	if got := ConfigFromEnv("fallback").SampleRatio; got != 0.15 {
		t.Fatalf("非法采样率必须回落到 0.15，got %v", got)
	}
}

func TestInitWithoutEndpointIsNoopButKeepsPropagator(t *testing.T) {
	// 先把全局清成空组合（等价 no-op）：否则前面用例装好的 propagator
	// 会让这条断言恒真，测不出 Init 到底有没有装。
	otelapi.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator())

	shutdown, err := Init(context.Background(), Config{ServiceName: "core", SampleRatio: 0.15})
	if err != nil {
		t.Fatalf("无 endpoint 不得报错：%v", err)
	}
	defer shutdown(context.Background())

	// 默认全局 propagator 是 no-op 且永不为 nil，所以断言必须落在「能不能提取」上。
	header := http.Header{}
	header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01")
	ctx := otelapi.GetTextMapPropagator().Extract(context.Background(), propagation.HeaderCarrier(header))
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsRemote() || sc.TraceID().String() != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("不导出时仍必须能提取 traceparent，got remote=%v trace=%s", sc.IsRemote(), sc.TraceID())
	}
}

// 2026-12-14 集群内实测：`OTEL_EXPORTER_OTLP_ENDPOINT` 是 base URL，但
// `otlptracehttp.WithEndpointURL` 当完整 URL 用，路径为空时请求落到根 `/`，
// Tempo 回 404、span 全丢。以下三条把「base URL 补默认路径」与
// 「显式路径一字不改」两种形态都钉住。
func TestTraceEndpointURLAppendsDefaultPathForBaseURL(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"base URL 无路径", "http://tempo.observability.svc:4318", "http://tempo.observability.svc:4318/v1/traces"},
		{"base URL 只有根斜杠", "http://tempo.observability.svc:4318/", "http://tempo.observability.svc:4318/v1/traces"},
		{"两端空白不去路径", "  http://tempo.observability.svc:4318  ", "http://tempo.observability.svc:4318/v1/traces"},
		{"base URL 带查询串", "http://tempo:4318?tenant=x", "http://tempo:4318/v1/traces?tenant=x"},
		{"显式路径不动", "http://tempo:4318/v1/traces", "http://tempo:4318/v1/traces"},
		{"显式自定义路径不动", "http://tempo:4318/otlp/custom", "http://tempo:4318/otlp/custom"},
		{"非法 URL 原样返回", "://bad", "://bad"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := traceEndpointURL(tc.in); got != tc.want {
				t.Fatalf("traceEndpointURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// 真 exporter 腿：不只测字符串，还要看 OTLP/HTTP 请求真的打到 `/v1/traces`。
func TestNewProviderPostsToDefaultTracesPath(t *testing.T) {
	paths := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case paths <- r.URL.Path:
		default:
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	tp, err := NewProvider(context.Background(), Config{
		ServiceName: "core", Endpoint: srv.URL, Insecure: true, SampleRatio: 1,
	})
	if err != nil {
		t.Fatalf("NewProvider failed: %v", err)
	}
	_, span := tp.Tracer("test").Start(context.Background(), "op")
	span.End()
	if err := tp.ForceFlush(context.Background()); err != nil {
		t.Fatalf("ForceFlush failed: %v", err)
	}
	_ = tp.Shutdown(context.Background())

	select {
	case got := <-paths:
		if got != "/v1/traces" {
			t.Fatalf("base URL 必须补到 /v1/traces（否则 collector 404、span 静默丢弃），got %q", got)
		}
	default:
		t.Fatal("exporter 没有发出任何请求：base URL 未被使用")
	}
}

func TestNewProviderKeepsExplicitTracesPath(t *testing.T) {
	paths := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case paths <- r.URL.Path:
		default:
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	tp, err := NewProvider(context.Background(), Config{
		ServiceName: "core", Endpoint: srv.URL + "/otlp/custom", Insecure: true, SampleRatio: 1,
	})
	if err != nil {
		t.Fatalf("NewProvider failed: %v", err)
	}
	_, span := tp.Tracer("test").Start(context.Background(), "op")
	span.End()
	if err := tp.ForceFlush(context.Background()); err != nil {
		t.Fatalf("ForceFlush failed: %v", err)
	}
	_ = tp.Shutdown(context.Background())

	select {
	case got := <-paths:
		if got != "/otlp/custom" {
			t.Fatalf("显式路径必须一字不改（不得再拼 /v1/traces），got %q", got)
		}
	default:
		t.Fatal("exporter 没有发出任何请求")
	}
}
