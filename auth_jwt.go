package main

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
)

const (
	roleViewer        = "viewer"
	roleNutricionista = "nutricionista"
	roleAdmin         = "admin"

	contextKeySubject    = "auth_subject"
	contextKeyRole       = "auth_role"
	contextKeyAuthMethod = "auth_method"

	defaultJWKSCacheTTL    = 5 * time.Minute
	maxJWKSCacheTTL        = 24 * time.Hour
	jwksHTTPTimeout        = 5 * time.Second
	maxJWKSBodyBytes       = 1 << 20 // 1 MiB
	jwksUnknownKIDCooldown = 30 * time.Second
	minRSAModulusBits      = 2048
)

type nutricontrolClaims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type jwksDocument struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	N   string `json:"n"`
	E   string `json:"e"`
}

func trimEnvWithWarn(raw, warnMsg string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" && raw != "" {
		slog.Warn(warnMsg)
	}
	return trimmed
}

// resolveAPIKey normaliza API_KEY recortando espacios y advierte si solo contiene espacios,
// dejando la autenticación por clave desactivada cuando queda vacía.
func resolveAPIKey(apiKeyEnv string) string {
	return trimEnvWithWarn(apiKeyEnv, "API_KEY solo contiene espacios, autenticación desactivada")
}

// resolveJWTSecret normaliza JWT_SECRET recortando espacios y advierte si solo contiene espacios.
func resolveJWTSecret(secretEnv string) string {
	return trimEnvWithWarn(secretEnv, "JWT_SECRET solo contiene espacios, autenticación JWT desactivada")
}

// resolveJWTPublicKey normaliza JWT_PUBLIC_KEY recortando espacios y convirtiendo "\n" escapados.
func resolveJWTPublicKey(pemEnv string) string {
	trimmed := trimEnvWithWarn(pemEnv, "JWT_PUBLIC_KEY solo contiene espacios, autenticación RS256 estática desactivada")
	if trimmed == "" {
		return ""
	}
	return strings.TrimSpace(strings.ReplaceAll(trimmed, `\n`, "\n"))
}

// resolveJWKSURL normaliza JWKS_URL recortando espacios y advierte si solo contiene espacios.
func resolveJWKSURL(urlEnv string) string {
	return trimEnvWithWarn(urlEnv, "JWKS_URL solo contiene espacios, autenticación JWKS desactivada")
}

// resolveJWTIssuer normaliza JWT_ISSUER recortando espacios.
func resolveJWTIssuer(issuerEnv string) string {
	return trimEnvWithWarn(issuerEnv, "JWT_ISSUER solo contiene espacios, validación de issuer desactivada")
}

// resolveJWTAudience normaliza JWT_AUDIENCE recortando espacios.
func resolveJWTAudience(audEnv string) string {
	return trimEnvWithWarn(audEnv, "JWT_AUDIENCE solo contiene espacios, validación de audience desactivada")
}

// resolveJWKSCacheTTL interpreta JWKS_CACHE_TTL de forma segura, acotado a [1ns, 24h] con 5m por defecto.
func resolveJWKSCacheTTL(ttlEnv string) time.Duration {
	raw := strings.TrimSpace(ttlEnv)
	if raw == "" {
		return defaultJWKSCacheTTL
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		slog.Warn("JWKS_CACHE_TTL inválido, usando valor por defecto", slog.String("raw", ttlEnv), slog.Duration("default", defaultJWKSCacheTTL))
		return defaultJWKSCacheTTL
	}
	if d > maxJWKSCacheTTL {
		slog.Warn("JWKS_CACHE_TTL excede el máximo, acotado", slog.Duration("raw", d), slog.Duration("max", maxJWKSCacheTTL))
		return maxJWKSCacheTTL
	}
	return d
}

func isLoopbackHostname(host string) bool {
	h := strings.TrimSpace(host)
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// validateJWKSURL exige HTTPS para endpoints remotos y restringe HTTP plano únicamente a loopback.
func validateJWKSURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return errors.New("JWKS_URL vacío")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return errors.New("JWKS_URL con formato inválido")
	}
	if u.User != nil {
		return errors.New("JWKS_URL no debe contener credenciales embebidas")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if !isLoopbackHostname(u.Hostname()) {
			return errors.New("JWKS_URL remoto debe usar https")
		}
		return nil
	default:
		return fmt.Errorf("esquema JWKS_URL no permitido: %s", u.Scheme)
	}
}

func validateRSAPublicKey(pub *rsa.PublicKey) error {
	if pub == nil || pub.N == nil {
		return errors.New("clave pública RSA nula")
	}
	if pub.N.BitLen() < minRSAModulusBits {
		return fmt.Errorf("clave pública RSA débil (%d bits < %d)", pub.N.BitLen(), minRSAModulusBits)
	}
	if pub.E < 3 || pub.E%2 == 0 {
		return errors.New("exponente público RSA inválido")
	}
	return nil
}

func parseRSAPublicKeyPEM(rawPEM string) (*rsa.PublicKey, error) {
	normalized := strings.TrimSpace(strings.ReplaceAll(rawPEM, `\n`, "\n"))
	if normalized == "" {
		return nil, errors.New("PEM vacío")
	}
	block, _ := pem.Decode([]byte(normalized))
	if block == nil {
		return nil, errors.New("bloque PEM inválido")
	}

	var pub *rsa.PublicKey
	if block.Type == "RSA PUBLIC KEY" {
		parsed, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("PKCS1 RSA inválido: %w", err)
		}
		pub = parsed
	} else {
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("PKIX público inválido: %w", err)
		}
		rsaPub, ok := parsed.(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("la clave pública PEM no es RSA")
		}
		pub = rsaPub
	}

	if err := validateRSAPublicKey(pub); err != nil {
		return nil, err
	}
	return pub, nil
}

func parseJWKToRSAPublicKey(k jwkKey) (*rsa.PublicKey, bool, error) {
	if !strings.EqualFold(strings.TrimSpace(k.Kty), "RSA") {
		return nil, false, nil
	}
	if use := strings.TrimSpace(k.Use); use != "" && !strings.EqualFold(use, "sig") {
		return nil, false, nil
	}
	if alg := strings.TrimSpace(k.Alg); alg != "" && !strings.EqualFold(alg, "RS256") {
		return nil, false, nil
	}

	nBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(k.N))
	if err != nil || len(nBytes) == 0 {
		return nil, true, errors.New("parámetro JWK 'n' inválido")
	}
	eBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(k.E))
	if err != nil || len(eBytes) == 0 || len(eBytes) > 8 {
		return nil, true, errors.New("parámetro JWK 'e' inválido")
	}

	var exp uint64
	for _, b := range eBytes {
		exp = (exp << 8) | uint64(b)
	}
	if exp > uint64(math.MaxInt) {
		return nil, true, errors.New("exponente JWK fuera de rango")
	}

	pub := &rsa.PublicKey{
		N: new(big.Int).SetBytes(nBytes),
		E: int(exp),
	}
	if err := validateRSAPublicKey(pub); err != nil {
		return nil, true, err
	}
	return pub, true, nil
}

func parseJWKS(raw []byte) (map[string]*rsa.PublicKey, *rsa.PublicKey, error) {
	var doc jwksDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, fmt.Errorf("JSON JWKS inválido: %w", err)
	}

	byKID := make(map[string]*rsa.PublicKey)
	var singleNoKID *rsa.PublicKey
	validCount := 0

	for _, k := range doc.Keys {
		pub, matched, err := parseJWKToRSAPublicKey(k)
		if err != nil {
			return nil, nil, err
		}
		if !matched {
			continue
		}
		validCount++
		kid := strings.TrimSpace(k.Kid)
		if kid == "" {
			singleNoKID = pub
			continue
		}
		if _, dup := byKID[kid]; dup {
			return nil, nil, fmt.Errorf("kid duplicado en JWKS: %s", kid)
		}
		byKID[kid] = pub
	}

	if validCount == 0 {
		return nil, nil, errors.New("JWKS sin claves públicas RS256 válidas")
	}
	if singleNoKID != nil && validCount > 1 {
		return nil, nil, errors.New("JWKS ambigua: clave sin kid junto a múltiples claves")
	}
	return byKID, singleNoKID, nil
}

type jwksKeyStore struct {
	url      string
	ttl      time.Duration
	cooldown time.Duration
	client   *http.Client
	now      func() time.Time

	refreshMu     sync.Mutex
	mu            sync.RWMutex
	keys          map[string]*rsa.PublicKey
	singleNoKID   *rsa.PublicKey
	expiresAt     time.Time
	lastAttemptAt time.Time
}

func newJWKSKeyStore(rawURL string, ttl time.Duration, client *http.Client) (*jwksKeyStore, error) {
	if err := validateJWKSURL(rawURL); err != nil {
		return nil, err
	}
	if ttl <= 0 {
		ttl = defaultJWKSCacheTTL
	}
	if client == nil {
		client = &http.Client{
			Timeout: jwksHTTPTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return &jwksKeyStore{
		url:      strings.TrimSpace(rawURL),
		ttl:      ttl,
		cooldown: jwksUnknownKIDCooldown,
		client:   client,
		now:      time.Now,
	}, nil
}

func (s *jwksKeyStore) isExpiredLocked(now time.Time) bool {
	return s.expiresAt.IsZero() || !now.Before(s.expiresAt)
}

func (s *jwksKeyStore) lookupLocked(kid string) (*rsa.PublicKey, bool) {
	if kid == "" {
		if len(s.keys) == 0 && s.singleNoKID != nil {
			return s.singleNoKID, true
		}
		return nil, false
	}
	pub, ok := s.keys[kid]
	return pub, ok
}

func (s *jwksKeyStore) GetKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	now := s.now()
	s.mu.RLock()
	if !s.isExpiredLocked(now) {
		if pub, ok := s.lookupLocked(kid); ok {
			s.mu.RUnlock()
			return pub, nil
		}
	}
	s.mu.RUnlock()

	s.refreshMu.Lock()
	defer s.refreshMu.Unlock()

	now = s.now()
	s.mu.RLock()
	expired := s.isExpiredLocked(now)
	if !expired {
		if pub, ok := s.lookupLocked(kid); ok {
			s.mu.RUnlock()
			return pub, nil
		}
	}
	cooldownElapsed := s.lastAttemptAt.IsZero() || now.Sub(s.lastAttemptAt) >= s.cooldown
	s.mu.RUnlock()

	if !expired && !cooldownElapsed {
		return nil, errors.New("clave kid ausente en caché JWKS vigente")
	}

	if err := s.fetchAndUpdate(ctx, now); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if pub, ok := s.lookupLocked(kid); ok {
		return pub, nil
	}
	return nil, errors.New("clave kid no encontrada en JWKS")
}

func (s *jwksKeyStore) fetchAndUpdate(ctx context.Context, now time.Time) error {
	fetchCtx, cancel := context.WithTimeout(ctx, jwksHTTPTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, s.url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")

	// Copia sin mutación del cliente por si se inyectó en tests, garantizando CheckRedirect fail-closed.
	clientCopy := *s.client
	clientCopy.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	resp, err := clientCopy.Do(req)
	if err != nil {
		s.recordFetchFailure(now)
		return fmt.Errorf("error consultando JWKS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		s.recordFetchFailure(now)
		return fmt.Errorf("respuesta JWKS inesperada: HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKSBodyBytes+1))
	if err != nil {
		s.recordFetchFailure(now)
		return fmt.Errorf("error leyendo cuerpo JWKS: %w", err)
	}
	if len(body) > maxJWKSBodyBytes {
		s.recordFetchFailure(now)
		return errors.New("respuesta JWKS excede tamaño máximo permitido")
	}

	byKID, singleNoKID, err := parseJWKS(body)
	if err != nil {
		s.recordFetchFailure(now)
		return err
	}

	s.mu.Lock()
	s.keys = byKID
	s.singleNoKID = singleNoKID
	s.expiresAt = now.Add(s.ttl)
	s.lastAttemptAt = now
	s.mu.Unlock()
	return nil
}

func (s *jwksKeyStore) recordFetchFailure(now time.Time) {
	s.mu.Lock()
	if s.isExpiredLocked(now) {
		s.keys = nil
		s.singleNoKID = nil
		s.expiresAt = time.Time{}
	}
	s.lastAttemptAt = now
	s.mu.Unlock()
}

type jwtValidator struct {
	enabled      bool
	hs256Secret  []byte
	staticRSAPub *rsa.PublicKey
	jwks         *jwksKeyStore
	validMethods []string
	issuer       string
	audience     string
}

func newJWTValidator(cfg serverConfig, logger *slog.Logger) *jwtValidator {
	secret := strings.TrimSpace(cfg.JWTSecret)
	pemStr := strings.TrimSpace(cfg.JWTPublicKey)
	jwksURL := strings.TrimSpace(cfg.JWKSURL)

	v := &jwtValidator{
		enabled:  secret != "" || pemStr != "" || jwksURL != "",
		issuer:   strings.TrimSpace(cfg.JWTIssuer),
		audience: strings.TrimSpace(cfg.JWTAudience),
	}
	if !v.enabled {
		return v
	}

	if secret != "" {
		v.hs256Secret = []byte(secret)
		v.validMethods = append(v.validMethods, jwt.SigningMethodHS256.Alg())
	}

	hasRS256 := false
	if pemStr != "" {
		pub, err := parseRSAPublicKeyPEM(pemStr)
		if err != nil {
			logger.Error("JWT_PUBLIC_KEY inválido, firmas RS256 estáticas rechazadas", slog.Any("error", err))
		} else {
			v.staticRSAPub = pub
			hasRS256 = true
		}
	}
	if jwksURL != "" {
		store, err := newJWKSKeyStore(jwksURL, cfg.JWKSCacheTTL, nil)
		if err != nil {
			logger.Error("JWKS_URL inválido o inseguro, validación JWKS rechazada", slog.Any("error", err))
		} else {
			v.jwks = store
			hasRS256 = true
		}
	}
	if hasRS256 {
		v.validMethods = append(v.validMethods, jwt.SigningMethodRS256.Alg())
	}

	return v
}

func (v *jwtValidator) resolveRSAPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	if v.jwks != nil && (kid != "" || v.staticRSAPub == nil) {
		pub, err := v.jwks.GetKey(ctx, kid)
		if err == nil {
			return pub, nil
		}
		if v.staticRSAPub == nil {
			return nil, err
		}
	}
	if v.staticRSAPub != nil {
		return v.staticRSAPub, nil
	}
	return nil, errors.New("clave pública RSA no disponible")
}

func (v *jwtValidator) ParseAndValidate(ctx context.Context, tokenStr string) (*nutricontrolClaims, error) {
	if !v.enabled || len(v.validMethods) == 0 {
		return nil, errors.New("validador jwt sin claves operativas")
	}

	opts := []jwt.ParserOption{
		jwt.WithValidMethods(v.validMethods),
		jwt.WithExpirationRequired(),
	}
	if v.issuer != "" {
		opts = append(opts, jwt.WithIssuer(v.issuer))
	}
	if v.audience != "" {
		opts = append(opts, jwt.WithAudience(v.audience))
	}

	claims := new(nutricontrolClaims)
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		switch t.Method.Alg() {
		case jwt.SigningMethodHS256.Alg():
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok || len(v.hs256Secret) == 0 {
				return nil, errors.New("método HS256 no habilitado")
			}
			return v.hs256Secret, nil
		case jwt.SigningMethodRS256.Alg():
			if _, ok := t.Method.(*jwt.SigningMethodRSA); !ok {
				return nil, errors.New("método RS256 inválido")
			}
			var kid string
			if rawKID, hasKID := t.Header["kid"]; hasKID {
				s, ok := rawKID.(string)
				if !ok || strings.TrimSpace(s) == "" {
					return nil, errors.New("cabecera kid inválida")
				}
				kid = strings.TrimSpace(s)
			}
			return v.resolveRSAPublicKey(ctx, kid)
		default:
			return nil, errors.New("algoritmo jwt no soportado")
		}
	}, opts...)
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
