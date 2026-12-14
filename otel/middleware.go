package otel

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/ruoxizhnya/tellurion-kit/observability"
)

const (
	// RequestIDHeader 与 tellurion-kit/observability 的常量同值：
	// 追踪与日志共用同一个关联 token，不引入第二个 ID。
	RequestIDHeader = "X-Request-ID"
	// TraceIDHeader 是新增的响应头：把 trace_id 暴露给调用方与日志。
	TraceIDHeader = "X-Trace-ID"

	tracerName = "github.com/ruoxizhnya/tellurion-kit/otel"

	attrRequestID = "http.request_id"
	attrMethod    = "http.request.method"
	attrRoute     = "http.route"
	attrStatus    = "http.response.status_code"
	attrPeer      = "server.address"
)

// GinMiddleware 为每个请求建一个 server span：从入站 header 提取 traceparent
// （上游优先），把 X-Request-ID 记成 span 属性，并把 trace_id 回写响应头。
func GinMiddleware(service string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		route := c.FullPath()
		if route == "" {
			route = c.Request.URL.Path
		}
		ctx, span := otel.Tracer(tracerName).Start(ctx, c.Request.Method+" "+route,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				attribute.String("service.name", service),
				attribute.String(attrMethod, c.Request.Method),
				attribute.String(attrRoute, route),
				attribute.String(attrPeer, c.Request.Host),
			),
		)
		defer span.End()

		if rid := c.GetHeader(RequestIDHeader); rid != "" {
			span.SetAttributes(attribute.String(attrRequestID, rid))
		}
		if sc := span.SpanContext(); sc.IsValid() {
			c.Writer.Header().Set(TraceIDHeader, sc.TraceID().String())
		}
		c.Request = c.Request.WithContext(ctx)

		c.Next()

		status := c.Writer.Status()
		span.SetAttributes(attribute.Int(attrStatus, status))
		if status >= 500 {
			span.SetStatus(codes.Error, http.StatusText(status))
		}
	}
}

// Handler 是同一语义的 stdlib net/http 版本（6 个服务仓用的是 http.ServeMux）。
func Handler(service string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := otel.GetTextMapPropagator().Extract(r.Context(), propagation.HeaderCarrier(r.Header))
			ctx, span := otel.Tracer(tracerName).Start(ctx, r.Method+" "+r.URL.Path,
				trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(
					attribute.String("service.name", service),
					attribute.String(attrMethod, r.Method),
					attribute.String(attrPeer, r.Host),
				),
			)
			defer span.End()

			if rid := r.Header.Get(RequestIDHeader); rid != "" {
				span.SetAttributes(attribute.String(attrRequestID, rid))
			}
			if sc := span.SpanContext(); sc.IsValid() {
				w.Header().Set(TraceIDHeader, sc.TraceID().String())
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// Transport 是出站追踪包装：从 context 取 span，注入 traceparent；
// X-Request-ID 由 observability.HTTPTransport 负责，两者可叠加在同一条链上。
type Transport struct {
	Base http.RoundTripper
}

func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx := req.Context()
	ctx, span := otel.Tracer(tracerName).Start(ctx, "HTTP "+req.Method,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(attribute.String(attrPeer, req.URL.Host)),
	)
	defer span.End()

	out := req.Clone(ctx)
	otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(out.Header))
	if out.Header.Get(RequestIDHeader) == "" {
		if rid := observability.RequestIDFromContext(ctx); rid != "" {
			out.Header.Set(RequestIDHeader, rid)
		}
	}

	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	resp, err := base.RoundTrip(out)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		return nil, err
	}
	span.SetAttributes(attribute.Int(attrStatus, resp.StatusCode))
	if resp.StatusCode >= 500 {
		span.SetStatus(codes.Error, http.StatusText(resp.StatusCode))
	}
	return resp, nil
}
