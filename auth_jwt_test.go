package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nutricontrol/pkg/firestore"
)

func generarParRSATest(t *testing.T, bits int) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, bits)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	require.NoError(t, err)
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	return priv, string(pemBytes)
}

func construirJWKTest(kid string, pub *rsa.PublicKey, use, alg string) map[string]any {
	eBytes := big.NewInt(int64(pub.E)).Bytes()
	jwk := map[string]any{
		"kty": "RSA",
		"n":   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		"e":   base64.RawURLEncoding.EncodeToString(eBytes),
	}
	if kid != "" {
		jwk["kid"] = kid
	}
	if use != "" {
		jwk["use"] = use
	}
	if alg != "" {
		jwk["alg"] = alg
	}
	return jwk
}

func firmarRS256JWTTest(
	t *testing.T,
	priv *rsa.PrivateKey,
	kid string,
	method jwt.SigningMethod,
	sub, role, iss string,
	aud []string,
	exp *time.Time,
) string {
	t.Helper()
	claims := nutricontrolClaims{
		Role: role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:  sub,
			Issuer:   iss,
			Audience: aud,
		},
	}
	if exp != nil {
		claims.ExpiresAt = jwt.NewNumericDate(*exp)
	}
	tok := jwt.NewWithClaims(method, claims)
	if kid != "" {
		tok.Header["kid"] = kid
	}
	var key any = priv
	if method == jwt.SigningMethodNone {
		key = jwt.UnsafeAllowNoneSignatureType
	}
	signed, err := tok.SignedString(key)
	require.NoError(t, err)
	return signed
}

func TestResolveJWTAsimetricoConfig(t *testing.T) {
	t.Run("resolveJWTPublicKey normaliza saltos escapados y espacios", func(t *testing.T) {
		assert.Equal(t, "", resolveJWTPublicKey(""))
		assert.Equal(t, "", resolveJWTPublicKey("   \t "))
		assert.Equal(t, "-----BEGIN PUBLIC KEY-----\nABC\n-----END PUBLIC KEY-----", resolveJWTPublicKey(`  -----BEGIN PUBLIC KEY-----\nABC\n-----END PUBLIC KEY-----  `))
	})

	t.Run("resolveJWKSURL recorta espacios", func(t *testing.T) {
		assert.Equal(t, "", resolveJWKSURL(""))
		assert.Equal(t, "", resolveJWKSURL("   "))
		assert.Equal(t, "https://idp.example.com/.well-known/jwks.json", resolveJWKSURL("  https://idp.example.com/.well-known/jwks.json  "))
	})

	t.Run("resolveJWKSCacheTTL aplica default, acota maximo y valida formato", func(t *testing.T) {
		casos := []struct {
			name     string
			envVal   string
			expected time.Duration
		}{
			{name: "vacio usa default 5m", envVal: "", expected: defaultJWKSCacheTTL},
			{name: "duracion valida", envVal: "2m", expected: 2 * time.Minute},
			{name: "invalido recurre a default", envVal: "no-duracion", expected: defaultJWKSCacheTTL},
			{name: "cero o negativo recurre a default", envVal: "-5s", expected: defaultJWKSCacheTTL},
			{name: "excesivo se acota a 24h", envVal: "72h", expected: maxJWKSCacheTTL},
		}
		for _, tc := range casos {
			t.Run(tc.name, func(t *testing.T) {
				assert.Equal(t, tc.expected, resolveJWKSCacheTTL(tc.envVal))
			})
		}
	})

	t.Run("loadServerConfig carga variables RS256, JWKS, iss y aud", func(t *testing.T) {
		t.Setenv("JWT_PUBLIC_KEY", `-----BEGIN PUBLIC KEY-----\nTEST\n-----END PUBLIC KEY-----`)
		t.Setenv("JWKS_URL", " https://auth.example.com/jwks.json ")
		t.Setenv("JWKS_CACHE_TTL", "10m")
		t.Setenv("JWT_ISSUER", " https://auth.example.com/ ")
		t.Setenv("JWT_AUDIENCE", " nutricontrol-api ")

		cfg := loadServerConfig()
		assert.Equal(t, "-----BEGIN PUBLIC KEY-----\nTEST\n-----END PUBLIC KEY-----", cfg.JWTPublicKey)
		assert.Equal(t, "https://auth.example.com/jwks.json", cfg.JWKSURL)
		assert.Equal(t, 10*time.Minute, cfg.JWKSCacheTTL)
		assert.Equal(t, "https://auth.example.com/", cfg.JWTIssuer)
		assert.Equal(t, "nutricontrol-api", cfg.JWTAudience)
	})
}

func TestValidateJWKSURL(t *testing.T) {
	casos := []struct {
		name    string
		url     string
		wantErr bool
	}{
		{name: "https valido", url: "https://login.example.com/.well-known/jwks.json", wantErr: false},
		{name: "http localhost permitido en desarrollo", url: "http://localhost:8080/jwks.json", wantErr: false},
		{name: "http 127.0.0.1 permitido en tests", url: "http://127.0.0.1:9999/jwks.json", wantErr: false},
		{name: "http IPv6 loopback permitido", url: "http://[::1]:8080/jwks.json", wantErr: false},
		{name: "http remoto rechazado por MITM", url: "http://idp.example.com/jwks.json", wantErr: true},
		{name: "http metadatos cloud rechazado", url: "http://169.254.169.254/latest/meta-data/", wantErr: true},
		{name: "esquema file rechazado", url: "file:///etc/passwd", wantErr: true},
		{name: "userinfo embebido rechazado", url: "https://user:pass@idp.example.com/jwks.json", wantErr: true},
		{name: "sin host rechazado", url: "https:///jwks.json", wantErr: true},
		{name: "url vacia rechazada", url: "", wantErr: true},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			err := validateJWKSURL(tc.url)
			if tc.wantErr {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestParseRSAPublicKeyPEM(t *testing.T) {
	priv2048, pemPKIX := generarParRSATest(t, 2048)
	pkcs1Bytes := x509.MarshalPKCS1PublicKey(&priv2048.PublicKey)
	pemPKCS1 := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: pkcs1Bytes}))

	_, pemWeak1024 := generarParRSATest(t, 1024)

	ecPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	ecDER, err := x509.MarshalPKIXPublicKey(&ecPriv.PublicKey)
	require.NoError(t, err)
	ecPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: ecDER}))

	t.Run("acepta PKIX y PKCS1 RSA >= 2048 bits", func(t *testing.T) {
		k1, err := parseRSAPublicKeyPEM(pemPKIX)
		require.NoError(t, err)
		assert.Equal(t, priv2048.PublicKey.N, k1.N)

		k2, err := parseRSAPublicKeyPEM(pemPKCS1)
		require.NoError(t, err)
		assert.Equal(t, priv2048.PublicKey.N, k2.N)

		escaped := strings.ReplaceAll(strings.TrimSpace(pemPKIX), "\n", `\n`)
		k3, err := parseRSAPublicKeyPEM(escaped)
		require.NoError(t, err)
		assert.Equal(t, priv2048.PublicKey.N, k3.N)
	})

	t.Run("rechaza PEM invalido, ECDSA o RSA debil 1024 bits", func(t *testing.T) {
		_, err := parseRSAPublicKeyPEM("no-es-pem")
		assert.Error(t, err)

		_, err = parseRSAPublicKeyPEM(ecPEM)
		assert.Error(t, err)

		_, err = parseRSAPublicKeyPEM(pemWeak1024)
		assert.Error(t, err)
	})
}

func TestParseJWKS(t *testing.T) {
	priv1, _ := generarParRSATest(t, 2048)
	priv2, _ := generarParRSATest(t, 2048)
	privWeak, _ := generarParRSATest(t, 1024)

	t.Run("parsea JWKS heterogeneo ignorando claves enc/EC/alg distinto", func(t *testing.T) {
		payload, err := json.Marshal(map[string]any{
			"keys": []any{
				map[string]any{"kty": "EC", "kid": "ec-1", "crv": "P-256", "x": "abc", "y": "def"},
				construirJWKTest("enc-key", &priv2.PublicKey, "enc", "RSA-OAEP"),
				construirJWKTest("rs512-key", &priv2.PublicKey, "sig", "RS512"),
				construirJWKTest("k1", &priv1.PublicKey, "sig", "RS256"),
			},
		})
		require.NoError(t, err)

		byKID, noKID, err := parseJWKS(payload)
		require.NoError(t, err)
		assert.Nil(t, noKID)
		require.Contains(t, byKID, "k1")
		assert.Equal(t, priv1.PublicKey.N, byKID["k1"].N)
	})

	t.Run("acepta una sola clave RSA sin kid y rechaza ambiguedad o debilidad", func(t *testing.T) {
		soloUno, err := json.Marshal(map[string]any{
			"keys": []any{construirJWKTest("", &priv1.PublicKey, "sig", "RS256")},
		})
		require.NoError(t, err)
		byKID, noKID, err := parseJWKS(soloUno)
		require.NoError(t, err)
		assert.Empty(t, byKID)
		require.NotNil(t, noKID)

		duplicadoKID, _ := json.Marshal(map[string]any{
			"keys": []any{
				construirJWKTest("dup", &priv1.PublicKey, "sig", "RS256"),
				construirJWKTest("dup", &priv2.PublicKey, "sig", "RS256"),
			},
		})
		_, _, err = parseJWKS(duplicadoKID)
		assert.Error(t, err)

		mixSinKID, _ := json.Marshal(map[string]any{
			"keys": []any{
				construirJWKTest("", &priv1.PublicKey, "sig", "RS256"),
				construirJWKTest("k2", &priv2.PublicKey, "sig", "RS256"),
			},
		})
		_, _, err = parseJWKS(mixSinKID)
		assert.Error(t, err)

		debilJWK, _ := json.Marshal(map[string]any{
			"keys": []any{construirJWKTest("weak", &privWeak.PublicKey, "sig", "RS256")},
		})
		_, _, err = parseJWKS(debilJWK)
		assert.Error(t, err)

		sinClaves, _ := json.Marshal(map[string]any{"keys": []any{}})
		_, _, err = parseJWKS(sinClaves)
		assert.Error(t, err)
	})
}

func TestJWKSKeyStoreCacheYRotacion(t *testing.T) {
	priv1, _ := generarParRSATest(t, 2048)
	priv2, _ := generarParRSATest(t, 2048)

	var fetches atomic.Int32
	var mu sync.Mutex
	currentKeys := []any{construirJWKTest("k1", &priv1.PublicKey, "sig", "RS256")}
	statusCode := http.StatusOK
	oversized := false
	redirectTo := ""

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		mu.Lock()
		code := statusCode
		keysCopy := append([]any(nil), currentKeys...)
		bigBody := oversized
		redir := redirectTo
		mu.Unlock()

		if redir != "" {
			http.Redirect(w, r, redir, http.StatusFound)
			return
		}
		if code != http.StatusOK {
			w.WriteHeader(code)
			return
		}
		if bigBody {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte("a"), maxJWKSBodyBytes+64))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keysCopy})
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	store, err := newJWKSKeyStore(srv.URL, 5*time.Minute, srv.Client())
	require.NoError(t, err)
	store.now = func() time.Time { return now }

	// Concurrencia en arranque frío: un solo fetch real (single-flight).
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			k, errKey := store.GetKey(context.Background(), "k1")
			assert.NoError(t, errKey)
			assert.Equal(t, priv1.PublicKey.N, k.N)
		}()
	}
	wg.Wait()
	assert.Equal(t, int32(1), fetches.Load())

	// Cooldown anti-DoS ante kid desconocido dentro de 30s: no golpea el IdP.
	_, err = store.GetKey(context.Background(), "kid-atacante")
	assert.Error(t, err)
	assert.Equal(t, int32(1), fetches.Load())

	// Rotación legítima tras superar cooldown (31s): refresca y obtiene k2.
	mu.Lock()
	currentKeys = []any{construirJWKTest("k2", &priv2.PublicKey, "sig", "RS256")}
	mu.Unlock()
	now = now.Add(31 * time.Second)
	k2, err := store.GetKey(context.Background(), "k2")
	require.NoError(t, err)
	assert.Equal(t, priv2.PublicKey.N, k2.N)
	assert.Equal(t, int32(2), fetches.Load())

	// Tras expirar TTL y responder HTTP 500, la caché expirada se purga (fail closed).
	mu.Lock()
	statusCode = http.StatusInternalServerError
	mu.Unlock()
	now = now.Add(6 * time.Minute)
	_, err = store.GetKey(context.Background(), "k2")
	assert.Error(t, err)

	// Rechaza cuerpo > 1 MiB y redirecciones HTTP.
	mu.Lock()
	statusCode = http.StatusOK
	oversized = true
	mu.Unlock()
	_, err = store.GetKey(context.Background(), "k2")
	assert.Error(t, err)

	mu.Lock()
	oversized = false
	redirectTo = srv.URL + "/otro"
	mu.Unlock()
	_, err = store.GetKey(context.Background(), "k2")
	assert.Error(t, err)
}

func TestNewEchoJWTAsimetricoYJWKS(t *testing.T) {
	priv1, pem1 := generarParRSATest(t, 2048)
	priv2, _ := generarParRSATest(t, 2048)
	privRogue, _ := generarParRSATest(t, 2048)

	futuro := time.Now().Add(time.Hour)
	pasado := time.Now().Add(-time.Minute)

	t.Run("JWT_PUBLIC_KEY valida RS256, aplica RBAC 403 y bloquea alg confusion", func(t *testing.T) {
		var logBuf bytes.Buffer
		e := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
			Addr:         ":8080",
			BodyLimit:    "50B",
			JWTPublicKey: pem1,
			Logger:       newStructuredLogger(&logBuf),
		})

		viewerTok := firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodRS256, "rs-viewer-1", "viewer", "", nil, &futuro)
		nutriTok := firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodRS256, "rs-nutri-1", "nutricionista", "", nil, &futuro)
		guestTok := firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodRS256, "rs-guest-1", "guest", "", nil, &futuro)

		// Rutas públicas exentas.
		for _, path := range []string{"/", "/health", "/ready"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusOK, rec.Code, path)
		}

		// Viewer puede leer, recibe 403 en escritura (antes de BodyLimit).
		reqGet := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqGet.Header.Set(echo.HeaderAuthorization, "Bearer "+viewerTok)
		recGet := httptest.NewRecorder()
		e.ServeHTTP(recGet, reqGet)
		assert.Equal(t, http.StatusOK, recGet.Code)

		reqPostViewer := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Demasiado Largo Para BodyLimit 50B","edad":30,"peso":70}`))
		reqPostViewer.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqPostViewer.Header.Set(echo.HeaderAuthorization, "Bearer "+viewerTok)
		recPostViewer := httptest.NewRecorder()
		e.ServeHTTP(recPostViewer, reqPostViewer)
		assert.Equal(t, http.StatusForbidden, recPostViewer.Code)
		assert.Contains(t, recPostViewer.Body.String(), "Acceso denegado para este rol")

		// Rol desconocido -> 403 en lectura.
		reqGuest := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqGuest.Header.Set(echo.HeaderAuthorization, "Bearer "+guestTok)
		recGuest := httptest.NewRecorder()
		e.ServeHTTP(recGuest, reqGuest)
		assert.Equal(t, http.StatusForbidden, recGuest.Code)

		// Nutricionista crea paciente (instancia BodyLimit normal).
		eWrite := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
			Addr:         ":8080",
			BodyLimit:    defaultBodyLimit,
			JWTPublicKey: pem1,
			Logger:       newStructuredLogger(io.Discard),
		})
		reqPostNutri := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Via RS256","edad":30,"peso":70}`))
		reqPostNutri.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqPostNutri.Header.Set(echo.HeaderAuthorization, "Bearer "+nutriTok)
		recPostNutri := httptest.NewRecorder()
		eWrite.ServeHTTP(recPostNutri, reqPostNutri)
		assert.Equal(t, http.StatusCreated, recPostNutri.Code)

		// Tokens inválidos -> 401 (incluido HS256 firmado con la clave pública PEM).
		hs256Confused, err := jwt.NewWithClaims(jwt.SigningMethodHS256, nutricontrolClaims{
			Role:             "admin",
			RegisteredClaims: jwt.RegisteredClaims{Subject: "atacante", ExpiresAt: jwt.NewNumericDate(futuro)},
		}).SignedString([]byte(pem1))
		require.NoError(t, err)

		kidNoStringTok := jwt.NewWithClaims(jwt.SigningMethodRS256, nutricontrolClaims{
			Role:             "admin",
			RegisteredClaims: jwt.RegisteredClaims{Subject: "u1", ExpiresAt: jwt.NewNumericDate(futuro)},
		})
		kidNoStringTok.Header["kid"] = 12345
		kidNoStringSigned, err := kidNoStringTok.SignedString(priv1)
		require.NoError(t, err)

		invalidos := []struct {
			name string
			hdr  string
			val  string
		}{
			{"sin token", "", ""},
			{"firma RSA incorrecta", echo.HeaderAuthorization, "Bearer " + firmarRS256JWTTest(t, privRogue, "", jwt.SigningMethodRS256, "u1", "admin", "", nil, &futuro)},
			{"expirado", echo.HeaderAuthorization, "Bearer " + firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodRS256, "u1", "admin", "", nil, &pasado)},
			{"sin exp", echo.HeaderAuthorization, "Bearer " + firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodRS256, "u1", "admin", "", nil, nil)},
			{"sin sub", echo.HeaderAuthorization, "Bearer " + firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodRS256, "", "admin", "", nil, &futuro)},
			{"sin role", echo.HeaderAuthorization, "Bearer " + firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodRS256, "u1", "", "", nil, &futuro)},
			{"algoritmo none", echo.HeaderAuthorization, "Bearer " + firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodNone, "u1", "admin", "", nil, &futuro)},
			{"RS512 rechazado", echo.HeaderAuthorization, "Bearer " + firmarRS256JWTTest(t, priv1, "", jwt.SigningMethodRS512, "u1", "admin", "", nil, &futuro)},
			{"kid no string rechazado", echo.HeaderAuthorization, "Bearer " + kidNoStringSigned},
			{"HS256 alg confusion con PEM", echo.HeaderAuthorization, "Bearer " + hs256Confused},
			{"JWT RS256 en X-API-Key rechazado", "X-API-Key", nutriTok},
		}
		for _, tc := range invalidos {
			t.Run(tc.name, func(t *testing.T) {
				req := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
				if tc.hdr != "" {
					req.Header.Set(tc.hdr, tc.val)
				}
				rec := httptest.NewRecorder()
				eWrite.ServeHTTP(rec, req)
				assert.Equal(t, http.StatusUnauthorized, rec.Code)
			})
		}

		rawLogs := logBuf.String()
		assert.Contains(t, rawLogs, `"msg":"auth_forbidden"`)
		assert.Contains(t, rawLogs, `"level":"WARN"`)
		assert.NotContains(t, rawLogs, viewerTok)
	})

	t.Run("JWKS_URL valida iss/aud, rotacion kid y convivencia triple con API_KEY y JWT_SECRET", func(t *testing.T) {
		const (
			apiKey    = "clave-integracion-triple"
			hsSecret  = "secreto-hs256-triple-convivencia"
			issuer    = "https://idp.nutricontrol.test/"
			audience  = "nutricontrol-api"
		)
		var mu sync.Mutex
		jwksBody := []any{construirJWKTest("k1", &priv1.PublicKey, "sig", "RS256")}
		jwksSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": jwksBody})
		}))
		defer jwksSrv.Close()

		e := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
			Addr:         ":8080",
			BodyLimit:    defaultBodyLimit,
			APIKey:       apiKey,
			JWTSecret:    hsSecret,
			JWKSURL:      jwksSrv.URL,
			JWKSCacheTTL: 5 * time.Minute,
			JWTIssuer:    issuer,
			JWTAudience:  audience,
			Logger:       newStructuredLogger(io.Discard),
		})

		rsAdmin := firmarRS256JWTTest(t, priv1, "k1", jwt.SigningMethodRS256, "idp-admin", "admin", issuer, []string{audience}, &futuro)
		rsViewer := firmarRS256JWTTest(t, priv1, "k1", jwt.SigningMethodRS256, "idp-viewer", "viewer", issuer, []string{audience}, &futuro)
		rsBadIss := firmarRS256JWTTest(t, priv1, "k1", jwt.SigningMethodRS256, "idp-admin", "admin", "https://otro-idp/", []string{audience}, &futuro)
		rsBadAud := firmarRS256JWTTest(t, priv1, "k1", jwt.SigningMethodRS256, "idp-admin", "admin", issuer, []string{"otra-api"}, &futuro)

		hsAdmin, err := jwt.NewWithClaims(jwt.SigningMethodHS256, nutricontrolClaims{
			Role: "admin",
			RegisteredClaims: jwt.RegisteredClaims{
				Subject:   "hs-admin",
				Issuer:    issuer,
				Audience:  jwt.ClaimStrings{audience},
				ExpiresAt: jwt.NewNumericDate(futuro),
			},
		}).SignedString([]byte(hsSecret))
		require.NoError(t, err)

		// RS256 válido (admin 201, viewer 403 en escritura).
		reqRSAdmin := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Via JWKS","edad":29,"peso":68}`))
		reqRSAdmin.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqRSAdmin.Header.Set(echo.HeaderAuthorization, "Bearer "+rsAdmin)
		recRSAdmin := httptest.NewRecorder()
		e.ServeHTTP(recRSAdmin, reqRSAdmin)
		assert.Equal(t, http.StatusCreated, recRSAdmin.Code)

		reqRSViewer := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Deny","edad":29,"peso":68}`))
		reqRSViewer.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqRSViewer.Header.Set(echo.HeaderAuthorization, "Bearer "+rsViewer)
		recRSViewer := httptest.NewRecorder()
		e.ServeHTTP(recRSViewer, reqRSViewer)
		assert.Equal(t, http.StatusForbidden, recRSViewer.Code)

		// iss o aud inválidos -> 401.
		for _, tok := range []string{rsBadIss, rsBadAud} {
			req := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
			req.Header.Set(echo.HeaderAuthorization, "Bearer "+tok)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusUnauthorized, rec.Code)
		}

		// HS256 sigue funcionando en convivencia (aplicando también iss/aud).
		reqHS := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Via HS256","edad":31,"peso":72}`))
		reqHS.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqHS.Header.Set(echo.HeaderAuthorization, "Bearer "+hsAdmin)
		recHS := httptest.NewRecorder()
		e.ServeHTTP(recHS, reqHS)
		assert.Equal(t, http.StatusCreated, recHS.Code)

		// API_KEY sigue funcionando sin exigir claims JWT.
		reqAPIKey := httptest.NewRequest(http.MethodPost, "/pacientes", strings.NewReader(`{"nombre":"Via API Key","edad":33,"peso":74}`))
		reqAPIKey.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqAPIKey.Header.Set("X-API-Key", apiKey)
		recAPIKey := httptest.NewRecorder()
		e.ServeHTTP(recAPIKey, reqAPIKey)
		assert.Equal(t, http.StatusCreated, recAPIKey.Code)

		// Rotación de JWKS a k2 con nueva instancia/expiración inmediata (TTL mínimo -> refresca).
		eRot := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
			Addr:         ":8080",
			BodyLimit:    defaultBodyLimit,
			JWKSURL:      jwksSrv.URL,
			JWKSCacheTTL: time.Nanosecond,
			JWTIssuer:    issuer,
			JWTAudience:  audience,
			Logger:       newStructuredLogger(io.Discard),
		})
		mu.Lock()
		jwksBody = []any{construirJWKTest("k2", &priv2.PublicKey, "sig", "RS256")}
		mu.Unlock()
		rsK2 := firmarRS256JWTTest(t, priv2, "k2", jwt.SigningMethodRS256, "idp-k2", "admin", issuer, []string{audience}, &futuro)
		reqK2 := httptest.NewRequest(http.MethodGet, "/pacientes", nil)
		reqK2.Header.Set(echo.HeaderAuthorization, "Bearer "+rsK2)
		recK2 := httptest.NewRecorder()
		eRot.ServeHTTP(recK2, reqK2)
		assert.Equal(t, http.StatusOK, recK2.Code)
	})

	t.Run("configuracion RS256 o JWKS invalida falla cerrado (401)", func(t *testing.T) {
		eBadPEM := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
			Addr:         ":8080",
			BodyLimit:    defaultBodyLimit,
			JWTPublicKey: "PEM-CORRUPTO",
			Logger:       newStructuredLogger(io.Discard),
		})
		rec := httptest.NewRecorder()
		eBadPEM.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/pacientes", nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code)

		eBadURL := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
			Addr:      ":8080",
			BodyLimit: defaultBodyLimit,
			JWKSURL:   "http://inseguro.idp.example.com/jwks.json",
			Logger:    newStructuredLogger(io.Discard),
		})
		recURL := httptest.NewRecorder()
		eBadURL.ServeHTTP(recURL, httptest.NewRequest(http.MethodGet, "/pacientes", nil))
		assert.Equal(t, http.StatusUnauthorized, recURL.Code)
	})
}
