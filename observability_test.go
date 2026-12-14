package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nutricontrol/pkg/firestore"
)

func TestServerMetricsUnidadYConcurrencia(t *testing.T) {
	m := newServerMetrics()

	m.incInFlight()
	assert.Contains(t, m.renderPrometheus(), "nutricontrol_http_requests_in_flight 1\n")
	m.decInFlight()

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m.recordHTTPStatus(http.StatusOK)
			m.recordHTTPStatus(http.StatusFound)
			m.recordHTTPStatus(http.StatusUnauthorized)
			m.recordHTTPStatus(http.StatusInternalServerError)
			m.incAuthFailure("unauthorized")
			m.incAuthFailure("forbidden")
			m.incRateLimitExceeded()
			m.incClinicalAudit(http.MethodPost)
			m.incClinicalAudit(http.MethodPut)
			m.incClinicalAudit(http.MethodPatch)
			m.incClinicalAudit(http.MethodDelete)
		}()
	}
	wg.Wait()

	out := m.renderPrometheus()
	assert.Contains(t, out, "# HELP nutricontrol_http_requests_in_flight")
	assert.Contains(t, out, "# TYPE nutricontrol_http_requests_in_flight gauge")
	assert.Contains(t, out, "nutricontrol_http_requests_in_flight 0\n")

	assert.Contains(t, out, `nutricontrol_http_requests_total{status_class="2xx"} 20`)
	assert.Contains(t, out, `nutricontrol_http_requests_total{status_class="3xx"} 20`)
	assert.Contains(t, out, `nutricontrol_http_requests_total{status_class="4xx"} 20`)
	assert.Contains(t, out, `nutricontrol_http_requests_total{status_class="5xx"} 20`)

	assert.Contains(t, out, `nutricontrol_auth_failures_total{outcome="unauthorized"} 20`)
	assert.Contains(t, out, `nutricontrol_auth_failures_total{outcome="forbidden"} 20`)
	assert.Contains(t, out, "nutricontrol_rate_limit_exceeded_total 20\n")

	assert.Contains(t, out, `nutricontrol_clinical_audit_events_total{method="POST"} 20`)
	assert.Contains(t, out, `nutricontrol_clinical_audit_events_total{method="PUT"} 20`)
	assert.Contains(t, out, `nutricontrol_clinical_audit_events_total{method="PATCH"} 20`)
	assert.Contains(t, out, `nutricontrol_clinical_audit_events_total{method="DELETE"} 20`)
}

func TestClinicalAuditMiddlewareYMetricasHTTP(t *testing.T) {
	const (
		apiKey    = "clave-auditoria-clinica-segura"
		jwtSecret = "secreto-auditoria-jwt-hs256-32bytes!"
	)
	futuro := time.Now().Add(time.Hour)
	nutriToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "usr-nutri-audit", "nutricionista", &futuro)
	viewerToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "usr-viewer-audit", "viewer", &futuro)
	guestToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "usr-guest-audit", "guest", &futuro)

	var logBuf bytes.Buffer
	e := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
		Addr:           ":8080",
		BodyLimit:      defaultBodyLimit,
		RateLimitRPS:   100,
		RateLimitBurst: 100,
		APIKey:         apiKey,
		JWTSecret:      jwtSecret,
		Logger:         newStructuredLogger(&logBuf),
	})

	doReq := func(method, target, body string, headers map[string]string) *httptest.ResponseRecorder {
		var r io.Reader
		if body != "" {
			r = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, target, r)
		if body != "" {
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	// 1. Petición sin credencial -> 401 y contador unauthorized, nunca clinical_audit.
	rec := doReq(http.MethodGet, "/metrics", "", nil)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 2. Rol desconocido -> 403 y contador forbidden.
	rec = doReq(http.MethodGet, "/metrics", "", map[string]string{echo.HeaderAuthorization: "Bearer " + guestToken})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 3. Viewer intenta POST -> 403, nunca clinical_audit.
	rec = doReq(http.MethodPost, "/pacientes", `{"nombre":"NoAuditarViewer","edad":30,"peso":70}`, map[string]string{
		echo.HeaderAuthorization: "Bearer " + viewerToken,
	})
	assert.Equal(t, http.StatusForbidden, rec.Code)

	// 4. Lectura exitosa con JWT nutricionista -> 200, nunca clinical_audit.
	rec = doReq(http.MethodGet, "/pacientes?nombre=FiltroPIIQuery", "", map[string]string{
		echo.HeaderAuthorization: "Bearer " + nutriToken,
	})
	assert.Equal(t, http.StatusOK, rec.Code)

	// 5. Mutación fallida (400) -> NO debe emitir clinical_audit.
	rec = doReq(http.MethodPost, "/pacientes", `{"nombre":"EdadInvalidaPII","edad":250,"peso":70}`, map[string]string{
		echo.HeaderAuthorization: "Bearer " + nutriToken,
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	// 6. Mutaciones exitosas (POST, PUT, PATCH, DELETE) con JWT y API_KEY -> SÍ emiten clinical_audit sin PII ni tokens.
	recCreate := doReq(http.MethodPost, "/pacientes?debug=SecretoQueryPII", `{"nombre":"PacienteSecretoPII","edad":32,"peso":75,"notas":"NotaClinicaPrivada"}`, map[string]string{
		echo.HeaderAuthorization: "Bearer " + nutriToken,
	})
	require.Equal(t, http.StatusCreated, recCreate.Code)
	var creado struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(recCreate.Body.Bytes(), &creado))
	require.NotEmpty(t, creado.ID)

	recPut := doReq(http.MethodPut, "/pacientes/"+creado.ID, `{"nombre":"NombreEditadoPII","edad":33,"peso":74,"porcentaje_grasa":19}`, map[string]string{
		echo.HeaderAuthorization: "Bearer " + nutriToken,
	})
	require.Equal(t, http.StatusOK, recPut.Code)

	recPatch := doReq(http.MethodPatch, "/pacientes/"+creado.ID, `{"peso":73.5}`, map[string]string{
		"X-API-Key": apiKey,
	})
	require.Equal(t, http.StatusOK, recPatch.Code)

	recDelete := doReq(http.MethodDelete, "/pacientes/"+creado.ID, "", map[string]string{
		"X-API-Key": apiKey,
	})
	require.Equal(t, http.StatusNoContent, recDelete.Code)

	// 7. POST fuera de /pacientes* (/ready) -> 405, nunca clinical_audit.
	recPostReady := doReq(http.MethodPost, "/ready", "", map[string]string{
		"X-API-Key": apiKey,
	})
	assert.Equal(t, http.StatusMethodNotAllowed, recPostReady.Code)

	// 8. Revisar logs JSON de clinical_audit: presentes exactamente para las 4 mutaciones exitosas y sin PII/secretos.
	rawLogs := logBuf.String()
	assert.NotContains(t, rawLogs, "PacienteSecretoPII")
	assert.NotContains(t, rawLogs, "NotaClinicaPrivada")
	assert.NotContains(t, rawLogs, "NombreEditadoPII")
	assert.NotContains(t, rawLogs, "EdadInvalidaPII")
	assert.NotContains(t, rawLogs, "NoAuditarViewer")
	assert.NotContains(t, rawLogs, "FiltroPIIQuery")
	assert.NotContains(t, rawLogs, "SecretoQueryPII")
	assert.NotContains(t, rawLogs, apiKey)
	assert.NotContains(t, rawLogs, jwtSecret)
	assert.NotContains(t, rawLogs, nutriToken)

	type logEntry struct {
		Level      string `json:"level"`
		Msg        string `json:"msg"`
		Subject    string `json:"subject"`
		Role       string `json:"role"`
		AuthMethod string `json:"auth_method"`
		Method     string `json:"method"`
		Path       string `json:"path"`
		Route      string `json:"route"`
		Status     int    `json:"status"`
		RequestID  string `json:"request_id"`
	}
	var audits []logEntry
	for _, line := range strings.Split(strings.TrimSpace(rawLogs), "\n") {
		if line == "" {
			continue
		}
		var entry logEntry
		require.NoError(t, json.Unmarshal([]byte(line), &entry))
		if entry.Msg == "clinical_audit" {
			audits = append(audits, entry)
		}
	}
	require.Len(t, audits, 4)

	assert.Equal(t, "INFO", audits[0].Level)
	assert.Equal(t, "usr-nutri-audit", audits[0].Subject)
	assert.Equal(t, "nutricionista", audits[0].Role)
	assert.Equal(t, "jwt", audits[0].AuthMethod)
	assert.Equal(t, http.MethodPost, audits[0].Method)
	assert.Equal(t, "/pacientes", audits[0].Path)
	assert.Equal(t, "/pacientes", audits[0].Route)
	assert.Equal(t, http.StatusCreated, audits[0].Status)
	assert.NotEmpty(t, audits[0].RequestID)

	assert.Equal(t, http.MethodPut, audits[1].Method)
	assert.Equal(t, "usr-nutri-audit", audits[1].Subject)

	assert.Equal(t, http.MethodPatch, audits[2].Method)
	assert.Equal(t, "api-key", audits[2].Subject)
	assert.Equal(t, "admin", audits[2].Role)
	assert.Equal(t, "api_key", audits[2].AuthMethod)

	assert.Equal(t, http.MethodDelete, audits[3].Method)
	assert.Equal(t, http.StatusNoContent, audits[3].Status)

	// 9. Viewer (monitoreo solo lectura) puede consultar GET /metrics y observa contadores consistentes.
	recMetrics := doReq(http.MethodGet, "/metrics", "", map[string]string{
		echo.HeaderAuthorization: "Bearer " + viewerToken,
	})
	require.Equal(t, http.StatusOK, recMetrics.Code)
	assert.Equal(t, prometheusContentType, recMetrics.Header().Get(echo.HeaderContentType))

	metricsBody := recMetrics.Body.String()
	assert.Contains(t, metricsBody, `nutricontrol_http_requests_total{status_class="2xx"} 5`) // GET + POST + PUT + PATCH + DELETE
	assert.Contains(t, metricsBody, `nutricontrol_http_requests_total{status_class="4xx"} 5`) // 401 + 403 + 403 + 400 + 405
	assert.Contains(t, metricsBody, `nutricontrol_auth_failures_total{outcome="unauthorized"} 1`)
	assert.Contains(t, metricsBody, `nutricontrol_auth_failures_total{outcome="forbidden"} 2`)
	assert.Contains(t, metricsBody, `nutricontrol_clinical_audit_events_total{method="POST"} 1`)
	assert.Contains(t, metricsBody, `nutricontrol_clinical_audit_events_total{method="PUT"} 1`)
	assert.Contains(t, metricsBody, `nutricontrol_clinical_audit_events_total{method="PATCH"} 1`)
	assert.Contains(t, metricsBody, `nutricontrol_clinical_audit_events_total{method="DELETE"} 1`)
}

func TestRateLimitMetricsYSinAuthAuditAnonimo(t *testing.T) {
	var logBuf bytes.Buffer
	e := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
		Addr:           ":8080",
		BodyLimit:      defaultBodyLimit,
		RateLimitRPS:   1,
		RateLimitBurst: 1,
		Logger:         newStructuredLogger(&logBuf),
	})

	reqCreate := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Anonimo","edad":28,"peso":65}`))
	reqCreate.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	reqCreate.RemoteAddr = "198.51.100.10:1234"
	recCreate := httptest.NewRecorder()
	e.ServeHTTP(recCreate, reqCreate)
	require.Equal(t, http.StatusCreated, recCreate.Code)

	// Segunda petición inmediata dispara 429; luego esperamos que el contador quede en 1 en /metrics desde otra IP.
	reqLimited := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
	reqLimited.RemoteAddr = "198.51.100.10:1234"
	recLimited := httptest.NewRecorder()
	e.ServeHTTP(recLimited, reqLimited)
	require.Equal(t, http.StatusTooManyRequests, recLimited.Code)

	reqMetrics := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqMetrics.RemoteAddr = "198.51.100.20:1234"
	recMetrics := httptest.NewRecorder()
	e.ServeHTTP(recMetrics, reqMetrics)
	require.Equal(t, http.StatusOK, recMetrics.Code)
	assert.Contains(t, recMetrics.Body.String(), "nutricontrol_rate_limit_exceeded_total 1\n")

	rawLogs := logBuf.String()
	assert.Contains(t, rawLogs, `"msg":"clinical_audit"`)
	assert.Contains(t, rawLogs, `"subject":"anonymous"`)
	assert.Contains(t, rawLogs, `"role":"none"`)
	assert.Contains(t, rawLogs, `"auth_method":"none"`)
}
