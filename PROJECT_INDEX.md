# PROJECT_INDEX — NutriControl API

Mapa de navegación, comandos de desarrollo y estado actual del proyecto. No reemplaza a `docs/constitution.md` (principios) ni a `odd/task/estado-actual-proyecto.md` (estado vivo ODD).

## 1. Propósito y stack

**NutriControl API** es un backend Go minimalista (Echo v4) para la gestión de pacientes. CRUD de pacientes sobre Firestore real o mock en memoria.

- **Runtime:** Go 1.26.1
- **HTTP:** `github.com/labstack/echo/v4` (router + bind + JSON)
- **Auth:** `API_KEY` (digest SHA-256) + `github.com/golang-jwt/jwt/v5` v5.4.0 (`JWT_SECRET` HS256 opcional + RBAC `403`)
- **Persistencia:** `cloud.google.com/go/firestore` v1.28 (Firestore real o emulador)
- **Testing:** `github.com/stretchr/testify` (assert/require)
- **Inyección:** manual vía argumento a handlers (no DI container).

## 2. Estructura de carpetas

```
nutricontrol/
├── .github/
│   └── workflows/
│       └── ci.yml                 # CI en GitHub Actions (vet, test -race, build, docker-smoke y firestore-emulator-smoke).
├── main.go                        # Entry point. Echo + middlewares + timeouts + graceful shutdown.
├── main_test.go                   # Tests de arranque, middlewares, timeouts y graceful shutdown.
├── auth_jwt.go                    # Validación JWT (HS256/RS256), JWKS RFC 7517, caché y RBAC 403.
├── auth_jwt_test.go               # Tests de JWKS, PEM RSA, rotación, cooldown y convivencia HTTP.
├── observability.go               # Auditoría clinical_audit libre de PII y métricas Prometheus /metrics.
├── observability_test.go          # Tests unitarios/HTTP de auditoría clínica, concurrencia y /metrics.
├── openapi_test.go                # Tests de paridad router y validación JSON/cabeceras contra docs/openapi.yaml.
├── cloudbuild.yaml                # Pipeline Cloud Build -> Artifact Registry + Cloud Run.
├── cloudbuild_test.go             # Validación estática YAML, sustituciones y sondas de cloudbuild.yaml.
├── Dockerfile                     # Build multi-stage (golang:1.26-alpine → distroless:nonroot).
├── .dockerignore                  # Excluye .git, docs, odd, binarios y archivos no-runtime del build.
├── go.mod / go.sum                # Módulo `nutricontrol`.
├── PROJECT_INDEX.md               # ESTE archivo: navegación, comandos, estado.
├── AGENTS.md                      # Contexto operativo breve (arranque rápido).
├── README.md                      # Bitácora histórica día a día (no editar por sesión).
├── plan.md                        # Hoja de ruta operativa para próximas sesiones.
├── todo                           # Checklist ligero de la sesión actual.
├── handlers/                      # Capa presentation (HTTP).
│   ├── paciente.go                # Handlers + SetupRoutes (inyecta repo).
│   └── paciente_test.go           # Tests (verdes).
├── models/                        # Capa domain (entidades puras, sin deps).
│   ├── paciente.go                # struct Paciente.
│   └── paciente_test.go           # Test de serialización JSON.
├── pkg/
│   └── firestore/                 # Adaptador Firestore (puerto: PacienteRepository).
│       ├── paciente_repo.go       # Interfaz PacienteRepository.
│       ├── repo.go                # Impl Firestore real.
│       ├── mock.go                # Impl mock en memoria.
│       ├── mock_test.go           # Tests unitarios del mock.
│       └── repo_test.go           # Tests Firestore sobre gRPC in-process / Emulator.
├── docs/
│   ├── constitution.md            # Principios innegociables (hexagonal, testing, minimalismo).
│   ├── CHANGELOG.md               # Historia de cambios contractuales.
│   ├── openapi.yaml               # Contrato estático OpenAPI 3.0.3 (31 operaciones, cero deps).
│   ├── dossier-tecnico.md         # Dossier técnico integral (arquitectura, API, Docker, GCP y trade-offs).
│   ├── arquitectura-y-defensa.md  # Decisiones de arquitectura y guía Q&A de defensa técnica.
│   └── organizacion-documentacion.md  # Mapa de esta documentación y porqué.
└── odd/
    ├── task/
    │   └── estado-actual-proyecto.md  # Único archivo de definición de estado actual (ODD).
    └── tasks/
        └── archive/               # Feature trackings cerrados (no se editan).
```

- `models/` = dominio. Sin dependencias externas. `Paciente` es el único agregado.
- `pkg/firestore/` = adaptador de persistencia. Expone la interfaz + dos implementaciones (real + mock).
- `handlers/` = orquestación HTTP. Recibe `firestore.PacienteRepository` por argumento; no construye el repo.

## 3. Entry points

### 3.1 Arranque — `main.go`

Lee env vars: `PORT` (default `:8080`), `BODY_LIMIT` (default `"1M"`), `CORS_ALLOWED_ORIGINS` (opcional, separado por comas; desactivado por defecto), `RATE_LIMIT_RPS` / `RATE_LIMIT_BURST` (opcionales; desactivado por defecto si `RATE_LIMIT_RPS` falta o es `<= 0`, acotados a `100000`), `API_KEY` (opcional; protege todas las rutas clínicas salvo `OPTIONS`, `GET /health`, `GET /ready` y `GET /` mediante comparación SHA-256), `JWT_SECRET` (opcional; habilita validación `HS256` vía `Authorization: Bearer` y RBAC `403`), `JWT_PUBLIC_KEY` / `JWKS_URL` / `JWKS_CACHE_TTL` / `JWT_ISSUER` / `JWT_AUDIENCE` (opcionales; habilitan validación asimétrica `RS256` vía PEM o JWKS RFC 7517 con caché TTL y validación `iss`/`aud`, pudiendo convivir con `JWT_SECRET` y `API_KEY`), `TRUST_PROXY` (opcional `bool`, default `false`; usa `ExtractIPDirect` o `ExtractIPFromXFFHeader` tras proxies confiables), `NUTRICONTROL_USE_MOCK=true`, `GCP_PROJECT_ID=<id>`.

- Si mock → `firestore.NewMockPacienteRepository()`.
- Si real → `firestore.NewPacienteFirestoreRepo(ctx, projectID)` (falla abiertamente si no hay credenciales GCP).
- Construye Echo vía `loadServerConfig()` + `newEchoWithConfig(repo, cfg)` (`strictJSONSerializer{}`, `e.IPExtractor` según `TRUST_PROXY`, `newServerMetrics()` por instancia, middlewares `RequestID` → `newMetricsInFlightMiddleware` → `RequestLoggerWithConfig` (`log/slog` JSON sin query strings ni cabeceras auth) → `RecoverWithConfig` → `CORSWithConfig` opcional → `RateLimiterWithConfig` opcional con `Retry-After` eximiendo `OPTIONS`/`GET /health`/`GET /ready` → `KeyAuthWithConfig` opcional (`API_KEY` y/o `jwtValidator` con `HS256`/`RS256`, eximiendo `OPTIONS`/`GET /health`/`GET /ready`/`GET /`) → RBAC `403` opcional (cuando JWT está activo, con evento `auth_forbidden`) → `BodyLimit` → `newClinicalAuditMiddleware` (`clinical_audit` libre de PII en mutaciones `2xx` de `/pacientes*`), `handlers.SetupRoutes(e, repo)`, `GET /` y `GET /metrics`).
- Arranca `*http.Server` (`newServerWithConfig`) con timeouts explícitos (`ReadHeaderTimeout: 5s`, `ReadTimeout: 15s`, `WriteTimeout: 15s`, `IdleTimeout: 60s`) y apagado ordenado (`runServer` / `serve`) ante `SIGINT`/`SIGTERM` con timeout de `10s`.

### 3.2 Rutas (contrato API)

| Método | Ruta | Handler | Repo método | Éxito |
|--------|------|---------|-------------|-------|
| GET | `/health` | HealthCheck | — (inspección de adaptador) | 200 OK `{"status": "ok", "storage": "mock"\|"firestore"}` |
| GET | `/ready` | ReadyCheck | ReadinessChecker.Ping (o fallback GetPage) | 200 OK `{"status": "ready", ...}` / 503 `{"status": "not_ready", ...}` |
| GET | `/pacientes` | GetPacientes | GetAll(ctx, limit, offset) | 200 OK `[Paciente]` |
| GET | `/pacientes/page` | GetPacientesPage | GetPage(ctx, limit, cursor) | 200 OK `{"items": [Paciente], "next_cursor": "..."}` (`default 10`, `max 100`) / 400 |
| POST | `/pacientes` | CreatePaciente | Create | 201 Created `Paciente` (el mock asigna `ID` si viene vacío) |
| POST | `/pacientes/batch` | CreatePacientesBatch | Create (múltiple) | 201 Created `[Paciente]` con IDs asignados / 400 Bad Request si vacío o algún elemento inválido |
| GET | `/pacientes/{id}` | GetPacienteByID | GetByID | 200 OK `Paciente` / 404 |
| PUT | `/pacientes/{id}` | UpdatePaciente | Update | 200 OK `Paciente` / 404 / 400 |
| PATCH | `/pacientes/{id}` | PatchPaciente | GetByID + Update | 200 OK `Paciente` / 404 / 400 |
| DELETE | `/pacientes/{id}` | DeletePaciente | Delete (soft delete) | 204 No Content / 404 |
| GET | `/pacientes/inactivos` | GetPacientesInactivos | GetInactivos | 200 OK `[Paciente]` |
| POST | `/pacientes/{id}/restore` | RestorePaciente | Restore | 200 OK `Paciente` / 404 |
| GET | `/pacientes/{id}/controles` | GetControlesPaciente | GetByID + GetControles + filtro `?desde=&hasta=` y paginación `?limit=&offset=` | 200 OK `[ControlClinico]` / 400 / 404 |
| GET | `/pacientes/{id}/controles/resumen` | GetResumenControlesPaciente | GetByID + GetControles + filtro `?desde=&hasta=` | 200 OK `ResumenControles` / 400 / 404 |
| GET | `/pacientes/{id}/controles/export` | ExportControlesPacienteCSV | GetByID + GetControles + filtro `?desde=&hasta=` | 200 OK `text/csv` (`attachment; filename="controles.csv"`) / 400 / 404 |
| GET | `/pacientes/{id}/controles/ultimo` | GetUltimoControlPaciente | GetByID + GetControles | 200 OK `ControlClinico` / 404 |
| GET | `/pacientes/{id}/controles/{controlId}` | GetControlPacienteByID | GetByID + GetControlByID | 200 OK `ControlClinico` / 404 |
| POST | `/pacientes/{id}/controles` | CreateControlPaciente | AddControl | 201 Created `ControlClinico` / 400 / 404 |
| PUT | `/pacientes/{id}/controles/{controlId}` | UpdateControlPaciente | UpdateControl | 200 OK `ControlClinico` / 400 / 404 |
| PATCH | `/pacientes/{id}/controles/{controlId}` | PatchControlPaciente | GetByID + GetControlByID + UpdateControl | 200 OK `ControlClinico` / 400 / 404 |
| DELETE | `/pacientes/{id}/controles/{controlId}` | DeleteControlPaciente | DeleteControl | 204 No Content / 404 |
| GET | `/pacientes/search` | SearchPacientes | GetAll(ctx, limit, offset) + filtro en memoria | 200 OK `[Paciente]` paginado |
| GET | `/pacientes/stats` | StatsPacientes | GetAll(ctx, limit, offset) + agregación en memoria | 200 OK `{total, edad_promedio, peso_promedio, porcentaje_grasa_promedio, edades[], pesos[]}` |
| GET | `/pacientes/reporte` | ReportePacientes | GetAll(ctx, 0, 0) + agregación demográfica y nutricional | 200 OK `RespuestaReporte` `{total, grupos_etarios, clasificacion_imc, promedios}` |
| GET | `/pacientes/count` | CountPacientes | GetAll(ctx, 0, 0) | 200 OK `{"total": <n>}` |
| GET | `/pacientes/export` | ExportPacientesCSV | GetAll(ctx, 0, 0) | 200 OK `text/csv` (`attachment; filename="pacientes.csv"`) |
| GET | `/pacientes/edad/{edad}` | GetPacientesPorEdad | GetAll(ctx, 0, 0) + filtro en memoria por edad exacta | 200 OK `[Paciente]` (vacío si no hay coincidencia) / 400 si edad no numérica |
| GET | `/pacientes/imc/{id}` | GetPacienteIMC | GetByID | 200 OK `RespuestaIMC` `{id, nombre, peso, altura, imc, clasificacion}` / 404 / 400 si sin altura o peso inválido |
| GET | `/pacientes/{id}/imc` | GetPacienteIMC | GetByID | 200 OK `RespuestaIMC` (alias REST sub-recurso) / 404 / 400 |
| GET | `/` | (inline echo) | — | 200 "API NutriControl Operativa" |
| GET | `/metrics` | (inline observability) | — | 200 OK `text/plain; version=0.0.4; charset=utf-8` (métricas Prometheus) |

- `{id}` proviene de `c.Param("id")`.
- Contrato formal OpenAPI `3.0.3` disponible para clientes e integraciones externas en `docs/openapi.yaml` (`23` paths, `31` operaciones, `BearerAuth` con `bearerFormat: JWT` o `API_KEY` / `ApiKeyHeader`, y `403 Forbidden` en las `28` operaciones protegidas).
- Validaciones: `nombre` requerido; `edad` entre 1 y 120; `peso` mayor que 0 y menor o igual a 500; `porcentaje_grasa` entre 0 y 100; `altura` (opcional) entre 0.30 y 2.50 metros si se envía. 400 con `{"error": "..."}` si falta o es inválido.
- El nombre se normaliza antes de guardar: se eliminan espacios sobrantes y se capitaliza la primera letra de cada palabra (`"  juan perez  "` → `"Juan Perez"`). El nombre compuesto solo por espacios se rechaza con 400 (tanto en `POST`/`PUT` como en `PATCH`).

## 4. Contratos clave

### 4.1 Puerto `PacienteRepository` — `pkg/firestore/paciente_repo.go`

```go
var ErrControlNoEncontrado = errors.New("control clínico no encontrado")

type PacienteRepository interface {
    Create(ctx context.Context, p models.Paciente) (*models.Paciente, error)
    GetAll(ctx context.Context, limit, offset int) ([]models.Paciente, error)
    GetPage(ctx context.Context, limit int, cursor string) ([]models.Paciente, string, error)
    GetByID(ctx context.Context, id string) (*models.Paciente, error)
    Update(ctx context.Context, id string, p models.Paciente) (*models.Paciente, error)
    Delete(ctx context.Context, id string) error
    Restore(ctx context.Context, id string) (*models.Paciente, error)
    GetInactivos(ctx context.Context) ([]models.Paciente, error)
    AddControl(ctx context.Context, pacienteID string, control models.ControlClinico) (*models.ControlClinico, error)
    GetControles(ctx context.Context, pacienteID string) ([]models.ControlClinico, error)
    GetControlByID(ctx context.Context, pacienteID, controlID string) (*models.ControlClinico, error)
    UpdateControl(ctx context.Context, pacienteID, controlID string, control models.ControlClinico) (*models.ControlClinico, error)
    DeleteControl(ctx context.Context, pacienteID, controlID string) error
}

type ReadinessChecker interface {
    Ping(ctx context.Context) error
}
```

### 4.2 Adaptadores

- **Firestore real** (`pkg/firestore/repo.go`): `PacienteFirestoreRepo` (`GetAll` filtra `DeletedAt == nil` antes de paginar; `GetPage` ordena por `DocumentID` ascendente en lotes `limit+1` con `StartAfter` sin índices compuestos; `Ping` valida conectividad ligera con `Select(DocumentID).Limit(1)` y `defer iter.Stop()`; usa `Set` para `Delete`/`Restore`, subcolección `pacientes/{id}/controles`, soporta `FIRESTORE_EMULATOR_HOST` e inyección vía `NewPacienteFirestoreRepoWithClient`). Tests gRPC in-process en `pkg/firestore/repo_test.go`.
- **Mock** (`pkg/firestore/mock.go`): `MockPacienteRepository`. Store en `[]models.Paciente` (seed `"paciente-001"` y `"paciente-002"`, `nextID: 100`) y `controles map[string][]models.ControlClinico`, protegido para concurrencia con `sync.RWMutex`, `getByIDLocked`, `clonarPaciente` y `Ping` (no persiste entre arranques).

### 4.3 Modelo de dominio — `models/paciente.go`

```go
type Paciente struct {
    ID              string     `json:"id,omitempty"`
    Nombre          string     `json:"nombre"`
    Edad            int        `json:"edad"`
    Peso            float64    `json:"peso"`
    Altura          float64    `json:"altura,omitempty"`
    PorcentajeGrasa float64    `json:"porcentaje_grasa"`
    Notas           string     `json:"notas"`
    DeletedAt       *time.Time `json:"deleted_at,omitempty"`
}

type ControlClinico struct {
    ID              string    `json:"id,omitempty"`
    PacienteID      string    `json:"paciente_id"`
    Fecha           time.Time `json:"fecha"`
    Peso            float64   `json:"peso"`
    PorcentajeGrasa float64   `json:"porcentaje_grasa"`
    IMC             float64   `json:"imc,omitempty"`
    Notas           string    `json:"notas,omitempty"`
}
```

## 5. Comandos de desarrollo

### 5.1 Dependencias
```bash
go mod tidy            # Limpia go.mod/go.sum
```

### 5.2 Build / Run
```bash
go build -o nutricontrol.exe .           # Windows (paquete main completo)
go run ./...                              # Ejecuta el paquete main (puerto :8080)
docker build -t nutricontrol-api .        # Imagen multi-stage distroless:nonroot (~22 MB)
docker run -p 8080:8080 -e NUTRICONTROL_USE_MOCK=true nutricontrol-api
gcloud builds submit --config=cloudbuild.yaml --project=<GCP_PROJECT_ID>
```

### 5.3 Testing
```bash
go test ./...                    # Todos los paquetes
go test -v ./handlers/           # Solo handlers
go test -v ./models/             # Solo models
go test -v ./pkg/firestore/      # Solo adaptador/mock
go test -cover ./...             # Con cobertura
go vet ./...                     # Verificación estándar
```

**Estado actual:** `go test ./...` verde (`handlers`, `models`, `pkg/firestore`).

### 5.4 Variables de entorno

| Variable | Obligatorio | Valor | Propósito |
|----------|-------------|-------|-----------|
| `PORT` | No | `8080` o `:8080` | Puerto de escucha HTTP (default `:8080`). |
| `BODY_LIMIT` | No | `1M`, `512K`, `2M` | Límite máximo de payload JSON/HTTP (`413`, default `1M`). |
| `CORS_ALLOWED_ORIGINS` | No | `http://localhost:3000,...` | Orígenes CORS permitidos separados por coma (desactivado si vacío). |
| `RATE_LIMIT_RPS` | No | `15`, `2.5` | Peticiones/segundo por IP (`RateLimiterMemoryStore`, TTL `3m`, tope `100000`, emite `Retry-After` en `429`; desactivado si falta o `<= 0`). |
| `RATE_LIMIT_BURST` | No | `30` | Ráfaga máxima por IP cuando `RATE_LIMIT_RPS > 0` (default `max(1, ceil(RATE_LIMIT_RPS))`, tope `100000`). |
| `API_KEY` | No | `<secreto>` | Clave Bearer / `X-API-Key` que habilita autenticación HTTP en `/pacientes*` (digest `SHA-256`, desactivado si falta; asigna rol de servicio `admin` si convive con JWT). |
| `JWT_SECRET` | No | `<secreto HS256>` | Secreto HMAC-SHA256 que habilita validación de tokens JWT Bearer (`sub`, `role`, `exp`) y control RBAC `403` (`viewer` solo `GET`/`HEAD`; `nutricionista`/`admin` todo). |
| `JWT_PUBLIC_KEY` | No | PEM RSA | Clave pública RSA (`PKIX` o `PKCS#1`, `>= 2048` bits, acepta `\n` escapados) que habilita verificación estática `RS256` sin llamadas remotas. |
| `JWKS_URL` | No | `https://...` | Endpoint JWKS RFC 7517 (`https` remoto o `http` solo loopback) para verificar `RS256` con rotación por `kid`. |
| `JWKS_CACHE_TTL` | No | `5m` | Duración de caché JWKS en memoria (`default 5m`, máximo acotado a `24h`). |
| `JWT_ISSUER` | No | `https://idp/` | Emisor (`iss`) obligatorio para todo JWT verificado cuando se configura. |
| `JWT_AUDIENCE` | No | `nutricontrol-api` | Audiencia (`aud`) obligatoria para todo JWT verificado cuando se configura. |
| `TRUST_PROXY` | No | `true`, `false` | Con `false` (default) usa `ExtractIPDirect()`; con `true` acepta `X-Forwarded-For` de proxies privados/loopback (`ExtractIPFromXFFHeader`). |
| `NUTRICONTROL_USE_MOCK` | No | `true` | Forzar mock en memoria. |
| `GCP_PROJECT_ID` | No | `<id>` | ID proyecto GCP para Firestore real. |
| `GOOGLE_APPLICATION_CREDENTIALS` | No | `/path/cred.json` | Credenciales de servicio GCP. |

## 6. Estado actual (ODD)

| Área | Estado |
|------|--------|
| Código fuente | Servidor HTTP endurecido (`main.go` + `auth_jwt.go` + `observability.go`: `PORT`, `BODY_LIMIT`, `CORS_ALLOWED_ORIGINS`, `RATE_LIMIT_RPS`/`RATE_LIMIT_BURST` acotados a `100000` + `Retry-After` en `429`, `API_KEY` con `SHA-256`, `JWT_SECRET` HS256 y `JWT_PUBLIC_KEY`/`JWKS_URL` RS256 opcionales + `JWT_ISSUER`/`JWT_AUDIENCE` + RBAC `403`, auditoría estructurada `clinical_audit` y endpoint Prometheus `GET /metrics` protegido, `TRUST_PROXY`/`e.IPExtractor`, logging JSON `log/slog` vía `RequestLoggerWithConfig`/`RecoverWithConfig`, `strictJSONSerializer`, timeouts, `graceful shutdown`), CRUD completo de pacientes (`GET/POST/PUT/PATCH/DELETE` soft delete, `restore`, `inactivos`, `PatchPaciente` con validación estricta de tipos), paginación por cursor `StartAfter` (`GetPage` y `GET /pacientes/page`) y controles clínicos (`GET/POST /pacientes/:id/controles`, `GET /pacientes/:id/controles/ultimo`, `GET/PUT/PATCH/DELETE /pacientes/:id/controles/:controlId`, `resumen` con `?desde=&hasta=`, `export`), `GET /health`, `GET /ready` (sonda `ReadinessChecker.Ping` con timeout `2s`), IMC, reporte analítico, alta masiva, búsqueda con filtros/orden/paginación, `stats`, `count`, exportación CSV con `altura`, filtro por edad y validaciones clínicas. |
| Tests | `go test -cover -count=1 ./...` verde (160 tests top-level: `nutricontrol` 87.5%, `handlers` 88.7%, `models` [no statements], `pkg/firestore` 90.7%, cubriendo paridad 31/31, schemas JSON reales, `HS256`/`RS256`/JWKS, `403`, `clinical_audit`, `GET /metrics` con histograma de latencia, aislamiento/orden `__name__` para Firestore Emulator y contrato `cloudbuild.yaml`). |
| Build / CI | `go build ./...`, `go vet ./...`, contenedor Docker multi-stage (`golang:1.26-alpine` → `gcr.io/distroless/static-debian12:nonroot`, ~22 MB), pipeline `cloudbuild.yaml` (`Artifact Registry` + `Cloud Run` validado en GCP real `nutricontrol-api-dev` `us-central1`, build `ae217800-58b1-43f6-9617-9a62f0aa034c` `SUCCESS` + smoke HTTP sobre Firestore real) y workflow CI `.github/workflows/ci.yml` (`actions/checkout@v7` + `actions/setup-go@v7`, Node.js 24, `go test -race -cover -count=1 ./...` + `docker-smoke` + `firestore-emulator-smoke`) en verde completo hasta `v1.0.39` (runs `45597881616`..`50023698791` y `50278642264` `2m14s` con los 3 jobs `PASS`). |
| Docs | `PROJECT_INDEX.md` consolidado. Contrato estático OpenAPI `3.0.3` en `docs/openapi.yaml`. Dossier integral en `docs/dossier-tecnico.md`. `odd/task/estado-actual-proyecto.md` vigente. |
| Seguimiento ODD | `odd/task/estado-actual-proyecto.md` vigente. `feature-c4-search.md` y `feature-b-paginacion-firestore.md` archivados en `odd/tasks/archive/`. |
| Ignorados | `*.exe`, `*.dll`, `.atl/` vía `.gitignore` (commit `3f78f12`). |

### 6.1 Features C.2 y C.3 (completadas)

**C.2 — Mock asigna ID autoincremental al crear**
- `MockPacienteRepository.Create` asigna `paciente-<n>` automáticamente cuando `p.ID` viene vacío, usando `atomic.AddInt64(&m.nextID, 1)`. Respeta el ID si ya viene seteado.
- Se agregaron `GetByID`, `Update` y `Delete` al mock, permitiendo que los handlers correspondientes funcionen con datos creados en memoria.
- Handler `GetPacienteByID` (GET `/pacientes/{id}`): devuelve 200 con el paciente o 404 si no existe.
- Handler `DeletePaciente` (DELETE `/pacientes/{id}`): devuelve 204 o 404 si no existe.
- Tests: `pkg/firestore/mock_test.go` (`TestMockCreateAsignaIDCuandoEstaVacio`, `TestMockCreateRespetaIDExistente`) y `handlers/paciente_test.go` (`TestGetPacienteByIDOK`, `TestGetPacienteByIDNoEncontrado`).
- Commit: `65b514d feat: tests de GetPacienteByID y mock asigna ID al crear`.

**C.3 — Endpoint `GET /pacientes?nombre=`**
- `GetPacientes` filtra por `c.QueryParam("nombre")` con coincidencia parcial y sin distinción de mayúsculas/minúsculas (`strings.Contains` + `strings.ToLower`).
- Test: `handlers/paciente_test.go` (`TestGetPacientesFiltrarPorNombre`).
- Commit: `9102ca9 feat: filtrar pacientes por nombre en GET /pacientes`.

### 6.2 Feature C.4: `GET /pacientes/search` (búsqueda con filtros y paginación)

- `SearchPacientes` filtra por `nombre` (parcial, case-insensitive), `edad_min`/`edad_max`, `peso_min`/`peso_max`, y pagina con `limit` (default 10) / `offset` (default 0).
- Ruta `GET /pacientes/search` registrada en `SetupRoutes`.
- Tests: `TestSearchPacientesSinFiltros`, `TestSearchPacientesFiltrarPorNombre`, `TestSearchPacientesFiltrarPorEdadMinMax`, `TestSearchPacientesFiltrarPorPesoMinMax`, `TestSearchPacientesPaginacionLimitOffset`, `TestSearchPacientesValoresPorDefectoLimitOffset`, `TestSearchPacientesResultadoVacio`, `TestSearchPacientesCombinadoFiltros` (8 tests).
- Commit: `a4675bb feat: endpoint GET /pacientes/search con filtros y paginación (C.4)`.

### 6.3 Feature C.5: `GET /pacientes/stats` (resumen de solo lectura)

- `StatsPacientes` devuelve `{total, edad_promedio, peso_promedio, porcentaje_grasa_promedio, edades[], pesos[]}` agregando en memoria sobre `repo.GetAll`. No modifica datos ni toca contratos existentes.
- Ruta `GET /pacientes/stats` registrada en `SetupRoutes`.
- Tests: `TestStatsPacientesOK` y `TestStatsPacientesListaVacia`.
- Commit: `f06b5aa feat: endpoint GET /pacientes/stats con resumen de solo lectura (C.5)`.

### 6.4 Feature C.6: `PUT /pacientes/{id}` (actualizar paciente con validación)

- Se agregaron `TestUpdatePacienteOK` (200 con datos actualizados) y `TestUpdatePacienteNoEncontrado` (404 ID inexistente), completando la cobertura junto con `TestUpdatePacienteEdadInvalida` y `TestUpdatePacientePesoInvalido` (400).
- Commit: `85ed67f feat: completar C.6 PUT /pacientes/{id} con tests de éxito y no encontrado`.

### 6.5 Feature PATCH parcial: `PATCH /pacientes/{id}` (actualización parcial)

- `PatchPaciente` en `handlers/paciente.go`: aplica solo los campos enviados en el body (`nombre`, `edad`, `peso`, `porcentaje_grasa`, `notas`). Los campos no enviados se conservan.
- Requiere que el paciente exista (`GetByID`), si no existe devuelve 404.
- Tests: `TestPatchPacienteOK`, `TestPatchPacienteSoloPeso`, `TestPatchPacienteNoEncontrado`, `TestPatchPacienteEdadInvalida`.
- Commit: `9c6f605 feat: agregar PATCH /pacientes/{id} actualización parcial y archivar tracking C.4`.

### 6.6 Feature B: Paginación nativa `GetAll` con `limit`/`offset` en Firestore y mock

- `PacienteRepository.GetAll(ctx, limit, offset)` aplica `.Limit(limit)` y `.Offset(offset)` en Firestore real y recorta en memoria en `MockPacienteRepository`.
- Los handlers `GetPacientes`, `SearchPacientes` y `StatsPacientes` leen `limit` (default 10) y `offset` (default 0) mediante `paginacionDesdeQuery`.
- Tests: `TestGetPacientesPaginacionLimitOffset`, `TestGetPacientesOffsetSuperaTotal` y tests en `pkg/firestore/mock_test.go`.
- Commit: `d4f5c15 feat: paginación nativa GetAll con limit/offset en Firestore y mock`.

### 6.7 Validaciones de negocio extra y normalización de nombres (v1.0.5)

- `validarPaciente`: `edad` entre 1 y 120; `peso` mayor que 0 y menor o igual a 500.
- `normalizarNombre`: recorta espacios (`strings.TrimSpace`) y capitaliza cada palabra (`"  juan perez  "` → `"Juan Perez"`).
- Tests: `TestCreatePacienteEdadFueraDeRango`, `TestCreatePacientePesoFueraDeRango`, `TestCreatePacienteNombreConEspaciosSeNormaliza`, `TestCreatePacienteNombreSoloEspacios`.
- Commit: `f21a6a8 feat: validaciones de negocio extra y normalizar nombres en pacientes`.

### 6.8 Endpoint `GET /pacientes/edad/{edad}` (filtro por edad exacta, v1.0.6)

- `GetPacientesPorEdad` filtra sobre `repo.GetAll(ctx, 0, 0)` y devuelve los pacientes con `Edad == edad` (`200 OK` con lista vacía si no hay coincidencias; `400 Bad Request` si `edad` no es un entero válido).
- Tests: `TestGetPacientesPorEdadOK`, `TestGetPacientesPorEdadVacio`, `TestGetPacientesPorEdadInvalida`.
- Commit: `ae00eea feat: endpoint GET /pacientes/edad/{edad} filtro por edad exacta`.

### 6.9 Validación de `porcentaje_grasa` (0–100), `nombre` en PATCH y tests de `Delete`/`Edad` (v1.0.7)

- `validarPaciente` y `PatchPaciente` validan `porcentaje_grasa` en el rango `[0, 100]` (`porcentajeGrasaMaximo = 100`).
- `PatchPaciente` verifica que `nombre`, cuando se envía, no quede vacío tras `normalizarNombre` (rechaza `"   "` con `400 Bad Request`).
- Cobertura completada con `TestCreatePacientePorcentajeGrasaFueraDeRango`, `TestUpdatePacientePorcentajeGrasaFueraDeRango`, `TestPatchPacienteValidacionesExtra`, `TestDeletePacienteOK`, `TestDeletePacienteNoEncontrado` y `TestGetPacientesPorEdadInvalida`.
- Commits: `a0ad130` (saneamiento de `PROJECT_INDEX.md` y archivo de Feature B) y `0fd27a6` (validaciones y tests v1.0.7).

### 6.10 Endpoints `GET /health`, `GET /pacientes/count` y filtros `porcentaje_grasa_min`/`max` en `search` (v1.0.8)

- `HealthCheck` (`GET /health`): devuelve `200 OK` con `{"status": "ok", "storage": "mock"|"firestore"}` inspeccionando el tipo concreto de `PacienteRepository`.
- `CountPacientes` (`GET /pacientes/count`): devuelve `200 OK` con `{"total": <n>}` sobre `repo.GetAll(ctx, 0, 0)`.
- `SearchPacientes` (`GET /pacientes/search`): incorpora los filtros opcionales `porcentaje_grasa_min` y `porcentaje_grasa_max` (rango inclusivo en `float64`).
- En `SetupRoutes` se reordenaron todas las rutas estáticas (`/pacientes/search`, `/pacientes/stats`, `/pacientes/count`, `/pacientes/edad/{edad}`) antes de `/pacientes/{id}`.
- Tests: `TestHealthCheckOK`, `TestCountPacientesOK`, `TestCountPacientesVacio` y `TestSearchPacientesFiltrarPorPorcentajeGrasaMinMax`.
- Commit: `8d32dd6 feat: agregar GET /health, GET /pacientes/count y filtro porcentaje_grasa en search`.

### 6.11 Ordenamiento dinámico y exportación CSV (v1.0.9)

- `ordenarPacientes` en `handlers/paciente.go`: soporte de ordenamiento en memoria por `nombre`, `edad`, `peso` y `porcentaje_grasa` en sentidos `asc` y `desc`. Aplicado en `GetPacientes` (`GET /pacientes?sort=...&order=...`) y en `SearchPacientes` (`GET /pacientes/search?sort=...&order=...`).
- `ExportPacientesCSV` (`GET /pacientes/export`): exporta el padrón completo a CSV compatible con RFC 4180 (`id,nombre,edad,peso,porcentaje_grasa,notas`) forzando descarga con `Content-Disposition: attachment; filename="pacientes.csv"`. Registrado en `SetupRoutes` antes de `/pacientes/{id}`.
- Tests: `TestGetPacientesOrdenamiento`, `TestSearchPacientesOrdenamiento`, `TestExportPacientesCSVOK`, `TestExportPacientesCSVVacio` y `TestExportPacientesCSVRutaRegistrada`.

### 6.12 Feature: Alta masiva de pacientes `POST /pacientes/batch` (v1.0.10)

- Handler `CreatePacientesBatch` (`POST /pacientes/batch`): permite registrar un lote de pacientes en una única petición HTTP.
- **Validación atómica en dos fases**:
  1. Fase 1 (Validación y normalización): Si el lote está vacío (`[]`), se rechaza con `400 Bad Request` (`"El lote de pacientes no puede estar vacío"`). Cada paciente es normalizado (`normalizarNombre`) y validado con `validarPaciente`. Si alguno falla, la petición completa se rechaza con `400 Bad Request` indicando la posición del fallo (`"Paciente en posición N inválido: ..."`) sin guardar nada en base de datos.
  2. Fase 2 (Persistencia): Una vez asegurada la validez del 100% del lote, se itera sobre los registros invocando `repo.Create(ctx, p)` y se responde con `201 Created` conteniendo el slice de pacientes con sus IDs asignados automáticamente.
- Tests: `TestCreatePacientesBatchOK`, `TestCreatePacientesBatchVacio`, `TestCreatePacientesBatchAtomicidadInvalido`, `TestCreatePacientesBatchJSONInvalido` y `TestCreatePacientesBatchRutaRegistrada`.

### 6.13 Feature: Extensión de Dominio con Altura y cálculo de IMC (v1.0.11)

- Se incorporó el campo `Altura float64` (`json:"altura,omitempty"`) al modelo de dominio `models.Paciente`.
- Se implementaron validaciones de rango clínico `alturaMinima = 0.30` y `alturaMaxima = 2.50` metros en `validarPaciente` y `PatchPaciente`. Si `Altura != 0`, se exige que cumpla dicho rango, rechazando con 400 Bad Request si está fuera.
- Se amplió `ordenarPacientes` para permitir `sort=altura` ascendente y descendente.
- Handler `GetPacienteIMC`: calcula el IMC ($peso / altura^2$) redondeado a 2 decimales y devuelve la clasificación OMS (`Bajo peso`, `Normal`, `Sobrepeso`, `Obesidad`). Falla con 404 si el ID no existe o 400 si el paciente no tiene altura registrada (`<= 0`) o peso válido (`<= 0`).
- Registro dual en `SetupRoutes`: accesible vía `/pacientes/imc/{id}` y `/pacientes/{id}/imc`. Se corrigió además la sintaxis en el router registrando con `:id` y `:edad` para garantizar la resolución en llamadas HTTP reales.
- Tests agregados: `TestPacienteJSONSerializacionConAltura`, `TestGetPacienteIMCOK`, `TestGetPacienteIMCRutasRegistradas`, `TestGetPacienteIMCNoEncontrado`, `TestGetPacienteIMCSinAltura`, `TestGetPacienteIMCClasificaciones`, `TestCreatePacienteAlturaValida`, `TestCreatePacienteAlturaFueraDeRango`, `TestPatchPacienteAltura`, `TestPatchPacienteAlturaInvalida`.

### 6.14 Feature: Endpoint analítico `GET /pacientes/reporte` (v1.0.12)

- Handler `ReportePacientes` (`GET /pacientes/reporte`): consulta el padrón completo mediante `repo.GetAll(ctx, 0, 0)` y devuelve `RespuestaReporte` con:
  - `total`: cantidad total de pacientes registrados.
  - `grupos_etarios` (`GruposEtarios`): distribución demográfica en `menores` (`< 18`), `adultos` (`18–65`) y `mayores` (`> 65`).
  - `clasificacion_imc` (`ClasificacionIMCPoblacion`): distribución nutricional según la OMS reutilizando `clasificarIMC` (`bajo_peso`, `normal`, `sobrepeso`, `obesidad`) y `sin_datos` para pacientes sin altura o peso válido.
  - `promedios` (`PromediosReporte`): promedios redondeados a 2 decimales de `edad`, `peso`, `porcentaje_grasa` e `imc` (este último calculado solo sobre los pacientes con `Altura > 0` y `Peso > 0`).
- Ruta `GET /pacientes/reporte` registrada en `SetupRoutes` antes de `/pacientes/:id` y `/pacientes/{id}`.
- Tests: `TestReportePacientesOK`, `TestReportePacientesVacio` y `TestReportePacientesRutaRegistrada`.
- Commit: `79d9c53 feat: endpoint GET /pacientes/reporte para analítica poblacional`.

### 6.15 Feature: Soft delete en pacientes e historial de controles clínicos (v1.0.13)

- **Soft delete y restauración**:
  - `models.Paciente` suma `DeletedAt *time.Time` (`json:"deleted_at,omitempty"`).
  - `Delete` marca `DeletedAt` con `time.Now().UTC()`; `GetAll`, `GetByID` y `Update` excluyen automáticamente registros con `DeletedAt != nil`.
  - Nuevos métodos en `PacienteRepository` y rutas HTTP: `GET /pacientes/inactivos` (`GetPacientesInactivos`) y `POST /pacientes/:id/restore` (`RestorePaciente`).
- **Historial de controles clínicos**:
  - Nuevo modelo `models.ControlClinico` (`id`, `paciente_id`, `fecha`, `peso`, `porcentaje_grasa`, `imc`, `notas`).
  - Nuevos métodos `AddControl` y `GetControles` (subcolección `pacientes/{id}/controles` en Firestore, mapa `nil`-safe en mock), restringidos a pacientes activos y ordenados por `Fecha` ascendente.
  - Endpoints `POST /pacientes/:id/controles` (valida peso/grasa, asigna fecha UTC por defecto y calcula IMC automático si `Altura > 0`) y `GET /pacientes/:id/controles`.
- Tests en `models/paciente_test.go`, `pkg/firestore/mock_test.go` y `handlers/paciente_test.go` (85 ejecuciones `--- PASS:` incluyendo subtests).
- Commit: `be4cc9a feat: soft delete en pacientes e historial de controles clínicos`.

### 6.16 Feature: Cobertura gRPC de `PacienteFirestoreRepo` y resumen evolutivo clínico `GET /pacientes/:id/controles/resumen` (v1.0.14)

- **Cierre de cobertura en `pkg/firestore/` (`repo_test.go`, `repo.go`)**:
  - `NewPacienteFirestoreRepoWithClient` y detección de `FIRESTORE_EMULATOR_HOST` en `NewPacienteFirestoreRepo`.
  - `fakeFirestoreServer` in-process sobre `firestorepb` (`Commit`, `BatchGetDocuments`, `RunQuery`) para ejercitar `Create`, `GetAll`, `GetByID`, `Update`, `Delete`, `Restore`, `GetInactivos`, `AddControl` y `GetControles` a través del `*firestore.Client` real (81.9% de cobertura en `pkg/firestore`).
  - Commit: `0660bf5 test: cubrir PacienteFirestoreRepo sobre gRPC in-process y Emulator`.
- **Resumen evolutivo clínico (`GET /pacientes/:id/controles/resumen`)**:
  - Struct `ResumenControles`, helper `redondear2` y handler `GetResumenControlesPaciente` en `handlers/paciente.go`: devuelve `total_controles`, `fecha_inicio`/`fecha_fin`, valores iniciales y actuales más `delta_peso`, `delta_porcentaje_grasa` y `delta_imc` (calculado solo cuando primer y último control tienen `IMC > 0`).
  - Tests: `TestGetResumenControlesPacienteOK`, `TestGetResumenControlesPacienteSinControlesYUnControl` y `TestGetResumenControlesPacienteNoEncontradoYSoftDeleted` (91 ejecuciones `--- PASS:` totales).
  - Commit: `e220d1c feat: endpoint GET /pacientes/:id/controles/resumen evolutivo`.

### 6.17 Feature: Filtrado por rango de fechas y paginación en `GET /pacientes/:id/controles` (v1.0.15)

- Helper `parseFechaQuery(valor string, finDeDia bool)` en `handlers/paciente.go` con soporte dual `RFC3339` y `YYYY-MM-DD` (ajustando `hasta` al cierre del día UTC `23:59:59.999999999`).
- `GetControlesPaciente` valida `desde <= hasta` (`400 Bad Request` si falla formato o rango invertido), filtra cronológicamente de forma inclusiva y aplica `paginacionDesdeQuery` (`limit=10`, `offset=0` por defecto).
- Tests: `TestGetControlesPacienteFiltroFechas`, `TestGetControlesPacienteFiltroFechasInvalidas` y `TestGetControlesPacientePaginacion` (94 tests top-level en verde).
- Commit: `8f4cad4 feat: filtrado por fechas y paginación en GET /pacientes/:id/controles`.

### 6.18 Feature: Exportación CSV de controles clínicos y columna `altura` en `ExportPacientesCSV` (v1.0.16)

- Refactorización con helpers compartidos `obtenerControlesFiltrados` (compartido por `GetControlesPaciente` y `ExportControlesPacienteCSV`) y `escribirCSV` (escritura RFC 4180 compartida entre exportadores).
- `ExportPacientesCSV` (`GET /pacientes/export`): incorpora `altura` como 7.ª columna (`""` si no está registrada).
- `ExportControlesPacienteCSV` (`GET /pacientes/:id/controles/export`): exporta controles cronológicos (`id,paciente_id,fecha,peso,porcentaje_grasa,imc,notas`) con soporte de filtro `?desde=&hasta=` y cabecera `attachment; filename="controles.csv"`.
- Tests: actualizados `TestExportPacientesCSVOK` y `TestExportPacientesCSVVacio`; agregados `TestExportControlesPacienteCSVOK`, `TestExportControlesPacienteCSVFiltroFechasYVacios` y `TestExportControlesPacienteCSVNoEncontradoYSoftDeleted` (97 tests top-level en verde).
- Commit: `986116a feat: exportación CSV de controles clínicos y altura en ExportPacientesCSV`.

### 6.19 Feature: Edición/eliminación puntual de controles clínicos y pipeline CI (v1.0.17)

- **Edición y eliminación puntual de controles (`PUT/DELETE /pacientes/:id/controles/:controlId`)**:
  - `pkg/firestore/paciente_repo.go`: nuevo error centinela `ErrControlNoEncontrado` y métodos `UpdateControl` y `DeleteControl` en `PacienteRepository`.
  - `pkg/firestore/mock.go` y `pkg/firestore/repo.go`: paridad completa verificando paciente activo (`DeletedAt == nil`), preservando `Fecha` original si llega en cero en `PUT`, aislando controles por paciente y traduciendo `codes.NotFound`/`!doc.Exists()` a `ErrControlNoEncontrado` mediante `obtenerControlExistente`.
  - `handlers/paciente.go`: helpers compartidos `validarControlClinico` y `calcularIMCControl` (reutilizados entre `POST` y `PUT`), handlers `UpdateControlPaciente` (`200 OK` con recálculo de IMC) y `DeleteControlPaciente` (`204 No Content`), y registro en `SetupRoutes`.
  - Tests: `TestUpdateControlPacienteOK`, `TestUpdateControlPacienteErrores`, `TestDeleteControlPacienteOK`, `TestDeleteControlPacienteErrores` (`handlers/paciente_test.go`), `TestMockUpdateYDeleteControl` (`pkg/firestore/mock_test.go`) y `TestFirestoreRepoUpdateYDeleteControl` (`pkg/firestore/repo_test.go`) — 103 tests top-level en verde.
  - Commit: `027f1af feat: edición y eliminación de controles clínicos puntuales`.
- **Pipeline CI en GitHub Actions (`.github/workflows/ci.yml`)**:
  - Ejecuta `go vet ./...`, `go test -race -count=1 ./...` y `go build ./...` en `ubuntu-latest` ante `push`/`pull_request` sobre `main` con permisos `contents: read`.
  - Commit: `b3df81f ci: agregar workflow de GitHub Actions con vet, test -race y build`.

### 6.20 Feature: Hardening HTTP en `main.go` y consulta/edición parcial de controles `GET/PATCH` (v1.0.18)

- **Hardening HTTP y ciclo de vida (`main.go`, `main_test.go`)**:
  - `resolveAddr` lee `PORT` (default `:8080`), `newEcho` registra `RequestID` → `Logger` → `Recover` (`HideBanner = true`), `newServer` configura timeouts explícitos (`5s`/`15s`/`15s`/`60s`) y `serve`/`runServer` gestionan apagado ordenado ante `SIGINT`/`SIGTERM` con timeout de `10s`.
  - Tests: `TestResolveAddr`, `TestNewEchoMiddlewaresYRoutes`, `TestNewServerTimeouts` y `TestServeGracefulShutdown`.
  - Commit: `161afbf feat: hardening HTTP, PORT por env var, middlewares y graceful shutdown en main.go`.
- **Consulta puntual y actualización parcial de controles (`GET/PATCH /pacientes/:id/controles/:controlId`)**:
  - `GetControlByID` en `PacienteRepository`, `MockPacienteRepository` (`nil`-safe, copia defensiva) y `PacienteFirestoreRepo` (reutilizando `obtenerControlExistente`).
  - `GetControlPacienteByID` (`200 OK` / `404`) y `PatchControlPaciente` (actualiza solo campos presentes: `fecha`, `peso`, `porcentaje_grasa`, `notas`, con validación estricta de tipos JSON y recálculo de `IMC`), registrados en `SetupRoutes` después de `/resumen` y `/export`.
  - Tests: `TestGetControlPacienteByIDOK`, `TestGetControlPacienteByIDErrores`, `TestPatchControlPacienteOK`, `TestPatchControlPacienteErrores`, `TestMockGetControlByID` y `TestFirestoreRepoGetControlByID` (113 tests top-level en verde).
  - Commit: `db52369 feat: consulta puntual y actualización parcial de controles clínicos (GET/PATCH)`.
- **Verificación de CI en GitHub Actions**: corrida `44898033376` sobre `main` (`46e9d59`) completada en verde (`1m26s`, incluyendo `-race`), con advertencia de deprecación de Node.js 20 en `actions/checkout@v4` y `actions/setup-go@v5`.

### 6.21 Feature: CI v7 con Node.js 24 + cobertura y endpoint `GET /pacientes/:id/controles/ultimo` (v1.0.19)

- **Actualización de CI (`.github/workflows/ci.yml`)**:
  - Migrado de `actions/checkout@v4` y `actions/setup-go@v5` a `actions/checkout@v7` (`v7.0.1`) y `actions/setup-go@v7` (`v7.1.0`, runtime `node24` verificado vía `gh api`), e incorporado `-cover` en `go test -race -cover -count=1 ./...`.
  - Commit: `894c816 ci: actualizar checkout y setup-go a v7 (Node 24) y sumar cobertura`.
- **Consulta rápida del último control (`GET /pacientes/:id/controles/ultimo`)**:
  - Handler `GetUltimoControlPaciente` en `handlers/paciente.go`: valida `id` (`400`), paciente activo (`404`), obtiene historial cronológico (`repo.GetControles`), responde `404` si aún no existen controles y `200 OK` con `controles[len(controles)-1]`. Registrado en `SetupRoutes` antes de `:controlId`.
  - Tests: `TestGetUltimoControlPacienteOK` y `TestGetUltimoControlPacienteErrores` (`115` tests top-level en verde).
  - Commit: `c89e0f5 feat: endpoint GET /pacientes/:id/controles/ultimo`.

### 6.22 Feature: Hardening HTTP (`BodyLimit`, `CORS`), `strictJSONSerializer` y tipos estrictos en `PatchPaciente` (v1.0.20)

- **Hardening de entrada HTTP (`main.go`, `main_test.go`, `go.mod`)**:
  - Configurables vía env vars (`BODY_LIMIT` default `"1M"` validado con `gommon/bytes.Parse`, `CORS_ALLOWED_ORIGINS` separado por coma y desactivado por defecto con `AllowCredentials: false`).
  - Orden en `newEchoWithConfig`: `RequestID` → `Logger` → `Recover` → `CORSWithConfig` (opcional) → `BodyLimit`, con `strictJSONSerializer` (`io.ReadAll` + `json.Unmarshal`).
  - Tests: `TestResolveBodyLimit`, `TestParseCORSOrigins`, `TestLoadServerConfig`, `TestNewEchoBodyLimit` (streaming `ContentLength = -1` en los 7 endpoints de escritura), `TestNewEchoCORS` y `TestStrictJSONSerializerDeserializePropaga413`.
- **Endurecimiento de `PatchPaciente` y lectura JSON (`handlers/paciente.go`, `handlers/paciente_test.go`)**:
  - Helpers compartidos `manejarBindError`, `bindJSONStrict`, `leerBodyPatchJSON`, `extraerStringJSON` y `extraerFloatJSON`.
  - `PatchPaciente` rechaza `null`, decimales en `edad`, `NaN`/`Inf` y cualquier tipo erróneo en `nombre`, `edad`, `peso`, `porcentaje_grasa`, `altura` y `notas` (`400`, sin panic en `notas`).
  - Test: `TestPatchPacienteTiposInvalidos` (`122` tests top-level en verde; cobertura `59.1%` / `88.1%` / `85.0%`).
  - Commits: `32e92d3 fix: endurecer tipos JSON en PatchPaciente y lectura estricta bindJSONStrict` y `86e94d9 feat: agregar BodyLimit, CORS configurable y strictJSONSerializer en main.go`.

### 6.23 Feature: Filtro temporal en resumen de controles, verificación CI v7 y `Dockerfile` multi-stage (v1.0.21)

- **Filtrado `?desde=&hasta=` en `GET /pacientes/:id/controles/resumen` (`handlers/paciente.go`, `handlers/paciente_test.go`)**:
  - `GetResumenControlesPaciente` reutiliza `obtenerControlesFiltrados(c, repo)` para filtrar por fecha (`YYYY-MM-DD` inclusivo hasta fin de día UTC o `RFC3339`) manteniendo compatibilidad sin parámetros y devolviendo `200 OK` con `total_controles: 0` cuando el rango no tiene coincidencias, `400` ante formato inválido/rango invertido y `404` si el paciente no existe o fue eliminado.
  - Tests: `TestGetResumenControlesPacienteFiltroFechas` (5 subcasos) y `TestGetResumenControlesPacienteFiltroFechasInvalidas` (3 subcasos).
  - Commit: `92f26e3 feat: soportar filtro temporal desde/hasta en resumen de controles`.
- **Verificación CI v7 y contenerización (`Dockerfile`, `.dockerignore`)**:
  - Confirmada vía `gh run view 45597881616` la corrida en verde de `.github/workflows/ci.yml` (`bd622f1`, `1m24s` en Go `1.26.1` con `actions/checkout@v7`, `actions/setup-go@v7`, `-race`, `-cover` y cero avisos Node.js 20).
  - Agregados `Dockerfile` multi-stage (`golang:1.26-alpine`, `CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w"` → `gcr.io/distroless/static-debian12:nonroot`, `USER nonroot:nonroot`, `PORT=8080`, `ENTRYPOINT ["/nutricontrol"]`) y `.dockerignore`.
  - Validados suite Go (`124` tests top-level: `nutricontrol` `59.1%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`), build/smoke test Docker real (`22.049.372 bytes`, `/health`, `/`, `POST /pacientes` y cierre por `SIGTERM`) y auditoría independiente read-only `PASS`.
  - Commit: `714f97a build: agregar Dockerfile multi-stage y .dockerignore`.

### 6.24 Feature: Rate limiting opcional por IP en `main.go` y `plan.md` (v1.0.22)

- **Rate limiting opcional por IP (`main.go`, `main_test.go`, `go.mod`)**:
  - `resolveRateLimit` valida `RATE_LIMIT_RPS` y `RATE_LIMIT_BURST` sin `panic` (desactivado por defecto si falta, es `<= 0`, texto inválido o `NaN`/`Inf`).
  - `newEchoWithConfig` registra `middleware.RateLimiterWithConfig` + `middleware.NewRateLimiterMemoryStoreWithConfig` (`defaultRateLimitTTL = 3m`, `golang.org/x/time/rate`) entre `CORSWithConfig` y `BodyLimit`, eximiendo `OPTIONS` y `GET /health` (`c.Path() == "/health"`) y devolviendo `429 Too Many Requests` JSON (`{"error": ...}`) mediante `echo.NewHTTPError`.
  - `go.mod`: `golang.org/x/time v0.16.0` promovido a `require` directo vía `go mod tidy`.
  - Tests: `TestLoadServerConfig`, `TestResolveRateLimit` (12 subcasos) y `TestNewEchoRateLimit` (`126` tests top-level en verde: `nutricontrol` `67.3%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`; auditoría read-only `PASS`; CI `v1.0.21` run `45799288074` PASS en `39s`).
  - Commit: `76fdb3b feat: agregar rate limiting opcional por IP en main.go`.
- **Hoja de ruta operativa (`plan.md`)**: creada en raíz con el plan técnico para autenticación HTTP (`API_KEY` vs `JWT`), paginación con cursores `StartAfter` en Firestore (`GetPage` + `fakeFirestoreServer.RunQuery`) y checklist ODD.

### 6.25 Feature: Autenticación HTTP opcional por `API_KEY` (`KeyAuthWithConfig`) y verificación CI `v1.0.22` (v1.0.23)

- **Autenticación opcional por `API_KEY` (`main.go`, `main_test.go`)**:
  - `resolveAPIKey` normaliza `API_KEY` con `strings.TrimSpace` (si falta o solo contiene espacios desactiva auth sin `panic`, registrando únicamente `auth_enabled=%t` al iniciar).
  - `newEchoWithConfig`: inserta `middleware.KeyAuthWithConfig` entre `RateLimiterWithConfig` y `BodyLimit`, amplía `CORSConfig.AllowHeaders` con `"X-API-Key"`, acepta `Authorization: Bearer <key>` y `X-API-Key: <key>` validados con `crypto/subtle.ConstantTimeCompare`, exime solo `OPTIONS`, `GET /health` y `GET /` (protegiendo lectura y escritura clínica `/pacientes*`) y responde `401` JSON uniforme (`{"error": "No autorizado"}`) vía `echo.NewHTTPError`.
  - Tests: `TestLoadServerConfig`, `TestResolveAPIKey` y `TestNewEchoAPIKeyAuth` (`128` tests top-level en verde: `nutricontrol` `70.2%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`; auditoría read-only `PASS`; CI `v1.0.22` run `45982386942` PASS en `1m17s`).
  - Commit: `de5c6e5 feat: agregar autenticación opcional por API key en main.go`.

### 6.26 Feature: Paginación nativa con cursores `StartAfter` (`GetPage` y `GET /pacientes/page`) y verificación CI `v1.0.23` (v1.0.24)

- **Puerto y adaptadores (`pkg/firestore/paciente_repo.go`, `repo.go`, `mock.go`)**:
  - Agregado `GetPage(ctx, limit, cursor) ([]models.Paciente, string, error)` y `defaultPageLimit = 10` en `PacienteRepository` sin modificar `GetAll`.
  - `PacienteFirestoreRepo.GetPage`: consulta lotes acotados de `limit+1` sobre `OrderBy(firestore.DocumentID, firestore.Asc)` + `StartAfter(scanCursor)`, filtrando `DeletedAt != nil` en Go y avanzando `scanCursor` por cada documento leído hasta reunir `limit+1` activos (evitando índices compuestos y falsos cursores en colas eliminadas).
  - `MockPacienteRepository`: seed actualizado con `ID: "paciente-001"` y `"paciente-002"` (`nextID: 100`); `GetPage` ordena activos por `ID` ascendente, aplica `p.ID > cursor` y retorna copia defensiva (`[]` no `nil`).
- **Endpoint HTTP (`handlers/paciente.go`)**:
  - `GetPacientesPage` (`GET /pacientes/page?cursor=&limit=`, registrado antes de `/pacientes/:id` y cubierto por `API_KEY`) devuelve `RespuestaPaginadaPacientes` (`{"items": [...], "next_cursor": "..."}`), rechaza `/` en `cursor` (`400 Bad Request`), aplica default `10` y tope `maxPageLimit = 100`.
- **Tests y verificación CI (`pkg/firestore/mock_test.go`, `repo_test.go`, `handlers/paciente_test.go`)**:
  - `fakeFirestoreServer.RunQuery` ampliado con `OrderBy(__name__)`, `StartAt` (`ReferenceValue`, `Before: false`) y `Limit`.
  - Nuevos tests: `TestMockGetPage`, `TestFirestoreRepoGetPage`, `TestGetPacientesPageOK` y `TestGetPacientesPageLimitesYCursorInvalido` (`132` tests top-level en verde: `nutricontrol` `70.2%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `86.5%`; auditoría read-only `PASS`; CI `v1.0.23` run `46133299193` PASS en `25s`).
  - Commit: `07956a7 feat: agregar paginación con cursores StartAfter (GetPage y GET /pacientes/page)`.

### 6.27 Feature: Concurrencia segura en `MockPacienteRepository` (`sync.RWMutex`) y verificación CI `v1.0.24` (v1.0.25)

- **Adaptador mock thread-safe (`pkg/firestore/mock.go`)**:
  - Agregado `mu sync.RWMutex` protegiendo los 13 métodos de `PacienteRepository` (`RLock`/`RUnlock` en las 6 lecturas y `Lock`/`Unlock` en las 7 escrituras), conservando compatibilidad zero-value con `&MockPacienteRepository{}`.
  - Extraído `getByIDLocked` para los 5 métodos de controles clínicos (eliminando el riesgo de deadlock por re-entrada no permitida de `sync.RWMutex`), unificados `nextID`/`nextControlID` bajo `m.mu.Lock()`, agregado `clonarPaciente` para aislar `DeletedAt *time.Time` en `Create`/`GetInactivos` y limpiado el slot final en `DeleteControl`.
- **Tests y verificación CI (`pkg/firestore/mock_test.go`)**:
  - Agregado `TestMockConcurrencia` (`creacion_y_lectura_concurrente_sin_perdidas`, `controles_y_ciclo_vida_concurrentes_zero_value`, `aislamiento_copia_defensiva_deleted_at`), validado en `20/20` corridas (`0.265s`), `133` tests top-level en verde (`pkg/firestore` `90.4%`), auditoría independiente read-only `PASS` y CI `v1.0.24` run `46442775688` PASS en `28s`.
  - Commit: `b5b6d02 feat: proteger concurrencia en MockPacienteRepository con sync.RWMutex`.

### 6.28 Feature: Hardening HTTP (`TRUST_PROXY` / `IPExtractor`, tope `rate limit` y digest `SHA-256`) y verificación CI `v1.0.25` (v1.0.26)

- **Hardening en `main.go` (cero dependencias nuevas):**
  - `TRUST_PROXY` (`resolveTrustProxy`, default `false`): selecciona `echo.ExtractIPDirect()` cuando es `false` (previene spoofing de `X-Forwarded-For`/`X-Real-IP`) y `echo.ExtractIPFromXFFHeader(TrustLoopback, TrustLinkLocal, TrustPrivateNet)` cuando es `true` (detrás de Cloud Run/proxy privado).
  - Tope entero seguro `maxRateLimitRPS = 100000` / `maxRateLimitBurst = 100000` mediante el helper compartido `clampRateLimit`, aplicado tanto en `resolveRateLimit` (incluyendo `strconv.ErrRange` positivo) como en `newEchoWithConfig` contra valores como `1e308`.
  - Comparación `SHA-256` (`crypto/sha256`) de 32 bytes fijos previa a `subtle.ConstantTimeCompare` en el validador de `API_KEY`.
- **Tests y verificación CI (`main_test.go`):**
  - Agregados `TestResolveTrustProxy`, `TestNewEchoIPExtractor` y ampliación de `TestLoadServerConfig`, `TestResolveRateLimit`, `TestNewEchoRateLimit` (`HEAD 429` + `serverConfig` directo `1e308`/burst excedido) y `TestNewEchoAPIKeyAuth` (claves vacías, cortas, prefijo y extendidas).
  - Suite verde (`135` tests top-level: `nutricontrol` `76.6%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `90.4%`), auditoría independiente read-only `PASS` y CI `v1.0.25` run `46647487239` PASS en `32s` con `-race`.
  - Commit: `71ad56f fix: endurecer IPExtractor, tope de rate limit y comparación SHA-256 en API_KEY`.

### 6.29 Feature: Cobertura `500` en `GetPacientesPage`, cabecera `Retry-After` en `429` y logging estructurado (`log/slog`) + verificación CI `v1.0.26` (v1.0.27)

- **Cobertura de error de almacenamiento en paginación (`handlers/paciente_test.go`):**
  - Agregado `repoErrorGetPage` y `TestGetPacientesPageErrorRepositorio` ejercitando el `500` JSON controlado de `GetPacientesPage` ante errores de `repo.GetPage`.
- **Observabilidad `log/slog` y `Retry-After` en `main.go` (cero dependencias nuevas):**
  - Reemplazado `log` estándar y `middleware.Logger()` por `log/slog` JSON (`newStructuredLogger`, `slog.SetDefault` al arranque y `Logger *slog.Logger` en `serverConfig`), `newRequestLoggerMiddleware` (`LogURIPath`, `LogRoutePath`, sin query string ni headers auth) y `RecoverWithConfig` (`panic_recovered`).
  - `calcRetryAfterSeconds` (entero RFC 9110 `>= 1`, tope `maxRetryAfterSeconds = 86400`) emitido en cabecera `Retry-After` tanto en `GET 429` como `HEAD 429`, junto a eventos `rate_limit_exceeded` y `auth_unauthorized`.
- **Tests y verificación CI (`main_test.go`):**
  - Agregados `TestCalcRetryAfterSeconds` y `TestNewEchoStructuredLogging` y ampliado `TestNewEchoRateLimit` (`138` tests top-level en verde: `nutricontrol` `77.9%`, `handlers` `88.5%`, `models` `[no statements]`, `pkg/firestore` `90.4%`; auditoría independiente read-only `PASS`; CI `v1.0.26` run `46864086014` PASS en `26s` con `-race`).
  - Commits: `2918228` (`test: cubrir respuesta 500 de repositorio en GetPacientesPage`) y `da488dc` (`feat: agregar Retry-After en 429 y logging estructurado slog en main.go`).

### 6.30 Feature: Endpoint `GET /ready` (`ReadinessChecker`), exenciones HTTP y verificación CI `v1.0.27` (v1.0.28)

- **Puerto y adaptadores (`pkg/firestore/paciente_repo.go`, `repo.go`, `mock.go`):**
  - Interfaz aditiva `ReadinessChecker` (`Ping(ctx context.Context) error`) sin alterar `PacienteRepository`.
  - `PacienteFirestoreRepo.Ping` (`Select(firestore.DocumentID).Limit(1)` + `defer iter.Stop()`, `iterator.Done` -> `nil`) y `MockPacienteRepository.Ping` (`RLock`/`RUnlock` + `ctx.Err()`).
- **Endpoint HTTP y exenciones (`handlers/paciente.go`, `main.go`):**
  - `storageMode` compartido por `HealthCheck` y `ReadyCheck`; `GET /ready` aplica `readyCheckTimeout = 2 * time.Second`, usa `ReadinessChecker.Ping` o fallback `repo.GetPage(probeCtx, 1, "")`, respondiendo `200` `{"status":"ready","storage":...}` o `503` genérico sin filtrar detalles GCP.
  - `RateLimiterWithConfig.Skipper` y `KeyAuthWithConfig.Skipper` eximen únicamente `OPTIONS` y `GET` sobre `/health` y `/ready` (`/` en `KeyAuth`), manteniendo `POST /ready` bloqueado (`429`/`401`).
- **Tests y verificación CI (`mock_test.go`, `repo_test.go`, `handlers/paciente_test.go`, `main_test.go`):**
  - Agregados `TestMockPing`, `TestFirestoreRepoPing`, `TestReadyCheckOKYErrores` y `TestNewEchoReadyCheck503YLogging` (`142` tests top-level en verde: `nutricontrol` `77.6%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`; auditoría independiente read-only `PASS`; CI `v1.0.27` run `47103824268` PASS en `49s` con `-race`).
  - Commit: `2908c31 feat: agregar endpoint GET /ready y sonda ReadinessChecker`.

### 6.31 Feature: Contrato estático OpenAPI 3.0.3 (`docs/openapi.yaml`) y verificación CI `v1.0.28` (v1.0.29)

- **Contrato externo sin dependencias nuevas (`docs/openapi.yaml`, `1530` líneas)**:
  - Documentadas las **30 operaciones HTTP** sobre **22 paths únicos** registrados en `main.go` (`GET /`) y `handlers.SetupRoutes`, agrupadas en `Sistema`, `Pacientes`, `Analítica` y `Controles Clínicos`.
  - Modelados `BearerAuth` / `ApiKeyHeader` (`API_KEY` opt-in), exenciones `security: []` (`GET /`, `/health`, `/ready`), `Retry-After` en `429` (incluido `GET /`), `413` (`EchoMessageError`), `ErrorResponse`, parámetros reutilizables (`sort` con `altura`, `desde`/`hasta`, `cursor`, `limit`/`offset`) y todos los esquemas de respuesta/entrada (`Paciente`, `PacienteInput`, `PacientePatchInput`, `ControlClinico`, `ControlClinicoInput`, `ControlClinicoPatchInput`, `ResumenControles`, `RespuestaIMC`, `RespuestaReporte`, `RespuestaPaginadaPacientes`, `StatsResponse`, `CountResponse`, `HealthResponse`, `ReadyResponse`, `NotReadyResponse`).
- **Validación y CI (`validate_openapi`, `go test`, GitHub Actions)**:
  - Validado sintaxis YAML y estructura/paridad en scratch con `go.yaml.in/yaml/v3`: `paths=22`, `operations=30`, `code_routes=30`, `unique_operationIds=30`, `unresolved_refs=0`.
  - Suite completa sin cambios en código Go (`go test -cover -count=1 ./...` verde con `142` tests top-level: `77.6%` / `88.7%` / `[no statements]` / `90.7%`; `go vet ./...` y `go build ./...` OK; CI `v1.0.28` run `47329739598` PASS en `1m1s` con `-race`).
  - Commit: `1d26bf6 docs: agregar contrato estático OpenAPI 3.0.3 en docs/openapi.yaml`.

### 6.32 Feature: Test automatizado de paridad `docs/openapi.yaml` ↔ router Echo (`openapi_test.go`) y verificación CI `v1.0.29` (v1.0.30)

- **Validación contractual continua en `package main` (`openapi_test.go`, `go.mod`)**:
  - `TestOpenAPIContratoParidadRouter`: evalúa `docs/openapi.yaml` contra `newEchoWithConfig` con `APIKey` activa (`Logger: newStructuredLogger(io.Discard)`), verifica conservación del formato `:param` de Echo (`extraerRutasRouter`), deduce en vivo las rutas exentas de `401` (`detectarRutasPublicasAuth`: `GET /`, `GET /health`, `GET /ready`) y confirma `22` paths, `30` operaciones y `30` `operationId` únicos sin `$ref` rotos.
  - `TestValidarContratoOpenAPIErrores`: `1` caso mínimo válido + `14` casos negativos table-driven cubriendo YAML malformado/duplicado, claves no-string (`map[any]any`), versión distinta de `3.0.3`, rutas faltantes/sobrantes, `$ref` rotos, `operationId` duplicados, `{param}` sin declarar/sin `required: true`, `security: []` indebido/faltante, `exclusiveMinimum` numérico y rutas sin `:param`.
  - Promoción vía `go mod tidy` de `go.yaml.in/yaml/v3 v3.0.5` desde `// indirect` a `require` directo sin modificar `go.sum`; `go list -f '{{.Imports}}'` y `go mod why` confirman alcance exclusivo en `nutricontrol.test` (cero dependencias YAML en producción).
- **Verificación y CI (`go test`, auditoría, GitHub Actions)**:
  - Auditoría independiente read-only `PASS` (incorporando derivación dinámica de auth, rechazo de `map[any]any` y chequeo de `:param`), seguida de `go vet ./...`, `go build ./...`, `TestOpenAPIContratoParidadRouter` + `TestValidarContratoOpenAPIErrores` (`PASS`), `go test -cover -count=1 ./...` (`144` tests top-level: `nutricontrol` `77.6%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`) y CI `v1.0.29` run `47847782005` (`1m12s`, `-race -cover`).
  - Commit: `ff605f4 test: agregar validación automatizada de paridad OpenAPI 3.0.3 contra router Echo`.

### 6.33 Feature: Validación de payloads JSON OpenAPI (`openapi_test.go`) y job `docker-smoke` en CI (`.github/workflows/ci.yml`) + verificación CI `v1.0.30` (v1.0.31)

- **Validación en vivo de respuestas y cabeceras contra `docs/openapi.yaml` (`openapi_test.go`)**:
  - `TestValidarSchemaJSONErrores` (`8` subtests) y `TestOpenAPIRespuestasHandlersContraSchemas`: validan recursivamente `required`, propiedades estrictas (sin campos extra), `integer`/`number`/`boolean`/`string`/`enum`, `format: date-time` (`RFC3339Nano`), `array` (`items`) y `$ref` encadenados sobre las **30 operaciones HTTP** reales (`200`, `201`, `204`, `400`, `401`, `404`, `413` `EchoMessageError`, `429` + `Retry-After`, `503` `/ready` con `repoReadyFailingContrato`, `text/plain` y `text/csv` + `Content-Disposition`).
- **Smoke test Docker automatizado en CI (`.github/workflows/ci.yml`)**:
  - Agregado job `docker-smoke` (`needs: test`, `actions/checkout@v7` en `ubuntu-latest`): `docker build` de `Dockerfile`, arranque en mock con `API_KEY`, comprobación `/health`, `/ready`, `401`, `200` (`X-API-Key`), `201` (`Bearer`), `docker stop -t 5`, `docker wait == 0` y log `"servidor detenido correctamente"`.
- **Verificación y CI**:
  - Auditoría independiente read-only `PASS`; YAML `ci.yml` validado (`CI YAML PASS: jobs=2`); `go vet ./...`, `go build ./...` y `go test -cover -count=1 ./...` verdes (`146` tests top-level: `77.6%` / `88.7%` / `[no statements]` / `90.7%`); CI `v1.0.31` run `48527573369` `PASS` (`1m12s`, validando `-race` y `docker-smoke`).
  - Commits: `891abe4` (`test: validar payloads y cabeceras HTTP reales contra schemas de openapi.yaml`) y `549e97d` (`ci: agregar job docker-smoke para validar contenedor Distroless y graceful shutdown`).

### 6.34 Feature: Autenticación JWT HS256 (`JWT_SECRET`), convivencia con `API_KEY` y RBAC `403` (v1.0.32)
- **Alcance:** evolución opcional de autenticación en `main.go` mediante `JWT_SECRET` (`github.com/golang-jwt/jwt/v5 v5.4.0`) conviviendo sin ruptura con `API_KEY`, middleware RBAC `403 Forbidden` según rol en claims y actualización del contrato OpenAPI en `docs/openapi.yaml` + `openapi_test.go`.
- **Implementación:**
  - `resolveJWTSecret` recorta espacios y advierte con `slog.Warn` si `JWT_SECRET` solo contiene whitespace (`jwt_enabled` agregado al log de arranque).
  - `parseAndValidateJWT` exige `HS256` (`jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})`), expiración (`jwt.WithExpirationRequired()`), `sub` no vacío y `role` normalizado en minúsculas; `isBearerCredential` restringe los JWT exclusivamente a `Authorization: Bearer <token>` incluso cuando `X-API-Key` también está habilitado en `KeyLookup`.
  - Con `JWT_SECRET` activo, `canAccessMethod` permite todo a `admin` y `nutricionista`, solo `GET`/`HEAD` a `viewer` y rechaza roles desconocidos o escrituras de `viewer` con `403 Forbidden` (`{"error":"Acceso denegado para este rol"}`) y log `auth_forbidden` a nivel `WARN` (junto con `status == 403` en `newRequestLoggerMiddleware`) antes de `BodyLimit`; las peticiones con `API_KEY` asignan `auth_role="admin"`.
  - Actualización de `BearerAuth` (`bearerFormat: JWT`), `ApiKeyHeader`, `getRoot` y `#/components/responses/Forbidden` (`403`) en las `27` operaciones protegidas de `docs/openapi.yaml`, verificados por `TestOpenAPIContratoParidadRouter` y `TestOpenAPIRespuestasHandlersContraSchemas`.
- **Verificación:** auditoría independiente read-only `PASS`; `go vet ./...`, `go build ./...`, `go mod verify` y `go test -cover -count=1 ./...` verdes (`148` tests top-level: `nutricontrol` `82.4%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`); CI `v1.0.31` run `48527573369` `PASS`.
- **Commit:** `cc3ff3b` (`feat(auth): agregar JWT HS256 opcional, convivencia con API_KEY y RBAC 403`).

### 6.35 Feature: Autenticación JWT asimétrica `RS256`, `JWT_PUBLIC_KEY` y `JWKS_URL` sin dependencias nuevas (v1.0.33)
- **Alcance:** soporte opcional para tokens JWT firmados con `RS256` por IdPs externos (`JWKS_URL` RFC 7517 y/o `JWT_PUBLIC_KEY` RSA PEM), validación opcional de `iss`/`aud` (`JWT_ISSUER`/`JWT_AUDIENCE`), convivencia segura con `JWT_SECRET` (`HS256`) y `API_KEY` reutilizando el middleware RBAC `403`.
- **Implementación:**
  - Nuevo archivo [`auth_jwt.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/auth_jwt.go) con resolvers compartidos (`trimEnvWithWarn`), `parseRSAPublicKeyPEM` (`PKIX`/`PKCS#1`, mínimo `2048` bits, soporte `\n`), `validateJWKSURL` (`https` remoto o `http` solo loopback), `parseJWKS` (filtra no-RSA/enc/no-`RS256`, rechaza `kid` duplicados o mezcla sin `kid`), `jwksKeyStore` (`sync.RWMutex` + single-flight `refreshMu`, caché TTL `5m` acotada a `24h`, timeout `5s`, redirecciones bloqueadas, cuerpo máximo `1 MiB`, cooldown `30s` anti-DoS y purga post-TTL ante fallo) y `jwtValidator` (aislamiento de algoritmos `HS256` vs `RS256`, verificación de `kid` string y fail-closed ante PEM/URL inválidos).
  - Cableado en [`main.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go) (`jwt_enabled` y `jwks_enabled` en arranque), actualización de [`docs/openapi.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/openapi.yaml) (`info.description`, `getRoot`, `BearerAuth`, `Unauthorized`) y ampliación de [`openapi_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/openapi_test.go) + [`auth_jwt_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/auth_jwt_test.go).
- **Verificación:** auditoría independiente read-only `PASS`; `go vet ./...`, `go build ./...`, `go mod verify` y `go test -cover -count=1 ./...` verdes (`154` tests top-level: `nutricontrol` `85.3%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`); CI `v1.0.32` run `48811679197` `PASS`.
- **Commit:** `aa5fcd9` (`feat(auth): agregar soporte JWT RS256, JWKS y validacion iss/aud`).

### 6.36 Feature: Auditoría estructurada de mutaciones clínicas (`clinical_audit`) y métricas Prometheus `GET /metrics` (v1.0.34)
- **Alcance:** trazabilidad auditable por `subject`/`role`/`auth_method` para mutaciones clínicas exitosas en `/pacientes*` y exposición de métricas operativas Prometheus `0.0.4` en `GET /metrics` con cero dependencias externas nuevas.
- **Implementación:**
  - Nuevo archivo [`observability.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/observability.go) con `serverMetrics` (12 campos `atomic.Int64` lock-free sin mapas ni cardinalidad dinámica: `inFlight`, `status2xx..5xx`, `authUnauthorized`, `authForbidden`, `rateLimitExceeded`, `auditPOST/PUT/PATCH/DELETE`), `newMetricsInFlightMiddleware` y `newClinicalAuditMiddleware` (solo `POST`/`PUT`/`PATCH`/`DELETE`, `strings.HasPrefix(route, "/pacientes")`, `err == nil` y `200 <= status < 300`, emitiendo `clinical_audit` en `slog.Info` con 9 metadatos libres de PII).
  - Cableado en [`main.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go) (`newRequestLoggerMiddleware` llama `recordHTTPStatus(v.Status)` para capturar también rechazos tempranos `401`/`403`/`413`/`429` y panics `500`, contadores en `RateLimiter`/`KeyAuth`/RBAC, `GET /metrics` protegido por auth y `RateLimiter`), actualización de [`docs/openapi.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/openapi.yaml) (`GET /metrics`, `23` paths / `31` ops) y pruebas en [`observability_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/observability_test.go) + [`openapi_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/openapi_test.go).
- **Verificación:** auditoría independiente read-only `PASS` (`2914ad7c`); `go vet ./...`, `go build ./...`, `go mod verify` y `go test -cover -count=1 ./...` verdes (`157` tests top-level: `nutricontrol` `87.1%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`); CI `v1.0.33` run `48968659633` `PASS`.
- **Commit:** `7176003` (`feat(obs): agregar auditoria clinica estructurada y endpoint Prometheus /metrics`).

### 6.37 Feature: Dossier técnico de arquitectura, API y despliegue GCP (v1.0.35)
- **Alcance:** redacción basada exclusivamente en el código fuente real de un dossier técnico de referencia ([`docs/dossier-tecnico.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/dossier-tecnico.md)) sin modificar `README.md` (histórico congelado) e indexación en [`PROJECT_INDEX.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/PROJECT_INDEX.md) y [`docs/organizacion-documentacion.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/organizacion-documentacion.md).
- **Contenido:** alcance verificado del repo (backend headless sin frontend HTML/JS ni IaC GCP), diagrama Mermaid, flujo end-to-end, criterios técnicos en Go/Echo/Firestore/Docker/GCP, catálogo de `31` operaciones + ejemplos reales de `Paciente`, `ControlClinico` y `RespuestaIMC`, guía local y Artifact Registry/Cloud Run, trade-offs y hoja de ruta.
- **Verificación:** `go vet ./...` y `go test -count=1 ./...` verdes (`157` tests top-level); CI en verde para `v1.0.34` (run `49261813492`) y `54522ca` (run `49266763999`).
- **Commit:** `54522ca` (`docs: agregar dossier tecnico de arquitectura y despliegue`).

### 6.38 Feature: Integración y smoke test contra Firestore Emulator real en CI (v1.0.36)
- **Alcance:** validar [`PacienteFirestoreRepo`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/pkg/firestore/repo.go), [`main.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go) y los handlers HTTP contra el emulador oficial de Cloud Firestore (`FIRESTORE_EMULATOR_HOST`) en GitHub Actions, manteniendo `fakeFirestoreServer` in-process y `docker-smoke`.
- **Implementación:**
  - [`pkg/firestore/repo_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/pkg/firestore/repo_test.go) (`3310f0e`): `fakeFirestoreServer.RunQuery` ordena `matched` por `__name__` ascendente cuando no hay `OrderBy` explícito; `nextEmulatorProjectID()` (`emulatorProjectSeq` `atomic.Int64`) aísla cada test en un proyecto único cuando `FIRESTORE_EMULATOR_HOST != ""` (`TestNextEmulatorProjectIDUnicoYValido`); `TestFirestoreRepoCRUDYGetAllPaginado` y `TestFirestoreRepoSoftDeleteYRestore` validan conjuntos (`assert.ElementsMatch`) y ventanas relativas sin asumir orden de creación sobre IDs aleatorios.
  - [`.github/workflows/ci.yml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/.github/workflows/ci.yml) (`e7d3325`): nuevo job `firestore-emulator-smoke` (`needs: test`, `ubuntu-latest`, `permissions: contents: read`, `actions/checkout@v7` y `actions/setup-go@v7`) que levanta `gcr.io/google.com/cloudsdktool/google-cloud-cli:emulators` (`gcloud emulators firestore start --host-port=0.0.0.0:8080`), ejecuta `go test -v -race -count=1 ./pkg/firestore/...` con `FIRESTORE_EMULATOR_HOST=127.0.0.1:8080` y corre el binario con `NUTRICONTROL_USE_MOCK=false`, `GCP_PROJECT_ID=nutricontrol-ci-smoke` y `API_KEY=ci-emu-key` validando `/health` y `/ready` (`"storage":"firestore"`), `401`, `POST /pacientes` (`201` + `jq -er`), `GET /pacientes/page`, `POST`/`GET .../controles` (`"imc":20`), `DELETE` (`204`), `GET` (`404`), `POST .../restore` (`200`) y `SIGTERM` (`"servidor detenido correctamente"`).
- **Verificación:** auditoría independiente read-only `PASS` (`Risk: item 5`); `go vet ./...`, `go build ./...`, `go mod verify`, `go test -cover -count=1 ./...` (`158` tests top-level: `87.1%` / `88.7%` / `[no statements]` / `90.7%`) y validación YAML (`CI YAML PASS: jobs=3`) verdes; CI `v1.0.35` run `49276586671` `PASS` (`28s` + `39s`).

### 6.39 Feature: Fix CI `go build .` en `firestore-emulator-smoke` y pipeline Cloud Build → Cloud Run (v1.0.37)
- **Alcance:** corregir el fallo de compilación `./main.go` detectado en CI `49512782936` sobre `firestore-emulator-smoke` y añadir el pipeline reproducible de despliegue [`cloudbuild.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/cloudbuild.yaml) hacia Artifact Registry + Cloud Run.
- **Implementación:**
  - [`.github/workflows/ci.yml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/.github/workflows/ci.yml) (`be5fb71`): actualizado `go build -o "$RUNNER_TEMP/nutricontrol-emu" ./main.go` → `.` para compilar `main.go`, `auth_jwt.go` y `observability.go` juntos (alineado con `Dockerfile` y actualizado también en `AGENTS.md` / `PROJECT_INDEX.md`).
  - [`cloudbuild.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/cloudbuild.yaml), [`.dockerignore`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/.dockerignore) y [`cloudbuild_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/cloudbuild_test.go) (`aff9662`): pipeline `go-vet-test` → `docker-build` → `docker-push` → `cloud-run-deploy` con `${BUILD_ID}`, `TRUST_PROXY=true`, `GCP_PROJECT_ID=${PROJECT_ID}`, Secret Manager (`--set-secrets`), sondas `/ready` y `/health`, `12` sustituciones string y `CLOUD_LOGGING_ONLY`; validado en `TestCloudBuildConfigValida` (con `go.yaml.in/yaml/v3` solo en tests, sin modificar `go.mod`).
- **Verificación:** auditoría independiente read-only `PASS` (`Risk: item 5`); `go vet ./...`, `go build ./...`, `go mod verify`, `go test -cover -count=1 ./...` (`159` tests top-level: `87.1%` / `88.7%` / `[no statements]` / `90.7%`) y validación YAML (`CI YAML PASS: jobs=3`) verdes.

### 6.40 Feature: Histograma de latencia HTTP Prometheus lock-free en `GET /metrics` (v1.0.38)
- **Alcance:** incorporar histograma `nutricontrol_http_request_duration_seconds` (`_bucket`, `_sum`, `_count`) en `GET /metrics` sin añadir dependencias externas en `go.mod` y manteniendo cardinalidad fija.
- **Implementación:**
  - [`observability.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/observability.go): `httpDurationBuckets` (`0.005`, `0.01`, `0.025`, `0.05`, `0.1`, `0.25`, `0.5`, `1`, `2.5`, `5`, `10` s), `durationBuckets [12]atomic.Int64` (conteo exclusivo por bucket) y `durationSumNs atomic.Int64`; `recordHTTPDuration` (clamp `d < 0`) y render acumulativo en `renderPrometheus()` (`b[i] <= b[i+1]`, `le="+Inf" == _count`, `_sum` con `strconv.FormatFloat(..., 'f', -1, 64)`).
  - [`main.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go): invoca `metrics.recordHTTPDuration(v.Latency)` en `newRequestLoggerMiddleware` (cubre `2xx`, `401`, `403`, `413`, `429` y `500` sin doble conteo).
  - [`docs/openapi.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/openapi.yaml) y [`observability_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/observability_test.go): actualizados `description` y `example` de `/metrics`, añadido `TestServerMetricsHistogramaLatencia` (límites exactos, `< 0`, `0`, `50us` y `20` goroutines) y aserciones HTTP en `TestClinicalAuditMiddlewareYMetricasHTTP` / `TestRateLimitMetricsYSinAuthAuditAnonimo`.
- **Verificación:** auditoría independiente read-only `PASS` (`Risk: item 4`); `go vet ./...`, `go build ./...`, `go mod verify` y `go test -cover -count=1 ./...` verdes (`160` tests top-level: `87.5%` / `88.7%` / `[no statements]` / `90.7%`); CI `v1.0.37` run `49771609737` `PASS` (`31s` + `52s` + `43s`).
- **Commit:** `067cc50` (`feat(obs): agregar histograma de latencia HTTP lock-free en /metrics`).

### 6.41 Validación real de `cloudbuild.yaml` en GCP Always Free y CI v1.0.38 (v1.0.39)
- **Alcance:** confirmar CI `v1.0.38` (`50023698791`) y ejecutar por primera vez el pipeline [`cloudbuild.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/cloudbuild.yaml) sobre un proyecto GCP real configurado dentro del nivel Always Free (0,00 €).
- **Ejecución y verificación:**
  - Confirmado CI `v1.0.38` (`8758b66`, run `50023698791`) y CI `v1.0.39` (`74306ac`, run `50278642264`, `2m14s`: `Go Vet, Test (race) & Build` `44s`, `Firestore Emulator Integration & Smoke Test` `1m20s` y `Docker Build & Smoke Test` `46s`) en `success`.
  - Aprovisionado `nutricontrol-api-dev` en `us-central1` (`freeTier: true` en Firestore Native `(default)`, repo `nutricontrol` en Artifact Registry con cleanup `KEEP 2` / `DELETE > 86400s`, secretos `nutricontrol-api-key` y `nutricontrol-jwt-secret` en Secret Manager, `nutricontrol-runner` SA, roles Cloud Build SA y presupuesto de alerta `1.00 EUR`, excluyendo Redis/Cloud Armor/VPC/PITR/`min-instances >= 1`). Documentado el blueprint Always Free `0,00 €` en [`docs/dossier-tecnico.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/dossier-tecnico.md).
  - Lanzado `gcloud builds submit --config=cloudbuild.yaml --project=nutricontrol-api-dev --substitutions="_REGION=us-central1,_MAX_INSTANCES=2"`: build `ae217800-58b1-43f6-9617-9a62f0aa034c` **`SUCCESS`** (`5m01s`).
  - Vinculado explícitamente `roles/run.invoker` a `allUsers` en `nutricontrol-api` tras el warning inicial de `--allow-unauthenticated`; validados `GET /health` (`200`, `"storage":"firestore"`), `GET /ready` (`200`, `"storage":"firestore"`), `GET /metrics` sin auth (`401`), `GET /pacientes` con `X-API-Key` (`200 []`) y `GET /metrics` con histograma (`200`), y limpiados `gs://nutricontrol-api-dev_cloudbuild/source/*`.

### 6.42 Dificultades acumuladas y decisiones de diseño

1. **`c.Response().Body.Bytes()` no compila en Echo v4**: Echo v4 eliminó `.Body` de `*echo.Response`. En los tests se lee el cuerpo mediante `c.Response().Writer.(*httptest.ResponseRecorder).Body.Bytes()` (commit `b3754f1`).
2. **Parámetros de ruta (`c.Param`) vacíos al invocar handlers directo en tests**: Echo v4 guarda `pnames` y `pvalues` en campos no exportados del contexto. Se creó el helper `setParam(c, key, value)` con `reflect` + `unsafe.Pointer` para inyectar parámetros en tests unitarios sin pasar por el router.
3. **`MockPacienteRepository.Create` sin ID**: el mock original no asignaba `ID` cuando venía vacío, impidiendo probar `GetByID`, `Update` o `Delete` sobre pacientes recién creados. Se incorporó el contador atómico `nextID` (`paciente-<n>`).
4. **Receptor de interfaz por valor vs puntero**: los handlers reciben `firestore.PacienteRepository` por valor (un puntero a interfaz `*firestore.PacienteRepository` no expone los métodos de la interfaz).
5. **Límites clínicos y formato de tipos**: se acotó `edad` a `1–120`, `peso` a `>0 y <=500`, `porcentaje_grasa` a `0–100` y `altura` a `0.30–2.50`. Las constantes enteras usan `%d` y flotantes `%.2f` en `fmt.Errorf`/`fmt.Sprintf` para pasar `go vet`.
6. **Prioridad de rutas en Echo v4**: `/pacientes/search`, `/pacientes/stats`, `/pacientes/count`, `/pacientes/export`, `/pacientes/edad/{edad}` y `/pacientes/imc/{id}` se registran en `SetupRoutes` antes que `/pacientes/{id}` para priorizar los segmentos estáticos frente al parámetro `{id}`.
7. **Simetría de invariantes en `PATCH` parcial**: como `PATCH` deserializa en `map[string]any` para no pisar campos omitidos, no puede invocar `validarPaciente` antes de fusionar cambios. Por eso aplica `normalizarNombre` y las cotas de rango campo por campo sobre los valores presentes antes de llamar a `repo.Update`.
8. **Recuperación de `PROJECT_INDEX.md` y separación de commits por unidad de trabajo**: ante un reemplazo accidental que había borrado las secciones `1` a `6.7` del índice en el working tree, se restauró desde `HEAD` en un commit documental independiente (`a0ad130`) antes de aplicar los cambios de código y tests (`0fd27a6`).
9. **Inspección de adaptador en `HealthCheck` sin acoplar `PacienteRepository`**: `HealthCheck` usa `_, isMock := repo.(*firestore.MockPacienteRepository)` para informar `"storage": "mock"|"firestore"` sin añadir métodos de infraestructura a la interfaz de dominio/puerto.
10. **Elección de `GET /pacientes/count` acorde al modelo de dominio**: dado que inicialmente `models.Paciente` no incluía `Altura`, se postergó el cálculo de IMC hasta v1.0.11 donde se incorporó el campo de forma retrocompatible.
11. **Verificación contra el seed real del mock en tests table-driven**: en la primera corrida de `TestSearchPacientesFiltrarPorPorcentajeGrasaMinMax` se detectó que en `NewMockPacienteRepository()` `Juan Perez` tiene `18.5%` de grasa y `Maria Gomez` tiene `22.0%` (al revés de lo supuesto inicialmente), ajustándose las aserciones al estado real del seed.
12. **Colisión estática vs paramétrica en `/pacientes/export` y test de integración router-level**: para asegurar que `GET /pacientes/export` no fuera capturado por `/pacientes/{id}` con `{id} = "export"`, se registró antes y se cubrió con `TestExportPacientesCSVRutaRegistrada` usando `e.ServeHTTP`. Además, se utilizó `encoding/csv.NewWriter` para respetar RFC 4180 y formateo decimal con `strconv.FormatFloat(val, 'f', -1, 64)`.
13. **Diagnóstico de configuración en relay de revisión RDD**: el proceso de revisión nativa identificó falta de modelo para la clave `review-readability` en la configuración global de Gentle AI (`models.json`). Bajo el contrato RDD, el fallo en transporte de lentes externas queda documentado como blocker de configuración y no afecta los contratos de compilación, tests locales ni entrega ordinaria de Git.
14. **Atomicidad de validación en operaciones batch y firma de `Create`**: para prevenir estados parciales o registros huérfanos sin necesidad de transacciones complejas distribuidas a nivel de base de datos, se aplicó un ciclo de validación estricto en dos fases (validar todo antes de persistir). Además, dado que `repo.Create` devuelve `*models.Paciente`, el acumulador de respuesta tipa con `[]*models.Paciente` para devolver limpiamente el slice serializado en JSON.
15. **Sintaxis de parámetros en el router de Echo v4 (`:id` vs `{id}`) y compatibilidad hacia atrás en `models.Paciente`**: Echo v4 espera parámetros de ruta con la sintaxis de dos puntos (`:id`, `:edad`), mientras que `{id}` era interpretado como literal estático por el motor radix cuando se pasaban peticiones HTTP completas a `e.ServeHTTP`. Se normalizó `SetupRoutes` registrando ambas sintaxis para máxima compatibilidad con tests unitarios y clientes HTTP reales. Por otro lado, la adición de `Altura` con `json:"altura,omitempty"` garantizó que toda la suite previa y registros sin altura sigan funcionando sin requerir migraciones de datos ni romper clientes existentes.
16. **Invariante contable con `sin_datos` y promedio condicional de IMC en `GET /pacientes/reporte`**: dado que `Altura` es opcional (`omitempty`), los registros previos sin altura (como los 2 pacientes del seed del mock) no permiten calcular el IMC. En `ReportePacientes` se agregó el contador explícito `sin_datos` dentro de `clasificacion_imc` para que la suma de categorías coincida siempre con `total`, y `promedios.imc` se divide exclusivamente entre los pacientes con IMC válido (`conIMC > 0`), reutilizando `clasificarIMC` tras redondear a 2 decimales para mantener consistencia exacta con `GET /pacientes/imc/:id`.
17. **Puntero `DeletedAt *time.Time` y paginación sobre activos tras soft delete**: usar `*time.Time` con `omitempty` en vez de `Activo bool` evitó que el valor cero (`false`) invalidara todos los literales de `models.Paciente` en tests existentes; además, `GetAll` filtra `DeletedAt == nil` antes de aplicar `limit`/`offset` tanto en el mock como en `PacienteFirestoreRepo` para no devolver páginas recortadas ni perder documentos históricos sin campo `deleted_at`.
18. **`nil`-safety en el mock y simetría de nombres en Firestore**: `MockPacienteRepository` inicializa `controles` de forma perezosa para soportar instanciaciones directas `&MockPacienteRepository{}` en tests existentes; en `PacienteFirestoreRepo`, `Delete` y `Restore` usan `docRef.Set` sobre el struct decodificado en lugar de `Update("deleted_at")` porque `models.Paciente` carece de tags `firestore:"..."`.
19. **Cierre de cobertura de `PacienteFirestoreRepo` mediante gRPC in-process y `FIRESTORE_EMULATOR_HOST`**: la brecha detectada en v1.0.13 (`Risk: item 6`) se resolvió con `fakeFirestoreServer` sobre `firestorepb` (`Commit`, `BatchGetDocuments`, `RunQuery`) conectado a `*firestore.Client` por loopback (`81.9%` de cobertura en `pkg/firestore`), y condicionando `option.WithEndpoint` en `NewPacienteFirestoreRepo` para respetar `FIRESTORE_EMULATOR_HOST`.
20. **Deltas evolutivos seguros y fechas opcionales en `GET /pacientes/:id/controles/resumen`**: `GetResumenControlesPaciente` usa `redondear2` para evitar deriva IEEE 754 en las restas, calcula `delta_imc` solo cuando primer y último control poseen `IMC > 0`, y emplea `*time.Time` con `omitempty` en `fecha_inicio`/`fecha_fin` para no serializar fechas cero cuando el paciente aún no tiene controles.
21. **Rango de fechas inclusivo `YYYY-MM-DD` y paginación posterior al filtrado en `GET /pacientes/:id/controles`**: `parseFechaQuery` extiende `hasta` en formato `YYYY-MM-DD` a `23:59:59.999999999 UTC` para no omitir controles del último día, rechaza explícitamente rangos invertidos con `400 Bad Request` y aplica `paginacionDesdeQuery` tras filtrar por fechas sin alterar el acceso directo al historial completo en `GetResumenControlesPaciente`.
22. **Columna `altura` al final en CSV y seguridad de cabeceras en `ExportControlesPacienteCSV`**: agregar `altura` como 7.ª columna en `ExportPacientesCSV` (emitiendo `""` cuando `Altura <= 0`) evita romper índices `0..5` existentes; extraer `obtenerControlesFiltrados` y `escribirCSV` elimina código duplicado, y usar el nombre estático `controles.csv` en `Content-Disposition` previene inyección de cabeceras vía parámetro `id`.
23. **Separación entre `404` de dominio y `500` de infraestructura en controles puntuales**: definir `ErrControlNoEncontrado` en `pkg/firestore` y traducir únicamente `codes.NotFound` o `!doc.Exists()` en `obtenerControlExistente` permite a `UpdateControlPaciente` y `DeleteControlPaciente` usar `errors.Is` para responder `404` sin ocultar fallos reales de red/Firestore tras falsos `404`.
24. **Preservación de fecha histórica en `PUT /pacientes/:id/controles/:controlId`**: cuando el cliente edita peso, grasa o notas omitiendo `fecha` (`control.Fecha.IsZero()`), ambos adaptadores conservan `existing.Fecha` en vez de pisarla con `0001-01-01` o `time.Now()`, evitando corromper el orden cronológico y `GetResumenControlesPaciente`.
25. **Limitación local de `-race` en Windows y validación en CI Linux**: `go test -race` requiere CGO/`gcc`, ausente en este entorno Windows; por ello `.github/workflows/ci.yml` corre en `ubuntu-latest` y `go.mod` fue actualizado con `go mod tidy` para declarar `google.golang.org/grpc` y `google.golang.org/protobuf` como dependencias directas.
26. **Bloqueo externo de Opción 3 (`review-readability` en `models.json`)**: se constató que `C:\Users\alvar\.pi\agent\models.json` solo configura `providers` (`strata`/`ollama`) y carece de claves de lentes RDD; al pertenecer a configuración externa del host fuera del repositorio, queda documentado como ajuste manual del entorno RDD.
27. **Testabilidad determinista del `graceful shutdown` en `main.go`**: separar `newEcho`, `newServer`, `serve(ctx, srv, ln, timeout)` y `runServer` permitió probar peticiones reales y apagado ordenado sobre `127.0.0.1:0` drenando `errCh` (buffer `1`) tras `srv.Shutdown`, sin puertos fijos ni fugas de goroutines (`50/50` iteraciones en verde).
28. **Precedencia estática de `/resumen` y `/export` frente a `GET /pacientes/:id/controles/:controlId`**: al compartir método `GET` y profundidad de segmentos, la ruta paramétrica `:controlId` se registró explícitamente después de `/resumen` y `/export` y quedó cubierta en `TestGetControlPacienteByIDOK`.
29. **Validación estricta de tipos JSON en `PatchControlPaciente`**: al deserializar en `map[string]any`, validar cada campo con type assertion seguro (`ok`) evita panics ante tipos inesperados y devuelve `400 Bad Request` explícito; también dejó en evidencia el type assertion directo `notas.(string)` pendiente de endurecer en `PatchPaciente`.
30. **Advertencia de Node.js 20 en GitHub Actions**: la primera corrida verde de CI (`44898033376`, `1m26s`) confirmó `go test -race` en Linux y mostró un aviso de deprecación de Node.js 20 en `actions/checkout@v4` y `actions/setup-go@v5`.
31. **Colisión de Echo v4 entre `/controles/ultimo` y `/controles/:controlId` en RED**: antes de registrar la ruta estática `/ultimo` antes de `/:controlId`, Echo enrutaba `"ultimo"` como `:controlId` devolviendo `404` de `GetControlPacienteByID`; registrar `/ultimo` justo tras `/export` elimina la colisión.
32. **`404 Not Found` ante paciente activo sin controles en `/controles/ultimo`**: devolver un struct cero en `200 OK` crearía registros sintéticos inválidos; retornar `404` explícito mantiene coherencia REST con `GET /controles/:controlId`.
33. **Verificación de `node24` en `checkout@v7` y `setup-go@v7` vía `gh api`**: se comprobaron las etiquetas reales (`v7.0.1`, `v7.1.0`) y sus `action.yml` antes de actualizar `.github/workflows/ci.yml`, preservando `go-version-file: go.mod` y añadiendo `-cover`.
34. **Propagación de `413` en streaming (`strictJSONSerializer` y `bindJSONStrict`) entre Go `1.26` y `1.27`**: en `encoding/json` v1 (Go `<= 1.26`, versión en `go.mod` y CI), `json.Decoder` escanea el buffer antes de revisar errores de lectura, pudiendo descartar `echo.ErrStatusRequestEntityTooLarge` si el JSON cierra en el mismo `Read` (enmascarado localmente bajo Go `1.27.2` con `json/v2`). Reemplazar la decodificación streaming por `io.ReadAll` + `json.Unmarshal` y probar `partialLimitReader` garantiza `413` en ambas versiones.
35. **Validación preventiva de `BODY_LIMIT` y CORS seguro por defecto**: validar `BODY_LIMIT` con `bytes.Parse` evita el `panic` de `middleware.BodyLimit` ante valores inválidos o `<= 0`, mientras que omitir `CORSWithConfig` cuando `CORS_ALLOWED_ORIGINS` está vacío evita el wildcard `*` predeterminado de Echo.
36. **Endurecimiento uniforme de `PatchPaciente` con `extraerStringJSON` y `extraerFloatJSON`**: reemplaza el type assertion inseguro `notas.(string)`, rechaza `null`, decimales en `edad` y tipos erróneos que antes devolvían `200 OK` sin aplicar cambios.
37. **Reutilización directa de `obtenerControlesFiltrados` en `GetResumenControlesPaciente`**: elimina la duplicación de validaciones (`id`, `repo.GetByID`, `repo.GetControles`) unificando el soporte de `?desde=&hasta=`, la precedencia `404` antes que `400` y el ajuste inclusivo hasta fin de día UTC sin introducir paginación en el resumen.
38. **Semántica `200 OK` con `total_controles: 0` ante rangos vacíos en `/controles/resumen`**: a diferencia de `/controles/ultimo` (recurso puntual que responde `404`), `/resumen` mantiene `200 OK` omitiendo `fecha_inicio`/`fecha_fin` (`omitempty`), coherente con el estado inicial de un paciente sin controles.
39. **`gcr.io/distroless/static-debian12:nonroot`, `ENTRYPOINT` exec y `.dockerignore`**: frente a `scratch`, `distroless:nonroot` incluye los certificados CA requeridos por Cloud Firestore gRPC/TLS y ejecución sin privilegios `root` (~22 MB); el formato exec entrega `SIGTERM` directo a `signal.NotifyContext` en `main.go`, y `.dockerignore` evita enviar `.git/`, docs o binarios invalidando la caché de `go mod download`.
40. **Orden `CORS` → `RateLimiter` → `BodyLimit` y `c.Path()` en `Skipper`**: registrar `CORSWithConfig` antes de `RateLimiterWithConfig` conserva `Access-Control-Allow-Origin` en respuestas `429`, poner `BodyLimit` detrás evita leer el body en peticiones rechazadas, y como `e.Use` corre tras `Router.Find`, `c.Path() == "/health"` exime el healthcheck sin abrir rutas inexistentes.
41. **`echo.NewHTTPError(429, map[string]string{...})` frente a `c.JSON` directo en `DenyHandler`**: `RateLimiterWithConfig` invoca `c.Error(config.DenyHandler(...))`; retornar un `*echo.HTTPError` con mapa evita el envoltorio `{"message": ...}` de `DefaultHTTPErrorHandler`, mantiene el formato `{"error": ...}`, registra el error en `Logger` y emite `NoContent(429)` ante `HEAD`.
42. **Supuestos operacionales de `RateLimiterMemoryStore` y `c.RealIP()`**: mantener `RATE_LIMIT_RPS` opt-in reutiliza `golang.org/x/time/rate` sin nuevas dependencias, aunque `c.RealIP()` asume proxy confiable para `X-Forwarded-For` si no se fija `e.IPExtractor`, las cuotas en memoria (`TTL 3m`) son por réplica, no se emite `Retry-After` y valores astronómicos (> `math.MaxInt`) desbordarían `int(math.Ceil(rps))`.
43. **`ErrorHandler` `401` frente al `400 Bad Request` por defecto de Echo `KeyAuthWithConfig`**: sin `ErrorHandler`, la falta de cabecera (`ErrKeyAuthMissing`) devuelve `400` y una clave errónea `401`; retornar `echo.NewHTTPError(http.StatusUnauthorized, map[string]string{"error": "No autorizado"})` unifica todo fallo en `401` JSON uniforme, conserva cabeceras CORS y responde `NoContent(401)` en `HEAD`.
44. **`createExtractors` en `KeyLookup` y `"X-API-Key"` en `CORSConfig.AllowHeaders`**: `"header:Authorization,header:X-API-Key"` con `AuthScheme: "Bearer"` recorta `"Bearer "` de forma case-insensitive únicamente en `Authorization` (rechazando `"Bearer "` vacío) y preserva íntegro `X-API-Key`; incluir `"X-API-Key"` en `CORSConfig.AllowHeaders` evita bloqueos en preflight `OPTIONS`.
45. **Protección total de `/pacientes*`, orden `RateLimit` → `KeyAuth` → `BodyLimit` y supuestos operacionales**: eximir en `Skipper` solo `OPTIONS`, `GET /health` y `GET /` resguarda datos clínicos sensibles (protegiendo también `/health/`, mayúsculas y `POST /health` tras `Router.Find`), frena fuerza bruta con `429` antes de validar claves y rechaza `401` antes de leer el cuerpo en `BodyLimit`; requiere TLS externo (Cloud Run), clave de alta entropía (>= 32 bytes) y tiene en cuenta que `ConstantTimeCompare` corta antes si difiere la longitud.
46. **Endpoint dedicado `GET /pacientes/page` frente a alterar `GET /pacientes`**: exponer `{"items": [...], "next_cursor": "..."}` en una ruta dedicada conserva 100% compatible `GET /pacientes` (`[Paciente]`) sin exigir cabeceras custom ni `ExposeHeaders` en CORS para clientes SPA.
47. **Lotes `limit+1` sobre `OrderBy(DocumentID)` en Firestore sin `where(deleted_at == nil)` ni índices compuestos**: evita excluir documentos históricos previos a v1.0.13 sin campo `DeletedAt` y evita páginas truncadas o falsos `next_cursor` cuando quedan registros soft-deleted al final, avanzando `scanCursor = doc.Ref.ID` en cada iteración sobre `__name__` ascendente.
48. **Serialización `ReferenceValue` de `StartAfter(string)` en `firestore@v1.28.0` y `fakeFirestoreServer.RunQuery`**: `OrderBy(DocumentID, Asc).StartAfter(docID)` codifica `StartAt.Values[0]` como `ReferenceValue` (`q.path + "/" + docID`, `Before: false`); implementar `OrderBy`, `StartAt` y `Limit` en `RunQuery` permitió cubrir `GetPage` de punta a punta in-process.
49. **IDs semilla ordenables en el mock, validación `/` y `maxPageLimit = 100`**: asignar `"paciente-001"` y `"paciente-002"` (`nextID: 100`) resuelve cursores iniciales sin alterar el orden lexicográfico natural hasta `"paciente-999"`, y rechazar `/` en `?cursor=` (`400`) protege la construcción de rutas Firestore ante llamadas HTTP.
50. **Trampa de deadlock con `sync.RWMutex` no reentrante en `MockPacienteRepository`**: los 5 métodos de controles (`AddControl`, `GetControles`, `GetControlByID`, `UpdateControl`, `DeleteControl`) llamaban internamente a `m.GetByID`. Extraer `getByIDLocked` evita deadlocks (`Lock → RLock` o `RLock → RLock` bajo contención de escritura), y en fase RED `TestMockConcurrencia` reprodujo pérdida de 52 escrituras en `m.store` y `fatal error: concurrent map read and map write` en `UpdateControl` incluso sin `-race`.
51. **Aislamiento defensivo de `DeletedAt *time.Time` y limpieza de backing array**: `clonarPaciente` evita que mutaciones sobre punteros recibidos en `Create` o `GetInactivos` alteren el estado interno tras liberar el lock, unificar `nextID`/`nextControlID` bajo `m.mu.Lock()` elimina sincronización mixta con `sync/atomic`, y `DeleteControl` desplaza con `copy` y limpia el slot final.
52. **Extractor legacy de Echo v4 vs `ExtractIPDirect()` por defecto**: omitir `e.IPExtractor` activa el extractor legacy de Echo que acepta `X-Forwarded-For` y `X-Real-IP` sin proxy delante; fijar `ExtractIPDirect()` por defecto cierra el spoofing directo y `TRUST_PROXY=true` habilita `ExtractIPFromXFFHeader(TrustLoopback, TrustLinkLocal, TrustPrivateNet)` para Cloud Run/proxies privados.
53. **Overflow silencioso de `1e308` en `int(math.Ceil(rps))`**: `strconv.ParseFloat("1e308", 64)` es finito (`err == nil`) y desbordaba `Burst` a entero negativo rechazando todo con `429`; centralizar `clampRateLimit` (`100000`) en `resolveRateLimit` y `newEchoWithConfig` (y acotar `strconv.ErrRange` positivo) elimina el desbordamiento en ambas rutas.
54. **Comparación `SHA-256` constante en `API_KEY`**: precalcular `sha256.Sum256([]byte(apiKey))` al iniciar el middleware y comparar slices de `32` bytes en `subtle.ConstantTimeCompare` elimina cualquier filtración teórica de longitud de clave sin añadir dependencias.
55. **Asimetría `KeyAuth` vs `RateLimiter` en `RequestLoggerWithConfig`**: `RateLimiter` llama a `c.Error` y retorna `nil` (`v.Error == nil`), mientras `KeyAuth` retorna el `*echo.HTTPError` de `ErrorHandler` (`v.Error != nil`), lo que en fase RED clasificaba rechazos `401` como `ERROR`; restringir `slog.LevelError` a `v.Status >= 500 || (v.Error != nil && v.Status < 400)` deja `401`/`429` en `WARN`.
56. **Privacidad clínica y de secretos en `log/slog`**: usar `LogURIPath`/`c.Request().URL.Path` (omitiendo `LogURI` con query strings como `?nombre=...`), dejar `LogHeaders` en `nil` y no registrar `err.Error()` en `auth_unauthorized` evita fugar filtros clínicos ni tokens en logs, mientras `Logger *slog.Logger` en `serverConfig` permite tests aislados sin estado global.
57. **Cálculo acotado de `Retry-After` entero en `429`**: `calcRetryAfterSeconds` aplica `math.Ceil(1.0/rps)` acotado a `maxRetryAfterSeconds = 86400` para evitar valores cero/decimales y overflows `+Inf` en `rps` subnormales (`1e-309`), preservando la cabecera en `GET 429` y `HEAD 429`.
58. **Interfaz aditiva `ReadinessChecker` y sonda ligera `Ping`**: definir `Ping(ctx)` en `ReadinessChecker` en lugar de ampliar `PacienteRepository` evita romper stubs existentes (`repoErrorGetPage`), con fallback a `repo.GetPage(probeCtx, 1, "")`. En Firestore, `Select(firestore.DocumentID).Limit(1)` con `defer iter.Stop()` evita descargar campos completos o fugar streams gRPC y trata `iterator.Done` (colección vacía) como disponible.
59. **Saneamiento `503` y exención estricta solo a `GET /ready`**: `ReadyCheck` oculta `err.Error()` tras `"Almacenamiento no disponible"` para no exponer endpoints ni credenciales en un endpoint público (registrando el `503` internamente en `log/slog`), mientras `RateLimiter`/`KeyAuth` eximen exclusivamente `OPTIONS` y `GET` de `/health` y `/ready` (rechazando `POST /ready` con `429`/`401`).
60. **OpenAPI `3.0.3` estático sin librerías de generación en runtime**: redactar `docs/openapi.yaml` manualmente evita agregar `swaggo`/`kin-openapi` a `go.mod` o anotaciones intrusivas en `handlers/`, manteniendo `3.0.3` por compatibilidad máxima en Swagger UI, Redoc, Postman y codegen (`exclusiveMinimum: true` booleano).
61. **Detección de escalar YAML sin comillas con `: ` (línea 692)**: validar en scratch con `go.yaml.in/yaml/v3` (ante ausencia de `PyYAML` en Python `3.15.2`) detectó un escalar plain con `` `total_controles: 0` `` interpretado como mapping key; se entrecomilló y se auditó el resto del YAML (`0` errores).
62. **Modelado exacto de errores duales y asimetrías de middlewares**: `BodyLimit` (`413`) retorna `{"message": "Request Entity Too Large"}` vía Echo estándar frente a `{"error": "..."}` (`ErrorResponse`), `GET /` está exento de `API_KEY` pero no de `RateLimiter` (`429` posible), `ordenarPacientes` incluye `altura`, y `PatchPaciente` rechaza `altura: 0` o `null`.
63. **Paridad automatizada 1:1 router↔OpenAPI sin tocar `go.mod`**: el validador scratch normalizó las rutas `:param`/{param} de `SetupRoutes` + `main.go` confirmando cobertura exacta de las `30` operaciones (`22` paths, `0` `$ref` rotos y `0` `operationId` duplicados).
64. **Promoción solo-test de `go.yaml.in/yaml/v3` en `go.mod`**: importar `go.yaml.in/yaml/v3 v3.0.5` exclusivamente desde `openapi_test.go` mueve la línea de `// indirect` a `require` directo con `go mod tidy` sin alterar `go.sum` ni incluir la librería en el binario de producción (`go list -f '{{.Imports}}' .`).
65. **Derivación dinámica del `Skipper` de `API_KEY` en `openapi_test.go`**: `detectarRutasPublicasAuth` prueba `newEchoWithConfig` con `APIKey` activa (`Logger: newStructuredLogger(io.Discard)`) en lugar de duplicar manualmente una lista de rutas públicas, evitando desincronización si cambia `main.go`.
66. **Rechazo de claves YAML no-string (`map[any]any`) y resguardo de `:param` en Echo**: `validarNodosOpenAPI` detecta claves sin comillas (p. ej. `200:` en `responses:`) que pasarían por `map[any]any`, y `extraerRutasRouter` falla si alguna ruta parametrizada se registra solo como `{param}` literal sin formato `:param`.
67. **Normalización numérica `YAML` vs `JSON` (`aFloat64`) y validación estricta `30/30` en `openapi_test.go`**: `yaml.v3` decodifica enteros como `int` y decimales como `float64`, mientras `json.Unmarshal` usa `float64`; `aFloat64` unifica límites numéricos y `validarObjetoContraSchema` rechaza cualquier clave extra no documentada exigiendo `len(validadas) == 30` en respuestas reales.
68. **Job `docker-smoke` sin `SIGPIPE` bajo `set -euo pipefail` y prueba de `SIGTERM` en `.github/workflows/ci.yml`**: guardar salidas en `HEALTH_BODY`/`READY_BODY`/`CONTAINER_LOGS` antes de `grep -Fq` evita fallos `141`, y omitir `--rm` (limpiando con `trap`) permite comprobar `docker wait == 0` y el log de apagado limpio tras `docker stop`; en v1.0.31 (`4bd5a29`) superó CI real en `ubuntu-latest` (run `48527573369` en `1m12s`).
69. **Aislamiento de canal entre `Authorization: Bearer` y `X-API-Key` en `KeyAuthWithConfig`**: `Validator(key, c)` recibe el valor extraído sin indicar el header origen; `isBearerCredential` verifica las cabeceras `Authorization` (`Bearer ` case-insensitive) para rechazar JWTs enviados en `X-API-Key` manteniendo la compatibilidad dual cuando coexisten `API_KEY` y `JWT_SECRET`.
70. **Restricción estricta de algoritmo y claims en `parseAndValidateJWT`**: fijar `jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})`, `jwt.WithExpirationRequired()` y exigir `sub` y `role` no vacíos impide ataques `alg: none`, sustitución de algoritmo (`HS512`) y tokens anónimos sin trazabilidad.
71. **Precedencia de RBAC antes de `BodyLimit` y semántica `HEAD` en Echo**: ubicar el middleware RBAC entre `KeyAuth` y `BodyLimit` evita leer cuerpos grandes antes de devolver `403`, y la prueba `HEAD /pacientes` con `viewer` devuelve `405` (tras superar `401` y `403`) porque Echo registra solo `GET`.
72. **Observabilidad `WARN` para `403` sin fuga de tokens ni secretos**: `newRequestLoggerMiddleware` clasifica `status == 403` como `WARN`, mientras `auth_forbidden` registra únicamente `subject` y `role` extraídos de claims verificados.
73. **Paridad `403 Forbidden` obligatoria en las `27` rutas protegidas de OpenAPI**: `TestOpenAPIContratoParidadRouter` comprueba las mismas exenciones públicas con `JWTSecret` y exige `"401"` + `"403"` en cada operación no pública, validado además en runtime real dentro de `TestOpenAPIRespuestasHandlersContraSchemas`.
74. **Prevención de *algorithm confusion* (`HS256` vs `RS256`, `oct` JWKs y `kid` no-string) en `jwtValidator`**: limitar `WithValidMethods` no basta si coexisten claves HMAC y RSA; validar el tipo de firma en el `keyFunc` (`*jwt.SigningMethodHMAC` solo contra `hs256Secret`; `*jwt.SigningMethodRSA` solo contra PEM/JWKS), exigir `rawKID.(string)` no vacío y filtrar en `parseJWKToRSAPublicKey` claves no-RSA (`kty: "oct"` / `"EC"`), `use != "sig"` o `alg != "RS256"` cierra toda vía de sustitución de clave.
75. **Comportamiento *fail-closed* cuando `JWT_PUBLIC_KEY` o `JWKS_URL` son inválidos**: si un resolver normalizara un PEM corrupto o una URL insegura devolviendo cadena vacía, `newEchoWithConfig` desactivaría `KeyAuth`; mantener `jwtValidator.enabled = true` ante cualquier valor no vacío deja `validMethods` restringido/vacío y fuerza `401 Unauthorized` en todas las rutas protegidas.
76. **Rotación sin thrashing ni claves zombis en `jwksKeyStore`**: separar `refreshMu` (single-flight en arranque frío) de `mu` (`sync.RWMutex`), aplicar `jwksUnknownKIDCooldown = 30s` cuando la caché vigente no ha expirado, bloquear redirecciones HTTP (`ErrUseLastResponse`) con tope `1 MiB` y purgar claves expiradas en `recordFetchFailure` evita tanto DoS sobre el IdP como aceptación de claves revocadas tras caída de red.
77. **Rechazo de `http://` remoto en `JWKS_URL` y claves RSA `< 2048` bits**: `validateJWKSURL` restringe HTTP plano únicamente a loopback (`localhost`, `127.0.0.1`, `::1`) e impide credenciales embebidas para evitar MITM y SSRF, mientras `validateRSAPublicKey` bloquea claves débiles de 1024 bits.
78. **Sincronización completa de `docs/openapi.yaml` (`info.description` + `BearerAuth`)**: al agregar variables asimétricas y fail-closed, la auditoría read-only detectó que `info.description` seguía resumiendo solo `API_KEY` y `JWT_SECRET`, corrigiéndose antes de la verificación final sin añadir dependencias en `go.mod`.
79. **Registro de métricas HTTP para rechazos tempranos y panics recuperados**: invocar `metrics.recordHTTPStatus(v.Status)` dentro de `newRequestLoggerMiddleware` (`HandleError: true`) junto a `newMetricsInFlightMiddleware` garantiza contabilizar también códigos `401`, `403`, `413`, `429` y `500` antes de alcanzar handlers.
80. **Cero cardinalidad dinámica ni fugas PII en `serverMetrics` y `clinical_audit`**: usar `12` campos `atomic.Int64` fijos en lugar de mapas por URL impide ataques de memoria por rutas arbitarias, y limitar `newClinicalAuditMiddleware` a mutaciones `2xx` bajo `/pacientes*` registrando únicamente 9 metadatos (`subject`, `role`, `auth_method`, `method`, `path`, `route`, `status`, `remote_ip`, `request_id`) evita registrar cuerpos JSON, PII ni query strings.
81. **Protección e instanciación aislada de `GET /metrics`**: omitir `/metrics` en `isPublicAuthExempt` exige credencial válida (`401`/`403` si falla, `200` incluso para rol `viewer` de solo lectura para monitoreo seguro), mientras que instanciar `newServerMetrics()` dentro de `newEchoWithConfig` evita contaminación entre tests.
82. **Paridad `31/31` operaciones en `docs/openapi.yaml` y `openapi_test.go`**: añadir `GET /metrics` en `Sistema` sin `security: []` (heredando auth global con `200 text/plain`, `401`, `403`, `429`) mantiene las mismas 3 rutas públicas y eleva el contrato validado a `23` paths y `31` operaciones.
83. **Verificación previa del árbol real antes de redactar `docs/dossier-tecnico.md`**: inspeccionar `git ls-files` evitó inventar un frontend HTML5/JS Vanilla o manifiestos IaC de Cloud Run inexistentes en el repositorio, documentando en su lugar las interfaces preparadas (`CORS_ALLOWED_ORIGINS`, `PORT`, `TRUST_PROXY`, `Dockerfile`, OpenAPI `3.0.3`).
84. **Exactitud de ejemplos y constantes desde código en el dossier**: verificar `AddControl` (`control-1`), `NewMockPacienteRepository` (`paciente-101`), `CreateControlPaciente` (`IMC` `22.41` con `Altura 1.65`) y `readyCheckTimeout = 2 * time.Second` evitó inconsistencias en la documentación de referencia.
85. **Separación de `docs/dossier-tecnico.md` frente a `README.md` y Mermaid portable**: mantener `README.md` congelado como bitácora histórica preserva el esquema de `docs/organizacion-documentacion.md`, y usar etiquetas Mermaid entrecomilladas sin tags HTML evita fallos de renderizado.
86. **Contaminación de proyecto compartido y orden de inserción vs `__name__` en `repo_test.go`**: `newTestFirestoreRepo` usaba `"test-project"` fijo y dos tests (`TestFirestoreRepoCRUDYGetAllPaginado` y `TestFirestoreRepoSoftDeleteYRestore`) dependían de orden de inserción porque `fakeFirestoreServer.RunQuery` no ordenaba consultas sin `OrderBy`; alinear el fake a `sort.Strings(matched)` reprodujo `RED` localmente y llevó a `nextEmulatorProjectID()`, `assert.ElementsMatch` y cortes relativos sobre `todos`/`activos`.
87. **Contenedor oficial `google-cloud-cli:emulators` frente a `gcloud` `apt` y requisito de Java 21+**: en `ubuntu-24.04` el `gcloud` instalado vía `apt` bloquea `gcloud components install` y el emulador moderno requiere Java 21+; se verificó vía `gh api` sobre `GoogleCloudPlatform/cloud-sdk-docker` que `gcr.io/google.com/cloudsdktool/google-cloud-cli:emulators` ya trae `openjdk-25-jre-headless` y `cloud-firestore-emulator`, evitando acciones externas y avisos Node.js 20.
88. **Protección contra fallback silencioso a mock y `SIGPIPE` en shell CI**: dado que `main.go` cae a `mock` si falla Firestore, `firestore-emulator-smoke` verifica `"storage":"firestore"` en `/health` y `/ready`; además reemplaza `grep -q` en pipeline (`docker inspect`) y parseo por `sed` usando `jq -er` y here-strings (`<<<`) bajo `set -euo pipefail`.
89. **Aislamiento ODD de `Risk: item 5` y validación pendiente en Linux CI**: se separó `pkg/firestore/repo_test.go` (`3310f0e`) de `.github/workflows/ci.yml` (`e7d3325`); como en Windows local falta Docker daemon activo y JDK 21+ (`java` 17), la primera ejecución real contra el contenedor del emulador queda pendiente de confirmación en GitHub Actions tras el push.
90. **Compilación de archivo suelto `./main.go` frente a paquete `.` tras dividir `package main`**: al pasar `./main.go` en `ci.yml` (`49512782936`), Go omitió `auth_jwt.go` y `observability.go`; usar `.` compila el paquete completo (igual que `Dockerfile`) y evita el error incluso al añadir nuevos archivos en raíz.
91. **Inmutabilidad con `${BUILD_ID}` frente a `$COMMIT_SHA` vacío en `gcloud builds submit`**: en envíos manuales sin trigger Git, `$COMMIT_SHA` llega vacío; `${BUILD_ID}` garantiza tags válidos siempre, y ejecutar `docker-push` antes de `cloud-run-deploy` asegura disponibilidad previa de la imagen en Artifact Registry.
92. **Detección de enteros sin comillas en `substitutions` dentro de `cloudbuild_test.go`**: `yaml.v3` convierte silenciosamente enteros a `string` al decodificar en `map[string]string`, ocultando errores de esquema de Cloud Build; inspeccionar los tipos crudos en `rawTree` evita esa trampa en tests.
93. **Exclusión de `cloudbuild.yaml` en `.dockerignore` y verificación CLI offline**: excluir `cloudbuild.yaml` del contexto Docker preserva la caché de capas Go sin afectar a `go test ./...` fuera de Docker; los flags de `gcloud run deploy` se verificaron contra `gcloud run deploy --help` (`594.0.1`), quedando la corrida en GCP Cloud Build para entorno real con proyecto/Secret Manager.
94. **Monotonía matemática en histograma Prometheus sin mutex (`durationBuckets` exclusivos)**: incrementar solo el bucket que corresponde a la duración y sumar `cumulative` durante `renderPrometheus()` evita lecturas inconsistentes (`b[i] > b[i+1]` o `le="+Inf" != _count`) entre goroutines concurrentes sin bloquear peticiones HTTP.
95. **Nanosegundos `atomic.Int64` y formato `'f'` sin notación científica en `_sum`**: acumular `int64(d)` (con clamp `d < 0`) evita CAS flotantes, y `strconv.FormatFloat(sumSeconds, 'f', -1, 64)` evita exponentes como `5e-05` en latencias sub-milisegundo manteniendo compatibilidad Prometheus `0.0.4`.
96. **Captura de latencia única en `newRequestLoggerMiddleware` (`HandleError: true`)**: registrar `metrics.recordHTTPDuration(v.Latency)` junto a `recordHTTPStatus(v.Status)` garantiza medir también `401`, `403`, `413`, `429` y `500` sin añadir otro middleware ni duplicar `time.Since`.
97. **Alineación regional `us-central1` y limpieza AR/GCS para coste 0,00 € en GCP**: desplegar Cloud Run, Firestore Native `(default)` (`freeTier: true`), Artifact Registry y Secret Manager juntos en `us-central1` evita cargos de egress Cloud Run fuera de Norteamérica, conserva tráfico interno gratuito entre Cloud Run y Firestore, mantiene Artifact Registry bajo `0,5 GiB` mediante cleanup policy (`keepCount: 2` + `DELETE > 86400s`) y requiere limpiar el bucket `gs://<PROJECT_ID>_cloudbuild` multi-región `US`.
98. **Warning inicial de `--allow-unauthenticated` en Cloud Run durante `cloudbuild.yaml`**: en la creación inicial del servicio, `cloud-run-deploy` emitió `Setting IAM policy failed` dejando `allUsers` sin `roles/run.invoker` (`403` público); se resolvió con `gcloud run services add-iam-policy-binding ... --member="allUsers" --role="roles/run.invoker"`.
99. **Comillas de `--substitutions` y secretos sin `\r\n` desde PowerShell 5.1**: pasar `--substitutions=_A=1,_B=2` sin comillas en PowerShell divide en la coma; entrecomillar `"_REGION=...,_MAX_INSTANCES=..."` preserva la cadena completa, y subir secretos vía archivo UTF-8 sin BOM ni salto de línea impide que `\r\n` rompa `API_KEY`/`JWT_SECRET`.
100. **Proyecto GCP dedicado frente a reutilización y diagnóstico `ego-browser` vs `gcloud`**: al detectar sesiones Google distintas entre `ego-browser` y `gcloud` CLI, elegir la cuenta con facturación activa en `gcloud` permitió automatizar la provisión reproducible sin pasos manuales de navegador; crear `nutricontrol-api-dev` aislado (y excluir Redis/Cloud Armor/VPC/PITR/`min-instances >= 1`) garantiza la única base Firestore `(default)` gratuita por proyecto sin interferir con otros proyectos previos.

## 7. Convenciones de entrega

- Estilo: **Conventional Commits** (`feat:`, `fix:`, `refactor:`, `docs:`, `build:`, `chore:`).
- Antes de commitear: `go mod tidy`, `go build ./...`, `go vet ./...`, `go test ./...`.
