package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"nutricontrol/pkg/firestore"
)

type contratoStats struct {
	Paths             int
	Operations        int
	CodeRoutes        int
	UniqueOperationID int
}

var (
	reParamColon = regexp.MustCompile(`:([A-Za-z0-9_]+)`)
	reParamLlave = regexp.MustCompile(`\{([^}]+)\}`)
)

var metodosHTTPValidos = map[string]bool{
	http.MethodGet:     true,
	http.MethodPost:    true,
	http.MethodPut:     true,
	http.MethodPatch:   true,
	http.MethodDelete:  true,
	http.MethodHead:    true,
	http.MethodOptions: true,
}

func resolverPunteroJSON(root any, ref string) (any, bool) {
	if !strings.HasPrefix(ref, "#/") {
		return nil, false
	}
	partes := strings.Split(strings.TrimPrefix(ref, "#/"), "/")
	actual := root
	for _, parte := range partes {
		parte = strings.ReplaceAll(strings.ReplaceAll(parte, "~1", "/"), "~0", "~")
		m, ok := actual.(map[string]any)
		if !ok {
			return nil, false
		}
		sig, existe := m[parte]
		if !existe {
			return nil, false
		}
		actual = sig
	}
	return actual, true
}

func validarNodosOpenAPI(root, nodo any, ubicacion string) []string {
	var errs []string
	switch v := nodo.(type) {
	case map[string]any:
		if refVal, tieneRef := v["$ref"]; tieneRef {
			refStr, ok := refVal.(string)
			if !ok {
				errs = append(errs, fmt.Sprintf("%s.$ref debe ser string", ubicacion))
			} else if _, okRes := resolverPunteroJSON(root, refStr); !okRes {
				errs = append(errs, fmt.Sprintf("%s: $ref sin resolver %q", ubicacion, refStr))
			}
		}
		if exMin, tiene := v["exclusiveMinimum"]; tiene {
			if _, ok := exMin.(bool); !ok {
				errs = append(errs, fmt.Sprintf("%s.exclusiveMinimum debe ser booleano en OpenAPI 3.0.3 (recibido %T)", ubicacion, exMin))
			}
		}
		if exMax, tiene := v["exclusiveMaximum"]; tiene {
			if _, ok := exMax.(bool); !ok {
				errs = append(errs, fmt.Sprintf("%s.exclusiveMaximum debe ser booleano en OpenAPI 3.0.3 (recibido %T)", ubicacion, exMax))
			}
		}
		for clave, val := range v {
			errs = append(errs, validarNodosOpenAPI(root, val, ubicacion+"."+clave)...)
		}
	case map[any]any:
		for clave, val := range v {
			errs = append(errs, fmt.Sprintf("%s: clave YAML no string %v (%T) no permitida", ubicacion, clave, clave))
			errs = append(errs, validarNodosOpenAPI(root, val, fmt.Sprintf("%s.%v", ubicacion, clave))...)
		}
	case []any:
		for i, item := range v {
			errs = append(errs, validarNodosOpenAPI(root, item, fmt.Sprintf("%s[%d]", ubicacion, i))...)
		}
	}
	return errs
}

func recogerParametrosPath(root any, rawParams any, destino map[string]bool, rutaOp string) []string {
	lista, ok := rawParams.([]any)
	if !ok {
		return nil
	}
	var errs []string
	for _, item := range lista {
		pm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if refStr, okRef := pm["$ref"].(string); okRef {
			if resuelto, existe := resolverPunteroJSON(root, refStr); existe {
				if rm, okRM := resuelto.(map[string]any); okRM {
					pm = rm
				}
			}
		}
		if pm["in"] == "path" {
			nombre, _ := pm["name"].(string)
			if pm["required"] != true {
				errs = append(errs, fmt.Sprintf("%s: parámetro path %q debe tener required: true", rutaOp, nombre))
			}
			if nombre != "" {
				destino[nombre] = true
			}
		}
	}
	return errs
}

func extraerRutasRouter(routes []*echo.Route) (map[string]bool, []string) {
	rutas := make(map[string]bool)
	crudoColon := make(map[string]bool)
	crudoLlave := make(map[string]bool)

	for _, r := range routes {
		if r == nil {
			continue
		}
		metodoUpper := strings.ToUpper(r.Method)
		if !metodosHTTPValidos[metodoUpper] {
			continue
		}
		pathNorm := reParamColon.ReplaceAllString(r.Path, `{$1}`)
		clave := strings.ToLower(metodoUpper) + " " + pathNorm
		rutas[clave] = true

		if reParamColon.MatchString(r.Path) {
			crudoColon[clave] = true
		} else if reParamLlave.MatchString(r.Path) {
			crudoLlave[clave] = true
		}
	}

	var alertas []string
	for clave := range crudoLlave {
		if !crudoColon[clave] {
			alertas = append(alertas, fmt.Sprintf("ruta %q registrada solo con llaves literales sin formato :param de Echo", clave))
		}
	}
	sort.Strings(alertas)
	return rutas, alertas
}

func detectarRutasPublicasAuth(e *echo.Echo, codeRoutes map[string]bool) map[string]bool {
	publicas := make(map[string]bool)
	for ruta := range codeRoutes {
		partes := strings.SplitN(ruta, " ", 2)
		if len(partes) != 2 {
			continue
		}
		metodo := strings.ToUpper(partes[0])
		pathPrueba := reParamLlave.ReplaceAllString(partes[1], "demo")
		req := httptest.NewRequest(metodo, pathPrueba, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			publicas[ruta] = true
		}
	}
	return publicas
}

func validarMetadatosBasicos(doc map[string]any) error {
	if doc["openapi"] != "3.0.3" {
		return fmt.Errorf("se esperaba openapi 3.0.3, recibido %v", doc["openapi"])
	}
	info, ok := doc["info"].(map[string]any)
	if !ok {
		return fmt.Errorf("falta objeto info")
	}
	title, _ := info["title"].(string)
	version, _ := info["version"].(string)
	if strings.TrimSpace(title) == "" || strings.TrimSpace(version) == "" {
		return fmt.Errorf("info.title e info.version son obligatorios")
	}
	secTop, ok := doc["security"].([]any)
	if !ok || len(secTop) == 0 {
		return fmt.Errorf("security global no puede estar vacío")
	}
	return nil
}

func validarContratoOpenAPI(specRaw []byte, routes []*echo.Route, rutasPublicas map[string]bool) (contratoStats, error) {
	var nodo yaml.Node
	if err := yaml.Unmarshal(specRaw, &nodo); err != nil {
		return contratoStats{}, fmt.Errorf("error de sintaxis YAML: %w", err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(specRaw, &doc); err != nil {
		return contratoStats{}, fmt.Errorf("error YAML al decodificar estructura: %w", err)
	}
	if err := validarMetadatosBasicos(doc); err != nil {
		return contratoStats{}, err
	}

	errs := validarNodosOpenAPI(doc, doc, "$")

	pathsMap, ok := doc["paths"].(map[string]any)
	if !ok || len(pathsMap) == 0 {
		return contratoStats{}, fmt.Errorf("paths ausente o vacío")
	}

	opIDs := make(map[string]string)
	specRoutes := make(map[string]bool)

	for pathKey, itemAny := range pathsMap {
		itemMap, ok := itemAny.(map[string]any)
		if !ok {
			errs = append(errs, fmt.Sprintf("path %s no es un objeto válido", pathKey))
			continue
		}
		var pathParamsRequeridos []string
		for _, m := range reParamLlave.FindAllStringSubmatch(pathKey, -1) {
			pathParamsRequeridos = append(pathParamsRequeridos, m[1])
		}

		for metodo, opAny := range itemMap {
			metodoLower := strings.ToLower(metodo)
			if !metodosHTTPValidos[strings.ToUpper(metodoLower)] {
				continue
			}
			rutaOp := metodoLower + " " + pathKey
			specRoutes[rutaOp] = true

			opMap, ok := opAny.(map[string]any)
			if !ok {
				errs = append(errs, fmt.Sprintf("%s: operación inválida", rutaOp))
				continue
			}

			opID, _ := opMap["operationId"].(string)
			if strings.TrimSpace(opID) == "" {
				errs = append(errs, fmt.Sprintf("%s: falta operationId", rutaOp))
			} else if previa, dup := opIDs[opID]; dup {
				errs = append(errs, fmt.Sprintf("operationId duplicado %q en %s y %s", opID, previa, rutaOp))
			} else {
				opIDs[opID] = rutaOp
			}

			declarados := make(map[string]bool)
			errs = append(errs, recogerParametrosPath(doc, itemMap["parameters"], declarados, rutaOp)...)
			errs = append(errs, recogerParametrosPath(doc, opMap["parameters"], declarados, rutaOp)...)
			for _, reqParam := range pathParamsRequeridos {
				if !declarados[reqParam] {
					errs = append(errs, fmt.Sprintf("%s: falta declarar parámetro path %q", rutaOp, reqParam))
				}
			}

			secOp, tieneSecOp := opMap["security"].([]any)
			esPublica := tieneSecOp && len(secOp) == 0
			if rutasPublicas[rutaOp] && !esPublica {
				errs = append(errs, fmt.Sprintf("%s: ruta pública debe declarar security: [] explícito", rutaOp))
			}
			if !rutasPublicas[rutaOp] && esPublica {
				errs = append(errs, fmt.Sprintf("%s: ruta protegida no debe declarar security: []", rutaOp))
			}
		}
	}

	codeRoutes, alertasRouter := extraerRutasRouter(routes)
	errs = append(errs, alertasRouter...)
	for r := range codeRoutes {
		if !specRoutes[r] {
			errs = append(errs, fmt.Sprintf("ruta %q registrada en router pero falta en OpenAPI", r))
		}
	}
	for r := range specRoutes {
		if !codeRoutes[r] {
			errs = append(errs, fmt.Sprintf("ruta %q declarada en OpenAPI pero no registrada en el router", r))
		}
	}

	if len(errs) > 0 {
		sort.Strings(errs)
		return contratoStats{}, fmt.Errorf("%s", strings.Join(errs, "; "))
	}

	return contratoStats{
		Paths:             len(pathsMap),
		Operations:        len(specRoutes),
		CodeRoutes:        len(codeRoutes),
		UniqueOperationID: len(opIDs),
	}, nil
}

func TestOpenAPIContratoParidadRouter(t *testing.T) {
	specRaw, err := os.ReadFile(filepath.Join("docs", "openapi.yaml"))
	require.NoError(t, err)

	repo := firestore.NewMockPacienteRepository()
	e := newEchoWithConfig(repo, serverConfig{
		Addr:      ":8080",
		BodyLimit: defaultBodyLimit,
		APIKey:    "paridad-openapi-test-key",
		Logger:    newStructuredLogger(io.Discard),
	})
	codeRoutes, alertas := extraerRutasRouter(e.Routes())
	require.Empty(t, alertas)

	rutasPublicas := detectarRutasPublicasAuth(e, codeRoutes)
	assert.Equal(t, map[string]bool{
		"get /":       true,
		"get /health": true,
		"get /ready":  true,
	}, rutasPublicas)

	stats, err := validarContratoOpenAPI(specRaw, e.Routes(), rutasPublicas)
	require.NoError(t, err)

	assert.Equal(t, 23, stats.Paths)
	assert.Equal(t, 31, stats.Operations)
	assert.Equal(t, stats.CodeRoutes, stats.Operations)
	assert.Equal(t, stats.UniqueOperationID, stats.Operations)

	// Confirmar que JWT_SECRET, JWT_PUBLIC_KEY y JWKS_URL comparten exactamente las mismas exenciones públicas que API_KEY
	for _, tc := range []struct {
		name string
		cfg  serverConfig
	}{
		{
			name: "JWT_SECRET",
			cfg:  serverConfig{Addr: ":8080", BodyLimit: defaultBodyLimit, JWTSecret: "paridad-openapi-jwt-secret-32chars!!", Logger: newStructuredLogger(io.Discard)},
		},
		{
			name: "JWT_PUBLIC_KEY",
			cfg:  serverConfig{Addr: ":8080", BodyLimit: defaultBodyLimit, JWTPublicKey: "paridad-pem-invalido-fail-closed", Logger: newStructuredLogger(io.Discard)},
		},
		{
			name: "JWKS_URL",
			cfg:  serverConfig{Addr: ":8080", BodyLimit: defaultBodyLimit, JWKSURL: "https://idp.example.com/.well-known/jwks.json", Logger: newStructuredLogger(io.Discard)},
		},
	} {
		eMode := newEchoWithConfig(repo, tc.cfg)
		assert.Equal(t, rutasPublicas, detectarRutasPublicasAuth(eMode, codeRoutes), tc.name)
	}

	// Confirmar que toda operación protegida documenta 401 y 403 en docs/openapi.yaml
	var doc map[string]any
	require.NoError(t, yaml.Unmarshal(specRaw, &doc))
	pathsMap := doc["paths"].(map[string]any)
	for pathKey, itemAny := range pathsMap {
		itemMap := itemAny.(map[string]any)
		for metodo, opAny := range itemMap {
			if !metodosHTTPValidos[strings.ToUpper(metodo)] {
				continue
			}
			rutaOp := strings.ToLower(metodo) + " " + pathKey
			if rutasPublicas[rutaOp] {
				continue
			}
			resps := opAny.(map[string]any)["responses"].(map[string]any)
			assert.Contains(t, resps, "401", "falta 401 en %s", rutaOp)
			assert.Contains(t, resps, "403", "falta 403 en %s", rutaOp)
		}
	}
}

func TestValidarContratoOpenAPIErrores(t *testing.T) {
	specBase := []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        "200":
          description: OK
  /pacientes/{id}:
    get:
      operationId: getPaciente
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: OK
components:
  securitySchemes:
    BearerAuth:
      type: http
      scheme: bearer
`)

	eBase := echo.New()
	eBase.GET("/health", func(c echo.Context) error { return nil })
	eBase.GET("/pacientes/:id", func(c echo.Context) error { return nil })
	eBase.GET("/pacientes/{id}", func(c echo.Context) error { return nil })
	publicasBase := map[string]bool{"get /health": true}

	t.Run("especificacion minima valida pasa", func(t *testing.T) {
		stats, err := validarContratoOpenAPI(specBase, eBase.Routes(), publicasBase)
		require.NoError(t, err)
		assert.Equal(t, 2, stats.Paths)
		assert.Equal(t, 2, stats.Operations)
		assert.Equal(t, 2, stats.CodeRoutes)
	})

	eSoloLlave := echo.New()
	eSoloLlave.GET("/health", func(c echo.Context) error { return nil })
	eSoloLlave.GET("/pacientes/{id}", func(c echo.Context) error { return nil })

	casosError := []struct {
		name      string
		spec      []byte
		routes    []*echo.Route
		errSubstr string
	}{
		{
			name:      "yaml invalido con colon en escalar plano",
			spec:      []byte("openapi: \"3.0.3\"\ninfo:\n  title: Bad: 0\n"),
			routes:    eBase.Routes(),
			errSubstr: "YAML",
		},
		{
			name:      "clave yaml duplicada",
			spec:      []byte("openapi: \"3.0.3\"\ninfo:\n  title: A\n  title: B\n  version: \"1\"\n"),
			routes:    eBase.Routes(),
			errSubstr: "YAML",
		},
		{
			name:      "version openapi distinta de 3.0.3",
			spec:      []byte("openapi: \"3.1.0\"\ninfo:\n  title: X\n  version: \"1\"\npaths: {}\n"),
			routes:    eBase.Routes(),
			errSubstr: "3.0.3",
		},
		{
			name: "ruta registrada en router pero faltante en spec",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "falta en OpenAPI",
		},
		{
			name: "ruta sobrante en spec no registrada en router",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        "200":
          description: OK
  /pacientes/{id}:
    get:
      operationId: getPaciente
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: OK
  /fantasma:
    get:
      operationId: fantasma
      responses:
        "200":
          description: OK
components:
  securitySchemes:
    BearerAuth:
      type: http
      scheme: bearer
`),
			routes:    eBase.Routes(),
			errSubstr: "no registrada en el router",
		},
		{
			name: "ref local roto",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        "200":
          $ref: "#/components/responses/NoExiste"
  /pacientes/{id}:
    get:
      operationId: getPaciente
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "$ref sin resolver",
		},
		{
			name: "operationId duplicado",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: duplicado
      security: []
      responses:
        "200":
          description: OK
  /pacientes/{id}:
    get:
      operationId: duplicado
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "operationId duplicado",
		},
		{
			name: "parametro path sin declarar en operacion",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        "200":
          description: OK
  /pacientes/{id}:
    get:
      operationId: getPaciente
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "parámetro path",
		},
		{
			name: "parametro path sin required true",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        "200":
          description: OK
  /pacientes/{id}:
    get:
      operationId: getPaciente
      parameters:
        - name: id
          in: path
          required: false
          schema:
            type: string
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "required: true",
		},
		{
			name: "ruta publica sin security vacio explicito",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      responses:
        "200":
          description: OK
  /pacientes/{id}:
    get:
      operationId: getPaciente
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "ruta pública debe declarar security: []",
		},
		{
			name: "endpoint clinico marcado erroneamente como publico",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        "200":
          description: OK
  /pacientes/{id}:
    get:
      operationId: getPaciente
      security: []
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "security: []",
		},
		{
			name: "exclusiveMinimum numerico incompatible con 3.0.3",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        "200":
          description: OK
  /pacientes/{id}:
    get:
      operationId: getPaciente
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: number
            exclusiveMinimum: 0
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "exclusiveMinimum",
		},
		{
			name: "clave numerica sin comillas en responses",
			spec: []byte(`openapi: "3.0.3"
info:
  title: Test API
  version: "1.0.0"
security:
  - BearerAuth: []
paths:
  /health:
    get:
      operationId: healthCheck
      security: []
      responses:
        200:
          description: OK
  /pacientes/{id}:
    get:
      operationId: getPaciente
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
      responses:
        "200":
          description: OK
`),
			routes:    eBase.Routes(),
			errSubstr: "clave YAML no string",
		},
		{
			name:      "ruta parametrizada registrada sin formato dos puntos",
			spec:      specBase,
			routes:    eSoloLlave.Routes(),
			errSubstr: "sin formato :param",
		},
	}

	for _, tc := range casosError {
		t.Run(tc.name, func(t *testing.T) {
			_, err := validarContratoOpenAPI(tc.spec, tc.routes, publicasBase)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.errSubstr)
		})
	}
}

type repoReadyFailingContrato struct {
	*firestore.MockPacienteRepository
}

func (r *repoReadyFailingContrato) Ping(context.Context) error {
	return errors.New("firestore unreachable")
}

func aFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func resolverSchema(root any, schemaRaw map[string]any) (map[string]any, error) {
	actual := schemaRaw
	for i := 0; i < 16; i++ {
		refStr, tieneRef := actual["$ref"].(string)
		if !tieneRef {
			return actual, nil
		}
		resuelto, ok := resolverPunteroJSON(root, refStr)
		if !ok {
			return nil, fmt.Errorf("$ref sin resolver %q", refStr)
		}
		siguiente, okMap := resuelto.(map[string]any)
		if !okMap {
			return nil, fmt.Errorf("$ref %q no apunta a objeto schema", refStr)
		}
		actual = siguiente
	}
	return nil, fmt.Errorf("ciclo en $ref de schema")
}

func validarNumeroContraSchema(schema map[string]any, val float64, ruta string, soloEntero bool) error {
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return fmt.Errorf("%s: número inválido %v", ruta, val)
	}
	if soloEntero && math.Trunc(val) != val {
		return fmt.Errorf("%s: se esperaba entero, recibido %v", ruta, val)
	}
	if minVal, ok := aFloat64(schema["minimum"]); ok {
		exMin, _ := schema["exclusiveMinimum"].(bool)
		if exMin && val <= minVal {
			return fmt.Errorf("%s: valor %v debe ser > %v", ruta, val, minVal)
		}
		if !exMin && val < minVal {
			return fmt.Errorf("%s: valor %v debe ser >= %v", ruta, val, minVal)
		}
	}
	if maxVal, ok := aFloat64(schema["maximum"]); ok {
		exMax, _ := schema["exclusiveMaximum"].(bool)
		if exMax && val >= maxVal {
			return fmt.Errorf("%s: valor %v debe ser < %v", ruta, val, maxVal)
		}
		if !exMax && val > maxVal {
			return fmt.Errorf("%s: valor %v debe ser <= %v", ruta, val, maxVal)
		}
	}
	return nil
}

func validarValorEnEnum(enumList []any, valor any, ruta string) error {
	for _, permitido := range enumList {
		if numVal, okV := aFloat64(valor); okV {
			if numPerm, okP := aFloat64(permitido); okP && numVal == numPerm {
				return nil
			}
		} else if fmt.Sprintf("%v", valor) == fmt.Sprintf("%v", permitido) {
			return nil
		}
	}
	return fmt.Errorf("%s: valor %v fuera de enum %v", ruta, valor, enumList)
}

func validarObjetoContraSchema(root any, schema map[string]any, valor any, rutaJSON string) error {
	obj, ok := valor.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: se esperaba objeto JSON, recibido %T", rutaJSON, valor)
	}
	if reqRaw, okReq := schema["required"].([]any); okReq {
		for _, campoRaw := range reqRaw {
			campo, _ := campoRaw.(string)
			if _, existe := obj[campo]; !existe {
				return fmt.Errorf("%s: falta campo requerido %q", rutaJSON, campo)
			}
		}
	}
	props, okProps := schema["properties"].(map[string]any)
	if !okProps {
		return nil
	}
	for clave, propVal := range obj {
		propSchemaAny, existe := props[clave]
		if !existe {
			return fmt.Errorf("%s: propiedad %q no declarada en schema OpenAPI", rutaJSON, clave)
		}
		propSchema, okMap := propSchemaAny.(map[string]any)
		if !okMap {
			return fmt.Errorf("%s.%s: definición de propiedad inválida", rutaJSON, clave)
		}
		if err := validarValorContraSchema(root, propSchema, propVal, rutaJSON+"."+clave); err != nil {
			return err
		}
	}
	return nil
}

func validarValorContraSchema(root any, schemaRaw map[string]any, valor any, rutaJSON string) error {
	schema, err := resolverSchema(root, schemaRaw)
	if err != nil {
		return fmt.Errorf("%s: %w", rutaJSON, err)
	}
	if enumList, okEnum := schema["enum"].([]any); okEnum {
		if err := validarValorEnEnum(enumList, valor, rutaJSON); err != nil {
			return err
		}
	}
	tipo, _ := schema["type"].(string)
	switch tipo {
	case "object":
		return validarObjetoContraSchema(root, schema, valor, rutaJSON)
	case "array":
		arr, ok := valor.([]any)
		if !ok {
			return fmt.Errorf("%s: se esperaba arreglo JSON, recibido %T", rutaJSON, valor)
		}
		itemSchema, okItem := schema["items"].(map[string]any)
		if !okItem {
			return nil
		}
		for i, elem := range arr {
			if err := validarValorContraSchema(root, itemSchema, elem, fmt.Sprintf("%s[%d]", rutaJSON, i)); err != nil {
				return err
			}
		}
		return nil
	case "string":
		s, ok := valor.(string)
		if !ok {
			return fmt.Errorf("%s: se esperaba string, recibido %T", rutaJSON, valor)
		}
		if schema["format"] == "date-time" {
			if _, err := time.Parse(time.RFC3339Nano, s); err != nil {
				return fmt.Errorf("%s: fecha %q no cumple RFC3339: %w", rutaJSON, s, err)
			}
		}
		return nil
	case "integer", "number":
		num, ok := aFloat64(valor)
		if !ok {
			return fmt.Errorf("%s: se esperaba número JSON, recibido %T", rutaJSON, valor)
		}
		return validarNumeroContraSchema(schema, num, rutaJSON, tipo == "integer")
	case "boolean":
		if _, ok := valor.(bool); !ok {
			return fmt.Errorf("%s: se esperaba boolean, recibido %T", rutaJSON, valor)
		}
		return nil
	default:
		return nil
	}
}

func validarRespuestaHTTPContraOpenAPI(t *testing.T, doc map[string]any, metodo, openAPIPath string, rec *httptest.ResponseRecorder) {
	t.Helper()

	pathsMap, ok := doc["paths"].(map[string]any)
	require.True(t, ok)
	pathItem, ok := pathsMap[openAPIPath].(map[string]any)
	require.True(t, ok, "path %s no existe en OpenAPI", openAPIPath)
	opMap, ok := pathItem[strings.ToLower(metodo)].(map[string]any)
	require.True(t, ok, "operacion %s %s no existe en OpenAPI", metodo, openAPIPath)
	responsesMap, ok := opMap["responses"].(map[string]any)
	require.True(t, ok)

	respRaw, ok := responsesMap[strconv.Itoa(rec.Code)].(map[string]any)
	require.True(t, ok, "status %d no documentado para %s %s", rec.Code, metodo, openAPIPath)

	if refStr, okRef := respRaw["$ref"].(string); okRef {
		resuelto, okPtr := resolverPunteroJSON(doc, refStr)
		require.True(t, okPtr, "$ref %q sin resolver", refStr)
		respRaw, ok = resuelto.(map[string]any)
		require.True(t, ok)
	}

	if headersMap, ok := respRaw["headers"].(map[string]any); ok {
		for hdrName := range headersMap {
			assert.NotEmpty(t, rec.Header().Get(hdrName), "falta cabecera %s en %s %s (%d)", hdrName, metodo, openAPIPath, rec.Code)
		}
	}

	contentMap, tieneContent := respRaw["content"].(map[string]any)
	if !tieneContent {
		assert.Empty(t, bytes.TrimSpace(rec.Body.Bytes()), "se esperaba cuerpo vacio en %s %s (%d)", metodo, openAPIPath, rec.Code)
		return
	}

	if jsonContent, ok := contentMap["application/json"].(map[string]any); ok {
		assert.Contains(t, rec.Header().Get(echo.HeaderContentType), "application/json", "Content-Type en %s %s (%d)", metodo, openAPIPath, rec.Code)
		schemaMap, okSchema := jsonContent["schema"].(map[string]any)
		require.True(t, okSchema, "falta schema JSON en %s %s (%d)", metodo, openAPIPath, rec.Code)

		var payload any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &payload), "JSON invalido en %s %s (%d): %s", metodo, openAPIPath, rec.Code, rec.Body.String())
		require.NoError(t, validarValorContraSchema(doc, schemaMap, payload, fmt.Sprintf("%s %s (%d)", metodo, openAPIPath, rec.Code)))
		return
	}

	for mediaType := range contentMap {
		assert.Contains(t, rec.Header().Get(echo.HeaderContentType), mediaType, "Content-Type en %s %s (%d)", metodo, openAPIPath, rec.Code)
	}
}

func TestValidarSchemaJSONErrores(t *testing.T) {
	spec := map[string]any{
		"components": map[string]any{
			"schemas": map[string]any{
				"PacienteTest": map[string]any{
					"type":     "object",
					"required": []any{"nombre", "edad", "peso", "estado", "fecha"},
					"properties": map[string]any{
						"nombre": map[string]any{"type": "string"},
						"edad":   map[string]any{"type": "integer", "minimum": 1, "maximum": 120},
						"peso":   map[string]any{"type": "number", "minimum": 0, "exclusiveMinimum": true},
						"estado": map[string]any{"type": "string", "enum": []any{"Normal", "Obesidad"}},
						"fecha":  map[string]any{"type": "string", "format": "date-time"},
						"notas":  map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0}},
					},
				},
			},
		},
	}
	ref := map[string]any{"$ref": "#/components/schemas/PacienteTest"}

	t.Run("objeto valido cumple schema", func(t *testing.T) {
		val := map[string]any{
			"nombre": "Ana",
			"edad":   float64(30),
			"peso":   float64(64.5),
			"estado": "Normal",
			"fecha":  "2026-12-10T10:00:00Z",
		}
		require.NoError(t, validarValorContraSchema(spec, ref, val, "$"))
	})

	casos := []struct {
		name      string
		valor     any
		errSubstr string
	}{
		{
			name:      "falta campo requerido",
			valor:     map[string]any{"nombre": "Ana", "edad": float64(30), "peso": float64(64.5), "estado": "Normal"},
			errSubstr: "requerido",
		},
		{
			name:      "propiedad extra no declarada en openapi",
			valor:     map[string]any{"nombre": "Ana", "edad": float64(30), "peso": float64(64.5), "estado": "Normal", "fecha": "2026-12-10T10:00:00Z", "extra": 1},
			errSubstr: "no declarada",
		},
		{
			name:      "decimal en campo integer",
			valor:     map[string]any{"nombre": "Ana", "edad": float64(30.5), "peso": float64(64.5), "estado": "Normal", "fecha": "2026-12-10T10:00:00Z"},
			errSubstr: "entero",
		},
		{
			name:      "exclusiveMinimum violado con cero",
			valor:     map[string]any{"nombre": "Ana", "edad": float64(30), "peso": float64(0), "estado": "Normal", "fecha": "2026-12-10T10:00:00Z"},
			errSubstr: ">",
		},
		{
			name:      "enum no permitido",
			valor:     map[string]any{"nombre": "Ana", "edad": float64(30), "peso": float64(60), "estado": "Otro", "fecha": "2026-12-10T10:00:00Z"},
			errSubstr: "enum",
		},
		{
			name:      "formato date-time invalido",
			valor:     map[string]any{"nombre": "Ana", "edad": float64(30), "peso": float64(60), "estado": "Normal", "fecha": "no-es-fecha"},
			errSubstr: "RFC3339",
		},
		{
			name:      "elemento invalido en arreglo",
			valor:     map[string]any{"nombre": "Ana", "edad": float64(30), "peso": float64(60), "estado": "Normal", "fecha": "2026-12-10T10:00:00Z", "notas": []any{float64(1), float64(-2)}},
			errSubstr: ">=",
		},
	}

	for _, tc := range casos {
		t.Run(tc.name, func(t *testing.T) {
			err := validarValorContraSchema(spec, ref, tc.valor, "$")
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.errSubstr)
		})
	}
}

func TestOpenAPIRespuestasHandlersContraSchemas(t *testing.T) {
	specRaw, err := os.ReadFile(filepath.Join("docs", "openapi.yaml"))
	require.NoError(t, err)

	var doc map[string]any
	require.NoError(t, yaml.Unmarshal(specRaw, &doc))

	const jwtSecretSchema = "secreto-jwt-openapi-schemas-32chars!!"
	privSchema, pemSchema := generarParRSATest(t, 2048)
	repo := firestore.NewMockPacienteRepository()
	e := newEchoWithConfig(repo, serverConfig{
		Addr:         ":8080",
		BodyLimit:    "1K",
		APIKey:       "clave-contrato-schema",
		JWTSecret:    jwtSecretSchema,
		JWTPublicKey: pemSchema,
		Logger:       newStructuredLogger(io.Discard),
	})

	doReq := func(t *testing.T, targetEcho *echo.Echo, method, reqPath, body string, headers map[string]string) *httptest.ResponseRecorder {
		t.Helper()
		var bodyReader io.Reader
		if body != "" {
			bodyReader = strings.NewReader(body)
		}
		req := httptest.NewRequest(method, reqPath, bodyReader)
		if body != "" {
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		targetEcho.ServeHTTP(rec, req)
		return rec
	}

	authHdr := map[string]string{"Authorization": "Bearer clave-contrato-schema"}
	validadas := make(map[string]bool)
	validarYRegistrar := func(metodo, openAPIPath string, rec *httptest.ResponseRecorder) {
		t.Helper()
		validarRespuestaHTTPContraOpenAPI(t, doc, metodo, openAPIPath, rec)
		validadas[strings.ToLower(metodo)+" "+openAPIPath] = true
	}

	// Sistema
	rec := doReq(t, e, http.MethodGet, "/", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodGet, "/", rec)

	rec = doReq(t, e, http.MethodGet, "/health", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodGet, "/health", rec)

	rec = doReq(t, e, http.MethodGet, "/ready", "", nil)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodGet, "/ready", rec)

	eNotReady := newEchoWithConfig(&repoReadyFailingContrato{MockPacienteRepository: firestore.NewMockPacienteRepository()}, serverConfig{
		Addr:      ":8080",
		BodyLimit: defaultBodyLimit,
		Logger:    newStructuredLogger(io.Discard),
	})
	rec = doReq(t, eNotReady, http.MethodGet, "/ready", "", nil)
	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	validarYRegistrar(http.MethodGet, "/ready", rec)

	rec = doReq(t, e, http.MethodGet, "/metrics", "", authHdr)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodGet, "/metrics", rec)

	// 401 sin credencial
	rec = doReq(t, e, http.MethodGet, "/pacientes", "", nil)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	validarYRegistrar(http.MethodGet, "/pacientes", rec)

	// 403 con JWT viewer (HS256 y RS256) intentando escritura
	futuro := time.Now().Add(time.Hour)
	viewerToken := firmarJWTTest(t, jwtSecretSchema, jwt.SigningMethodHS256, "u-openapi-viewer", "viewer", &futuro)
	rec = doReq(t, e, http.MethodPost, "/pacientes", `{"nombre":"No Autorizado","edad":30,"peso":70}`, map[string]string{
		echo.HeaderAuthorization: "Bearer " + viewerToken,
	})
	require.Equal(t, http.StatusForbidden, rec.Code)
	validarYRegistrar(http.MethodPost, "/pacientes", rec)

	rsViewerToken := firmarRS256JWTTest(t, privSchema, "", jwt.SigningMethodRS256, "u-openapi-rs-viewer", "viewer", "", nil, &futuro)
	rec = doReq(t, e, http.MethodPost, "/pacientes", `{"nombre":"No Autorizado RS256","edad":30,"peso":70}`, map[string]string{
		echo.HeaderAuthorization: "Bearer " + rsViewerToken,
	})
	require.Equal(t, http.StatusForbidden, rec.Code)
	validarYRegistrar(http.MethodPost, "/pacientes", rec)

	// 413 BodyLimit
	oversized := `{"nombre":"` + strings.Repeat("a", 1500) + `","edad":30,"peso":70,"porcentaje_grasa":20}`
	rec = doReq(t, e, http.MethodPost, "/pacientes", oversized, authHdr)
	require.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	validarYRegistrar(http.MethodPost, "/pacientes", rec)

	// 429 RateLimit con Retry-After
	eRL := newEchoWithConfig(firestore.NewMockPacienteRepository(), serverConfig{
		Addr:           ":8080",
		BodyLimit:      defaultBodyLimit,
		RateLimitRPS:   1,
		RateLimitBurst: 1,
		Logger:         newStructuredLogger(io.Discard),
	})
	_ = doReq(t, eRL, http.MethodGet, "/pacientes", "", nil)
	rec = doReq(t, eRL, http.MethodGet, "/pacientes", "", nil)
	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	validarYRegistrar(http.MethodGet, "/pacientes", rec)

	// POST /pacientes (201 y 400)
	rec = doReq(t, e, http.MethodPost, "/pacientes", `{"nombre":"laura","edad":28,"peso":60.5,"altura":1.65,"porcentaje_grasa":21.5,"notas":"Alta"}`, authHdr)
	require.Equal(t, http.StatusCreated, rec.Code)
	validarYRegistrar(http.MethodPost, "/pacientes", rec)
	var creado struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &creado))
	require.NotEmpty(t, creado.ID)

	rec = doReq(t, e, http.MethodPost, "/pacientes", `{"nombre":"","edad":0,"peso":0,"porcentaje_grasa":120}`, authHdr)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	validarYRegistrar(http.MethodPost, "/pacientes", rec)

	// POST /pacientes/batch
	rec = doReq(t, e, http.MethodPost, "/pacientes/batch", `[{"nombre":"carlos","edad":40,"peso":82,"altura":1.80,"porcentaje_grasa":18,"notas":"Batch"}]`, authHdr)
	require.Equal(t, http.StatusCreated, rec.Code)
	validarYRegistrar(http.MethodPost, "/pacientes/batch", rec)

	// Endpoints de consulta de pacientes
	for _, ep := range []struct {
		url         string
		openAPIPath string
	}{
		{"/pacientes", "/pacientes"},
		{"/pacientes/search?nombre=laura&edad_min=20&sort=altura&order=asc", "/pacientes/search"},
		{"/pacientes/page?limit=2", "/pacientes/page"},
		{"/pacientes/page?cursor=paciente-999&limit=2", "/pacientes/page"},
		{"/pacientes/stats", "/pacientes/stats"},
		{"/pacientes/reporte", "/pacientes/reporte"},
		{"/pacientes/count", "/pacientes/count"},
		{"/pacientes/export", "/pacientes/export"},
		{"/pacientes/edad/28", "/pacientes/edad/{edad}"},
		{"/pacientes/" + creado.ID, "/pacientes/{id}"},
		{"/pacientes/" + creado.ID + "/imc", "/pacientes/{id}/imc"},
		{"/pacientes/imc/" + creado.ID, "/pacientes/imc/{id}"},
	} {
		rec = doReq(t, e, http.MethodGet, ep.url, "", authHdr)
		require.Equal(t, http.StatusOK, rec.Code, ep.url)
		validarYRegistrar(http.MethodGet, ep.openAPIPath, rec)
	}

	// PUT y PATCH /pacientes/{id}
	rec = doReq(t, e, http.MethodPut, "/pacientes/"+creado.ID, `{"nombre":"laura editada","edad":29,"peso":61.0,"altura":1.65,"porcentaje_grasa":21.0,"notas":"Put"}`, authHdr)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodPut, "/pacientes/{id}", rec)

	rec = doReq(t, e, http.MethodPatch, "/pacientes/"+creado.ID, `{"peso":59.5}`, authHdr)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodPatch, "/pacientes/{id}", rec)

	// Controles clínicos (resumen vacío, creación, listado, último, byID, PUT, PATCH, resumen con datos, export, DELETE)
	rec = doReq(t, e, http.MethodGet, "/pacientes/"+creado.ID+"/controles/resumen", "", authHdr)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodGet, "/pacientes/{id}/controles/resumen", rec)

	rec = doReq(t, e, http.MethodPost, "/pacientes/"+creado.ID+"/controles", `{"fecha":"2026-10-01T10:00:00Z","peso":61.0,"porcentaje_grasa":22.0,"notas":"Inicial"}`, authHdr)
	require.Equal(t, http.StatusCreated, rec.Code)
	validarYRegistrar(http.MethodPost, "/pacientes/{id}/controles", rec)
	var ctrl struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &ctrl))
	require.NotEmpty(t, ctrl.ID)

	for _, ep := range []struct {
		url         string
		openAPIPath string
	}{
		{"/pacientes/" + creado.ID + "/controles", "/pacientes/{id}/controles"},
		{"/pacientes/" + creado.ID + "/controles/ultimo", "/pacientes/{id}/controles/ultimo"},
		{"/pacientes/" + creado.ID + "/controles/" + ctrl.ID, "/pacientes/{id}/controles/{controlId}"},
		{"/pacientes/" + creado.ID + "/controles/resumen", "/pacientes/{id}/controles/resumen"},
		{"/pacientes/" + creado.ID + "/controles/export", "/pacientes/{id}/controles/export"},
	} {
		rec = doReq(t, e, http.MethodGet, ep.url, "", authHdr)
		require.Equal(t, http.StatusOK, rec.Code, ep.url)
		validarYRegistrar(http.MethodGet, ep.openAPIPath, rec)
	}

	rec = doReq(t, e, http.MethodPut, "/pacientes/"+creado.ID+"/controles/"+ctrl.ID, `{"peso":60.0,"porcentaje_grasa":21.5,"notas":"Put ctrl"}`, authHdr)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodPut, "/pacientes/{id}/controles/{controlId}", rec)

	rec = doReq(t, e, http.MethodPatch, "/pacientes/"+creado.ID+"/controles/"+ctrl.ID, `{"peso":59.2,"notas":"Patch ctrl"}`, authHdr)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodPatch, "/pacientes/{id}/controles/{controlId}", rec)

	rec = doReq(t, e, http.MethodDelete, "/pacientes/"+creado.ID+"/controles/"+ctrl.ID, "", authHdr)
	require.Equal(t, http.StatusNoContent, rec.Code)
	validarYRegistrar(http.MethodDelete, "/pacientes/{id}/controles/{controlId}", rec)

	// 404 control eliminado
	rec = doReq(t, e, http.MethodGet, "/pacientes/"+creado.ID+"/controles/"+ctrl.ID, "", authHdr)
	require.Equal(t, http.StatusNotFound, rec.Code)
	validarYRegistrar(http.MethodGet, "/pacientes/{id}/controles/{controlId}", rec)

	// Soft delete, inactivos y restore
	rec = doReq(t, e, http.MethodDelete, "/pacientes/"+creado.ID, "", authHdr)
	require.Equal(t, http.StatusNoContent, rec.Code)
	validarYRegistrar(http.MethodDelete, "/pacientes/{id}", rec)

	rec = doReq(t, e, http.MethodGet, "/pacientes/inactivos", "", authHdr)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodGet, "/pacientes/inactivos", rec)

	rec = doReq(t, e, http.MethodPost, "/pacientes/"+creado.ID+"/restore", "", authHdr)
	require.Equal(t, http.StatusOK, rec.Code)
	validarYRegistrar(http.MethodPost, "/pacientes/{id}/restore", rec)

	assert.Len(t, validadas, 31, "todas las 31 operaciones documentadas deben validarse contra respuestas reales")
}
