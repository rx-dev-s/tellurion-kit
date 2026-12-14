// Package otel 是 12 个仓共用的追踪接线：初始化、gin / net/http 中间件、
// 出站 transport、W3C traceparent 与既有 X-Request-ID 的关联。
//
// 设计口径（ADR-054 D5 / ADR-017 §1）：
//   - 业务仓只调用 Init + 装中间件 / 换 Transport，不各自配置 exporter；
//   - 采样默认 15%，落在 10–20% 区间内；错误与慢请求由 Tempo 侧 tail sampling 保留；
//   - X-Request-ID 与 trace_id 双向可见：入站 header 进 span 属性，
//     trace_id 回写响应头 X-Trace-ID，日志与追踪因此能互相定位。
package otel

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Config 是唯一的追踪配置形状。零值可用：不给 Endpoint 就是「只传播不导出」。
type Config struct {
	ServiceName    string
	ServiceVersion string
	// Endpoint 是 OTLP/HTTP 目标，两种形态都收：
	//   - base URL（标准 OTEL_EXPORTER_OTLP_ENDPOINT 口径，如 http://tempo:4318）——
	//     路径为空时自动补 /v1/traces；
	//   - 完整 URL（含显式路径，如 http://tempo:4318/v1/traces）—— 原样使用。
	Endpoint    string
	Insecure    bool
	SampleRatio float64
	// Exporter 只给测试与特殊装配用；生产走 Endpoint。
	Exporter sdktrace.SpanExporter
	// Disabled 显式关闭追踪（仍会安装 propagator，保证 traceparent 透传不丢）。
	Disabled bool
}

// ConfigFromEnv 读标准 OTel 环境变量，便于各仓 main 直接接线：
//
//	OTEL_SERVICE_NAME         服务名（缺省 serviceName 参数）
//	OTEL_EXPORTER_OTLP_ENDPOINT  OTLP HTTP 端点（如 http://tempo.observability.svc:4318）
//	OTEL_TRACES_SAMPLER_ARG   采样比例（0–1，缺省 0.15）
//	OTEL_EXPORTER_OTLP_INSECURE  true/false
func ConfigFromEnv(serviceName string) Config {
	cfg := Config{
		ServiceName:    serviceName,
		ServiceVersion: os.Getenv("TELLURION_SERVICE_VERSION"),
		Endpoint:       strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")),
		SampleRatio:    0.15,
	}
	if name := strings.TrimSpace(os.Getenv("OTEL_SERVICE_NAME")); name != "" {
		cfg.ServiceName = name
	}
	if raw := strings.TrimSpace(os.Getenv("OTEL_TRACES_SAMPLER_ARG")); raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			cfg.SampleRatio = v
		}
	}
	if raw := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_INSECURE")); raw != "" {
		cfg.Insecure, _ = strconv.ParseBool(raw)
	}
	return cfg
}

// Init 安装全局 TracerProvider 与 propagator，返回 shutdown（进程退出前调用，负责 flush）。
//
// 没有 Endpoint 也没有 Exporter 时返回 no-op：**不报错**，因为「本地开发不连
// Tempo」是常态；但 propagator 一定装上，否则 traceparent 会在这一跳断掉。
func Init(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	otel.SetTextMapPropagator(propagator())

	if cfg.Disabled || (cfg.Endpoint == "" && cfg.Exporter == nil) {
		tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.NeverSample()))
		otel.SetTracerProvider(tp)
		return tp.Shutdown, nil
	}
	tp, err := NewProvider(ctx, cfg)
	if err != nil {
		return func(context.Context) error { return nil }, err
	}
	otel.SetTracerProvider(tp)
	return tp.Shutdown, nil
}

// NewProvider 只造 provider，不碰全局状态：测试可以拿到 provider 直接
// ForceFlush 后再断言导出内容（Shutdown 会清空 in-memory exporter）。
func NewProvider(ctx context.Context, cfg Config) (*sdktrace.TracerProvider, error) {
	exporter := cfg.Exporter
	if exporter == nil {
		opts := []otlptracehttp.Option{otlptracehttp.WithEndpointURL(traceEndpointURL(cfg.Endpoint))}
		if cfg.Insecure {
			opts = append(opts, otlptracehttp.WithInsecure())
		}
		exp, err := otlptracehttp.New(ctx, opts...)
		if err != nil {
			return nil, fmt.Errorf("otel: 创建 OTLP exporter 失败：%w", err)
		}
		exporter = exp
	}

	attrs := []attribute.KeyValue{attribute.String("service.name", cfg.ServiceName)}
	if cfg.ServiceVersion != "" {
		attrs = append(attrs, attribute.String("service.version", cfg.ServiceVersion))
	}
	res, err := resource.Merge(resource.Default(), resource.NewSchemaless(attrs...))
	if err != nil {
		return nil, fmt.Errorf("otel: 构造 resource 失败：%w", err)
	}

	return sdktrace.NewTracerProvider(
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(clampRatio(cfg.SampleRatio)))),
		sdktrace.WithBatcher(exporter),
	), nil
}

// defaultTracesPath 是 OTLP/HTTP 的规范 trace 接收路径（OTLP spec：`/v1/traces`）。
//
// `OTEL_EXPORTER_OTLP_ENDPOINT` 按规范是 **base URL**（不含路径），但
// `otlptracehttp.WithEndpointURL` 把入参当**完整 URL**：路径为空时请求落到根 `/`，
// collector 返回 404、span 全被静默丢弃（2026-12-14 集群内实测：Tempo 回
// `404 page not found`，analysis 日志 `traces export: failed to send to http://tempo...:4318/`）。
// 因此这里只在路径为空时补规范路径；显式给了路径的调用方一字不改，
// 「base URL」与「显式完整 URL」两种形态都成立（X-QA-AGENTIC-OPS P3 的 follow-up）。
const defaultTracesPath = "/v1/traces"

// traceEndpointURL 在 endpoint 没有路径（或只有根 `/`）时补上 defaultTracesPath。
// 非法 URL 原样返回，交给 exporter 报错——不在这一层吞掉坏配置。
func traceEndpointURL(endpoint string) string {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil {
		return endpoint
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = defaultTracesPath
	}
	return u.String()
}

func propagator() propagation.TextMapPropagator {
	return propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{})
}

func clampRatio(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
