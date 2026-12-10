# AGENTS.md - NutriControl API Operational Context (ODD / Gentle Shell)

> Flujo ODD (Organic Driven Development): cambios emergen del código, no de specs rígidas previas. La especificación SDD antigua está archivada.

## Project Summary
NutriControl API proporciona endpoints para gestión de pacientes (Go + Echo v4). CRUD completo con persistencia Firestore, repositorio abstracto (`PacienteRepository`) y mock para desarrollo/test.

## Current Architecture
- **Language**: Go 1.26.1
- **Web Framework**: Echo v4.16.0
- **Structure**: Domain (`models/`) / HTTP (`handlers/`) / Adaptador (`pkg/firestore/`).
- **Persistence**: Firestore (`pkg/firestore/repo.go`, `paciente_repo.go`) con mock (`mock.go`).
- **State**: Persistencia operativa, servidor HTTP endurecido (`main.go`: `PORT`, `BODY_LIMIT`, `CORS_ALLOWED_ORIGINS`, `RATE_LIMIT_RPS`/`RATE_LIMIT_BURST` acotados a `100000` + `Retry-After` en `429`, `API_KEY` con digest `SHA-256`, `TRUST_PROXY`/`e.IPExtractor`, logging JSON `log/slog`, `strictJSONSerializer`, `RequestID`/`RequestLoggerWithConfig`/`RecoverWithConfig`/`CORS`/`RateLimiter`/`KeyAuth`/`BodyLimit`, timeouts, `graceful shutdown` con `main_test.go`), CRUD completo de pacientes y controles clínicos. Tests presentes (`main_test.go`, `handlers/`, `models/`, `pkg/firestore/`).
- **Cálculo de IMC y Altura**: campo `Altura` en `models.Paciente` (`alturaMinima = 0.30`, `alturaMaxima = 2.50` metros). Endpoints `GET /pacientes/imc/{id}` y `GET /pacientes/{id}/imc` calculan $IMC = peso / altura^2$ (redondeado a 2 decimales) y devuelven categorización OMS (Bajo peso, Normal, Sobrepeso, Obesidad). 404 si ID no existe; 400 si falta altura o peso inválido. Tests: `TestGetPacienteIMCOK`, `TestGetPacienteIMCRutasRegistradas`, `TestGetPacienteIMCNoEncontrado`, `TestGetPacienteIMCSinAltura`, `TestGetPacienteIMCClasificaciones`, `TestCreatePacienteAlturaValida`, `TestCreatePacienteAlturaFueraDeRango`, `TestPatchPacienteAltura`, `TestPatchPacienteAlturaInvalida`.
- **Mock**: `MockPacienteRepository` protege sus 13 métodos con `sync.RWMutex` (`RLock` en lecturas, `Lock` en escrituras), `getByIDLocked` (sin re-entrada en controles) y `clonarPaciente` (aislamiento de `DeletedAt *time.Time`). `Create` asigna `paciente-<n>` automáticamente cuando `p.ID` está vacío (`nextID` protegido bajo `Lock`), con seed inicial `"paciente-001"` y `"paciente-002"`, respetando el ID si ya viene. Test concurrente: `TestMockConcurrencia`.
- **Alta masiva (Batch)**: `POST /pacientes/batch` registra un lote de pacientes en una única operación atómica a nivel de validación (201 Created con lista de pacientes y sus IDs; 400 Bad Request si el lote está vacío o si algún elemento tiene datos inválidos, sin persistir nada). Tests: `TestCreatePacientesBatchOK`, `TestCreatePacientesBatchVacio`, `TestCreatePacientesBatchAtomicidadInvalido`, `TestCreatePacientesBatchJSONInvalido`, `TestCreatePacientesBatchRutaRegistrada`.
- **Filtro nombre y ordenamiento**: `GET /pacientes?nombre=&sort=&order=` filtra por coincidencia parcial y ordena por `nombre`, `edad`, `peso`, `porcentaje_grasa` en `asc`/`desc`.
- **Search y paginación**: `GET /pacientes/search` con filtros `nombre` (parcial, case-insensitive), `edad_min`/`edad_max`, `peso_min`/`peso_max`, `porcentaje_grasa_min`/`porcentaje_grasa_max`, ordenamiento `sort`/`order` y paginación `limit` (default 10) / `offset` (default 0) en memoria sobre `repo.GetAll`. Para listado escalable sin cargar toda la colección, `GET /pacientes/page?cursor=&limit=` (`default 10`, `maxPageLimit = 100`) delega en `repo.GetPage(ctx, limit, cursor)` usando `OrderBy(DocumentID, Asc)` + `StartAfter` en Firestore (lotes `limit+1` filtrando `DeletedAt != nil`, sin índices compuestos). Tests: `TestMockGetPage`, `TestFirestoreRepoGetPage`, `TestGetPacientesPageOK`, `TestGetPacientesPageLimitesYCursorInvalido`.
- **Export CSV**: `GET /pacientes/export` descarga el listado completo en formato CSV compatible con RFC 4180 (`attachment; filename="pacientes.csv"`, columnas `id,nombre,edad,peso,porcentaje_grasa,notas,altura`). `GET /pacientes/{id}/controles/export` exporta controles clínicos del paciente activo (`attachment; filename="controles.csv"`) con soporte de `?desde=&hasta=`. Tests: `TestExportPacientesCSVOK`, `TestExportPacientesCSVVacio`, `TestExportPacientesCSVRutaRegistrada`, `TestExportControlesPacienteCSVOK`, `TestExportControlesPacienteCSVFiltroFechasYVacios`, `TestExportControlesPacienteCSVNoEncontradoYSoftDeleted`.
- **Stats**: `GET /pacientes/stats` devuelve resumen de solo lectura: `total`, `edad_promedio`, `peso_promedio`, `porcentaje_grasa_promedio`, `edades[]`, `pesos[]`.
- **Reporte analítico**: `GET /pacientes/reporte` (`ReportePacientes`) agrega el padrón completo (`repo.GetAll(ctx, 0, 0)`) por rangos etarios (`menores` <18, `adultos` 18–65, `mayores` >65), clasificación OMS de IMC (`bajo_peso`, `normal`, `sobrepeso`, `obesidad`, `sin_datos`) y promedios redondeados a 2 decimales (`edad`, `peso`, `porcentaje_grasa`, `imc`). Tests: `TestReportePacientesOK`, `TestReportePacientesVacio`, `TestReportePacientesRutaRegistrada`.
- **Count**: `GET /pacientes/count` devuelve `{"total": <n>}` consultando `repo.GetAll(ctx, 0, 0)`. Tests: `TestCountPacientesOK`, `TestCountPacientesVacio`.
- **Health y Readiness**: `GET /health` devuelve `{"status": "ok", "storage": "mock"|"firestore"}` (`TestHealthCheckOK`). `GET /ready` (`ReadyCheck`, timeout `2s`) verifica conectividad real mediante `ReadinessChecker.Ping` (fallback `repo.GetPage`), respondiendo `200` `{"status": "ready", ...}` o `503` `{"status": "not_ready", ...}`, exento solo en `GET` junto a `/health`. Tests: `TestReadyCheckOKYErrores`, `TestNewEchoReadyCheck503YLogging`.
- **Filtro por edad exacta**: `GET /pacientes/edad/{edad}` devuelve lista de pacientes cuya edad coincida exactamente (200 con lista vacía si no hay coincidencia; 400 si `edad` no es numérico). Tests: `TestGetPacientesPorEdadOK`, `TestGetPacientesPorEdadVacio`, `TestGetPacientesPorEdadInvalida`.
- **PUT validado**: `PUT /pacientes/{id}` actualiza paciente existente con validación (`nombre` requerido, `edad` entre 1 y 120, `peso` > 0 y <= 500, `porcentaje_grasa` entre 0 y 100 → 400; ID inexistente → 404). El nombre se normaliza (trim + capitalización) antes de guardar. Tests: `TestUpdatePacienteOK`, `TestUpdatePacienteNoEncontrado`, `TestUpdatePacienteEdadInvalida`, `TestUpdatePacientePesoInvalido`, `TestUpdatePacientePorcentajeGrasaFueraDeRango`, `TestCreatePacienteEdadFueraDeRango`, `TestCreatePacientePesoFueraDeRango`, `TestCreatePacientePorcentajeGrasaFueraDeRango`, `TestCreatePacienteNombreConEspaciosSeNormaliza`, `TestCreatePacienteNombreSoloEspacios`.
- **PATCH parcial**: `PATCH /pacientes/{id}` actualiza solo los campos enviados (nombre, edad, peso, altura, porcentaje_grasa, notas) con validación estricta de tipos JSON (rechaza `null`, decimales en `edad`, `NaN`/`Inf` y tipos erróneos → 400). Valida `nombre` no vacío, `edad` 1–120, `peso` > 0 y <= 500, `altura` 0.30–2.50 m y `porcentaje_grasa` 0–100 cuando se envían (400); ID inexistente → 404. El nombre se normaliza cuando se envía. Tests: `TestPatchPacienteOK`, `TestPatchPacienteSoloPeso`, `TestPatchPacienteNoEncontrado`, `TestPatchPacienteEdadInvalida`, `TestPatchPacienteValidacionesExtra`, `TestPatchPacienteTiposInvalidos`.
- **DELETE lógico, inactivos y restauración**: `DELETE /pacientes/{id}` aplica soft delete marcando `DeletedAt` (`204 No Content` si estaba activo; `404` si no existe o ya fue dado de baja). `GetAll`, `GetByID` y `Update` excluyen registros con `DeletedAt != nil`. `GET /pacientes/inactivos` lista dados de baja y `POST /pacientes/{id}/restore` reactiva un paciente (`200 OK` / `404`). Tests: `TestDeletePacienteOK`, `TestDeletePacienteNoEncontrado`, `TestSoftDeleteExcluyeDeListadosYEndpoints`, `TestGetPacientesInactivosOK`, `TestRestorePacienteOK`, `TestRestorePacienteErrores`.
- **Controles clínicos**: `models.ControlClinico` (`id`, `paciente_id`, `fecha`, `peso`, `porcentaje_grasa`, `imc`, `notas`). `POST /pacientes/{id}/controles` valida paciente activo (`404`), peso y porcentaje de grasa (`400`), asigna fecha UTC por defecto y calcula `IMC` si `Altura > 0` (`201 Created`). `GET /pacientes/{id}/controles` devuelve historial ordenado cronológicamente por `Fecha` ascendente con filtrado opcional `?desde=&hasta=` (`YYYY-MM-DD` o `RFC3339`) y paginación `?limit=&offset=` (default `10`/`0`). `GET /pacientes/{id}/controles/ultimo` devuelve el control cronológicamente más reciente (`200 OK` / `404` si no hay paciente o controles). `GET /pacientes/{id}/controles/{controlId}` devuelve un control puntual (`200 OK` / `404`), `PUT /pacientes/{id}/controles/{controlId}` lo reemplaza recalculando `IMC` y preservando `Fecha` si se omite (`200 OK` / `400` / `404`), `PATCH /pacientes/{id}/controles/{controlId}` actualiza solo los campos enviados con validación estricta de tipos y recálculo de `IMC` (`200 OK` / `400` / `404`), y `DELETE /pacientes/{id}/controles/{controlId}` lo elimina (`204 No Content` / `404`). `GET /pacientes/{id}/controles/resumen` devuelve `ResumenControles` con totales, fechas extremas y deltas (`delta_peso`, `delta_porcentaje_grasa`, `delta_imc`) redondeados a 2 decimales, soportando filtrado opcional `?desde=&hasta=` (`YYYY-MM-DD` o `RFC3339`) vía `obtenerControlesFiltrados`. Tests: `TestCreateControlPacienteOK`, `TestCreateControlPacienteValidaciones`, `TestGetControlesPacienteOK`, `TestControlesPacienteNoEncontradoYSoftDeleted`, `TestGetControlesPacienteFiltroFechas`, `TestGetControlesPacienteFiltroFechasInvalidas`, `TestGetControlesPacientePaginacion`, `TestGetResumenControlesPacienteOK`, `TestGetResumenControlesPacienteSinControlesYUnControl`, `TestGetResumenControlesPacienteNoEncontradoYSoftDeleted`, `TestGetResumenControlesPacienteFiltroFechas`, `TestGetResumenControlesPacienteFiltroFechasInvalidas`, `TestUpdateControlPacienteOK`, `TestUpdateControlPacienteErrores`, `TestDeleteControlPacienteOK`, `TestDeleteControlPacienteErrores`, `TestGetControlPacienteByIDOK`, `TestGetControlPacienteByIDErrores`, `TestPatchControlPacienteOK`, `TestPatchControlPacienteErrores`, `TestGetUltimoControlPacienteOK`, `TestGetUltimoControlPacienteErrores`.
- **Cobertura Firestore real, CI, contenedor y contrato OpenAPI**: `pkg/firestore/repo_test.go` ejercita `PacienteFirestoreRepo` mediante `*firestore.Client` sobre servidor gRPC in-process (`firestorepb`) o `FIRESTORE_EMULATOR_HOST`. Tests: `TestFirestoreRepoCRUDYGetAllPaginado`, `TestFirestoreRepoSoftDeleteYRestore`, `TestFirestoreRepoControlesClinicos`, `TestFirestoreRepoUpdateYDeleteControl`, `TestFirestoreRepoGetControlByID`, `TestFirestoreRepoGetPage`, `TestFirestoreRepoPing`. `.github/workflows/ci.yml` (`actions/checkout@v7` y `actions/setup-go@v7`, Node.js 24) ejecuta `go vet`, `go test -race -cover -count=1 ./...`, `go build ./...` y el job `docker-smoke` (`Dockerfile` + smoke HTTP + graceful shutdown `SIGTERM`) en `ubuntu-latest` (validado en verde sin avisos Node 20 en runs `44898033376`, `45597881616`, `45799288074`, `45982386942`, `46133299193`, `46442775688`, `46647487239`, `46864086014`, `47103824268`, `47329739598`, `47847782005` y `48282790390`). `Dockerfile` multi-stage (`golang:1.26-alpine` → `gcr.io/distroless/static-debian12:nonroot`, `CGO_ENABLED=0`, `PORT=8080`) + `.dockerignore` listos para despliegue. `RATE_LIMIT_RPS`/`RATE_LIMIT_BURST` activan rate limiting opcional por IP (`RateLimiterMemoryStore` con `Retry-After` en `429`), `TRUST_PROXY` selecciona `e.IPExtractor` (`ExtractIPDirect` por defecto) y `API_KEY` activa autenticación opcional (`KeyAuthWithConfig` + `SHA-256`) con observabilidad JSON vía `log/slog` en `main.go`. Especificación estática **OpenAPI `3.0.3`** en `docs/openapi.yaml` (30 operaciones, 22 paths, cero deps de runtime), cuya paridad 1:1 contra `e.Routes()`, `KeyAuth` y payloads/cabeceras reales de respuesta se valida automáticamente en `openapi_test.go` (`TestOpenAPIContratoParidadRouter`, `TestValidarContratoOpenAPIErrores`, `TestValidarSchemaJSONErrores`, `TestOpenAPIRespuestasHandlersContraSchemas`).

## Key Commands
```bash
# Run the API server
go run ./...

# Test
go test ./...

# Build
go build -o nutricontrol.exe ./main.go
```

## Project structure
```
./main.go           # Entry point and server setup
./openapi_test.go   # Automated OpenAPI 3.0.3 <-> Echo router & payload schema tests
./Dockerfile        # Multi-stage container build (golang:1.26-alpine -> distroless:nonroot)
./.dockerignore     # Build context exclusions (.git, docs, odd, binaries)
./handlers/         # HTTP handlers and routes
./models/           # Domain models
./pkg/firestore/    # Firestore adapter (repo + mock)
./go.mod           # Dependencies
./PROJECT_INDEX.md  # Navigation, commands, and current state
./AGENTS.md         # THIS file
./plan.md           # Next sessions technical roadmap
./docs/constitution.md   # Non-negotiable principles
./docs/openapi.yaml      # Static OpenAPI 3.0.3 API specification
./odd/task/estado-actual-proyecto.md  # Single ODD state definition
```

## Established Conventions
- **Code Structure**: Domain (`models/`) / Presentation (`handlers/`) / Adapter (`pkg/firestore/`).
- **JSON Tags**: Struct fields include `json:"field_name"` annotations (`models/paciente.go`).
- **Error Handling**: Basic HTTP error responses with JSON bodies (`handlers/paciente.go`).
- **Mocking**: Mock repository (`pkg/firestore/mock.go`) + Firestore real (`pkg/firestore/repo.go`).
- **Inyección**: Repositorio por argumento a handlers (`SetupRoutes`).
- **Commit Style**: Conventional commits.
- **ODD**: Trabajo small inline sin documentos de feature; trabajo large con `odd/tasks/<feature>.md` + espejo en Engram.

## Boundaries (No-touch zones without explicit permission)
- **Data Persistence**: `pkg/firestore/` es la capa de persistencia activa; no crear `data/`, `db/`, `storage/` sin acuerdo.
- **Testing Strategy**: Tests existentes (`main_test.go`, `openapi_test.go`, `handlers/paciente_test.go`, `models/paciente_test.go`, `pkg/firestore/*_test.go`). Nuevos tests deben seguir Go (`testing` + `testify`).
- **API Documentation**: Especificación estática OpenAPI 3.0.3 en `docs/openapi.yaml` (cero dependencias de runtime; validada contra `e.Routes()` en `openapi_test.go`); contratos en código por archivo (`handlers/paciente.go`, `main.go`).
- **Configuration**: No `.env` estructurado aún (`main.go` lee env vars directa).