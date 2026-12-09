package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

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

	assert.Equal(t, 22, stats.Paths)
	assert.Equal(t, 30, stats.Operations)
	assert.Equal(t, stats.CodeRoutes, stats.Operations)
	assert.Equal(t, stats.UniqueOperationID, stats.Operations)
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
