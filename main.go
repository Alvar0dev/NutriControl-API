package main

import (
	stdbytes "bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/labstack/gommon/bytes"
	"golang.org/x/time/rate"

	"nutricontrol/handlers"
	"nutricontrol/pkg/firestore"
)

const (
	defaultAddr          = ":8080"
	defaultBodyLimit     = "1M"
	defaultRateLimitTTL  = 3 * time.Minute
	maxRateLimitRPS      = 100000
	maxRateLimitBurst    = 100000
	maxRetryAfterSeconds = 86400
	readHeaderTimeout    = 5 * time.Second
	readTimeout          = 15 * time.Second
	writeTimeout         = 15 * time.Second
	idleTimeout          = 60 * time.Second
	shutdownTimeout      = 10 * time.Second

	roleViewer        = "viewer"
	roleNutricionista = "nutricionista"
	roleAdmin         = "admin"

	contextKeySubject    = "auth_subject"
	contextKeyRole       = "auth_role"
	contextKeyAuthMethod = "auth_method"
)

type nutricontrolClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type serverConfig struct {
	Addr               string
	BodyLimit          string
	CORSAllowedOrigins []string
	RateLimitRPS       float64
	RateLimitBurst     int
	APIKey             string
	JWTSecret          string
	TrustProxy         bool
	Logger             *slog.Logger
}

// newStructuredLogger construye un logger JSON estándar (log/slog) sobre w.
func newStructuredLogger(w io.Writer) *slog.Logger {
	if w == nil {
		w = io.Discard
	}
	return slog.New(slog.NewJSONHandler(w, nil))
}

// calcRetryAfterSeconds calcula los segundos enteros para Retry-After (>= 1, acotado a 86400s).
func calcRetryAfterSeconds(rps float64) int {
	if rps <= 0 || math.IsNaN(rps) || math.IsInf(rps, 0) {
		return 1
	}
	secs := math.Ceil(1.0 / rps)
	if math.IsInf(secs, 0) || secs >= float64(maxRetryAfterSeconds) {
		return maxRetryAfterSeconds
	}
	if secs < 1 {
		return 1
	}
	return int(secs)
}

// resolveAddr normaliza el valor de la variable de entorno PORT al formato ":<puerto>".
func resolveAddr(portEnv string) string {
	port := strings.TrimSpace(portEnv)
	if port == "" {
		return defaultAddr
	}
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}

// resolveBodyLimit valida BODY_LIMIT con la gramática de Echo/gommon para evitar panics en arranque,
// recurriendo al límite por defecto cuando el valor falta, es <= 0 o tiene formato inválido.
func resolveBodyLimit(limitEnv string) string {
	limit := strings.TrimSpace(limitEnv)
	if limit == "" {
		return defaultBodyLimit
	}
	parsed, err := bytes.Parse(limit)
	if err != nil || parsed <= 0 {
		slog.Warn("BODY_LIMIT inválido, usando valor por defecto", slog.String("raw", limitEnv), slog.String("default", defaultBodyLimit))
		return defaultBodyLimit
	}
	return limit
}

// parseCORSOrigins extrae los orígenes permitidos separados por coma; devuelve nil si no hay ninguno.
func parseCORSOrigins(originsEnv string) []string {
	parts := strings.Split(originsEnv, ",")
	var origins []string
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	return origins
}

// clampRateLimit acota RPS y ráfaga al tope seguro para impedir desbordamientos al convertir float64 a int.
func clampRateLimit(rps float64, burst int) (float64, int, bool, bool) {
	rpsClamped := false
	burstClamped := false
	if rps > maxRateLimitRPS {
		rps = maxRateLimitRPS
		rpsClamped = true
	}
	if burst <= 0 {
		burst = int(math.Max(1, math.Ceil(rps)))
	}
	if burst > maxRateLimitBurst {
		burst = maxRateLimitBurst
		burstClamped = true
	}
	return rps, burst, rpsClamped, burstClamped
}

// resolveRateLimit valida RATE_LIMIT_RPS y RATE_LIMIT_BURST de forma segura sin provocar panics ni overflows;
// si RATE_LIMIT_RPS falta o es <= 0/inválido devuelve (0, 0) dejando el rate limiting desactivado.
func resolveRateLimit(rpsEnv, burstEnv string) (float64, int) {
	rawRPS := strings.TrimSpace(rpsEnv)
	if rawRPS == "" {
		return 0, 0
	}
	rps, err := strconv.ParseFloat(rawRPS, 64)
	if err != nil || math.IsNaN(rps) || math.IsInf(rps, 0) || rps <= 0 {
		slog.Warn("RATE_LIMIT_RPS inválido, rate limiting desactivado", slog.String("raw", rpsEnv))
		return 0, 0
	}

	clampedRPS, defaultBurst, rpsClamped, _ := clampRateLimit(rps, 0)
	if rpsClamped {
		slog.Warn("RATE_LIMIT_RPS excede el máximo, acotado", slog.Float64("raw_rps", rps), slog.Int("max_rps", maxRateLimitRPS))
	}

	rawBurst := strings.TrimSpace(burstEnv)
	if rawBurst == "" {
		return clampedRPS, defaultBurst
	}
	parsedBurst, err := strconv.Atoi(rawBurst)
	if errors.Is(err, strconv.ErrRange) && !strings.HasPrefix(rawBurst, "-") {
		slog.Warn("RATE_LIMIT_BURST excede el máximo, acotado", slog.String("raw", burstEnv), slog.Int("max_burst", maxRateLimitBurst))
		return clampedRPS, maxRateLimitBurst
	}
	if err != nil || parsedBurst <= 0 {
		slog.Warn("RATE_LIMIT_BURST inválido, usando ráfaga por defecto", slog.String("raw", burstEnv), slog.Int("default_burst", defaultBurst))
		return clampedRPS, defaultBurst
	}

	_, finalBurst, _, burstClamped := clampRateLimit(clampedRPS, parsedBurst)
	if burstClamped {
		slog.Warn("RATE_LIMIT_BURST excede el máximo, acotado", slog.Int("raw_burst", parsedBurst), slog.Int("max_burst", maxRateLimitBurst))
	}
	return clampedRPS, finalBurst
}

// resolveAPIKey normaliza API_KEY recortando espacios y advierte si solo contiene espacios,
// dejando la autenticación desactivada cuando queda vacía.
func resolveAPIKey(apiKeyEnv string) string {
	key := strings.TrimSpace(apiKeyEnv)
	if key == "" && apiKeyEnv != "" {
		slog.Warn("API_KEY solo contiene espacios, autenticación desactivada")
	}
	return key
}

// resolveJWTSecret normaliza JWT_SECRET recortando espacios y advierte si solo contiene espacios.
func resolveJWTSecret(secretEnv string) string {
	secret := strings.TrimSpace(secretEnv)
	if secret == "" && secretEnv != "" {
		slog.Warn("JWT_SECRET solo contiene espacios, autenticación JWT desactivada")
	}
	return secret
}

func isPublicAuthExempt(c echo.Context) bool {
	if c.Request().Method == http.MethodOptions {
		return true
	}
	return c.Request().Method == http.MethodGet && (c.Path() == "/health" || c.Path() == "/ready" || c.Path() == "/")
}

func isBearerCredential(c echo.Context, key string) bool {
	for _, hdr := range c.Request().Header.Values(echo.HeaderAuthorization) {
		if len(hdr) >= 7 && strings.EqualFold(hdr[:7], "Bearer ") && hdr[7:] == key {
			return true
		}
	}
	return false
}

func parseAndValidateJWT(tokenStr string, secret []byte) (*nutricontrolClaims, error) {
	if len(secret) == 0 {
		return nil, errors.New("jwt secret vacío")
	}
	claims := new(nutricontrolClaims)
	token, err := jwt.ParseWithClaims(
		tokenStr,
		claims,
		func(t *jwt.Token) (any, error) { return secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	)
	if err != nil || !token.Valid {
		return nil, errors.New("jwt inválido")
	}
	claims.Subject = strings.TrimSpace(claims.Subject)
	claims.Role = strings.ToLower(strings.TrimSpace(claims.Role))
	if claims.Subject == "" || claims.Role == "" {
		return nil, errors.New("claims obligatorios ausentes")
	}
	return claims, nil
}

func canAccessMethod(role, httpMethod string) bool {
	switch role {
	case roleAdmin, roleNutricionista:
		return true
	case roleViewer:
		return httpMethod == http.MethodGet || httpMethod == http.MethodHead
	default:
		return false
	}
}

// resolveTrustProxy interpreta TRUST_PROXY de forma segura; valores vacíos o inválidos devuelven false
// para evitar aceptar cabeceras X-Forwarded-For sin proxy inverso de confianza delante.
func resolveTrustProxy(trustProxyEnv string) bool {
	raw := strings.TrimSpace(trustProxyEnv)
	if raw == "" {
		return false
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		slog.Warn("TRUST_PROXY inválido, usando false por defecto", slog.String("raw", trustProxyEnv))
		return false
	}
	return parsed
}

func defaultServerConfig(addr string) serverConfig {
	return serverConfig{
		Addr:      resolveAddr(addr),
		BodyLimit: defaultBodyLimit,
	}
}

func loadServerConfig() serverConfig {
	rps, burst := resolveRateLimit(os.Getenv("RATE_LIMIT_RPS"), os.Getenv("RATE_LIMIT_BURST"))
	return serverConfig{
		Addr:               resolveAddr(os.Getenv("PORT")),
		BodyLimit:          resolveBodyLimit(os.Getenv("BODY_LIMIT")),
		CORSAllowedOrigins: parseCORSOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),
		RateLimitRPS:       rps,
		RateLimitBurst:     burst,
		APIKey:             resolveAPIKey(os.Getenv("API_KEY")),
		JWTSecret:          resolveJWTSecret(os.Getenv("JWT_SECRET")),
		TrustProxy:         resolveTrustProxy(os.Getenv("TRUST_PROXY")),
	}
}

type strictJSONSerializer struct {
	echo.DefaultJSONSerializer
}

// Deserialize lee el cuerpo completo antes de parsear JSON para evitar que json.Decoder (Go <=1.26)
// descarte echo.ErrStatusRequestEntityTooLarge cuando un valor JSON cierra dentro del mismo Read.
func (strictJSONSerializer) Deserialize(c echo.Context, i any) error {
	body, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return err
	}
	if len(stdbytes.TrimSpace(body)) == 0 {
		return io.EOF
	}
	return json.Unmarshal(body, i)
}

// newRequestLoggerMiddleware registra cada petición HTTP vía log/slog omitiendo el query string para no exponer filtros clínicos.
func newRequestLoggerMiddleware(logger *slog.Logger) echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogLatency:      true,
		LogRemoteIP:     true,
		LogMethod:       true,
		LogURIPath:      true,
		LogRoutePath:    true,
		LogRequestID:    true,
		LogStatus:       true,
		LogError:        true,
		LogResponseSize: true,
		HandleError:     true,
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			level := slog.LevelInfo
			if v.Status >= http.StatusInternalServerError || (v.Error != nil && v.Status < http.StatusBadRequest) {
				level = slog.LevelError
			} else if v.Status == http.StatusTooManyRequests || v.Status == http.StatusUnauthorized || v.Status == http.StatusForbidden {
				level = slog.LevelWarn
			}
			attrs := []slog.Attr{
				slog.String("method", v.Method),
				slog.String("path", v.URIPath),
				slog.String("route", v.RoutePath),
				slog.Int("status", v.Status),
				slog.Duration("latency", v.Latency),
				slog.String("remote_ip", v.RemoteIP),
				slog.String("request_id", v.RequestID),
				slog.Int64("bytes_out", v.ResponseSize),
			}
			if v.Error != nil {
				attrs = append(attrs, slog.String("error", v.Error.Error()))
			}
			logger.LogAttrs(c.Request().Context(), level, "http_request", attrs...)
			return nil
		},
	})
}

// newEchoWithConfig construye Echo con middlewares operativos, IPExtractor seguro, observabilidad slog, protección de entrada (CORS, RateLimit con Retry-After, API Key opcionales, BodyLimit) y rutas.
func newEchoWithConfig(repo firestore.PacienteRepository, cfg serverConfig) *echo.Echo {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}

	e := echo.New()
	e.HideBanner = true
	e.JSONSerializer = strictJSONSerializer{}
	if cfg.TrustProxy {
		e.IPExtractor = echo.ExtractIPFromXFFHeader(
			echo.TrustLoopback(true),
			echo.TrustLinkLocal(true),
			echo.TrustPrivateNet(true),
		)
	} else {
		e.IPExtractor = echo.ExtractIPDirect()
	}

	e.Use(middleware.RequestID())
	e.Use(newRequestLoggerMiddleware(logger))
	e.Use(middleware.RecoverWithConfig(middleware.RecoverConfig{
		LogErrorFunc: func(c echo.Context, err error, stack []byte) error {
			logger.Error("panic_recovered",
				slog.Any("error", err),
				slog.String("method", c.Request().Method),
				slog.String("path", c.Request().URL.Path),
				slog.String("route", c.Path()),
				slog.String("request_id", c.Response().Header().Get(echo.HeaderXRequestID)),
			)
			return err
		},
	}))
	if len(cfg.CORSAllowedOrigins) > 0 {
		e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
			AllowOrigins:     cfg.CORSAllowedOrigins,
			AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
			AllowHeaders:     []string{echo.HeaderOrigin, echo.HeaderContentType, echo.HeaderAccept, echo.HeaderAuthorization, "X-API-Key", echo.HeaderXRequestID},
			AllowCredentials: false,
		}))
	}
	if cfg.RateLimitRPS > 0 && !math.IsNaN(cfg.RateLimitRPS) && !math.IsInf(cfg.RateLimitRPS, 0) {
		rateRPS, burst, _, _ := clampRateLimit(cfg.RateLimitRPS, cfg.RateLimitBurst)
		retryAfterSecs := calcRetryAfterSeconds(rateRPS)
		retryAfterHeader := strconv.Itoa(retryAfterSecs)
		limiterStore := middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
			Rate:      rate.Limit(rateRPS),
			Burst:     burst,
			ExpiresIn: defaultRateLimitTTL,
		})
		e.Use(middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
			Skipper: func(c echo.Context) bool {
				if c.Request().Method == http.MethodOptions {
					return true
				}
				return c.Request().Method == http.MethodGet && (c.Path() == "/health" || c.Path() == "/ready")
			},
			Store: limiterStore,
			DenyHandler: func(c echo.Context, identifier string, err error) error {
				c.Response().Header().Set(echo.HeaderRetryAfter, retryAfterHeader)
				logger.Warn("rate_limit_exceeded",
					slog.String("remote_ip", identifier),
					slog.String("method", c.Request().Method),
					slog.String("path", c.Request().URL.Path),
					slog.String("route", c.Path()),
					slog.String("request_id", c.Response().Header().Get(echo.HeaderXRequestID)),
					slog.Int("retry_after_seconds", retryAfterSecs),
				)
				return echo.NewHTTPError(http.StatusTooManyRequests, map[string]string{
					"error": "Demasiadas peticiones, intente nuevamente más tarde",
				})
			},
		}))
	}
	apiKey := strings.TrimSpace(cfg.APIKey)
	jwtSecret := strings.TrimSpace(cfg.JWTSecret)
	if apiKey != "" || jwtSecret != "" {
		var expectedKeyHash [32]byte
		if apiKey != "" {
			expectedKeyHash = sha256.Sum256([]byte(apiKey))
		}
		jwtSecretBytes := []byte(jwtSecret)
		keyLookup := "header:" + echo.HeaderAuthorization
		if apiKey != "" {
			keyLookup += ",header:X-API-Key"
		}
		e.Use(middleware.KeyAuthWithConfig(middleware.KeyAuthConfig{
			Skipper:    isPublicAuthExempt,
			KeyLookup:  keyLookup,
			AuthScheme: "Bearer",
			Validator: func(key string, c echo.Context) (bool, error) {
				if apiKey != "" {
					providedKeyHash := sha256.Sum256([]byte(key))
					if subtle.ConstantTimeCompare(providedKeyHash[:], expectedKeyHash[:]) == 1 {
						c.Set(contextKeyAuthMethod, "api_key")
						c.Set(contextKeySubject, "api-key")
						c.Set(contextKeyRole, roleAdmin)
						return true, nil
					}
				}
				if len(jwtSecretBytes) > 0 && isBearerCredential(c, key) {
					claims, err := parseAndValidateJWT(key, jwtSecretBytes)
					if err == nil {
						c.Set(contextKeyAuthMethod, "jwt")
						c.Set(contextKeySubject, claims.Subject)
						c.Set(contextKeyRole, claims.Role)
						return true, nil
					}
				}
				return false, nil
			},
			ErrorHandler: func(err error, c echo.Context) error {
				logger.Warn("auth_unauthorized",
					slog.String("remote_ip", c.RealIP()),
					slog.String("method", c.Request().Method),
					slog.String("path", c.Request().URL.Path),
					slog.String("route", c.Path()),
					slog.String("request_id", c.Response().Header().Get(echo.HeaderXRequestID)),
				)
				return echo.NewHTTPError(http.StatusUnauthorized, map[string]string{
					"error": "No autorizado",
				})
			},
		}))
	}
	if jwtSecret != "" {
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
				if isPublicAuthExempt(c) {
					return next(c)
				}
				if method, _ := c.Get(contextKeyAuthMethod).(string); method == "api_key" {
					return next(c)
				}
				role, _ := c.Get(contextKeyRole).(string)
				if canAccessMethod(role, c.Request().Method) {
					return next(c)
				}
				sub, _ := c.Get(contextKeySubject).(string)
				logger.Warn("auth_forbidden",
					slog.String("remote_ip", c.RealIP()),
					slog.String("method", c.Request().Method),
					slog.String("path", c.Request().URL.Path),
					slog.String("route", c.Path()),
					slog.String("request_id", c.Response().Header().Get(echo.HeaderXRequestID)),
					slog.String("subject", sub),
					slog.String("role", role),
				)
				return echo.NewHTTPError(http.StatusForbidden, map[string]string{
					"error": "Acceso denegado para este rol",
				})
			}
		})
	}
	e.Use(middleware.BodyLimit(resolveBodyLimit(cfg.BodyLimit)))

	handlers.SetupRoutes(e, repo)

	e.GET("/", func(c echo.Context) error {
		return c.String(http.StatusOK, "API NutriControl Operativa")
	})

	return e
}

// newEcho construye la instancia de Echo con la configuración segura por defecto.
func newEcho(repo firestore.PacienteRepository) *echo.Echo {
	return newEchoWithConfig(repo, defaultServerConfig(""))
}

// newServerWithConfig configura un *http.Server con timeouts explícitos y la configuración HTTP dada.
func newServerWithConfig(cfg serverConfig, repo firestore.PacienteRepository) *http.Server {
	return &http.Server{
		Addr:              cfg.Addr,
		Handler:           newEchoWithConfig(repo, cfg),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
	}
}

// newServer configura un *http.Server con timeouts explícitos sobre el router Echo.
func newServer(addr string, repo firestore.PacienteRepository) *http.Server {
	return newServerWithConfig(defaultServerConfig(addr), repo)
}

// serve arranca srv sobre ln y ejecuta un apagado ordenado (graceful shutdown) al cancelarse ctx.
func serve(ctx context.Context, srv *http.Server, ln net.Listener, timeout time.Duration) error {
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		shutdownErr := srv.Shutdown(shutdownCtx)
		serveErr := <-errCh
		if shutdownErr != nil {
			return shutdownErr
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return serveErr
		}
		return nil
	}
}

// runServer abre el listener TCP en srv.Addr y delega el ciclo de vida a serve.
func runServer(ctx context.Context, srv *http.Server, timeout time.Duration) error {
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	return serve(ctx, srv, ln, timeout)
}

func main() {
	logger := newStructuredLogger(os.Stdout)
	slog.SetDefault(logger)

	var repo firestore.PacienteRepository
	var err error

	// Determinar si usar repositorio real (Firestore) o mock
	// Para desarrollo, se puede usar la variable de entorno NUTRICONTROL_USE_MOCK
	// Para producción, se requiere configuración de GCP con credenciales válidas
	useMock := os.Getenv("NUTRICONTROL_USE_MOCK") == "true"

	if !useMock {
		// Intentar crear repositorio real con Firestore
		// Esto requiere:
		// 1. Proyecto GCP configurado
		// 2. Credenciales de servicio (GOOGLE_APPLICATION_CREDENTIALS)
		// 3. Dependencia cloud.google.com/go/firestore
		projectID := os.Getenv("GCP_PROJECT_ID")
		if projectID != "" {
			repo, err = firestore.NewPacienteFirestoreRepo(context.Background(), projectID)
			if err == nil {
				logger.Info("repositorio inicializado", slog.String("storage", "firestore"))
			} else {
				logger.Warn("error al inicializar Firestore, cambiando a mock", slog.Any("error", err))
				useMock = true
			}
		} else {
			logger.Info("GCP_PROJECT_ID no está definido, cambiando a mock")
			useMock = true
		}
	}

	if useMock {
		repo = firestore.NewMockPacienteRepository()
		logger.Info("repositorio inicializado", slog.String("storage", "mock"))
	}

	cfg := loadServerConfig()
	cfg.Logger = logger
	srv := newServerWithConfig(cfg, repo)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("iniciando servidor HTTP",
		slog.String("addr", cfg.Addr),
		slog.String("body_limit", cfg.BodyLimit),
		slog.Int("cors_origins", len(cfg.CORSAllowedOrigins)),
		slog.Float64("rate_limit_rps", cfg.RateLimitRPS),
		slog.Int("rate_limit_burst", cfg.RateLimitBurst),
		slog.Bool("auth_enabled", cfg.APIKey != ""),
		slog.Bool("jwt_enabled", cfg.JWTSecret != ""),
		slog.Bool("trust_proxy", cfg.TrustProxy),
	)
	if err := runServer(ctx, srv, shutdownTimeout); err != nil {
		logger.Error("error en servidor HTTP", slog.Any("error", err))
		os.Exit(1)
	}
	logger.Info("servidor detenido correctamente")
}
