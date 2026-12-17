package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/labstack/echo/v4"
)

const prometheusContentType = "text/plain; version=0.0.4; charset=utf-8"

type durationBucket struct {
	le    time.Duration
	label string
}

var httpDurationBuckets = [...]durationBucket{
	{le: 5 * time.Millisecond, label: "0.005"},
	{le: 10 * time.Millisecond, label: "0.01"},
	{le: 25 * time.Millisecond, label: "0.025"},
	{le: 50 * time.Millisecond, label: "0.05"},
	{le: 100 * time.Millisecond, label: "0.1"},
	{le: 250 * time.Millisecond, label: "0.25"},
	{le: 500 * time.Millisecond, label: "0.5"},
	{le: 1 * time.Second, label: "1"},
	{le: 2500 * time.Millisecond, label: "2.5"},
	{le: 5 * time.Second, label: "5"},
	{le: 10 * time.Second, label: "10"},
}

// serverMetrics mantiene contadores atómicos lock-free de cardinalidad fija (sin explosión por rutas dinámicas).
type serverMetrics struct {
	inFlight          atomic.Int64
	status2xx         atomic.Int64
	status3xx         atomic.Int64
	status4xx         atomic.Int64
	status5xx         atomic.Int64
	authUnauthorized  atomic.Int64
	authForbidden     atomic.Int64
	rateLimitExceeded atomic.Int64
	auditPOST         atomic.Int64
	auditPUT          atomic.Int64
	auditPATCH        atomic.Int64
	auditDELETE       atomic.Int64
	durationBuckets   [len(httpDurationBuckets) + 1]atomic.Int64
	durationSumNs     atomic.Int64
}

func newServerMetrics() *serverMetrics {
	return &serverMetrics{}
}

func (m *serverMetrics) incInFlight() {
	m.inFlight.Add(1)
}

func (m *serverMetrics) decInFlight() {
	m.inFlight.Add(-1)
}

func (m *serverMetrics) recordHTTPStatus(status int) {
	switch {
	case status >= http.StatusOK && status < http.StatusMultipleChoices:
		m.status2xx.Add(1)
	case status >= http.StatusMultipleChoices && status < http.StatusBadRequest:
		m.status3xx.Add(1)
	case status >= http.StatusBadRequest && status < http.StatusInternalServerError:
		m.status4xx.Add(1)
	case status >= http.StatusInternalServerError:
		m.status5xx.Add(1)
	}
}

func (m *serverMetrics) recordHTTPDuration(d time.Duration) {
	if d < 0 {
		d = 0
	}
	m.durationSumNs.Add(int64(d))
	for i, bucket := range httpDurationBuckets {
		if d <= bucket.le {
			m.durationBuckets[i].Add(1)
			return
		}
	}
	m.durationBuckets[len(httpDurationBuckets)].Add(1)
}

func (m *serverMetrics) incAuthFailure(outcome string) {
	switch outcome {
	case "unauthorized":
		m.authUnauthorized.Add(1)
	case "forbidden":
		m.authForbidden.Add(1)
	}
}

func (m *serverMetrics) incRateLimitExceeded() {
	m.rateLimitExceeded.Add(1)
}

func (m *serverMetrics) incClinicalAudit(method string) {
	switch method {
	case http.MethodPost:
		m.auditPOST.Add(1)
	case http.MethodPut:
		m.auditPUT.Add(1)
	case http.MethodPatch:
		m.auditPATCH.Add(1)
	case http.MethodDelete:
		m.auditDELETE.Add(1)
	}
}

func (m *serverMetrics) renderPrometheus() string {
	var b strings.Builder

	b.WriteString("# HELP nutricontrol_http_requests_in_flight Peticiones HTTP activas en ejecución.\n")
	b.WriteString("# TYPE nutricontrol_http_requests_in_flight gauge\n")
	fmt.Fprintf(&b, "nutricontrol_http_requests_in_flight %d\n", m.inFlight.Load())

	b.WriteString("# HELP nutricontrol_http_requests_total Total de respuestas HTTP completadas por clase de estado.\n")
	b.WriteString("# TYPE nutricontrol_http_requests_total counter\n")
	fmt.Fprintf(&b, "nutricontrol_http_requests_total{status_class=\"2xx\"} %d\n", m.status2xx.Load())
	fmt.Fprintf(&b, "nutricontrol_http_requests_total{status_class=\"3xx\"} %d\n", m.status3xx.Load())
	fmt.Fprintf(&b, "nutricontrol_http_requests_total{status_class=\"4xx\"} %d\n", m.status4xx.Load())
	fmt.Fprintf(&b, "nutricontrol_http_requests_total{status_class=\"5xx\"} %d\n", m.status5xx.Load())

	b.WriteString("# HELP nutricontrol_auth_failures_total Rechazos de autenticación (401) y autorización RBAC (403).\n")
	b.WriteString("# TYPE nutricontrol_auth_failures_total counter\n")
	fmt.Fprintf(&b, "nutricontrol_auth_failures_total{outcome=\"unauthorized\"} %d\n", m.authUnauthorized.Load())
	fmt.Fprintf(&b, "nutricontrol_auth_failures_total{outcome=\"forbidden\"} %d\n", m.authForbidden.Load())

	b.WriteString("# HELP nutricontrol_rate_limit_exceeded_total Peticiones rechazadas por limitador de tasa (429).\n")
	b.WriteString("# TYPE nutricontrol_rate_limit_exceeded_total counter\n")
	fmt.Fprintf(&b, "nutricontrol_rate_limit_exceeded_total %d\n", m.rateLimitExceeded.Load())

	b.WriteString("# HELP nutricontrol_clinical_audit_events_total Mutaciones clínicas exitosas registradas en auditoría.\n")
	b.WriteString("# TYPE nutricontrol_clinical_audit_events_total counter\n")
	fmt.Fprintf(&b, "nutricontrol_clinical_audit_events_total{method=\"POST\"} %d\n", m.auditPOST.Load())
	fmt.Fprintf(&b, "nutricontrol_clinical_audit_events_total{method=\"PUT\"} %d\n", m.auditPUT.Load())
	fmt.Fprintf(&b, "nutricontrol_clinical_audit_events_total{method=\"PATCH\"} %d\n", m.auditPATCH.Load())
	fmt.Fprintf(&b, "nutricontrol_clinical_audit_events_total{method=\"DELETE\"} %d\n", m.auditDELETE.Load())

	b.WriteString("# HELP nutricontrol_http_request_duration_seconds Duración de peticiones HTTP completadas en segundos.\n")
	b.WriteString("# TYPE nutricontrol_http_request_duration_seconds histogram\n")
	var cumulative int64
	for i, bucket := range httpDurationBuckets {
		cumulative += m.durationBuckets[i].Load()
		fmt.Fprintf(&b, "nutricontrol_http_request_duration_seconds_bucket{le=\"%s\"} %d\n", bucket.label, cumulative)
	}
	cumulative += m.durationBuckets[len(httpDurationBuckets)].Load()
	fmt.Fprintf(&b, "nutricontrol_http_request_duration_seconds_bucket{le=\"+Inf\"} %d\n", cumulative)
	sumSeconds := float64(m.durationSumNs.Load()) / float64(time.Second)
	fmt.Fprintf(&b, "nutricontrol_http_request_duration_seconds_sum %s\n", strconv.FormatFloat(sumSeconds, 'f', -1, 64))
	fmt.Fprintf(&b, "nutricontrol_http_request_duration_seconds_count %d\n", cumulative)

	return b.String()
}

func newMetricsInFlightMiddleware(m *serverMetrics) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			m.incInFlight()
			defer m.decInFlight()
			return next(c)
		}
	}
}

func isClinicalMutationMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

func stringFromContextOrDefault(c echo.Context, key, fallback string) string {
	if val, ok := c.Get(key).(string); ok && val != "" {
		return val
	}
	return fallback
}

// newClinicalAuditMiddleware emite un evento JSON clinical_audit libre de PII tras cada mutación exitosa (2xx) en /pacientes*.
func newClinicalAuditMiddleware(logger *slog.Logger, m *serverMetrics) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			method := c.Request().Method
			if !isClinicalMutationMethod(method) {
				return next(c)
			}

			err := next(c)
			if err != nil {
				return err
			}

			route := c.Path()
			if !strings.HasPrefix(route, "/pacientes") {
				return nil
			}
			status := c.Response().Status
			if status < http.StatusOK || status >= http.StatusMultipleChoices {
				return nil
			}

			m.incClinicalAudit(method)
			logger.Info("clinical_audit",
				slog.String("subject", stringFromContextOrDefault(c, contextKeySubject, "anonymous")),
				slog.String("role", stringFromContextOrDefault(c, contextKeyRole, "none")),
				slog.String("auth_method", stringFromContextOrDefault(c, contextKeyAuthMethod, "none")),
				slog.String("method", method),
				slog.String("path", c.Request().URL.Path),
				slog.String("route", route),
				slog.Int("status", status),
				slog.String("remote_ip", c.RealIP()),
				slog.String("request_id", c.Response().Header().Get(echo.HeaderXRequestID)),
			)
			return nil
		}
	}
}
