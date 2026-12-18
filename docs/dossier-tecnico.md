# NutriControl API — Arquitectura y Dossier Técnico

Backend REST stateless escrito en **Go 1.26.1** con **Echo v4.16.0** para la gestión clínica de pacientes, cálculo antropométrico (IMC OMS), historial de controles evolutivos y exportación tabular (CSV RFC 4180). Implementa una **Arquitectura Hexagonal (Puertos y Adaptadores) minimalista** con persistencia intercambiable entre **Google Cloud Firestore** y un **repositorio concurrente en memoria**, empaquetado en imagen **Docker multi-stage (`distroless:nonroot`)** listo para ejecutarse en **Google Cloud Run**.

> **Alcance verificado del repositorio (estado v1.0.39, 160 tests top-level):** este repositorio contiene el servicio backend REST API, su suite de contratos/pruebas, el workflow CI (`.github/workflows/ci.yml`) y el pipeline de entrega Cloud Build → Artifact Registry / Cloud Run (`cloudbuild.yaml`, validado en GCP real `nutricontrol-api-dev` `us-central1`). No incluye código frontend (`HTML5`/`CSS3`/`JavaScript`) ni módulos Terraform; la capa cliente desacoplada se documenta sobre los puntos de integración reales expuestos por el código (`CORS`, OpenAPI `3.0.3`, `PORT`, `TRUST_PROXY`, sondas HTTP, `Dockerfile` y `cloudbuild.yaml`).

---

## 1. Visión General y Arquitectura del Sistema

### Propósito y flujo de datos end-to-end

NutriControl API resuelve el registro de pacientes nutricionales (`Paciente`), su baja lógica y restauración (`DeletedAt`), el cálculo de IMC según criterios OMS, el seguimiento cronológico de controles evolutivos (`ControlClinico` en subcolección) y la analítica agregada (`stats`, `reporte`, `resumen`, `export` CSV).

Cada petición sigue un flujo determinista y sin estado compartido en disco:

1. **Entrada HTTP y endurecimiento perimetral (`main.go`):** extracción segura de IP (`TRUST_PROXY`), trazabilidad con `X-Request-Id`, conteo de peticiones activas (`in_flight`), logging JSON estructurado sin query strings ni secretos (`log/slog`), recuperación de *panics*, `CORS` opt-in para clientes web externos, `RateLimiter` por IP con `Retry-After` en `429`, autenticación opcional (`API_KEY` SHA-256 y/o JWT `HS256`/`RS256`/JWKS) con RBAC `403`, límite de payload (`BODY_LIMIT`) y auditoría clínica (`clinical_audit`) en mutaciones `2xx`.
2. **Orquestación de casos de uso (`handlers/paciente.go`):** los handlers reciben `firestore.PacienteRepository` por argumento, normalizan nombres y validan cotas clínicas (`edad`, `peso`, `porcentaje_grasa`, `altura`), calculan indicadores derivados y propagan `c.Request().Context()` hacia el repositorio.
3. **Persistencia desacoplada (`pkg/firestore/`):** al arrancar (`main.go`), según `NUTRICONTROL_USE_MOCK=true` o la presencia de `GCP_PROJECT_ID`, se inyecta `MockPacienteRepository` (desarrollo/testing sin credenciales GCP) o `PacienteFirestoreRepo` (`cloud.google.com/go/firestore` v1.28.0 contra Cloud Firestore o `FIRESTORE_EMULATOR_HOST`).

### Diagrama de arquitectura

```mermaid
flowchart LR
    UI["Cliente HTTP / SPA externa (fuera del repo)"] -->|"HTTPS JSON / CSV"| CloudRun
    subgraph CloudRun["Google Cloud Run - Contenedor Distroless stateless"]
        MW["Cadena HTTP Echo v4 (main.go, auth_jwt.go, observability.go)"]
        Handlers["handlers/ (Validación clínica, IMC OMS, CSV, /health, /ready)"]
        Port["pkg/firestore/PacienteRepository (Puerto) + ReadinessChecker"]
        Domain["models/ (Dominio puro: Paciente, ControlClinico)"]
        Mock["pkg/firestore/MockPacienteRepository (Memoria + RWMutex)"]
        FSAdapter["pkg/firestore/PacienteFirestoreRepo (SDK v1.28.0)"]
        MW --> Handlers
        Handlers -->|"Usa interfaz"| Port
        Handlers -->|"Usa entidades"| Domain
        Port -.->|"Mock local / test"| Mock
        Port -.->|"Producción / Emulator"| FSAdapter
    end
    FSAdapter -->|"gRPC TLS / Emulator"| GCPFS[("Cloud Firestore: pacientes y subcolección controles")]
```

### Estructura de directorios

```text
NutriControl-API/
├── main.go                          # Wiring HTTP, middlewares, timeouts, loadServerConfig y graceful shutdown
├── auth_jwt.go                      # Validación JWT HS256/RS256, parser PEM/JWKS RFC 7517, caché TTL y RBAC 403
├── observability.go                 # Auditoría clínica PII-free (clinical_audit) y métricas Prometheus /metrics
├── handlers/
│   ├── paciente.go                  # Handlers HTTP, validación clínica, IMC, reportes, CSV y SetupRoutes
│   └── paciente_test.go             # Pruebas unitarias e HTTP de endpoints clínicos y de sistema
├── models/
│   ├── paciente.go                  # Entidades de dominio puras (Paciente y ControlClinico) sin deps externas
│   └── paciente_test.go             # Verificación de serialización y tags JSON
├── pkg/
│   └── firestore/
│       ├── paciente_repo.go         # Puertos de salida: PacienteRepository, ReadinessChecker y ErrControlNoEncontrado
│       ├── repo.go                  # Adaptador Google Cloud Firestore (CRUD, StartAfter, Ping y controles)
│       ├── mock.go                  # Adaptador concurrente en memoria (sync.RWMutex + clonación defensiva)
│       ├── mock_test.go             # Pruebas unitarias y de concurrencia del repositorio mock
│       └── repo_test.go             # Pruebas contra *firestore.Client real vía servidor gRPC in-process / Emulator
├── docs/
│   ├── openapi.yaml                 # Contrato estático OpenAPI 3.0.3 (23 paths, 31 operaciones)
│   ├── dossier-tecnico.md           # Este documento de arquitectura y defensa técnica
│   ├── constitution.md              # Principios arquitectónicos del proyecto
│   ├── arquitectura-y-defensa.md    # Decisiones técnicas y guía Q&A
│   ├── organizacion-documentacion.md# Mapa y reglas documentales ODD
│   └── CHANGELOG.md                 # Historial de versiones y dificultades resueltas
├── main_test.go                     # Tests de arranque, CORS, RateLimit, API_KEY, JWT HS256, 413 y shutdown
├── auth_jwt_test.go                 # Tests de PEM RSA, JWKS, rotación de kid, anti-DoS, alg confusion y fail-closed
├── observability_test.go            # Tests de concurrencia en métricas, /metrics protegido y auditoría sin PII
├── openapi_test.go                  # Validación automática de paridad OpenAPI <-> router y payloads JSON reales
├── cloudbuild.yaml                  # Pipeline Cloud Build: go vet/test, docker build/push y gcloud run deploy
├── cloudbuild_test.go               # Validación YAML estática de cloudbuild.yaml, sustituciones y sondas
├── Dockerfile                       # Build multi-etapa: golang:1.26-alpine -> distroless/static-debian12:nonroot
├── .dockerignore                    # Exclusión de docs, .git, binarios, cloudbuild.yaml y archivos no-runtime
├── .github/workflows/ci.yml         # Pipeline CI: go vet, go test -race -cover, go build, docker-smoke y firestore-emulator-smoke
└── go.mod / go.sum                  # Dependencias mínimas del módulo `nutricontrol` (Go 1.26.1)
```

---

## 2. Implementación Técnica por Tecnología (Criterio de Ingeniería)

### Backend en Go 1.26 + Echo v4.16.0

* **Enrutamiento y prevención de colisiones (`handlers/paciente.go`):**
  Echo v4 utiliza un árbol radix que espera `:param` (`{param}` se interpreta como literal estático). En `SetupRoutes`, las rutas parametrizadas registran `:id`, `:edad` y `:controlId` junto con alias `{id}`/`{edad}`/`{controlId}` heredados; `extraerRutasRouter` en `openapi_test.go` verifica que ninguna ruta quede solo con llaves literales. Las rutas estáticas (`/pacientes/search`, `/pacientes/page`, `/pacientes/stats`, `/pacientes/reporte`, `/pacientes/count`, `/pacientes/export`, `/pacientes/inactivos`, `/controles/resumen`, `/controles/export`, `/controles/ultimo`) se declaran **antes** que `/pacientes/:id` y `/controles/:controlId` para impedir que el router capture segmentos reservados como identificadores.
* **Orden estricto de middlewares (`newEchoWithConfig` en `main.go`):**
  `IPExtractor` → `RequestID` → `MetricsInFlight` → `RequestLoggerWithConfig` → `RecoverWithConfig` → `CORSWithConfig` *(opcional)* → `RateLimiterWithConfig` *(opcional)* → `KeyAuthWithConfig` *(opcional)* → `RBAC 403` *(opcional)* → `BodyLimit` → `ClinicalAudit`.
  * **Por qué ese orden:** situar `RequestLoggerWithConfig` (con `HandleError: true`) en la capa exterior asegura registrar y contabilizar rechazos tempranos (`401`, `403`, `413`, `429`) y panics (`500`). Ubicar `CORS` antes de `RateLimiter`/`KeyAuth` conserva `Access-Control-Allow-Origin` en respuestas de error `429`/`401`/`403`. Ejecutar `RateLimiter`, autenticación y RBAC **antes** de `BodyLimit` evita leer cuerpos grandes en memoria cuando el cliente carece de credenciales, rol o cuota.
* **Serialización y validación estricta de JSON (`main.go` y `handlers/paciente.go`):**
  * `strictJSONSerializer` y `bindJSONStrict` leen la petición completa con `io.ReadAll` antes de ejecutar `json.Unmarshal`. En `encoding/json` de Go `<= 1.26`, `json.Decoder` escanea el buffer antes de comprobar errores del lector subyacente y puede descartar `echo.ErrStatusRequestEntityTooLarge` si el objeto JSON cierra dentro de la primera lectura; leer el stream completo antes de parsear garantiza la devolución real de `413`.
  * `PATCH /pacientes/:id` y `PATCH /pacientes/:id/controles/:controlId` deserializan sobre `map[string]any` (`leerBodyPatchJSON`) en lugar del struct del modelo para distinguir entre campo omitido y valor cero explícito (`0`, `""`, `null`), validando tipos con `extraerStringJSON`, `extraerFloatJSON`, rechazo de `NaN`/`Inf` y enteros estrictos para `edad`.
* **Seguridad HTTP, JWT y RBAC (`main.go` + `auth_jwt.go`):**
  * `API_KEY` precalcula un digest `SHA-256` en arranque y valida mediante `subtle.ConstantTimeCompare`, evitando filtraciones por longitud de clave.
  * `JWT_SECRET` (`HS256`) y `JWT_PUBLIC_KEY` / `JWKS_URL` (`RS256` implementado íntegramente con Go stdlib + `golang-jwt/jwt/v5`) aíslan familias criptográficas dentro de `jwtValidator` (`jwt.WithValidMethods` + comprobación de tipo `*jwt.SigningMethodHMAC` vs `*jwt.SigningMethodRSA` en el `keyFunc` + validación de cabecera `kid` string no vacía), exigiendo `exp`, `sub`, `role` (`viewer`, `nutricionista`, `admin`) y opcionalmente `iss`/`aud` (`JWT_ISSUER`/`JWT_AUDIENCE`).
  * `isBearerCredential` restringe los JWT exclusivamente a `Authorization: Bearer <token>`, impidiendo que `X-API-Key` acepte JWTs en convivencia. Si `JWT_PUBLIC_KEY` (PEM RSA `< 2048` bits o inválido) o `JWKS_URL` (no HTTPS remoto o formato inválido) fallan, `jwtValidator` conserva `enabled = true` para responder **fail-closed (`401`)** en lugar de deshabilitar la protección.
* **Manejo de errores, `context.Context` y concurrencia:**
  * Los errores de negocio y seguridad responden `{"error": "..."}` (`400`, `401`, `403`, `404`, `429`, `500`), reservando el mensaje estándar de Echo para `413` y el payload diagnóstico seguro para `503` en `/ready`.
  * Todos los handlers propagan `c.Request().Context()` hacia el repositorio; `ReadyCheck` acota su sonda a `readyCheckTimeout = 2 * time.Second` mediante `context.WithTimeout`.
  * `jwksKeyStore` coordina `refreshMu` (single-flight) y `sync.RWMutex` con cooldown de `30s` ante `kid` desconocidos; `MockPacienteRepository` protege sus `13` métodos con `sync.RWMutex` y clonación defensiva (`clonarPaciente`); `serverMetrics` utiliza `12` contadores `atomic.Int64` lock-free más el histograma de latencia HTTP (`durationBuckets` de 12 buckets exclusivos acumulados al serializar y `durationSumNs`) sin mutexes ni mapas dinámicos; y `serve` ejecuta apagado ordenado en `10s` ante `SIGINT`/`SIGTERM`.

### Persistencia NoSQL con Google Cloud Firestore

* **Modelo documental (`models/paciente.go` y `pkg/firestore/repo.go`):**
  * Colección raíz `pacientes`: almacena `Paciente` (`Nombre`, `Edad`, `Peso`, `Altura`, `PorcentajeGrasa`, `Notas`, `DeletedAt *time.Time`) usando IDs autogenerados por `r.col.Add(ctx, p)`.
  * Subcolección `pacientes/{pacienteID}/controles`: almacena registros `ControlClinico` (`PacienteID`, `Fecha`, `Peso`, `PorcentajeGrasa`, `IMC`, `Notas`). Separarlos en subcolección evita hacer crecer ilimitadamente el documento padre `Paciente` y permite consultar o mutar controles de forma aislada.
* **Decisiones clave sobre Firestore:**
  * **Soft delete compatible hacia atrás (`DeletedAt *time.Time`):** un booleano (`Activo bool`) ocultaría documentos históricos o literales de test cuyo zero-value es `false`. Además, `Delete` y `Restore` usan `docRef.Set(ctx, p)` sobre el struct leído porque `models.Paciente` solo define tags `json:` (sin tags `firestore:`), preservando los nombres de campo Go exactos usados en `Create` y `Update`.
  * **Paginación sin índices compuestos (`GetPage`):** itera lotes de tamaño `limit + 1` ordenados por `firestore.DocumentID` ascendente (`__name__`) con `StartAfter(scanCursor)`, descartando registros con `DeletedAt != nil`. Evita requerir índices compuestos, evita perder documentos antiguos sin campo `DeletedAt` y garantiza que `next_cursor` solo se emita si realmente existen registros activos posteriores.
  * **Separación `404` / `500` y sonda ligera:** `obtenerControlExistente` traduce `codes.NotFound` o `!doc.Exists()` en `firestore.ErrControlNoEncontrado` para que el handler emita `404` sin ocultar errores de red/permisos tras falsos not-found. `Ping(ctx)` consulta `r.col.Select(firestore.DocumentID).Limit(1).Documents(ctx)` con `defer iter.Stop()` para verificar conectividad real sin transferir payload de documentos ni fugar streams gRPC.
  * **Inicialización adaptativa (`NewPacienteFirestoreRepo`):** solo añade `option.WithEndpoint("firestore.googleapis.com:443")` cuando `FIRESTORE_EMULATOR_HOST` está vacío, permitiendo ejecutar el cliente real contra producción (ADC), el emulador de Firestore o el servidor gRPC `firestorepb` in-process utilizado en `pkg/firestore/repo_test.go`.

### Integración con Frontend Web Desacoplado *(No incluido en este repositorio)*

* **Realidad del repositorio:** no existen archivos HTML5, CSS3, JavaScript ni carpetas de recursos estáticos en el proyecto. NutriControl API actúa como servicio headless puro.
* **Capacidades preparadas para consumo desde una SPA externa (p. ej. JS Vanilla + `Fetch API`):**
  * **CORS configurable (`CORS_ALLOWED_ORIGINS`):** habilita orígenes explícitos separados por coma para `GET, POST, PUT, PATCH, DELETE, OPTIONS` con cabeceras `Origin, Content-Type, Accept, Authorization, X-API-Key, X-Request-Id` y `AllowCredentials: false` (pensado para tokens Bearer/API Key por cabecera).
  * **Cursor en JSON estándar (`GET /pacientes/page`):** expone `{"items": [...], "next_cursor": "..."}` en el cuerpo de respuesta, evitando depender de cabeceras custom o `ExposeHeaders` en preflights CORS.
  * **Exportación tabular y contrato OpenAPI:** `/pacientes/export` y `/pacientes/{id}/controles/export` entregan `text/csv; charset=utf-8` listo para descarga directa, y `docs/openapi.yaml` detalla esquemas y errores tipados (`ErrorResponse` vs `EchoMessageError`).

### Contenerización Optimizada con Docker (Multi-Stage)

El archivo `Dockerfile` genera una imagen mínima (~22 MB) orientada a contenedores serverless:

1. **Contexto limpio (`.dockerignore`):** excluye `.git/`, `.github/`, `docs/`, `odd/`, `specs/`, `*.md`, `todo` y binarios locales (`*.exe`, `*.dll`), evitando invalidar la caché de compilación al editar documentación.
2. **Etapa `builder` (`golang:1.26-alpine`):** copia `go.mod` y `go.sum` para cachear `go mod download`, luego compila un binario completamente estático con `CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/nutricontrol .` (sin `libc` y sin tablas de símbolos o rutas locales).
3. **Etapa `runtime` (`gcr.io/distroless/static-debian12:nonroot`):** frente a `scratch`, incluye certificados CA raíz necesarios para TLS hacia Cloud Firestore (gRPC) y endpoints HTTPS `JWKS_URL`, manteniendo ejecución no privilegiada (`USER nonroot:nonroot`) sin shell ni herramientas del sistema operativo.
4. **Cierre ordenado en contenedor:** `ENTRYPOINT ["/nutricontrol"]` en forma *exec* garantiza la entrega directa de `SIGTERM` a `signal.NotifyContext` en `main.go` (validado en CI con `docker stop -t 5` y `docker wait == 0`).

### Infraestructura Serverless en GCP (Artifact Registry y Cloud Run — Arquitectura Lista para Despliegue)

* **Diseño adaptado a instancias efímeras y escalado a cero:**
  * Binario **stateless**: cero dependencias de sistema de archivos local; persistencia delegada en Cloud Firestore.
  * **Puerto dinámico:** `resolveAddr(os.Getenv("PORT"))` normaliza `"8080"` o `":8080"` conforme al contrato de Cloud Run.
  * **Extracción de IP real tras balanceador (`TRUST_PROXY=true`):** cambia `e.IPExtractor` de `ExtractIPDirect()` (seguro por defecto) a `ExtractIPFromXFFHeader` confiando en `Loopback`, `LinkLocal` y redes privadas, evitando que el rate limiter agrupe a todos los usuarios bajo la IP interna del proxy de Google.
  * **Sondas y IAM:** `/health` (liveness) y `/ready` (readiness con timeout `2s`) permiten configurar *healthchecks* diferenciados, y el SDK de Firestore consume automáticamente *Application Default Credentials* (ADC) de la Service Account de Cloud Run al definir `GCP_PROJECT_ID`.
* **Matiz arquitectónico en escala horizontal:** `RateLimiterMemoryStore` y la caché `jwksKeyStore` operan en memoria por instancia; en Cloud Run con múltiples réplicas simultáneas, las cuotas de tasa son locales por contenedor salvo que se deleguen a Cloud Armor o a un almacén compartido (Redis).

---

## 3. Referencia de la API REST

El contrato OpenAPI `3.0.3` completo vive en `docs/openapi.yaml` (`23` paths y `31` operaciones verificadas automáticamente en `openapi_test.go`, con alias `:param` y `{param}` equivalentes en Echo).

### Resumen de endpoints

| Método | Ruta | Descripción funcional | Auth / RBAC (si está activo) | Códigos HTTP |
|---|---|---|---|---|
| `GET` | `/` | Estado básico en texto plano (`API NutriControl Operativa`) | Pública (sujeta a RateLimit) | `200`, `429` |
| `GET` | `/health` | Liveness probe (`status`, `storage`) | Pública (exenta de Auth y RateLimit) | `200` |
| `GET` | `/ready` | Readiness probe real con timeout `2s` (`Ping`) | Pública (exenta de Auth y RateLimit) | `200`, `503` |
| `GET` | `/metrics` | Métricas operativas Prometheus `0.0.4` (`12` contadores + histograma `nutricontrol_http_request_duration_seconds` con atómicos fijos) | Protegida (`API_KEY` o JWT `viewer`/`nutricionista`/`admin`) | `200`, `401`, `403`, `429` |
| `GET` | `/pacientes` | Lista pacientes activos (`?nombre=&sort=&order=&limit=&offset=`) | Protegida (`GET`) | `200`, `401`, `403`, `429`, `500` |
| `POST` | `/pacientes` | Crea paciente activo normalizando nombre | Protegida (`nutricionista`, `admin`, `API_KEY`) | `201`, `400`, `401`, `403`, `413`, `429`, `500` |
| `POST` | `/pacientes/batch` | Alta masiva atómica a nivel de validación | Protegida (`nutricionista`, `admin`, `API_KEY`) | `201`, `400`, `401`, `403`, `413`, `429`, `500` |
| `GET` | `/pacientes/page` | Paginación por cursor `StartAfter` (`?cursor=&limit=`, máx `100`) | Protegida (`GET`) | `200`, `400`, `401`, `403`, `429`, `500` |
| `GET` | `/pacientes/search` | Búsqueda combinada (`nombre`, `edad_*`, `peso_*`, `porcentaje_grasa_*`, orden y paginación) | Protegida (`GET`) | `200`, `401`, `403`, `429`, `500` |
| `GET` | `/pacientes/stats` | Resumen estadístico (totales, promedios, arrays ordenados) | Protegida (`GET`) | `200`, `401`, `403`, `429`, `500` |
| `GET` | `/pacientes/reporte` | Reporte agregado por grupos etarios, IMC OMS y promedios | Protegida (`GET`) | `200`, `401`, `403`, `429`, `500` |
| `GET` | `/pacientes/count` | Conteo total de pacientes activos (`{"total": n}`) | Protegida (`GET`) | `200`, `401`, `403`, `429`, `500` |
| `GET` | `/pacientes/export` | Descarga CSV RFC 4180 (`pacientes.csv`, incluye `altura`) | Protegida (`GET`) | `200`, `401`, `403`, `429`, `500` |
| `GET` | `/pacientes/inactivos` | Lista pacientes con baja lógica (`DeletedAt != nil`) | Protegida (`GET`) | `200`, `401`, `403`, `429`, `500` |
| `GET` | `/pacientes/edad/{edad}` | Filtra pacientes activos por edad exacta | Protegida (`GET`) | `200`, `400`, `401`, `403`, `429`, `500` |
| `GET` | `/pacientes/imc/{id}` / `/pacientes/{id}/imc` | Calcula IMC ($peso / altura^2$) y categoría OMS | Protegida (`GET`) | `200`, `400`, `401`, `403`, `404`, `429` |
| `GET` | `/pacientes/{id}` | Obtiene detalle de un paciente activo | Protegida (`GET`) | `200`, `400`, `401`, `403`, `404`, `429` |
| `PUT` | `/pacientes/{id}` | Reemplazo completo validado de paciente activo | Protegida (`nutricionista`, `admin`, `API_KEY`) | `200`, `400`, `401`, `403`, `404`, `413`, `429`, `500` |
| `PATCH` | `/pacientes/{id}` | Actualización parcial estricta (solo campos enviados) | Protegida (`nutricionista`, `admin`, `API_KEY`) | `200`, `400`, `401`, `403`, `404`, `413`, `429`, `500` |
| `DELETE` | `/pacientes/{id}` | Baja lógica (*soft delete* marcando `deleted_at`) | Protegida (`nutricionista`, `admin`, `API_KEY`) | `204`, `400`, `401`, `403`, `404`, `429`, `500` |
| `POST` | `/pacientes/{id}/restore` | Reactiva un paciente dado de baja lógica | Protegida (`nutricionista`, `admin`, `API_KEY`) | `200`, `400`, `401`, `403`, `404`, `429`, `500` |
| `GET` | `/pacientes/{id}/controles` | Historial cronológico (`?desde=&hasta=&limit=&offset=`) | Protegida (`GET`) | `200`, `400`, `401`, `403`, `404`, `429`, `500` |
| `POST` | `/pacientes/{id}/controles` | Registra control clínico calculando IMC si el paciente tiene `altura` | Protegida (`nutricionista`, `admin`, `API_KEY`) | `201`, `400`, `401`, `403`, `404`, `413`, `429`, `500` |
| `GET` | `/pacientes/{id}/controles/resumen` | Resumen evolutivo y deltas (`?desde=&hasta=`) | Protegida (`GET`) | `200`, `400`, `401`, `403`, `404`, `429`, `500` |
| `GET` | `/pacientes/{id}/controles/export` | Descarga CSV RFC 4180 (`controles.csv`) con `?desde=&hasta=` | Protegida (`GET`) | `200`, `400`, `401`, `403`, `404`, `429`, `500` |
| `GET` | `/pacientes/{id}/controles/ultimo` | Control cronológicamente más reciente del paciente activo | Protegida (`GET`) | `200`, `400`, `401`, `403`, `404`, `429`, `500` |
| `GET` | `/pacientes/{id}/controles/{controlId}` | Consulta puntual de un control clínico | Protegida (`GET`) | `200`, `400`, `401`, `403`, `404`, `429`, `500` |
| `PUT` | `/pacientes/{id}/controles/{controlId}` | Actualización completa de control (preserva fecha si viene vacía) | Protegida (`nutricionista`, `admin`, `API_KEY`) | `200`, `400`, `401`, `403`, `404`, `413`, `429`, `500` |
| `PATCH` | `/pacientes/{id}/controles/{controlId}` | Actualización parcial estricta y recálculo de IMC | Protegida (`nutricionista`, `admin`, `API_KEY`) | `200`, `400`, `401`, `403`, `404`, `413`, `429`, `500` |
| `DELETE` | `/pacientes/{id}/controles/{controlId}` | Elimina físicamente un control de la subcolección | Protegida (`nutricionista`, `admin`, `API_KEY`) | `204`, `400`, `401`, `403`, `404`, `429`, `500` |

### Ejemplos reales de Request y Response (`models.Paciente`, `models.ControlClinico`, `handlers.RespuestaIMC`)

**1. Alta de paciente — `POST /pacientes`**

```json
// Request
{
  "nombre": "  ana   maria lopez ",
  "edad": 29,
  "peso": 62.5,
  "altura": 1.65,
  "porcentaje_grasa": 21.0,
  "notas": "Objetivo: recomposición corporal"
}
```

```json
// Response (201 Created) — nombre normalizado y ID asignado por MockPacienteRepository (o Firestore ID)
{
  "id": "paciente-101",
  "nombre": "Ana Maria Lopez",
  "edad": 29,
  "peso": 62.5,
  "altura": 1.65,
  "porcentaje_grasa": 21.0,
  "notas": "Objetivo: recomposición corporal"
}
```

**2. Registro de control evolutivo — `POST /pacientes/paciente-101/controles`**

```json
// Request
{
  "fecha": "2026-10-01T10:00:00Z",
  "peso": 61.0,
  "porcentaje_grasa": 20.2,
  "notas": "Primera revisión quincenal"
}
```

```json
// Response (201 Created) — IMC calculado automáticamente con paciente.Altura (61.0 / 1.65^2)
{
  "id": "control-1",
  "paciente_id": "paciente-101",
  "fecha": "2026-10-01T10:00:00Z",
  "peso": 61.0,
  "porcentaje_grasa": 20.2,
  "imc": 22.41,
  "notas": "Primera revisión quincenal"
}
```

**3. Cálculo antropométrico — `GET /pacientes/paciente-101/imc`**

```json
// Response (200 OK) — handlers.RespuestaIMC
{
  "id": "paciente-101",
  "nombre": "Ana Maria Lopez",
  "peso": 62.5,
  "altura": 1.65,
  "imc": 22.96,
  "clasificacion": "Normal"
}
```

---

## 4. Guía de Despliegue Local y en Google Cloud

### Variables de entorno soportadas (`main.go` y `auth_jwt.go`)

| Variable | Obligatoria | Valor por defecto | Función |
|---|---|---|---|
| `PORT` | No | `:8080` | Puerto de escucha HTTP (`8080` o `:8080`) |
| `NUTRICONTROL_USE_MOCK` | No | `false` | Con `"true"` fuerza `MockPacienteRepository` sin GCP |
| `GCP_PROJECT_ID` | Condicional | `""` | Proyecto GCP para Cloud Firestore (si falta y no es mock, hace fallback a mock) |
| `GOOGLE_APPLICATION_CREDENTIALS` | Condicional | `""` | Ruta al JSON de credenciales GCP fuera de entornos con ADC/Cloud Run |
| `FIRESTORE_EMULATOR_HOST` | No | `""` | Dirección `host:port` del Firestore Emulator local (ej. `127.0.0.1:8086`) |
| `BODY_LIMIT` | No | `"1M"` | Límite máximo de payload HTTP (`413`) |
| `CORS_ALLOWED_ORIGINS` | No | Desactivado | Lista separada por comas de orígenes permitidos |
| `RATE_LIMIT_RPS` | No | Desactivado | Peticiones/segundo por IP (`<= 100000`; `Retry-After` en `429`) |
| `RATE_LIMIT_BURST` | No | `max(1, ceil(RPS))` | Ráfaga máxima permitida por IP (`<= 100000`) |
| `TRUST_PROXY` | No | `false` | Con `"true"` acepta `X-Forwarded-For` solo desde redes privadas/loopback |
| `API_KEY` | No | Desactivado | Secreto estático (`Bearer` o `X-API-Key`, validado vía SHA-256) |
| `JWT_SECRET` | No | Desactivado | Secreto HMAC-SHA256 para JWT (`HS256`, claims `sub`, `role`, `exp`) |
| `JWT_PUBLIC_KEY` | No | Desactivado | Clave pública RSA PEM (`RS256`, `PKIX`/`PKCS#1`, `>= 2048` bits, acepta `\n`) |
| `JWKS_URL` | No | Desactivado | Endpoint JWKS RFC 7517 (`https` remoto o `http` solo loopback) |
| `JWKS_CACHE_TTL` | No | `5m` | TTL de caché JWKS en memoria (tope `24h`) |
| `JWT_ISSUER` | No | Desactivado | Claim `iss` exigido en todo JWT verificado |
| `JWT_AUDIENCE` | No | Desactivado | Claim `aud` exigido en todo JWT verificado |

### Ejecución y verificación local

```bash
# 1. Verificación estática, compilación y suite completa offline (mock + gRPC in-process)
go vet ./...
go test -cover -count=1 ./...
go build -o nutricontrol ./...

# 2. Levantar servidor local en modo mock (sin GCP ni Firestore Emulator)
NUTRICONTROL_USE_MOCK=true PORT=8080 go run .

# 3. Levantar en modo desarrollo con auth y CORS habilitados para cliente web externo
NUTRICONTROL_USE_MOCK=true \
CORS_ALLOWED_ORIGINS="http://localhost:5173" \
JWT_SECRET="reemplazar-por-secreto-desarrollo-min-32-bytes" \
RATE_LIMIT_RPS=20 \
go run .
```

### Construcción Docker y despliegue estándar en GCP (Artifact Registry + Cloud Run)

*(El repositorio provee el `Dockerfile` optimizado, la lectura de variables y el pipeline automatizado en [`cloudbuild.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/cloudbuild.yaml) —validado en GCP real `nutricontrol-api-dev` vía `gcloud builds submit --config=cloudbuild.yaml --project=<GCP_PROJECT_ID> --substitutions="_REGION=us-central1,_MAX_INSTANCES=2"`, usando `us-central1` si se busca cubrir también `1 GB/mes` de egress Cloud Run dentro del Always Free y recordando vincular `roles/run.invoker` a `allUsers` si la creación inicial del servicio emite warning IAM—; los comandos `gcloud` siguientes muestran también el flujo manual equivalente.)*

#### Perfil GCP Always Free (`0,00 €`) aplicado en `nutricontrol-api-dev`

1. **Proyecto aislado dedicado (`nutricontrol-api-dev`):** Firestore permite **una sola base `(default)` gratuita por proyecto** (`1 GiB`, `50k` lecturas/día, `20k` escrituras/día, `20k` borrados/día, `10 GiB/mes` egress); crear un proyecto nuevo evita colisionar con proyectos Firebase previos y aísla IAM y secretos.
2. **Misma región `us-central1` para todo el stack:** Cloud Run (`2M` req/mes, `180k` vCPU-s, `360k` GiB-s, `_MIN_INSTANCES=0`), Firestore Native, Artifact Registry y Secret Manager comparten `us-central1`; así el tráfico interno Cloud Run ↔ Firestore es gratuito y se accede a `1 GB/mes` de egress Cloud Run gratis (en `europe-west1` el egress público de Cloud Run se cobra desde el primer byte).
3. **Topes de almacenamiento, secretos y presupuesto:** Artifact Registry (`0,5 GiB/mes` gratis) con *cleanup policy* (`KEEP latest 2` y `DELETE > 86400s`), Secret Manager (`6` versiones activas gratis/mes; cargados en UTF-8 sin BOM ni `\r\n`), limpieza de tarballs temporales en `gs://<PROJECT_ID>_cloudbuild/source/*`, y presupuesto de alerta **`1.00 EUR`** (`50%`/`90%`/`100%`, teniendo en cuenta que las alertas notifican por email pero no cortan facturación automáticamente).
4. **Exclusiones estrictas para mantener `0,00 €`:** no habilitar Memorystore (Redis), Serverless VPC Access Connector, Cloud Armor, Load Balancer con IP estática, Cloud NAT, PITR/backups de Firestore, TTL deletes ni `--min-instances >= 1`.

```bash
# 1. Construir y probar imagen local igual que en CI (docker-smoke)
docker build -t nutricontrol:local .
docker run --rm -p 8080:8080 -e NUTRICONTROL_USE_MOCK=true nutricontrol:local

# 2. Etiquetar y subir a Google Artifact Registry
export PROJECT_ID="tu-proyecto-gcp"
export REGION="europe-west1"
export REPO="nutricontrol"
export IMAGE="${REGION}-docker.pkg.dev/${PROJECT_ID}/${REPO}/nutricontrol-api:v1.0.34"

gcloud auth configure-docker "${REGION}-docker.pkg.dev"
docker build -t "${IMAGE}" .
docker push "${IMAGE}"

# 3. Desplegar servicio stateless en Google Cloud Run
gcloud run deploy nutricontrol-api \
  --image "${IMAGE}" \
  --region "${REGION}" \
  --platform managed \
  --allow-unauthenticated \
  --service-account "nutricontrol-runner@${PROJECT_ID}.iam.gserviceaccount.com" \
  --set-env-vars "GCP_PROJECT_ID=${PROJECT_ID},TRUST_PROXY=true,BODY_LIMIT=1M,RATE_LIMIT_RPS=30,RATE_LIMIT_BURST=60,JWKS_CACHE_TTL=5m" \
  --set-secrets "API_KEY=nutricontrol-api-key:latest,JWT_SECRET=nutricontrol-jwt-secret:latest"
```

---

## 5. Decisiones de Arquitectura, Trade-offs y Evolución

| Decisión actual | Por qué se eligió así | Trade-off asumido |
|---|---|---|
| **Puertos y Adaptadores mínimos en 3 paquetes** (`models/`, `handlers/`, `pkg/firestore/`) | Evita capas vacías (`dto/`, `usecases/`) manteniendo `models/` sin dependencias y permitiendo correr el 100% de la lógica offline con `MockPacienteRepository`. | Los handlers orquestan directamente validación HTTP + repositorio; si creciera a otro transporte (gRPC/CLI), convendría extraer una capa `service/`. |
| **Cloud Firestore con subcolección `controles` vs SQL relacional** | Cero gestión de instancias SQL ni migraciones en Cloud Run, aislamiento de historial clínico por paciente y pruebas in-process con `fakeFirestoreServer`. | Firestore limita filtros de subcadena (`contains` case-insensitive) y desigualdades múltiples; `SearchPacientes` y `ReportePacientes` filtran sobre `GetAll` en memoria. |
| **Paginación por cursores `GET /pacientes/page` separada de `GET /pacientes`** | Mantiene compatibilidad hacia atrás con clientes de `GET /pacientes` mientras entrega paginación escalable por `__name__` (`OrderBy(DocumentID)` + `StartAfter`) sin índices compuestos. | Al superar miles de documentos activos, las pantallas de listado deben consumir `/pacientes/page` en lugar de `GET /pacientes` o `SearchPacientes`. |
| **Contrato estático OpenAPI `3.0.3` + `openapi_test.go` vs `swaggo`** | Mantiene `go.mod` y el binario final limpios (`go.yaml.in/yaml/v3` solo se compila en `*_test.go`) y valida en cada `go test` las `31/31` operaciones reales contra `components/schemas`. | Requiere mantener actualizado `docs/openapi.yaml` ante cambios de contrato, aunque `openapi_test.go` impide cualquier deriva en CI. |
| **Métricas atómicas lock-free (`atomic.Int64`) en `/metrics` y cliente SPA desacoplado** | Provee métricas Prometheus `0.0.4` (contadores + histograma global de latencia HTTP `nutricontrol_http_request_duration_seconds`) sin dependencias externas ni explosión de cardinalidad por ruta dinámica, y desacopla por completo la UI de la API. | Las métricas tienen cardinalidad fija (histograma global sin desglose por endpoint ni tracing), y los rate limits en memoria son locales a cada réplica de Cloud Run. |

### Hoja de ruta técnica para escalar

1. **Integración en CI contra Firestore Emulator:** implementada en [`.github/workflows/ci.yml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/.github/workflows/ci.yml) (job `firestore-emulator-smoke` usando `FIRESTORE_EMULATOR_HOST` junto a `fakeFirestoreServer` gRPC y `docker-smoke`).
2. **Cuotas distribuidas en escenarios multi-réplica:** externalizar `middleware.RateLimiterStore` detrás de un adaptador opcional (`REDIS_URL` con política explícita fail-open/fail-closed) o delegar el rate limiting perimetral a Google Cloud Armor delante de Cloud Run.
3. **Escalado de búsqueda clínica e índices compuestos:** definir `firestore.indexes.json` y mover filtros numéricos por rango (`edad`, `peso`) hacia consultas indexadas de Firestore si el padrón clínico crece por encima del filtrado cómodo en memoria.
4. **Observabilidad distribuida bajo demanda:** el histograma global de latencia HTTP ya está incorporado de forma lock-free en `/metrics` (`v1.0.38`); incorporar trazas OpenTelemetry únicamente cuando el sistema evolucione hacia múltiples servicios o gateways intermedios.
