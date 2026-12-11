package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nutricontrol/models"
	"nutricontrol/pkg/firestore"
)

func TestResolveAddr(t *testing.T) {
	casos := []struct {
		name     string
		portEnv  string
		expected string
	}{
		{name: "vacio usa 8080 por defecto", portEnv: "", expected: ":8080"},
		{name: "espacios usa 8080 por defecto", portEnv: "   ", expected: ":8080"},
		{name: "puerto numerico agrega dos puntos", portEnv: "9090", expected: ":9090"},
		{name: "puerto con dos puntos se preserva", portEnv: ":3000", expected: ":3000"},
		{name: "recorta espacios alrededor", portEnv: " 8081 ", expected: ":8081"},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, resolveAddr(tc.portEnv))
		})
	}
}

func TestNewEchoMiddlewaresYRoutes(t *testing.T) {
	repo := firestore.NewMockPacienteRepository()
	e := newEcho(repo)

	t.Run("ruta raiz responde 200 y emite X-Request-ID", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "API NutriControl Operativa", rec.Body.String())
		assert.NotEmpty(t, rec.Header().Get(echo.HeaderXRequestID))
	})

	t.Run("ruta health registrada y preserva X-Request-ID entrante", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set(echo.HeaderXRequestID, "req-test-123")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, "req-test-123", rec.Header().Get(echo.HeaderXRequestID))
		assert.Contains(t, rec.Body.String(), `"storage":"mock"`)
	})

	t.Run("middleware Recover intercepta panic y devuelve 500", func(t *testing.T) {
		e.GET("/panic-test", func(c echo.Context) error {
			panic("fallo simulado")
		})
		req := httptest.NewRequest(http.MethodGet, "/panic-test", nil)
		rec := httptest.NewRecorder()

		assert.NotPanics(t, func() {
			e.ServeHTTP(rec, req)
		})
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
	})
}

func TestNewServerTimeouts(t *testing.T) {
	repo := firestore.NewMockPacienteRepository()
	srv := newServer(":9090", repo)

	assert.Equal(t, ":9090", srv.Addr)
	assert.NotNil(t, srv.Handler)
	assert.Equal(t, 5*time.Second, srv.ReadHeaderTimeout)
	assert.Equal(t, 15*time.Second, srv.ReadTimeout)
	assert.Equal(t, 15*time.Second, srv.WriteTimeout)
	assert.Equal(t, 60*time.Second, srv.IdleTimeout)
}

func TestServeGracefulShutdown(t *testing.T) {
	repo := firestore.NewMockPacienteRepository()
	srv := newServer("127.0.0.1:0", repo)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errCh := make(chan error, 1)
	go func() {
		errCh <- serve(ctx, srv, ln, 2*time.Second)
	}()

	// Verificar que el servidor atiende peticiones HTTP reales
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + ln.Addr().String() + "/health")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NotEmpty(t, resp.Header.Get(echo.HeaderXRequestID))

	// Cancelar contexto y comprobar apagado ordenado sin error
	cancel()

	select {
	case serveErr := <-errCh:
		assert.NoError(t, serveErr)
	case <-time.After(3 * time.Second):
		t.Fatal("el servidor no completó el graceful shutdown dentro del tiempo esperado")
	}
}

func TestResolveBodyLimit(t *testing.T) {
	casos := []struct {
		name     string
		envVal   string
		expected string
	}{
		{name: "vacio usa 1M por defecto", envVal: "", expected: "1M"},
		{name: "espacios usa 1M por defecto", envVal: "   ", expected: "1M"},
		{name: "valor valido en KB", envVal: " 512K ", expected: "512K"},
		{name: "valor valido en MB", envVal: "2M", expected: "2M"},
		{name: "cero vuelve al defecto seguro", envVal: "0", expected: "1M"},
		{name: "negativo vuelve al defecto seguro", envVal: "-1M", expected: "1M"},
		{name: "valor invalido vuelve al defecto seguro", envVal: "no-valido", expected: "1M"},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, resolveBodyLimit(tc.envVal))
		})
	}
}

func TestParseCORSOrigins(t *testing.T) {
	casos := []struct {
		name     string
		envVal   string
		expected []string
	}{
		{name: "vacio devuelve nil (CORS desactivado)", envVal: "", expected: nil},
		{name: "solo espacios o comas devuelve nil", envVal: " , , ", expected: nil},
		{name: "un origen se recorta", envVal: " http://localhost:3000 ", expected: []string{"http://localhost:3000"}},
		{name: "multiples origenes separados por coma", envVal: "http://localhost:3000, https://app.nutricontrol.com ,", expected: []string{"http://localhost:3000", "https://app.nutricontrol.com"}},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, parseCORSOrigins(tc.envVal))
		})
	}
}

func TestLoadServerConfig(t *testing.T) {
	t.Setenv("PORT", "9091")
	t.Setenv("BODY_LIMIT", "2M")
	t.Setenv("CORS_ALLOWED_ORIGINS", "http://localhost:5173, https://admin.example.com")
	t.Setenv("RATE_LIMIT_RPS", "15")
	t.Setenv("RATE_LIMIT_BURST", "30")
	t.Setenv("API_KEY", "  secret-test-key  ")
	t.Setenv("JWT_SECRET", "  jwt-super-secret-key-32bytes!!  ")
	t.Setenv("TRUST_PROXY", "true")

	cfg := loadServerConfig()
	assert.Equal(t, ":9091", cfg.Addr)
	assert.Equal(t, "2M", cfg.BodyLimit)
	assert.Equal(t, []string{"http://localhost:5173", "https://admin.example.com"}, cfg.CORSAllowedOrigins)
	assert.Equal(t, 15.0, cfg.RateLimitRPS)
	assert.Equal(t, 30, cfg.RateLimitBurst)
	assert.Equal(t, "secret-test-key", cfg.APIKey)
	assert.Equal(t, "jwt-super-secret-key-32bytes!!", cfg.JWTSecret)
	assert.True(t, cfg.TrustProxy)
	assert.False(t, defaultServerConfig("").TrustProxy)
}

func TestResolveTrustProxy(t *testing.T) {
	casos := []struct {
		name     string
		envVal   string
		expected bool
	}{
		{name: "vacio desactiva proxy confiable", envVal: "", expected: false},
		{name: "solo espacios desactiva proxy confiable", envVal: "   ", expected: false},
		{name: "true habilita proxy confiable", envVal: "true", expected: true},
		{name: "uno con espacios habilita proxy confiable", envVal: " 1 ", expected: true},
		{name: "TRUE mayusculas habilita proxy confiable", envVal: "TRUE", expected: true},
		{name: "false desactiva proxy confiable", envVal: "false", expected: false},
		{name: "cero desactiva proxy confiable", envVal: "0", expected: false},
		{name: "valor invalido recurre a false seguro", envVal: "quizas", expected: false},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, resolveTrustProxy(tc.envVal))
		})
	}
}

func TestCalcRetryAfterSeconds(t *testing.T) {
	casos := []struct {
		name     string
		rps      float64
		expected int
	}{
		{name: "rps alto redondea al minimo 1 segundo", rps: 15, expected: 1},
		{name: "rps exacto 1 devuelve 1 segundo", rps: 1.0, expected: 1},
		{name: "rps 0.5 devuelve 2 segundos", rps: 0.5, expected: 2},
		{name: "rps 0.001 devuelve 1000 segundos", rps: 0.001, expected: 1000},
		{name: "rps minimo positivo se acota al maximo permitido", rps: 1e-12, expected: maxRetryAfterSeconds},
		{name: "rps subnormal extremo se acota sin overflow", rps: 1e-309, expected: maxRetryAfterSeconds},
		{name: "rps cero devuelve 1 seguro", rps: 0, expected: 1},
		{name: "rps negativo devuelve 1 seguro", rps: -5, expected: 1},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, calcRetryAfterSeconds(tc.rps))
		})
	}
}

func TestResolveAPIKey(t *testing.T) {
	casos := []struct {
		name     string
		envVal   string
		expected string
	}{
		{name: "vacio desactiva autenticacion", envVal: "", expected: ""},
		{name: "solo espacios desactiva autenticacion", envVal: "   \t ", expected: ""},
		{name: "recorta espacios alrededor", envVal: " mi-clave-secreta ", expected: "mi-clave-secreta"},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, resolveAPIKey(tc.envVal))
		})
	}
}

func TestResolveJWTSecret(t *testing.T) {
	casos := []struct {
		name     string
		envVal   string
		expected string
	}{
		{name: "vacio desactiva jwt", envVal: "", expected: ""},
		{name: "solo espacios desactiva jwt", envVal: "   \t ", expected: ""},
		{name: "recorta espacios alrededor", envVal: " mi-secreto-jwt-largo ", expected: "mi-secreto-jwt-largo"},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, resolveJWTSecret(tc.envVal))
		})
	}
}

func TestResolveRateLimit(t *testing.T) {
	casos := []struct {
		name          string
		rpsEnv        string
		burstEnv      string
		expectedRPS   float64
		expectedBurst int
	}{
		{name: "vacio desactiva rate limiting", rpsEnv: "", burstEnv: "", expectedRPS: 0, expectedBurst: 0},
		{name: "solo espacios desactiva rate limiting", rpsEnv: "   ", burstEnv: "10", expectedRPS: 0, expectedBurst: 0},
		{name: "cero desactiva rate limiting", rpsEnv: "0", burstEnv: "10", expectedRPS: 0, expectedBurst: 0},
		{name: "negativo desactiva rate limiting", rpsEnv: "-5", burstEnv: "10", expectedRPS: 0, expectedBurst: 0},
		{name: "texto invalido desactiva rate limiting", rpsEnv: "abc", burstEnv: "10", expectedRPS: 0, expectedBurst: 0},
		{name: "NaN e Inf desactivan rate limiting", rpsEnv: "NaN", burstEnv: "10", expectedRPS: 0, expectedBurst: 0},
		{name: "+Inf desactiva rate limiting", rpsEnv: "+Inf", burstEnv: "10", expectedRPS: 0, expectedBurst: 0},
		{name: "-Inf desactiva rate limiting", rpsEnv: "-Inf", burstEnv: "10", expectedRPS: 0, expectedBurst: 0},
		{name: "RPS astronomico sin burst se acota al tope seguro", rpsEnv: "1e308", burstEnv: "", expectedRPS: float64(maxRateLimitRPS), expectedBurst: maxRateLimitBurst},
		{name: "RPS por encima del tope se acota al maximo permitido", rpsEnv: "250000", burstEnv: "", expectedRPS: float64(maxRateLimitRPS), expectedBurst: maxRateLimitBurst},
		{name: "burst por encima del tope se acota al maximo permitido", rpsEnv: "50", burstEnv: "500000", expectedRPS: 50.0, expectedBurst: maxRateLimitBurst},
		{name: "burst fuera de rango entero se acota al maximo permitido", rpsEnv: "50", burstEnv: "99999999999999999999999", expectedRPS: 50.0, expectedBurst: maxRateLimitBurst},
		{name: "RPS entero sin burst usa ceil(RPS)", rpsEnv: "10", burstEnv: "", expectedRPS: 10.0, expectedBurst: 10},
		{name: "RPS decimal sin burst redondea hacia arriba", rpsEnv: "1.5", burstEnv: "", expectedRPS: 1.5, expectedBurst: 2},
		{name: "RPS menor a 1 sin burst fija burst minimo 1", rpsEnv: "0.5", burstEnv: "", expectedRPS: 0.5, expectedBurst: 1},
		{name: "RPS y burst explicitos con espacios", rpsEnv: " 20 ", burstEnv: " 50 ", expectedRPS: 20.0, expectedBurst: 50},
		{name: "burst invalido o <= 0 recurre al burst por defecto", rpsEnv: "10", burstEnv: "no-int", expectedRPS: 10.0, expectedBurst: 10},
		{name: "burst cero recurre al burst por defecto", rpsEnv: "10", burstEnv: "0", expectedRPS: 10.0, expectedBurst: 10},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			rps, burst := resolveRateLimit(tc.rpsEnv, tc.burstEnv)
			assert.Equal(t, tc.expectedRPS, rps)
			assert.Equal(t, tc.expectedBurst, burst)
		})
	}
}

func TestNewEchoBodyLimit(t *testing.T) {
	repo := firestore.NewMockPacienteRepository()
	e := newEchoWithConfig(repo, serverConfig{
		Addr:      ":8080",
		BodyLimit: "100B",
	})

	t.Run("payload dentro del limite responde 201", func(t *testing.T) {
		payload := `{"nombre":"Ana","edad":28,"peso":60,"porcentaje_grasa":20}`
		req := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(payload))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusCreated, rec.Code)
	})

	t.Run("payload que supera Content-Length responde 413", func(t *testing.T) {
		payload := `{"nombre":"Ana","edad":28,"peso":60,"porcentaje_grasa":20,"notas":"` + strings.Repeat("x", 150) + `"}`
		req := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(payload))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	})

	t.Run("payload streaming sin Content-Length que supera limite responde 413 en todos los endpoints de escritura", func(t *testing.T) {
		creado, err := repo.Create(context.Background(), models.Paciente{Nombre: "Stream Test", Edad: 30, Peso: 70})
		require.NoError(t, err)
		ctrl, err := repo.AddControl(context.Background(), creado.ID, models.ControlClinico{
			Fecha:           time.Now().UTC(),
			Peso:            70,
			PorcentajeGrasa: 20,
		})
		require.NoError(t, err)

		relleno := strings.Repeat("y", 150)
		casos := []struct {
			name    string
			method  string
			target  string
			payload string
		}{
			{
				name:    "POST /pacientes",
				method:  http.MethodPost,
				target:  "/pacientes",
				payload: `{"nombre":"Ana","edad":28,"peso":60,"porcentaje_grasa":20,"notas":"` + relleno + `"}`,
			},
			{
				name:    "POST /pacientes/batch",
				method:  http.MethodPost,
				target:  "/pacientes/batch",
				payload: `[{"nombre":"Ana","edad":28,"peso":60,"porcentaje_grasa":20,"notas":"` + relleno + `"}]`,
			},
			{
				name:    "PUT /pacientes/:id",
				method:  http.MethodPut,
				target:  "/pacientes/" + creado.ID,
				payload: `{"nombre":"Ana","edad":28,"peso":60,"porcentaje_grasa":20,"notas":"` + relleno + `"}`,
			},
			{
				name:    "PATCH /pacientes/:id",
				method:  http.MethodPatch,
				target:  "/pacientes/" + creado.ID,
				payload: `{"notas":"` + relleno + `"}`,
			},
			{
				name:    "POST /pacientes/:id/controles",
				method:  http.MethodPost,
				target:  "/pacientes/" + creado.ID + "/controles",
				payload: `{"peso":70,"porcentaje_grasa":20,"notas":"` + relleno + `"}`,
			},
			{
				name:    "PUT /pacientes/:id/controles/:controlId",
				method:  http.MethodPut,
				target:  "/pacientes/" + creado.ID + "/controles/" + ctrl.ID,
				payload: `{"peso":70,"porcentaje_grasa":20,"notas":"` + relleno + `"}`,
			},
			{
				name:    "PATCH /pacientes/:id/controles/:controlId",
				method:  http.MethodPatch,
				target:  "/pacientes/" + creado.ID + "/controles/" + ctrl.ID,
				payload: `{"notas":"` + relleno + `"}`,
			},
		}

		for _, tc := range casos {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.payload+"\n"))
				req.ContentLength = -1
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				rec := httptest.NewRecorder()

				e.ServeHTTP(rec, req)
				assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
			})
		}
	})
}

func TestNewEchoCORS(t *testing.T) {
	t.Run("sin CORS_ALLOWED_ORIGINS no emite cabeceras CORS", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEcho(repo)

		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.Header.Set(echo.HeaderOrigin, "https://evil.example.com")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
	})

	t.Run("con origen permitido responde preflight OPTIONS y cabecera CORS", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:               ":8080",
			BodyLimit:          defaultBodyLimit,
			CORSAllowedOrigins: []string{"http://localhost:3000"},
		})

		reqPre := httptest.NewRequest(http.MethodOptions, "/pacientes", nil)
		reqPre.Header.Set(echo.HeaderOrigin, "http://localhost:3000")
		reqPre.Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodPost)
		recPre := httptest.NewRecorder()

		e.ServeHTTP(recPre, reqPre)
		assert.Equal(t, http.StatusNoContent, recPre.Code)
		assert.Equal(t, "http://localhost:3000", recPre.Header().Get(echo.HeaderAccessControlAllowOrigin))
		assert.Empty(t, recPre.Header().Get(echo.HeaderAccessControlAllowCredentials))

		// Origen no autorizado no recibe Access-Control-Allow-Origin
		reqDisallowed := httptest.NewRequest(http.MethodGet, "/health", nil)
		reqDisallowed.Header.Set(echo.HeaderOrigin, "https://otro.example.com")
		recDisallowed := httptest.NewRecorder()

		e.ServeHTTP(recDisallowed, reqDisallowed)
		assert.Equal(t, http.StatusOK, recDisallowed.Code)
		assert.Empty(t, recDisallowed.Header().Get(echo.HeaderAccessControlAllowOrigin))
	})
}

type partialLimitReader struct {
	data []byte
	done bool
}

func (r *partialLimitReader) Read(p []byte) (int, error) {
	if r.done {
		return 0, echo.ErrStatusRequestEntityTooLarge
	}
	n := copy(p, r.data)
	r.done = true
	return n, echo.ErrStatusRequestEntityTooLarge
}

func (r *partialLimitReader) Close() error { return nil }

func TestStrictJSONSerializerDeserializePropaga413(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodPost, "/pacientes", nil)
	req.Body = &partialLimitReader{data: []byte(`{"nombre":"Ana"}` + "\n")}
	req.ContentLength = -1
	c := e.NewContext(req, httptest.NewRecorder())

	var p models.Paciente
	err := (strictJSONSerializer{}).Deserialize(c, &p)
	assert.True(t, errors.Is(err, echo.ErrStatusRequestEntityTooLarge))
	assert.Empty(t, p.Nombre)
}

func TestNewEchoRateLimit(t *testing.T) {
	t.Run("sin RATE_LIMIT_RPS no limita peticiones", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEcho(repo)

		for i := 0; i < 10; i++ {
			req := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
			req.RemoteAddr = "203.0.113.10:1234"
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
		}
	})

	t.Run("con limite activo permite rafaga, devuelve 429 JSON, aisla por IP, omite health/OPTIONS y conserva CORS", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:               ":8080",
			BodyLimit:          defaultBodyLimit,
			CORSAllowedOrigins: []string{"http://localhost:3000"},
			RateLimitRPS:       0.001,
			RateLimitBurst:     2,
		})

		ip1 := "203.0.113.10:1234"
		ip2 := "203.0.113.20:5678"

		// Ráfaga inicial de 2 peticiones permitida para ip1
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
			req.RemoteAddr = ip1
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
		}

		// La tercera petición de ip1 excede la cuota → 429 JSON manteniendo cabecera CORS
		reqLimited := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqLimited.RemoteAddr = ip1
		reqLimited.Header.Set(echo.HeaderOrigin, "http://localhost:3000")
		recLimited := httptest.NewRecorder()
		e.ServeHTTP(recLimited, reqLimited)
		assert.Equal(t, http.StatusTooManyRequests, recLimited.Code)
		assert.Contains(t, recLimited.Body.String(), `"error"`)
		assert.Contains(t, recLimited.Body.String(), "Demasiadas peticiones")
		assert.Equal(t, "http://localhost:3000", recLimited.Header().Get(echo.HeaderAccessControlAllowOrigin))
		assert.Equal(t, "1000", recLimited.Header().Get(echo.HeaderRetryAfter))

		// Otra IP mantiene su propia cuota intacta
		reqIP2 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqIP2.RemoteAddr = ip2
		recIP2 := httptest.NewRecorder()
		e.ServeHTTP(recIP2, reqIP2)
		assert.Equal(t, http.StatusOK, recIP2.Code)

		// /health, /ready (GET) y preflight OPTIONS siguen permitidos incluso para ip1 bloqueada
		for i := 0; i < 3; i++ {
			for _, probePath := range []string{"/health", "/ready"} {
				reqProbe := httptest.NewRequest(http.MethodGet, probePath, nil)
				reqProbe.RemoteAddr = ip1
				recProbe := httptest.NewRecorder()
				e.ServeHTTP(recProbe, reqProbe)
				assert.Equal(t, http.StatusOK, recProbe.Code)
			}

			reqOpt := httptest.NewRequest(http.MethodOptions, "/pacientes", nil)
			reqOpt.RemoteAddr = ip1
			reqOpt.Header.Set(echo.HeaderOrigin, "http://localhost:3000")
			reqOpt.Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodPost)
			recOpt := httptest.NewRecorder()
			e.ServeHTTP(recOpt, reqOpt)
			assert.Equal(t, http.StatusNoContent, recOpt.Code)
		}

		// POST /ready no exime el rate limiter
		reqPostReady := httptest.NewRequest(http.MethodPost, "/ready", nil)
		reqPostReady.RemoteAddr = ip1
		recPostReady := httptest.NewRecorder()
		e.ServeHTTP(recPostReady, reqPostReady)
		assert.Equal(t, http.StatusTooManyRequests, recPostReady.Code)

		// HEAD bloqueado devuelve 429 sin cuerpo y conserva Retry-After
		reqHead := httptest.NewRequest(http.MethodHead, "/pacientes", nil)
		reqHead.RemoteAddr = ip1
		recHead := httptest.NewRecorder()
		e.ServeHTTP(recHead, reqHead)
		assert.Equal(t, http.StatusTooManyRequests, recHead.Code)
		assert.Equal(t, "1000", recHead.Header().Get(echo.HeaderRetryAfter))
		assert.Empty(t, recHead.Body.String())
	})

	t.Run("RPS alto emite Retry-After minimo de 1 segundo al agotar rafaga", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:           ":8080",
			BodyLimit:      defaultBodyLimit,
			RateLimitRPS:   15,
			RateLimitBurst: 1,
		})

		req1 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		req1.RemoteAddr = "203.0.113.30:1234"
		rec1 := httptest.NewRecorder()
		e.ServeHTTP(rec1, req1)
		assert.Equal(t, http.StatusOK, rec1.Code)

		req2 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		req2.RemoteAddr = "203.0.113.30:1234"
		rec2 := httptest.NewRecorder()
		e.ServeHTTP(rec2, req2)
		assert.Equal(t, http.StatusTooManyRequests, rec2.Code)
		assert.Equal(t, "1", rec2.Header().Get(echo.HeaderRetryAfter))
	})

	t.Run("serverConfig directo con RPS astronomico o burst fuera de tope no desbordan", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		for _, cfg := range []serverConfig{
			{Addr: ":8080", BodyLimit: defaultBodyLimit, RateLimitRPS: 1e308},
			{Addr: ":8080", BodyLimit: defaultBodyLimit, RateLimitRPS: 50, RateLimitBurst: maxRateLimitBurst + 5000},
		} {
			e := newEchoWithConfig(repo, cfg)
			req := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
			req.RemoteAddr = "203.0.113.99:1234"
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
		}
	})
}

func TestNewEchoIPExtractor(t *testing.T) {
	t.Run("sin TRUST_PROXY usa ExtractIPDirect e ignora X-Forwarded-For para evitar spoofing", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:           ":8080",
			BodyLimit:      defaultBodyLimit,
			RateLimitRPS:   0.001,
			RateLimitBurst: 1,
		})

		req1 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		req1.RemoteAddr = "198.51.100.10:1234"
		req1.Header.Set(echo.HeaderXForwardedFor, "203.0.113.1")
		rec1 := httptest.NewRecorder()
		e.ServeHTTP(rec1, req1)
		assert.Equal(t, http.StatusOK, rec1.Code)

		// Cambiar X-Forwarded-For o X-Real-IP desde la misma IP directa no evade la cuota
		req2 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		req2.RemoteAddr = "198.51.100.10:1234"
		req2.Header.Set(echo.HeaderXForwardedFor, "203.0.113.2")
		req2.Header.Set(echo.HeaderXRealIP, "203.0.113.3")
		rec2 := httptest.NewRecorder()
		e.ServeHTTP(rec2, req2)
		assert.Equal(t, http.StatusTooManyRequests, rec2.Code)

		// Otra IP directa conserva su cuota intacta aunque comparta XFF previo
		reqOtro := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqOtro.RemoteAddr = "198.51.100.11:1234"
		reqOtro.Header.Set(echo.HeaderXForwardedFor, "203.0.113.1")
		recOtro := httptest.NewRecorder()
		e.ServeHTTP(recOtro, reqOtro)
		assert.Equal(t, http.StatusOK, recOtro.Code)
	})

	t.Run("con TRUST_PROXY=true usa X-Forwarded-For solo si el salto directo es proxy confiable", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:           ":8080",
			BodyLimit:      defaultBodyLimit,
			RateLimitRPS:   0.001,
			RateLimitBurst: 1,
			TrustProxy:     true,
		})

		// Proxy confiable en red privada (10.0.0.5) reenvía clientes distintos por X-Forwarded-For
		reqC1 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqC1.RemoteAddr = "10.0.0.5:4321"
		reqC1.Header.Set(echo.HeaderXForwardedFor, "203.0.113.50")
		recC1 := httptest.NewRecorder()
		e.ServeHTTP(recC1, reqC1)
		assert.Equal(t, http.StatusOK, recC1.Code)

		reqC2 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqC2.RemoteAddr = "10.0.0.5:4321"
		reqC2.Header.Set(echo.HeaderXForwardedFor, "203.0.113.51")
		recC2 := httptest.NewRecorder()
		e.ServeHTTP(recC2, reqC2)
		assert.Equal(t, http.StatusOK, recC2.Code)

		// Repetir el primer cliente agota su cuota, incluso si antepone otro IP falsificado a la izquierda en XFF
		reqC1Spoofed := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqC1Spoofed.RemoteAddr = "10.0.0.5:4321"
		reqC1Spoofed.Header.Set(echo.HeaderXForwardedFor, "198.51.100.99, 203.0.113.50")
		recC1Spoofed := httptest.NewRecorder()
		e.ServeHTTP(recC1Spoofed, reqC1Spoofed)
		assert.Equal(t, http.StatusTooManyRequests, recC1Spoofed.Code)

		// Cliente público directo (no proxy) intentando falsificar XFF no evade su propia IP real
		reqDirecto1 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqDirecto1.RemoteAddr = "192.0.2.77:5555"
		reqDirecto1.Header.Set(echo.HeaderXForwardedFor, "203.0.113.80")
		recDirecto1 := httptest.NewRecorder()
		e.ServeHTTP(recDirecto1, reqDirecto1)
		assert.Equal(t, http.StatusOK, recDirecto1.Code)

		reqDirecto2 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqDirecto2.RemoteAddr = "192.0.2.77:5555"
		reqDirecto2.Header.Set(echo.HeaderXForwardedFor, "203.0.113.81")
		recDirecto2 := httptest.NewRecorder()
		e.ServeHTTP(recDirecto2, reqDirecto2)
		assert.Equal(t, http.StatusTooManyRequests, recDirecto2.Code)
	})
}

func TestNewEchoAPIKeyAuth(t *testing.T) {
	const testAPIKey = "clave-clinica-super-secreta"

	t.Run("sin API_KEY mantiene acceso abierto en lectura y escritura", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEcho(repo)

		reqGet := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		recGet := httptest.NewRecorder()
		e.ServeHTTP(recGet, reqGet)
		assert.Equal(t, http.StatusOK, recGet.Code)

		reqPost := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Abierto","edad":30,"peso":70}`))
		reqPost.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recPost := httptest.NewRecorder()
		e.ServeHTTP(recPost, reqPost)
		assert.Equal(t, http.StatusCreated, recPost.Code)
	})

	t.Run("API_KEY con solo espacios no activa autenticacion", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:      ":8080",
			BodyLimit: defaultBodyLimit,
			APIKey:    "   ",
		})

		req := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("con API_KEY exime GET /health, GET /ready, GET / y preflight OPTIONS incluyendo X-API-Key en CORS", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:               ":8080",
			BodyLimit:          defaultBodyLimit,
			CORSAllowedOrigins: []string{"http://localhost:3000"},
			APIKey:             testAPIKey,
		})

		for _, tc := range []struct {
			path string
			body string
		}{
			{path: "/health", body: `"status":"ok"`},
			{path: "/ready", body: `"status":"ready"`},
			{path: "/", body: "API NutriControl Operativa"},
		} {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Body.String(), tc.body)
		}

		// POST /ready sin credencial sigue rechazando con 401
		reqPostReady := httptest.NewRequest(http.MethodPost, "/ready", nil)
		recPostReady := httptest.NewRecorder()
		e.ServeHTTP(recPostReady, reqPostReady)
		assert.Equal(t, http.StatusUnauthorized, recPostReady.Code)

		reqOpt := httptest.NewRequest(http.MethodOptions, "/pacientes", nil)
		reqOpt.Header.Set(echo.HeaderOrigin, "http://localhost:3000")
		reqOpt.Header.Set(echo.HeaderAccessControlRequestMethod, http.MethodPost)
		reqOpt.Header.Set(echo.HeaderAccessControlRequestHeaders, "X-API-Key, Content-Type")
		recOpt := httptest.NewRecorder()
		e.ServeHTTP(recOpt, reqOpt)
		assert.Equal(t, http.StatusNoContent, recOpt.Code)
		assert.Equal(t, "http://localhost:3000", recOpt.Header().Get(echo.HeaderAccessControlAllowOrigin))
		assert.Contains(t, recOpt.Header().Get(echo.HeaderAccessControlAllowHeaders), "X-API-Key")

		// OPTIONS sin CORS activo tampoco devuelve 401
		eSinCORS := newEchoWithConfig(repo, serverConfig{
			Addr:      ":8080",
			BodyLimit: defaultBodyLimit,
			APIKey:    testAPIKey,
		})
		reqOptSinCORS := httptest.NewRequest(http.MethodOptions, "/pacientes", nil)
		recOptSinCORS := httptest.NewRecorder()
		eSinCORS.ServeHTTP(recOptSinCORS, reqOptSinCORS)
		assert.NotEqual(t, http.StatusUnauthorized, recOptSinCORS.Code)
	})

	t.Run("con API_KEY rechaza lectura y escritura sin clave o con clave invalida con 401 JSON y conserva CORS", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:               ":8080",
			BodyLimit:          defaultBodyLimit,
			CORSAllowedOrigins: []string{"http://localhost:3000"},
			APIKey:             testAPIKey,
		})

		rutasProtegidas := []struct {
			name   string
			method string
			target string
			body   string
		}{
			{name: "GET pacientes", method: http.MethodGet, target: "/pacientes"},
			{name: "GET export", method: http.MethodGet, target: "/pacientes/export"},
			{name: "POST pacientes", method: http.MethodPost, target: "/pacientes", body: `{"nombre":"Test","edad":30,"peso":70}`},
			{name: "PUT paciente", method: http.MethodPut, target: "/pacientes/paciente-1", body: `{"nombre":"Test","edad":30,"peso":70}`},
			{name: "PATCH paciente", method: http.MethodPatch, target: "/pacientes/paciente-1", body: `{"peso":71}`},
			{name: "DELETE paciente", method: http.MethodDelete, target: "/pacientes/paciente-1"},
			{name: "POST control", method: http.MethodPost, target: "/pacientes/paciente-1/controles", body: `{"peso":70,"porcentaje_grasa":20}`},
		}

		for _, tc := range rutasProtegidas {
			t.Run(tc.name+" sin credencial", func(t *testing.T) {
				req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
				if tc.body != "" {
					req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				}
				req.Header.Set(echo.HeaderOrigin, "http://localhost:3000")
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusUnauthorized, rec.Code)
				assert.Contains(t, rec.Body.String(), `"error"`)
				assert.Contains(t, rec.Body.String(), "No autorizado")
				assert.Equal(t, "http://localhost:3000", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
			})
		}

		credencialesInvalidas := []struct {
			name   string
			header string
			value  string
		}{
			{name: "Bearer incorrecto", header: echo.HeaderAuthorization, value: "Bearer incorrecta"},
			{name: "Bearer vacio", header: echo.HeaderAuthorization, value: "Bearer "},
			{name: "X-API-Key incorrecta", header: "X-API-Key", value: "incorrecta"},
			{name: "X-API-Key vacia", header: "X-API-Key", value: ""},
			{name: "X-API-Key corta", header: "X-API-Key", value: "x"},
			{name: "X-API-Key prefijo parcial", header: "X-API-Key", value: testAPIKey[:5]},
			{name: "X-API-Key longitud extendida", header: "X-API-Key", value: testAPIKey + "-extra"},
			{name: "Authorization sin prefijo Bearer", header: echo.HeaderAuthorization, value: testAPIKey},
		}

		for _, tc := range credencialesInvalidas {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
				req.Header.Set(tc.header, tc.value)
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusUnauthorized, rec.Code)
				assert.Contains(t, rec.Body.String(), "No autorizado")
			})
		}

		// HEAD no debe emitir cuerpo en 401
		reqHead := httptest.NewRequest(http.MethodHead, "/pacientes", nil)
		recHead := httptest.NewRecorder()
		e.ServeHTTP(recHead, reqHead)
		assert.Equal(t, http.StatusUnauthorized, recHead.Code)
		assert.Empty(t, recHead.Body.String())
	})

	t.Run("con API_KEY permite acceso completo con Authorization Bearer o X-API-Key validos", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:      ":8080",
			BodyLimit: defaultBodyLimit,
			APIKey:    testAPIKey,
		})

		// Authorization: Bearer
		reqGetBearer := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqGetBearer.Header.Set(echo.HeaderAuthorization, "Bearer "+testAPIKey)
		recGetBearer := httptest.NewRecorder()
		e.ServeHTTP(recGetBearer, reqGetBearer)
		assert.Equal(t, http.StatusOK, recGetBearer.Code)

		// POST con Bearer en minúscula ("bearer ") también aceptado por valuesFromHeader
		reqPostBearer := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Auth OK","edad":29,"peso":68}`))
		reqPostBearer.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqPostBearer.Header.Set(echo.HeaderAuthorization, "bearer "+testAPIKey)
		recPostBearer := httptest.NewRecorder()
		e.ServeHTTP(recPostBearer, reqPostBearer)
		assert.Equal(t, http.StatusCreated, recPostBearer.Code)

		// X-API-Key
		reqGetKey := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqGetKey.Header.Set("X-API-Key", testAPIKey)
		recGetKey := httptest.NewRecorder()
		e.ServeHTTP(recGetKey, reqGetKey)
		assert.Equal(t, http.StatusOK, recGetKey.Code)
	})

	t.Run("rate limiter actua antes que KeyAuth frente a intentos sin credencial", func(t *testing.T) {
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:           ":8080",
			BodyLimit:      defaultBodyLimit,
			RateLimitRPS:   0.001,
			RateLimitBurst: 1,
			APIKey:         testAPIKey,
		})

		req1 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		req1.RemoteAddr = "198.51.100.44:1234"
		rec1 := httptest.NewRecorder()
		e.ServeHTTP(rec1, req1)
		assert.Equal(t, http.StatusUnauthorized, rec1.Code)

		req2 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		req2.RemoteAddr = "198.51.100.44:1234"
		rec2 := httptest.NewRecorder()
		e.ServeHTTP(rec2, req2)
		assert.Equal(t, http.StatusTooManyRequests, rec2.Code)
	})
}

func TestNewEchoStructuredLogging(t *testing.T) {
	var logBuf bytes.Buffer
	repo := firestore.NewMockPacienteRepository()
	e := newEchoWithConfig(repo, serverConfig{
		Addr:           ":8080",
		BodyLimit:      defaultBodyLimit,
		RateLimitRPS:   0.5,
		RateLimitBurst: 1,
		APIKey:         "clave-ultra-secreta-12345",
		Logger:         newStructuredLogger(&logBuf),
	})

	// 1. Petición pública exitosa: emite evento http_request JSON sin consumir cuota
	reqOK := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqOK.Header.Set(echo.HeaderXRequestID, "req-slog-1")
	recOK := httptest.NewRecorder()
	e.ServeHTTP(recOK, reqOK)
	require.Equal(t, http.StatusOK, recOK.Code)

	// 2. Petición con token inválido y query param clínico: emite auth_unauthorized + http_request (401)
	// sin filtrar el secreto ni el query string completo en logs
	reqAuth := httptest.NewRequest(http.MethodGet, "/pacientes?nombre=PacienteSensible", nil)
	reqAuth.RemoteAddr = "198.51.100.70:1234"
	reqAuth.Header.Set(echo.HeaderAuthorization, "Bearer token-falso-no-filtrar")
	reqAuth.Header.Set(echo.HeaderXRequestID, "req-slog-2")
	recAuth := httptest.NewRecorder()
	e.ServeHTTP(recAuth, reqAuth)
	require.Equal(t, http.StatusUnauthorized, recAuth.Code)

	// 3. Petición posterior desde la misma IP agota ráfaga (1): emite rate_limit_exceeded + http_request (429) y Retry-After: 2
	reqRate := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
	reqRate.RemoteAddr = "198.51.100.70:1234"
	reqRate.Header.Set(echo.HeaderXRequestID, "req-slog-3")
	recRate := httptest.NewRecorder()
	e.ServeHTTP(recRate, reqRate)
	require.Equal(t, http.StatusTooManyRequests, recRate.Code)
	assert.Equal(t, "2", recRate.Header().Get(echo.HeaderRetryAfter))

	rawLogs := logBuf.String()
	assert.NotContains(t, rawLogs, "clave-ultra-secreta-12345")
	assert.NotContains(t, rawLogs, "token-falso-no-filtrar")
	assert.NotContains(t, rawLogs, "PacienteSensible")

	lines := strings.Split(strings.TrimSpace(rawLogs), "\n")
	require.GreaterOrEqual(t, len(lines), 5)

	var eventos []map[string]any
	for _, line := range lines {
		var entry map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &entry))
		eventos = append(eventos, entry)
	}

	tieneEvento := func(msg, level string, extra func(map[string]any) bool) bool {
		for _, ev := range eventos {
			if ev["msg"] == msg && ev["level"] == level && extra(ev) {
				return true
			}
		}
		return false
	}

	assert.True(t, tieneEvento("http_request", "INFO", func(ev map[string]any) bool {
		return ev["method"] == http.MethodGet &&
			ev["path"] == "/health" &&
			ev["status"] == float64(http.StatusOK) &&
			ev["request_id"] == "req-slog-1"
	}))
	assert.True(t, tieneEvento("auth_unauthorized", "WARN", func(ev map[string]any) bool {
		return ev["path"] == "/pacientes" &&
			ev["route"] == "/pacientes" &&
			ev["remote_ip"] == "198.51.100.70" &&
			ev["request_id"] == "req-slog-2"
	}))
	assert.True(t, tieneEvento("http_request", "WARN", func(ev map[string]any) bool {
		return ev["path"] == "/pacientes" &&
			ev["status"] == float64(http.StatusUnauthorized) &&
			ev["request_id"] == "req-slog-2"
	}))
	assert.True(t, tieneEvento("rate_limit_exceeded", "WARN", func(ev map[string]any) bool {
		return ev["remote_ip"] == "198.51.100.70" &&
			ev["retry_after_seconds"] == float64(2) &&
			ev["request_id"] == "req-slog-3"
	}))
	assert.True(t, tieneEvento("http_request", "WARN", func(ev map[string]any) bool {
		return ev["path"] == "/pacientes" &&
			ev["status"] == float64(http.StatusTooManyRequests) &&
			ev["request_id"] == "req-slog-3"
	}))
}

type repoReadyFailingMock struct {
	*firestore.MockPacienteRepository
	err error
}

func (r *repoReadyFailingMock) Ping(ctx context.Context) error {
	return r.err
}

func TestNewEchoReadyCheck503YLogging(t *testing.T) {
	var logBuf bytes.Buffer
	repo := &repoReadyFailingMock{
		MockPacienteRepository: firestore.NewMockPacienteRepository(),
		err:                    errors.New("firestore unreachable"),
	}
	e := newEchoWithConfig(repo, serverConfig{
		Addr:           ":8080",
		BodyLimit:      defaultBodyLimit,
		RateLimitRPS:   0.001,
		RateLimitBurst: 1,
		APIKey:         "clave-secreta-ready",
		Logger:         newStructuredLogger(&logBuf),
	})

	req := httptest.NewRequest(http.MethodGet, "/ready", nil)
	req.Header.Set(echo.HeaderXRequestID, "req-ready-503")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), `"not_ready"`)
	assert.NotContains(t, rec.Body.String(), "firestore unreachable")

	var logEntry map[string]any
	require.NoError(t, json.Unmarshal([]byte(strings.TrimSpace(logBuf.String())), &logEntry))
	assert.Equal(t, "http_request", logEntry["msg"])
	assert.Equal(t, "ERROR", logEntry["level"])
	assert.Equal(t, "/ready", logEntry["path"])
	assert.Equal(t, float64(http.StatusServiceUnavailable), logEntry["status"])
	assert.Equal(t, "req-ready-503", logEntry["request_id"])
}

func firmarJWTTest(t *testing.T, secret string, method jwt.SigningMethod, sub, role string, exp *time.Time) string {
	t.Helper()
	claims := jwt.MapClaims{}
	if sub != "" {
		claims["sub"] = sub
	}
	if role != "" {
		claims["role"] = role
	}
	if exp != nil {
		claims["exp"] = jwt.NewNumericDate(*exp)
	}
	tok := jwt.NewWithClaims(method, claims)
	if method == jwt.SigningMethodNone {
		signed, err := tok.SignedString(jwt.UnsafeAllowNoneSignatureType)
		require.NoError(t, err)
		return signed
	}
	signed, err := tok.SignedString([]byte(secret))
	require.NoError(t, err)
	return signed
}

func TestNewEchoJWTAuthYRBAC(t *testing.T) {
	const (
		jwtSecret = "secreto-jwt-clinico-muy-seguro-32chars"
		apiKey    = "clave-servicio-api-key-integracion"
	)
	futuro := time.Now().Add(time.Hour)
	pasado := time.Now().Add(-time.Minute)

	t.Run("JWT_SECRET valida token HS256 y aplica RBAC viewer vs nutricionista y admin", func(t *testing.T) {
		var logBuf bytes.Buffer
		repo := firestore.NewMockPacienteRepository()
		e := newEchoWithConfig(repo, serverConfig{
			Addr:               ":8080",
			BodyLimit:          "50B",
			CORSAllowedOrigins: []string{"http://localhost:3000"},
			JWTSecret:          jwtSecret,
			Logger:             newStructuredLogger(&logBuf),
		})

		viewerToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "usr-viewer-1", "viewer", &futuro)
		nutriToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "usr-nutri-1", "nutricionista", &futuro)
		adminToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "usr-admin-1", "admin", &futuro)
		guestToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "usr-guest-1", "guest", &futuro)

		// Rutas públicas exentas sin token
		for _, path := range []string{"/", "/health", "/ready"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code, path)
		}

		// Viewer puede leer
		reqGet := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqGet.Header.Set(echo.HeaderAuthorization, "Bearer "+viewerToken)
		recGet := httptest.NewRecorder()
		e.ServeHTTP(recGet, reqGet)
		assert.Equal(t, http.StatusOK, recGet.Code)

		reqHead := httptest.NewRequest(http.MethodHead, "/pacientes", nil)
		reqHead.Header.Set(echo.HeaderAuthorization, "Bearer "+viewerToken)
		recHead := httptest.NewRecorder()
		e.ServeHTTP(recHead, reqHead)
		assert.Equal(t, http.StatusMethodNotAllowed, recHead.Code)

		// Viewer recibe 403 en escritura (y antes de BodyLimit)
		for _, tc := range []struct {
			method string
			path   string
			body   string
		}{
			{http.MethodPost, "/pacientes", `{"nombre":"Bloqueado","edad":30,"peso":70,"porcentaje_grasa":20,"extra":"excede-50-bytes"}`},
			{http.MethodPut, "/pacientes/paciente-001", `{"nombre":"Edit","edad":30,"peso":70,"porcentaje_grasa":20}`},
			{http.MethodPatch, "/pacientes/paciente-001", `{"peso":71}`},
			{http.MethodDelete, "/pacientes/paciente-001", ""},
			{http.MethodPost, "/pacientes/paciente-001/restore", ""},
			{http.MethodPost, "/pacientes/paciente-001/controles", `{"peso":70,"porcentaje_grasa":20}`},
			{http.MethodPost, "/ready", ""},
		} {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			if tc.body != "" {
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			}
			req.Header.Set(echo.HeaderOrigin, "http://localhost:3000")
			req.Header.Set(echo.HeaderAuthorization, "Bearer "+viewerToken)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusForbidden, rec.Code, tc.method+" "+tc.path)
			assert.Contains(t, rec.Body.String(), "Acceso denegado para este rol")
			assert.Equal(t, "http://localhost:3000", rec.Header().Get(echo.HeaderAccessControlAllowOrigin))
		}

		// Rol desconocido recibe 403 incluso en lectura
		reqGuest := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqGuest.Header.Set(echo.HeaderAuthorization, "Bearer "+guestToken)
		recGuest := httptest.NewRecorder()
		e.ServeHTTP(recGuest, reqGuest)
		assert.Equal(t, http.StatusForbidden, recGuest.Code)

		// Nutricionista y admin tienen acceso de escritura (usamos instancia con BodyLimit normal)
		eWrite := newEchoWithConfig(repo, serverConfig{
			Addr:      ":8080",
			BodyLimit: defaultBodyLimit,
			JWTSecret: jwtSecret,
			Logger:    newStructuredLogger(&logBuf),
		})
		for _, tok := range []string{nutriToken, adminToken} {
			reqPost := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Permitido","edad":30,"peso":70}`))
			reqPost.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			reqPost.Header.Set(echo.HeaderAuthorization, "Bearer "+tok)
			recPost := httptest.NewRecorder()
			eWrite.ServeHTTP(recPost, reqPost)
			assert.Equal(t, http.StatusCreated, recPost.Code)
		}

		// Logging de auth_forbidden (WARN) sin filtrar el JWT completo
		rawLogs := logBuf.String()
		assert.NotContains(t, rawLogs, viewerToken)
		assert.NotContains(t, rawLogs, jwtSecret)
		assert.Contains(t, rawLogs, `"msg":"auth_forbidden"`)
		assert.Contains(t, rawLogs, `"level":"WARN"`)
		assert.Contains(t, rawLogs, `"subject":"usr-viewer-1"`)
		assert.Contains(t, rawLogs, `"role":"viewer"`)
	})

	t.Run("tokens invalidos, expirados, sin claims o con otro algoritmo responden 401", func(t *testing.T) {
		e := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
			Addr:      ":8080",
			BodyLimit: defaultBodyLimit,
			JWTSecret: jwtSecret,
			Logger:    newStructuredLogger(io.Discard),
		})

		invalidos := []struct {
			name   string
			header string
			val    string
		}{
			{"sin cabecera", "", ""},
			{"token malformado", echo.HeaderAuthorization, "Bearer no.es.jwt"},
			{"firma incorrecta", echo.HeaderAuthorization, "Bearer " + firmarJWTTest(t, "otro-secreto", jwt.SigningMethodHS256, "u1", "admin", &futuro)},
			{"token expirado", echo.HeaderAuthorization, "Bearer " + firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "u1", "admin", &pasado)},
			{"sin exp", echo.HeaderAuthorization, "Bearer " + firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "u1", "admin", nil)},
			{"sin sub", echo.HeaderAuthorization, "Bearer " + firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "", "admin", &futuro)},
			{"sin role", echo.HeaderAuthorization, "Bearer " + firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "u1", "", &futuro)},
			{"algoritmo none", echo.HeaderAuthorization, "Bearer " + firmarJWTTest(t, "", jwt.SigningMethodNone, "u1", "admin", &futuro)},
			{"HS512 rechazado", echo.HeaderAuthorization, "Bearer " + firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS512, "u1", "admin", &futuro)},
			{"X-API-Key rechazada si no hay API_KEY", "X-API-Key", firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "u1", "admin", &futuro)},
		}

		for _, tc := range invalidos {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
				if tc.header != "" {
					req.Header.Set(tc.header, tc.val)
				}
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)
				assert.Equal(t, http.StatusUnauthorized, rec.Code)
				assert.Contains(t, rec.Body.String(), "No autorizado")
			})
		}
	})

	t.Run("convivencia dual API_KEY y JWT_SECRET", func(t *testing.T) {
		e := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
			Addr:      ":8080",
			BodyLimit: defaultBodyLimit,
			APIKey:    apiKey,
			JWTSecret: jwtSecret,
			Logger:    newStructuredLogger(io.Discard),
		})
		viewerToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "u-viewer", "viewer", &futuro)
		adminToken := firmarJWTTest(t, jwtSecret, jwt.SigningMethodHS256, "u-admin", "admin", &futuro)

		// X-API-Key valida permite lectura y escritura
		reqKey := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Via Key","edad":25,"peso":60}`))
		reqKey.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqKey.Header.Set("X-API-Key", apiKey)
		recKey := httptest.NewRecorder()
		e.ServeHTTP(recKey, reqKey)
		assert.Equal(t, http.StatusCreated, recKey.Code)

		// Authorization: Bearer con API_KEY tambien funciona
		reqBearerKey := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Via Bearer Key","edad":25,"peso":60}`))
		reqBearerKey.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqBearerKey.Header.Set(echo.HeaderAuthorization, "Bearer "+apiKey)
		recBearerKey := httptest.NewRecorder()
		e.ServeHTTP(recBearerKey, reqBearerKey)
		assert.Equal(t, http.StatusCreated, recBearerKey.Code)

		// Authorization: Bearer con JWT aplica RBAC
		reqViewerPost := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Deny","edad":25,"peso":60}`))
		reqViewerPost.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqViewerPost.Header.Set(echo.HeaderAuthorization, "Bearer "+viewerToken)
		recViewerPost := httptest.NewRecorder()
		e.ServeHTTP(recViewerPost, reqViewerPost)
		assert.Equal(t, http.StatusForbidden, recViewerPost.Code)

		reqAdminPost := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Via JWT Admin","edad":25,"peso":60}`))
		reqAdminPost.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqAdminPost.Header.Set(echo.HeaderAuthorization, "Bearer "+adminToken)
		recAdminPost := httptest.NewRecorder()
		e.ServeHTTP(recAdminPost, reqAdminPost)
		assert.Equal(t, http.StatusCreated, recAdminPost.Code)

		// X-API-Key nunca acepta un JWT aunque sea valido
		reqJWTInKeyHeader := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqJWTInKeyHeader.Header.Set("X-API-Key", adminToken)
		recJWTInKeyHeader := httptest.NewRecorder()
		e.ServeHTTP(recJWTInKeyHeader, reqJWTInKeyHeader)
		assert.Equal(t, http.StatusUnauthorized, recJWTInKeyHeader.Code)
	})
}

var _ io.ReadCloser = (*partialLimitReader)(nil)
