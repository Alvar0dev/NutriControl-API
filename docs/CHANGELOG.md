# CHANGELOG.md

## Versión 1.0.39 - 2026-12-18

### Agregado y verificado (`docs`, `ops/gcp`)
- **Validación real de extremo a extremo en GCP a coste 0 € ([`cloudbuild.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/cloudbuild.yaml), proyecto `nutricontrol-api-dev`, región `us-central1`):**
  - Confirmada la corrida CI `v1.0.38` (`8758b66`, run `50023698791`) en verde completo (`Go Vet, Test (race) & Build` `1m4s`, `Docker Build & Smoke Test` `51s`, `Firestore Emulator Integration & Smoke Test` `1m22s`).
  - Aprovisionado proyecto dedicado `nutricontrol-api-dev` dentro de los límites Always Free en `us-central1`: APIs habilitadas (`cloudbuild`, `run`, `artifactregistry`, `secretmanager`, `firestore`, `iam`, `billingbudgets`), base Firestore Native `(default)` con `freeTier: true`, repositorio Docker `nutricontrol` en Artifact Registry con política de limpieza automática (`KEEP latest 2`, `DELETE > 86400s`), secretos `nutricontrol-api-key` y `nutricontrol-jwt-secret` en Secret Manager (`user_managed` en `us-central1`), `nutricontrol-runner` SA (`roles/datastore.user` + `roles/secretmanager.secretAccessor`), roles de Cloud Build SA (`run.admin`, `iam.serviceAccountUser`, `artifactregistry.writer`) y alerta de presupuesto de `1.00 EUR` (`50%`/`90%`/`100%`).
  - Ejecutado `gcloud builds submit --config=cloudbuild.yaml --project=nutricontrol-api-dev --substitutions="_REGION=us-central1,_MAX_INSTANCES=2"`: build `ae217800-58b1-43f6-9617-9a62f0aa034c` **`SUCCESS`** en `5m01s` (`go-vet-test`, `docker-build`, `docker-push` y `cloud-run-deploy`).
  - Smoke HTTP real contra Cloud Run (`https://nutricontrol-api-929951633566.us-central1.run.app`): `GET /health` `200 {"status":"ok","storage":"firestore"}`, `GET /ready` `200 {"status":"ready","storage":"firestore"}`, `GET /metrics` sin auth `401`, `GET /pacientes` con `X-API-Key` `200 []` y `GET /metrics` autenticado `200` con histograma `nutricontrol_http_request_duration_seconds_bucket`. Limpiados los tarballs temporales de `gs://nutricontrol-api-dev_cloudbuild/source/*` al finalizar.

### Dificultades encontradas y por qué se construyó así
- **Alineación regional `us-central1` frente a `europe-west1` para coste 0,00 €:** aunque Cloud Run y Firestore tienen Always Free en `europe-west1`, el egress de Cloud Run hacia Internet fuera de Norteamérica se factura desde el primer byte; ejecutar en `us-central1` (manteniendo Cloud Run, Firestore, Artifact Registry y secretos en la misma región) incluye `1 GB/mes` de egress Cloud Run gratis, mantiene gratuito el tráfico interno Cloud Run ↔ Firestore y evita costes residuales eliminando tarballs de staging en `gs://<PROJECT_ID>_cloudbuild`.
- **Warning inicial de `--allow-unauthenticated` en el primer deploy de Cloud Run:** en el alta inicial del servicio, el paso `cloud-run-deploy` registró `Setting IAM policy failed` y dejó sin `allUsers` a Cloud Run (`403` público desde el frontend de Google). Se resolvió vinculando explícitamente `roles/run.invoker` a `allUsers` sobre `nutricontrol-api`, habilitando el acceso HTTP público hacia `/health`, `/ready` y la capa `API_KEY`/`JWT` de la API.
- **Comillas de `--substitutions` y newlines en Secret Manager desde PowerShell 5.1:** pasar `--substitutions=_REGION=...,_MAX_INSTANCES=...` sin comillas en PowerShell divide en la coma y corrompe la referencia de imagen Docker (`--substitutions="_REGION=...,_MAX_INSTANCES=..."` corrige el parsing); además, canalizar secretos por pipe en PowerShell agrega `\r\n` al final, por lo que se escribieron en UTF-8 sin BOM ni salto de línea vía archivo temporal efímero borrado en `finally`.

### Verificación
- **CI v1.0.38 (`8758b66`, run `50023698791`) y CI v1.0.39 (`74306ac`, run `50278642264`, `2m14s`):** **PASS** completos en `ubuntu-latest` (`Go Vet, Test (race) & Build` `44s`, `Firestore Emulator Integration & Smoke Test` `1m20s` y `Docker Build & Smoke Test` `46s` en `50278642264`).
- **Cloud Build & Cloud Run real (`ae217800-58b1-43f6-9617-9a62f0aa034c`):** **SUCCESS** (`5m01s`) + smoke HTTP real sobre `/health`, `/ready`, `/pacientes` y `/metrics` (con y sin `X-API-Key` desde Secret Manager) sin cambios en el código Go ni en `go.mod`. Guía Always Free `0,00 €` ampliada en [`docs/dossier-tecnico.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/dossier-tecnico.md).
- **Aislamiento de proyecto frente a reutilizar proyectos previos y `ego-browser`:** al diagnosticar cuentas antes de aprovisionar, se detectaron sesiones distintas entre `ego-browser` y `gcloud` CLI; se optó por operar directamente vía `gcloud` sobre la cuenta ya vinculada a facturación y crear un proyecto dedicado (`nutricontrol-api-dev`, excluyendo Redis/Cloud Armor/VPC/PITR/`min-instances >= 1`) para respetar la regla de 1 única base Firestore `(default)` gratuita por proyecto y evitar colisiones IAM.

## Versión 1.0.38 - 2026-12-17

### Agregado y modificado (`feat(obs)`)
- **Histograma de latencia HTTP Prometheus lock-free en `GET /metrics` ([`observability.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/observability.go), [`main.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go), [`observability_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/observability_test.go) y [`docs/openapi.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/openapi.yaml), commit `067cc50`):**
  - Añadido en `serverMetrics` el histograma `nutricontrol_http_request_duration_seconds` (`_bucket`, `_sum`, `_count`) sin nuevas dependencias en `go.mod` y manteniendo cardinalidad fija (cero mapas por ruta).
  - Define `httpDurationBuckets` con 11 límites estándar (`0.005`, `0.01`, `0.025`, `0.05`, `0.1`, `0.25`, `0.5`, `1`, `2.5`, `5`, `10` s) + overflow `> 10s` (`durationBuckets [12]atomic.Int64`) y `durationSumNs atomic.Int64`.
  - `recordHTTPDuration(d)` acota duraciones negativas (`< 0` → `0`), suma nanosegundos e incrementa **un único bucket exclusivo**; `renderPrometheus()` acumula `cumulative` de menor a mayor, garantizando `b[i] <= b[i+1]` y `bucket{le="+Inf"} == _count` bajo escrituras concurrentes, y formatea `_sum` con `strconv.FormatFloat(..., 'f', -1, 64)` sin notación científica.
  - Cableado en [`main.go#L258-L263`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go#L258-L263) llamando `metrics.recordHTTPDuration(v.Latency)` dentro de `newRequestLoggerMiddleware` (`HandleError: true`), capturando también `401`, `403`, `413`, `429` y `500` sin doble conteo ni PII.
  - Actualizados `description` y `example` de `GET /metrics` en [`docs/openapi.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/openapi.yaml) y añadido `TestServerMetricsHistogramaLatencia` (límites exactos, `< 0`, `0`, `50us` y `20` goroutines concurrentes) más aserciones de histograma en `TestClinicalAuditMiddlewareYMetricasHTTP` y `TestRateLimitMetricsYSinAuthAuditAnonimo`.

### Dificultades encontradas y por qué se construyó así
- **Consistencia acumulada lock-free bajo lecturas concurrentes:** si `recordHTTPDuration` incrementara todos los buckets `j >= i` en cada petición, un scrape concurrente podría leer un bucket superior antes de completar la cascada; usar **conteo exclusivo** (1 único `atomic.Add(1)` por petición) y sumar `cumulative` en `renderPrometheus()` garantiza matemáticamente `b[i] <= b[i+1]` y `bucket{le="+Inf"} == _count` sin mutexes.
- **Formato decimal fijo de `_sum` en Prometheus `0.0.4` sin CAS flotante:** almacenar nanosegundos enteros en `durationSumNs atomic.Int64` (soporte ~292 años acumulados en `int64`) evita bucles `CompareAndSwap` sobre `float64`, y usar `strconv.FormatFloat(sumSeconds, 'f', -1, 64)` evita notación científica en latencias sub-milisegundo (p. ej. `50µs` → `0.00005`, nunca `5e-05`).
- **Nota de diseño y captura única en `newRequestLoggerMiddleware`:** conectar `metrics.recordHTTPDuration(v.Latency)` junto a `recordHTTPStatus(v.Status)` cubre también rechazos tempranos (`401`/`403`/`413`/`429`) y panics (`500`) sin otro middleware de timing. En diseño lock-free, `durationSumNs.Add` precede a `durationBuckets[...].Add(1)`, por lo que un scrape en vuelo podría ver `_sum` ligeramente adelantado respecto a `_count` durante ese nanosegundo de transición.

### Verificación
- **Verificación local y auditoría:** auditoría independiente read-only `PASS` (`Risk: item 4`); tras la última edición (`observability_test.go`), `go vet ./...`, `go build ./...`, `go mod verify` (`all modules verified`) y `go test -cover -count=1 ./...` (`160` tests top-level: `nutricontrol` `87.5%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`) en verde (`-race` queda para CI Linux).
- **CI v1.0.37 (`ff984ed`, run `49771609737`) confirmado en verde (`1m28s`):** `Go Vet, Test (race) & Build` (`31s`), `Firestore Emulator Integration & Smoke Test` (`52s`) y `Docker Build & Smoke Test` (`43s`) en `success`.

## Versión 1.0.37 - 2026-12-16

### Agregado y modificado (`fix(ci)`, `build`)
- **Fix de compilación en job `firestore-emulator-smoke` ([`.github/workflows/ci.yml#L94`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/.github/workflows/ci.yml#L94), commit `be5fb71`):**
  - Corregido `go build -o "$RUNNER_TEMP/nutricontrol-emu" ./main.go` → `go build -o "$RUNNER_TEMP/nutricontrol-emu" .`, compilando el paquete `main` completo (`main.go`, `auth_jwt.go` y `observability.go`) igual que [`Dockerfile#L11`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/Dockerfile#L11).
  - Resuelve el fallo del run `49512782936` (donde `test` `23s` y `docker-smoke` `50s` pasaron en verde, pero `firestore-emulator-smoke` falló al compilar por `undefined: resolveAPIKey`, `undefined: newServerMetrics`, etc.).
- **Pipeline automatizado Cloud Build → Artifact Registry + Cloud Run ([`cloudbuild.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/cloudbuild.yaml), [`.dockerignore`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/.dockerignore) y [`cloudbuild_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/cloudbuild_test.go), commit `aff9662`):**
  - Creado `cloudbuild.yaml` con 4 pasos secuenciales (`go-vet-test` sobre `golang:1.26-alpine` → `docker-build` → `docker-push` → `cloud-run-deploy` sobre `gcr.io/google.com/cloudsdktool/google-cloud-cli:slim`), etiquetado con `${BUILD_ID}`, `TRUST_PROXY=true`, `GCP_PROJECT_ID=${PROJECT_ID}`, secretos vía Secret Manager (`--set-secrets=API_KEY=${_API_KEY_SECRET}:latest,JWT_SECRET=${_JWT_SECRET_NAME}:latest`), sondas Cloud Run (`--startup-probe` en `/ready` y `--liveness-probe` en `/health`), `12` sustituciones string entrecomilladas (`_REGION`, `_ARTIFACT_REPO`, `_SERVICE_NAME`, `_SERVICE_ACCOUNT_NAME`, `_MIN_INSTANCES`, `_MAX_INSTANCES`, `_BODY_LIMIT`, `_RATE_LIMIT_RPS`, `_RATE_LIMIT_BURST`, `_JWKS_CACHE_TTL`, `_API_KEY_SECRET`, `_JWT_SECRET_NAME`) y `options.logging: CLOUD_LOGGING_ONLY`.
  - Añadido `cloudbuild.yaml` a `.dockerignore` para no invalidar la caché de Docker al modificar el manifiesto de despliegue.
  - Añadido `cloudbuild_test.go` (`TestCloudBuildConfigValida`, reutilizando `go.yaml.in/yaml/v3` solo en tests sin añadir dependencias a `go.mod`): valida esquema estricto (`KnownFields(true)`), tipos string explícitos en el árbol crudo YAML de `substitutions`, regex `^_[A-Z0-9_]+$`, orden secuencial de pasos, igualdad de imagen `${BUILD_ID}`, sondas `/ready`/`/health` y ausencia de secretos en `--set-env-vars`.

### Dificultades encontradas y por qué se construyó así
- **Fallo silencioso de `./main.go` frente a `.` tras dividir `package main`:** al introducir `auth_jwt.go` (v1.0.33) y `observability.go` (v1.0.34), compilar únicamente `./main.go` excluye los otros archivos del paquete `main` (reproducido en `RED` local antes del fix). Además de corregir `ci.yml`, se actualizaron los comandos heredados `./main.go` en `AGENTS.md` y `PROJECT_INDEX.md`.
- **Etiqueta `${BUILD_ID}` frente a `$COMMIT_SHA` en `cloudbuild.yaml`:** en ejecuciones manuales con `gcloud builds submit`, Cloud Build deja `$COMMIT_SHA` vacío si no hay trigger Git; usar `${BUILD_ID}` garantiza tags inmutables en cualquier modalidad, y ejecutar `docker-push` explícito antes de `cloud-run-deploy` asegura que la imagen ya exista en Artifact Registry al invocar `gcloud run deploy`.
- **Coerción silenciosa de enteros en `yaml/v3` y separación de caché Docker:** `yaml.Unmarshal` hacia `map[string]string` convierte enteros sin comillas en strings automáticamente, ocultando errores que Cloud Build rechaza en `substitutions`; por eso `TestCloudBuildConfigValida` inspecciona además los tipos crudos en `rawTree`. Excluir `cloudbuild.yaml` en `.dockerignore` evita reconstruir capas Go cuando solo cambia la configuración de despliegue.
- **Validación sin acceso a proyecto GCP activo en local:** los flags exactos de `gcloud run deploy` (`--startup-probe`, `--liveness-probe`, `--set-secrets`, `--set-env-vars`) se verificaron contra `gcloud run deploy --help` (`594.0.1`), quedando pendiente la primera ejecución real en Cloud Build contra Artifact Registry / Secret Manager y la confirmación CI de `firestore-emulator-smoke` tras el push.

### Verificación
- **Verificación local y auditoría:** auditoría independiente read-only `PASS` (`Risk: item 5`); tras la última edición de código, `go vet ./...`, `go build ./...`, `go mod verify`, `go test -v -run TestCloudBuildConfigValida .`, `go test -cover -count=1 ./...` (`159` tests top-level: `nutricontrol` `87.1%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`) y validación YAML de `.github/workflows/ci.yml` (`CI YAML PASS: jobs=3`) en verde.
- **CI v1.0.36 (`45a6aa0`, run `49512782936`):** `Go Vet, Test (race) & Build` (`23s`) y `Docker Build & Smoke Test` (`50s`) `PASS`; `Firestore Emulator Integration & Smoke Test` falló en `go build ... ./main.go` (corregido en `be5fb71`).

## Versión 1.0.36 - 2026-12-15

### Agregado y modificado (`test(firestore)`, `ci`)
- **Aislamiento de proyecto y orden `__name__` en [`pkg/firestore/repo_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/pkg/firestore/repo_test.go) (commit `3310f0e`):**
  - `fakeFirestoreServer.RunQuery` ahora ordena `matched` por `DocumentID` (`sort.Strings(matched)`) cuando no recibe `OrderBy` explícito, replicando el orden por defecto `__name__` ascendente de Cloud Firestore.
  - Agregado `nextEmulatorProjectID()` (respaldado por `emulatorProjectSeq` `atomic.Int64`) para asignar un proyecto GCP único y válido (`test-<nanos>-<seq>`) a cada `newTestFirestoreRepo(t)` cuando `FIRESTORE_EMULATOR_HOST` está definido, evitando contaminación cruzada entre tests en un mismo emulador; cubierto por `TestNextEmulatorProjectIDUnicoYValido`.
  - Actualizados `TestFirestoreRepoCRUDYGetAllPaginado` y `TestFirestoreRepoSoftDeleteYRestore` para validar conjuntos con `assert.ElementsMatch` y cortes relativos (`todos[1:3]`, `activos[1].ID`) sin depender del orden de creación sobre IDs aleatorios de Firestore.
- **Job `firestore-emulator-smoke` en [`.github/workflows/ci.yml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/.github/workflows/ci.yml) (commit `e7d3325`):**
  - Ejecuta `needs: test` en `ubuntu-latest` (`permissions: contents: read`, `actions/checkout@v7` y `actions/setup-go@v7` Node.js 24).
  - Levanta el contenedor oficial `gcr.io/google.com/cloudsdktool/google-cloud-cli:emulators` (`gcloud emulators firestore start --host-port=0.0.0.0:8080`) con `trap cleanup EXIT` (volcando logs del servicio y del emulador ante cualquier error).
  - Ejecuta `go test -v -race -count=1 ./pkg/firestore/...` con `FIRESTORE_EMULATOR_HOST=127.0.0.1:8080`.
  - Arranca el binario real compilado (`NUTRICONTROL_USE_MOCK=false`, `GCP_PROJECT_ID=nutricontrol-ci-smoke`, `API_KEY=ci-emu-key`, `PORT=18081`) y verifica end-to-end `/health` (`"storage":"firestore"`), `/ready` (`"status":"ready"` y `"storage":"firestore"`), `401` sin credencial, `POST /pacientes` (`201` + `.id` validado con `jq -er`), `GET /pacientes/page`, `POST`/`GET /pacientes/:id/controles` (`"imc":20`), `DELETE` (`204`), `GET` (`404`), `POST .../restore` (`200`) y apagado ordenado por `SIGTERM` (`"servidor detenido correctamente"`).

### Dificultades encontradas y por qué se construyó así
- **Fallas latentes en `repo_test.go` frente al emulador real (`test-project` compartido y orden de inserción):** al auditar `repo_test.go` antes de habilitar el emulador en CI, se detectó que todos los tests usaban `"test-project"` y que `TestFirestoreRepoCRUDYGetAllPaginado` y `TestFirestoreRepoSoftDeleteYRestore` asumían orden de inserción en `GetAll`, cuando Cloud Firestore real ordena `col.Documents(ctx)` por `__name__` sobre IDs aleatorios. Alinear `fakeFirestoreServer.RunQuery` con `__name__` ascendente reprodujo inmediatamente el fallo (`RED`) en local y permitió validar `nextEmulatorProjectID()`, `ElementsMatch` y las ventanas relativas sobre `todos`/`activos`.
- **Contenedor oficial `:emulators` frente a `gcloud` `apt`/JDK en runner:** en `ubuntu-24.04` el `gcloud` instalado vía `apt` deshabilita `gcloud components install` y el emulador moderno exige Java 21+. Inspeccionando `GoogleCloudPlatform/cloud-sdk-docker` (`emulators/Dockerfile`) se verificó que `gcr.io/google.com/cloudsdktool/google-cloud-cli:emulators` ya incluye `openjdk-25-jre-headless` y `cloud-firestore-emulator`, evitando acciones externas y avisos de Node.js 20.
- **Evitar fallback silencioso a mock y `SIGPIPE` en shell estricto:** como `main.go` cae a `mock` con `slog.Warn` si falla la inicialización de Firestore, el smoke test comprueba explícitamente `"storage":"firestore"` en `/health` y `/ready`. En bash bajo `set -euo pipefail`, se evitaron `grep -q` en pipelines (`docker inspect`) y extracciones frágiles por `sed`, usando `jq -er` y here-strings (`<<<`).
- **Aislamiento ODD y verificación local limitada:** se separó `3310f0e` (`test(firestore)`) de `e7d3325` (`ci`, `Risk: item 5`). Por ausencia de Docker daemon activo y JDK 21+ en Windows local (`java` 17), la corrida real contra `google-cloud-cli:emulators` y `-race` queda para confirmación en GitHub Actions tras el push.

### Verificación
- **Verificación local y auditoría:** auditoría independiente read-only `PASS` (`Risk: item 5`); tras la última edición, `go vet ./...`, `go build ./...`, `go test -cover -count=1 ./...` (`158` tests top-level: `nutricontrol` `87.1%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`), `go mod verify` y validación YAML de `.github/workflows/ci.yml` (`CI YAML PASS: jobs=3 [test docker-smoke firestore-emulator-smoke]`) en verde.
- **CI v1.0.35 (`4f4aa77`) confirmado en verde:** run `49276586671` (`Go Vet, Test (race) & Build` `28s` + `Docker Build & Smoke Test` `39s`, `success`).

## Versión 1.0.35 - 2026-12-14

### Agregado y modificado (`docs`)
- **Dossier técnico integral de arquitectura, stack, API REST y despliegue GCP ([`docs/dossier-tecnico.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/dossier-tecnico.md), commit `54522ca`):**
  - Creado [`docs/dossier-tecnico.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/dossier-tecnico.md) tras auditoría directa del código fuente (`go.mod`, `models/paciente.go`, `handlers/paciente.go`, `main.go`, `auth_jwt.go`, `observability.go`, `pkg/firestore/*`, `Dockerfile`, `.dockerignore` y `.github/workflows/ci.yml`), indexado además en [`PROJECT_INDEX.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/PROJECT_INDEX.md) y [`docs/organizacion-documentacion.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/organizacion-documentacion.md).
  - Documenta flujo end-to-end, diagrama Mermaid compatible (`Cloud Run` ↔ `Cloud Firestore`), árbol de responsabilidades, decisiones de diseño en Go/Echo (prioridad `:param`, orden de middlewares, `strictJSONSerializer`/`bindJSONStrict`, `HS256`/`RS256`/JWKS, RBAC `403`, `clinical_audit` y `serverMetrics`), modelado NoSQL en Firestore (`pacientes/{id}/controles`, `Set` vs `Update`, `GetPage` sin índices compuestos, `Ping` y `ErrControlNoEncontrado`), imagen Docker multi-stage (`distroless/static-debian12:nonroot`, `CGO_ENABLED=0`, ~22 MB, `SIGTERM`), superficie preparada para SPA externa (`CORS_ALLOWED_ORIGINS`, `GET /pacientes/page`, OpenAPI `3.0.3`), catálogo completo de endpoints + `3` ejemplos reales Request/Response (`POST /pacientes`, `POST /pacientes/.../controles`, `GET /pacientes/.../imc`), guía de variables/despliegue en Artifact Registry/Cloud Run y trade-offs + hoja de ruta técnica.

### Dificultades encontradas y por qué se construyó así
- **Alineación estricta con la realidad del código frente a supuestos externos:** al verificar `git ls-files` se constató que el repositorio no incluye frontend (`HTML5`/`CSS3`/`JavaScript`) ni manifiestos IaC de GCP (`Terraform`/`cloudbuild.yaml`) y que su dominio real es nutrición clínica (`Paciente`/`ControlClinico`). En vez de inventar código inexistente, se dejaron explícitas las brechas en el encabezado y se documentaron únicamente los puntos reales preparados en el backend (`CORS_ALLOWED_ORIGINS`, `PORT`, `TRUST_PROXY`, `Dockerfile`, `GCP_PROJECT_ID`, `/health` y `/ready`).
- **Verificación de IDs, cálculos y timeouts desde fuente antes de ejemplificar:** al leer `MockPacienteRepository.AddControl` y `CreateControlPaciente`/`ReadyCheck` en `handlers/paciente.go`, se corrigió el formato de ejemplos y constantes para reflejar los valores exactos en código (`paciente-101`, `control-1`, `IMC: 22.41` / `22.96`, `readyCheckTimeout = 2 * time.Second`).
- **Preservación de [`README.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/README.md) como histórico congelado y compatibilidad Mermaid:** siguiendo `docs/organizacion-documentacion.md`, no se sobrescribió `README.md`; el dossier se guardó en `docs/dossier-tecnico.md`, con nodos Mermaid entrecomillados sin HTML para renderizado limpio en GitHub e IDEs.

### Verificación
- **Verificación local:** `go vet ./...` y `go test -count=1 ./...` en verde tras la indexación (`157` tests top-level en `nutricontrol`, `handlers`, `models` y `pkg/firestore`).
- **CI confirmado en verde:** runs `49261813492` (`0956705`, cierre `v1.0.34`) y `49266763999` (`54522ca`, dossier técnico) en `completed / success`.

## Versión 1.0.34 - 2026-12-14

### Agregado y modificado (`feat(obs)`)
- **Auditoría estructurada de mutaciones clínicas (`clinical_audit`) y endpoint Prometheus `GET /metrics` sin nuevas dependencias** (commit `7176003`):
  - Creado [`observability.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/observability.go) con `serverMetrics` basado en `12` contadores/gauges atómicos `atomic.Int64` lock-free y de cardinalidad fija (cero mapas ni crecimiento por rutas o IDs dinámicos):
    - `nutricontrol_http_requests_in_flight` (gauge)
    - `nutricontrol_http_requests_total{status_class="2xx|3xx|4xx|5xx"}` (counter)
    - `nutricontrol_auth_failures_total{outcome="unauthorized|forbidden"}` (counter)
    - `nutricontrol_rate_limit_exceeded_total` (counter)
    - `nutricontrol_clinical_audit_events_total{method="POST|PUT|PATCH|DELETE"}` (counter)
  - Middleware `newClinicalAuditMiddleware` ubicado después de `BodyLimit`: registra únicamente mutaciones (`POST`, `PUT`, `PATCH`, `DELETE`) exitosas (`err == nil` y estado `200..299`) sobre rutas `/pacientes*`, emitiendo el evento JSON `clinical_audit` (`slog.Info`) con `9` metadatos (`subject`, `role`, `auth_method`, `method`, `path` sin query string, `route`, `status`, `remote_ip`, `request_id`, con fallback `anonymous`/`none` sin auth) — nunca cuerpos JSON, datos PII clínicos ni secretos.
  - Cableado en [`main.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go): crea un `serverMetrics` por instancia de `newEchoWithConfig`, conecta `newMetricsInFlightMiddleware` y `recordHTTPStatus(v.Status)` dentro de `newRequestLoggerMiddleware`, contabiliza rechazos `401`/`403`/`429` y registra `GET /metrics` (`text/plain; version=0.0.4; charset=utf-8`), protegido por autenticación (`API_KEY` o JWT `viewer`/`nutricionista`/`admin` → `200`; sin credencial → `401`; rol desconocido → `403`) y por `RateLimiter`.
- **Contrato OpenAPI `3.0.3` y tests ([`docs/openapi.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/openapi.yaml), [`openapi_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/openapi_test.go) y [`observability_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/observability_test.go)):**
  - Documentado `GET /metrics` (`operationId: getMetrics`, `200 text/plain`, `401`, `403`, `429`) heredando `security` global (`23` paths y `31` operaciones verificadas en `TestOpenAPIContratoParidadRouter` y `TestOpenAPIRespuestasHandlersContraSchemas`).
  - Añadidos `3` tests top-level en `observability_test.go` (`TestServerMetricsUnidadYConcurrencia` con `20` goroutines, `TestClinicalAuditMiddlewareYMetricasHTTP` y `TestRateLimitMetricsYSinAuthAuditAnonimo`).

### Dificultades encontradas y por qué se construyó así
- **Conteo completo de respuestas incluyendo rechazos tempranos y panics:** registrar `metrics.recordHTTPStatus(v.Status)` dentro de `newRequestLoggerMiddleware` (`HandleError: true`) junto a `newMetricsInFlightMiddleware` garantiza contabilizar también códigos `401` (`KeyAuth`), `403` (`RBAC`), `413` (`BodyLimit`), `429` (`RateLimiter`) y `500` (`RecoverWithConfig`), algo que un middleware posterior no vería.
- **Evitar explosión de cardinalidad y fugas PII:** se evitaron etiquetas por ruta dinámica/URL (`map[string]*atomic.Int64`) en favor de `12` campos `atomic.Int64` fijos en memoria, y `newClinicalAuditMiddleware` evalúa explícitamente `isClinicalMutationMethod`, `strings.HasPrefix(c.Path(), "/pacientes")`, `err == nil` y `200 <= status < 300` para no auditar errores `400`/`404`/`500` ni rutas ajenas y no exponer cuerpos ni query strings.
- **Aislamiento entre pruebas y acceso seguro a `GET /metrics`:** instanciar `newServerMetrics()` dentro de `newEchoWithConfig` (sin estado global compartido) evita contaminación cruzada entre tests; además, dejar `GET /metrics` fuera de `isPublicAuthExempt` permite scraping con rol `viewer` de solo lectura cuando la autenticación está activa sin abrir métricas operativas a internet.

### Verificación
- **Verificación local y auditoría:** auditoría independiente read-only `PASS` (`2914ad7c`); tras la última edición, `go vet ./...`, `go build ./...`, `go mod verify` y `go test -cover -count=1 ./...` en verde (`157` tests top-level: `nutricontrol` `87.1%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`).
- **CI v1.0.33 (`b3b7e57`) confirmado en verde:** workflow `48968659633` (`2026-12-12T11:27:11Z`) con `Go Vet, Test (race) & Build` y `Docker Build & Smoke Test` en `success`.

## Versión 1.0.33 - 2026-12-12

### Agregado y modificado (`feat(auth)`)
- **Soporte JWT asimétrico `RS256` (`JWT_PUBLIC_KEY` / `JWKS_URL`), `iss`/`aud` opcionales y cero dependencias nuevas** (commit `aa5fcd9`):
  - Creado [`auth_jwt.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/auth_jwt.go) reutilizando la librería estándar de Go (`crypto/rsa`, `crypto/x509`, `encoding/pem`, `encoding/base64`, `math/big`, `net/http`) junto con `github.com/golang-jwt/jwt/v5 v5.4.0` (sin añadir dependencias a [`go.mod`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/go.mod)).
  - **Clave pública estática (`JWT_PUBLIC_KEY`):** `resolveJWTPublicKey` normaliza espacios y saltos de línea escapados (`\n`), mientras `parseRSAPublicKeyPEM` soporta bloques PEM `PKIX` (`PUBLIC KEY`) y `PKCS#1` (`RSA PUBLIC KEY`), exigiendo módulo RSA `>= 2048` bits y exponente impar `>= 3` (`validateRSAPublicKey`).
  - **Soporte JWKS remoto RFC 7517 (`JWKS_URL` + `JWKS_CACHE_TTL`):** `validateJWKSURL` exige esquema `https` para hosts remotos y restringe `http` plano únicamente a loopback (`localhost`, `127.0.0.1`, `::1`), rechazando credenciales embebidas o esquemas no permitidos. `jwksKeyStore` mantiene caché en memoria (`defaultJWKSCacheTTL = 5m`, tope `maxJWKSCacheTTL = 24h`) protegida por `sync.RWMutex` + `refreshMu` (single-flight), timeout HTTP `5s`, redirecciones bloqueadas (`http.ErrUseLastResponse`), lectura acotada a `1 MiB` (`maxJWKSBodyBytes`), cooldown anti-DoS de `30s` ante `kid` desconocidos con caché vigente (`jwksUnknownKIDCooldown`) y purga automática de claves expiradas si falla el refresco.
  - **Claims opcionales de IdP (`JWT_ISSUER` y `JWT_AUDIENCE`) y aislamiento total de algoritmos:** `jwtValidator` aísla `HS256` (`JWT_SECRET`) y `RS256` (`JWT_PUBLIC_KEY` / `JWKS_URL`) tanto en `jwt.WithValidMethods` como dentro del `keyFunc` (`SigningMethodHMAC` vs `SigningMethodRSA`), validando además `kid` como string no vacío si viene en cabecera, aplicando `jwt.WithIssuer` / `jwt.WithAudience` cuando se configuran y reutilizando sin cambios el middleware RBAC `403` (`canAccessMethod` y `isBearerCredential`).
  - **Fail-closed y observabilidad en [`main.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go):** ante `JWT_PUBLIC_KEY` o `JWKS_URL` mal configurados, `jwtValidator` conserva `enabled = true` rechazando con `401` en vez de dejar rutas abiertas; el arranque registra únicamente booleanos `jwt_enabled` y `jwks_enabled` (sin exponer secretos, PEMs ni URLs).
- **Contrato OpenAPI `3.0.3` y tests ([`docs/openapi.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/openapi.yaml), [`openapi_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/openapi_test.go) y [`auth_jwt_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/auth_jwt_test.go)):**
  - Actualizados `info.description`, `getRoot`, `BearerAuth` y `Unauthorized` en `docs/openapi.yaml` para reflejar `HS256`/`RS256`, `JWT_PUBLIC_KEY`, `JWKS_URL`, `JWT_ISSUER`, `JWT_AUDIENCE` y comportamiento fail-closed.
  - Añadidos `6` tests top-level en `auth_jwt_test.go` (`TestResolveJWTAsimetricoConfig`, `TestValidateJWKSURL`, `TestParseRSAPublicKeyPEM`, `TestParseJWKS`, `TestJWKSKeyStoreCacheYRotacion`, `TestNewEchoJWTAsimetricoYJWKS`) y ampliado `openapi_test.go` (paridad de rutas públicas con `JWT_PUBLIC_KEY` / `JWKS_URL` y validación real de `403` con `RS256`).

### Dificultades encontradas y por qué se construyó así
- **Prevención de *algorithm confusion* (`HS256` con clave pública PEM/JWK y JWKs `oct`/`enc`):** en configuraciones mixtas `JWT_SECRET` + `RS256`, limitar solo `WithValidMethods` no basta si el `keyFunc` devolviera la clave equivocada. Se restringió el `keyFunc` por familia (`*jwt.SigningMethodHMAC` exclusivamente contra `hs256Secret`; `*jwt.SigningMethodRSA` exclusivamente contra PEM/JWKS), mientras `parseJWKToRSAPublicKey` filtra claves no-RSA (`kty: "oct"` / `"EC"`), `use != "sig"` y `alg != "RS256"`.
- **Fail-closed frente a errores de configuración asimétrica:** si `resolveJWTPublicKey` o `resolveJWKSURL` hubieran devuelto cadena vacía ante un PEM corrupto o un `JWKS_URL` con `http://` remoto, `newEchoWithConfig` habría interpretado la autenticación como desactivada. Evaluar `jwtValidator.enabled` antes de parsear la clave/URL garantiza que todo error de configuración siga protegiendo los endpoints con `401 Unauthorized`.
- **Equilibrio entre rotación de claves JWKS y protección DoS / fugas:** en caché caliente, un flood con `kid` inexistentes no debe golpear al IdP por cada petición, pero una rotación legítima sí debe refrescar tras un cooldown (`30s`) sin bloquear múltiples goroutines concurrentes (single-flight con `refreshMu`), ni mantener claves revocadas tras vencer el `TTL` (`recordFetchFailure` limpia caché expirada ante error HTTP, 3xx o cuerpo `> 1 MiB`).
- **Alineación completa de `docs/openapi.yaml`:** la auditoría read-only detectó que `info.description` (líneas 8–13) seguía mencionando solo `API_KEY` y `JWT_SECRET`, por lo que se actualizó antes de la verificación final junto a `getRoot`, `BearerAuth` y `Unauthorized`.

### Verificación
- **Verificación local y auditoría:** auditoría independiente read-only `PASS`; tras la última edición (`docs/openapi.yaml`), `go vet ./...`, `go build ./...`, `go mod verify` y `go test -cover -count=1 ./...` en verde (`154` tests top-level: `nutricontrol` `85.3%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`).
- **CI v1.0.32 (`a09aa9c`) confirmado en verde:** workflow `48811679197` (`2026-12-11T15:16:39Z`) con `Go Vet, Test (race) & Build` y `Docker Build & Smoke Test` en `success`.

## Versión 1.0.32 - 2026-12-11

### Agregado y modificado (`feat(auth)`)
- **Autenticación JWT HS256 opcional (`JWT_SECRET`) y RBAC `403 Forbidden` en [`main.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main.go)** (commit `cc3ff3b`):
  - Dependencia `github.com/golang-jwt/jwt/v5 v5.4.0` en `go.mod` / `go.sum`.
  - Nuevo campo `JWTSecret` en `serverConfig` y helper `resolveJWTSecret` (recorta espacios y emite `slog.Warn("JWT_SECRET solo contiene espacios, autenticación JWT desactivada")` si solo contiene whitespace); el log de arranque ahora registra `jwt_enabled`.
  - Validación estricta de tokens en `parseAndValidateJWT`: exige firma `HS256` (`jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})`), expiración obligatoria (`jwt.WithExpirationRequired()`), `sub` (`Subject`) no vacío y `role` (`viewer`, `nutricionista`, `admin`) normalizado en minúsculas sin espacios; rechaza cualquier fallo con `401 Unauthorized` (`{"error":"No autorizado"}`).
  - **Convivencia dual `API_KEY` + `JWT_SECRET` y aislamiento de canal:** `KeyAuthWithConfig` acepta `Authorization: Bearer` y `X-API-Key` solo cuando `API_KEY` está definida, pero `isBearerCredential` restringe la validación JWT únicamente al canal `Authorization: Bearer <token>` (un JWT válido enviado por `X-API-Key` devuelve `401`). Las peticiones autenticadas con `API_KEY` reciben internamente `auth_method="api_key"`, `auth_subject="api-key"` y `auth_role="admin"`.
  - **Control de acceso basado en roles (`canAccessMethod` + middleware RBAC antes de `BodyLimit`):** con `JWT_SECRET` activo, los roles `admin` y `nutricionista` acceden a todos los métodos, `viewer` solo a `GET` y `HEAD`, y cualquier rol desconocido recibe `403 Forbidden` (`{"error":"Acceso denegado para este rol"}`) incluso en lectura. Las denegaciones se registran en `log/slog` con evento `auth_forbidden` a nivel `WARN` (`subject` y `role`, nunca el JWT ni el secreto) y `newRequestLoggerMiddleware` clasifica también los códigos `403` como `WARN`.
- **Contrato OpenAPI `3.0.3` y paridad en [`docs/openapi.yaml`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/openapi.yaml) y [`openapi_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/openapi_test.go):**
  - Actualizado `BearerAuth` (`bearerFormat: JWT`), aclarado en `ApiKeyHeader` que no acepta tokens JWT, aclarada la exención en `getRoot` (`API_KEY` y `JWT_SECRET`) y agregado `#/components/responses/Forbidden` (`403`) en las `27` operaciones protegidas (manteniendo `security: []` en `GET /`, `GET /health` y `GET /ready`).
  - `TestOpenAPIContratoParidadRouter` verifica que `JWT_SECRET` comparte exactamente las mismas 3 exenciones públicas y exige `"401"` + `"403"` en todas las rutas protegidas; `TestOpenAPIRespuestasHandlersContraSchemas` valida además una respuesta real `403 Forbidden` (JWT `viewer` sobre `POST /pacientes`) frente al esquema `ErrorResponse`.
- **Tests unitarios y de integración en [`main_test.go`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/main_test.go):**
  - `TestResolveJWTSecret` (3 subtests) y `TestNewEchoJWTAuthYRBAC` (RBAC `viewer`/`nutricionista`/`admin`/`guest`, `HEAD /pacientes` -> `405`, precedencia RBAC antes de `BodyLimit`, ausencia de fuga de secreto/token en logs, 10 subtests de tokens inválidos/expirados/sin `exp`/`sub`/`role`/`alg: none`/`HS512`/`X-API-Key`, y convivencia dual `API_KEY` + `JWT_SECRET`).

### Dificultades encontradas y por qué se construyó así
- **Aislamiento de canal entre `Authorization: Bearer` y `X-API-Key` en `KeyAuthWithConfig`:** el callback `Validator(key string, c echo.Context)` de Echo no informa qué extractor del `KeyLookup` aportó `key`. Para evitar aceptar tokens JWT enviados por `X-API-Key` cuando `API_KEY` y `JWT_SECRET` conviven —y sin perder el respaldo de `X-API-Key` válido si `Authorization` viene inválido—, `isBearerCredential` compara `hdr[7:] == key` sobre las cabeceras `Authorization` (`Bearer ` case-insensitive) antes de llamar a `parseAndValidateJWT`.
- **Prevención de downgrade y claims incompletos en JWT:** se fijó `jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})` junto a `jwt.WithExpirationRequired()` y validación explícita de `sub` y `role` no vacíos tras recortar espacios, evitando tokens `alg: none`, `HS512` o sin expiración ni identidad auditable.
- **Comportamiento de `HEAD` y orden respecto a `BodyLimit`:** en la ejecución TDD inicial `HEAD /pacientes` con rol `viewer` devolvió `405 Method Not Allowed` (porque Echo solo registra rutas `GET`), confirmando que superó tanto `KeyAuth` (`401`) como RBAC (`403`). Además, colocar el middleware RBAC antes de `BodyLimit` evita leer cuerpos grandes en memoria cuando un `viewer` intenta escribir (`403` inmediato) y mantiene el `RateLimiter` / `CORS` aplicándose uniformemente.

### Verificación
- **Verificación local y auditoría:** auditoría independiente read-only `PASS`; `go vet ./...`, `go build ./...`, `go mod verify` y `go test -cover -count=1 ./...` en verde tras la última edición (`148` tests top-level: `nutricontrol` `82.4%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`).
- **CI v1.0.31 (`4bd5a29`) confirmado en verde:** workflow `48527573369` (`2026-12-10T10:41:11Z`, `1m12s`) con ambos jobs `Go Vet, Test (race) & Build` y `Docker Build & Smoke Test` (`docker-smoke`) en `success`.

## Versión 1.0.31 - 2026-12-10

### Validación de payloads JSON contra OpenAPI (`openapi_test.go`) y job `docker-smoke` en CI (`.github/workflows/ci.yml`)

- **Validación en vivo de respuestas HTTP contra `components/schemas` (`openapi_test.go`)**:
  - Agregados `TestValidarSchemaJSONErrores` (`8` subtests unitarios) y `TestOpenAPIRespuestasHandlersContraSchemas`, junto al motor recursivo de esquema (`validarRespuestaHTTPContraOpenAPI`, `validarValorContraSchema`, `validarObjetoContraSchema`, `validarNumeroContraSchema`, `validarValorEnEnum`, `resolverSchema`, `aFloat64`) sin nuevas dependencias en `go.mod`.
  - **Cobertura `30/30` operaciones reales**: dispara peticiones HTTP contra `newEchoWithConfig` (con `APIKey`, `BodyLimit: "1K"`, `RateLimiter` y mock de fallo `repoReadyFailingContrato`) y verifica `validadas == 30` cubriendo `200`, `201`, `204` sin cuerpo, `400`, `401`, `404`, `413` (`EchoMessageError`), `429` (`ErrorResponse` + cabecera `Retry-After`), `503` `/ready` (`NotReadyResponse`), `text/plain` (`GET /`) y `text/csv` con `Content-Disposition` (`/pacientes/export`, `/pacientes/{id}/controles/export`).
  - **Reglas estrictas de esquema**: comprueba campos `required`, rechaza propiedades extra no declaradas en `docs/openapi.yaml`, valida enteros estrictos (`integer`), límites numéricos `minimum`/`exclusiveMinimum`/`maximum`, `enum`, `format: date-time` (`RFC3339Nano`) y `items` recursivos en arreglos.
- **Smoke test de contenedor en GitHub Actions (`.github/workflows/ci.yml`)**:
  - Agregado job `docker-smoke` (`needs: test`, `actions/checkout@v7` en `ubuntu-latest`): construye `Dockerfile` (`nutricontrol:ci-smoke`), levanta el binario Distroless con `NUTRICONTROL_USE_MOCK=true` y `API_KEY`, verifica `GET /health` (`"status":"ok"`), `GET /ready` (`"status":"ready"`), rechazo `401` sin credencial, `200` con `X-API-Key`, `201` en `POST /pacientes` con `Bearer`, `docker stop -t 5` (`SIGTERM`), salida `0` en `docker wait` y el log JSON `"servidor detenido correctamente"`.
- **Verificación y CI**:
  - Auditoría independiente read-only: `PASS`; sintaxis YAML de `.github/workflows/ci.yml` verificada con `go.yaml.in/yaml/v3` en scratch (`CI YAML PASS: jobs=2`); `go vet ./...`, `go build ./...` y `go test -cover -count=1 ./...` en verde (`146` tests top-level: `nutricontrol` `77.6%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`). *(Nota: `docker-smoke` no pudo correrse localmente en Windows por estar apagado el daemon Docker; queda para corrida real en GitHub Actions tras el push).*
  - Confirmada vía `gh run list` la corrida en verde de CI `v1.0.30` (`6531606`, run `48282790390`, `1m33s` en `ubuntu-latest` con Go `1.26.1` y `-race -cover`).
- Commits: `891abe4` (`test: validar payloads y cabeceras HTTP reales contra schemas de openapi.yaml`) y `549e97d` (`ci: agregar job docker-smoke para validar contenedor Distroless y graceful shutdown`).

**Dificultades encontradas y por qué se construyó así:**

1. **Conversión numérica heterogénea en YAML vs JSON (`aFloat64`) y rechazo estricto de campos extra.** Al decodificar `docs/openapi.yaml` con `go.yaml.in/yaml/v3`, cotas como `minimum: 1` o `maximum: 500` llegan como `int` mientras que `minimum: 0.3` llega como `float64`, a diferencia de `json.Unmarshal` donde todo número entra como `float64`. Se normalizó con `aFloat64` (`float64`/`int`/`int64`), y `validarObjetoContraSchema` rechaza cualquier clave JSON no declarada en `properties` para atrapar de inmediato campos añadidos en handlers/modelos sin actualizar el YAML.
2. **Garantía real de cobertura `30/30` mediante `validadas` y fallos sintéticos.** Sin un registro explícito por `metodo + openAPIPath`, es fácil cubrir solo el happy path y omitir alias o endpoints secundarios (`GET /pacientes/imc/{id}`, `/resumen` vacío, `/ultimo`, `413`, `429`, `503`). Exigir `assert.Len(t, validadas, 30)` junto a `repoReadyFailingContrato` fuerza cobertura real de las `30` operaciones y de todos los formatos de error diferenciados (`ErrorResponse`, `EchoMessageError` y `NotReadyResponse`).
3. **Prevención de `SIGPIPE` (`141`) bajo `set -euo pipefail` y prueba de `SIGTERM` en `docker-smoke`.** En Bash con `pipefail`, `curl ... | grep -q` o `docker logs ... | grep -q` puede abortar por `SIGPIPE` si `grep -q` cierra la lectura al hacer match antes de cerrarse el escritor; capturar primero `HEALTH_BODY`, `READY_BODY` y `CONTAINER_LOGS` en variables y filtrar con `printf ... | grep -Fq` elimina esa carrera. Además, se omitió `--rm` en `docker run` (limpiando con `trap cleanup EXIT`) para poder inspeccionar `docker wait == 0` y los logs posteriores al `docker stop -t 5`.
4. **Ausencia de daemon Docker activo localmente en Windows.** `docker.exe` estaba instalado pero `docker info` falló con código `1`; para no emitir un falso positivo se validó el workflow por inspección de pares YAML (`go.yaml.in/yaml/v3`), revisión exhaustiva contra `Dockerfile`/`.dockerignore`/`main.go` y auditoría independiente read-only (`PASS`), dejando la comprobación runtime del job `docker-smoke` al push en `ubuntu-latest`.

---
## Versión 1.0.30 - 2026-12-09

### Test automatizado de paridad `docs/openapi.yaml` ↔ router Echo (`openapi_test.go`) y verificación CI `v1.0.29`

- **Suite de contrato OpenAPI en `package main` (`openapi_test.go`, `go.mod`)**:
  - Agregados `TestOpenAPIContratoParidadRouter` y `TestValidarContratoOpenAPIErrores` (`1` escenario válido mínimo + `14` casos negativos table-driven) junto al validador puro `validarContratoOpenAPI`.
  - **Paridad bidireccional 1:1 en vivo contra Echo**: `TestOpenAPIContratoParidadRouter` instancia `newEchoWithConfig` con `APIKey` activa y `Logger: newStructuredLogger(io.Discard)`, extrae `e.Routes()`, verifica que toda ruta parametrizada conserve el formato `:param` del radix tree de Echo, deduce dinámicamente con `detectarRutasPublicasAuth` qué rutas no devuelven `401` (`GET /`, `GET /health`, `GET /ready`) y valida contra `docs/openapi.yaml` las **30 operaciones HTTP** sobre **22 paths únicos** y **30 `operationId` únicos**.
  - **Reglas estructurales OpenAPI `3.0.3` y YAML**: detecta errores de sintaxis YAML y claves duplicadas, claves no-string (`map[any]any` como `200:` sin comillas), versión distinta de `"3.0.3"`, referencias locales `#/...` rotas (`resolverPunteroJSON`), `operationId` duplicados, parámetros `{param}` ausentes o sin `required: true` (tanto en operación como en path item), `security: []` omitido en rutas públicas o colocado en rutas clínicas, y `exclusiveMinimum`/`exclusiveMaximum` no booleanos.
  - **Dependencias en `go.mod`**: `go mod tidy` promovió únicamente `go.yaml.in/yaml/v3 v3.0.5` desde `// indirect` a `require` directo sin modificar `go.sum` ni descargar paquetes; `go list -f '{{.Imports}}'` y `go mod why go.yaml.in/yaml/v3` confirman que entra solo vía `nutricontrol.test` (cero impacto en el binario de producción).
- **Verificación y CI**:
  - Suite completa tras refactor post-auditoría (`PASS` en auditoría read-only por `Risk: item 5`): `go vet ./...` y `go build ./...` OK, `go test -v -run OpenAPI .` silencioso y PASS, y `go test -cover -count=1 ./...` verde (`144` tests top-level: `nutricontrol` `77.6%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`).
  - Confirmada vía `gh run list` la corrida en verde de CI `v1.0.29` (`eaf406f`, run `47847782005`, `1m12s` en `ubuntu-latest` con Go `1.26.1` y `-race -cover`).
- Commit: `ff605f4` (`test: agregar validación automatizada de paridad OpenAPI 3.0.3 contra router Echo`).

**Dificultades encontradas y por qué se construyó así:**

1. **Promoción acotada a tests sin alterar el grafo de producción ni `go.sum`.** Escribir un parser YAML manual en stdlib habría introducido falsos negativos en anclas, multilínea y claves duplicadas, mientras `go.yaml.in/yaml/v3 v3.0.5` ya figuraba en `go.mod` como dependencia indirecta. Al aislar la importación en `openapi_test.go`, `go mod tidy` la promovió a `require` directo manteniendo `go.sum` intacto y dejando el binario compilado (`go build ./...`) sin dependencia YAML.
2. **Derivación dinámica de `Skipper` mediante `detectarRutasPublicasAuth` frente a duplicar listas en tests (sugerencia de auditoría read-only).** Mantener un mapa estático `rutasPublicasSinAPIKey` en `openapi_test.go` habría obligado a sincronizar manualmente futuros cambios en `KeyAuthWithConfig.Skipper` de `main.go`. Consultar el propio `newEchoWithConfig` con `APIKey` activa vía `httptest` garantiza coherencia automática entre el middleware real y las marcas `security: []` del YAML.
3. **Claves no-string (`map[any]any`) y preservación del formato `:param` en Echo.** En `go.yaml.in/yaml/v3`, una clave YAML numérica sin comillas (ej. `200:` en `responses:`) decodifica como `map[any]any` y esquivaría un recorrido limitado a `map[string]any`; `validarNodosOpenAPI` rechaza `map[any]any` explícitamente y continúa recorriendo el subárbol. Además, `extraerRutasRouter` comprueba que toda ruta parametrizada mantenga su registro con `:param` y no quede únicamente con llaves literales `{param}`.
4. **Cobertura de regresiones contractuales sin pasos extra en CI.** Integrar `TestOpenAPIContratoParidadRouter` en el paquete raíz `.` ejecuta automáticamente la verificación de paridad `docs/openapi.yaml` ↔ `e.Routes()` dentro de `.github/workflows/ci.yml` (`go test -race -cover`) sin modificar el workflow ni depender de herramientas externas (`Node`/`Python`/`Docker`).

---
## Versión 1.0.29 - 2026-12-07

### Contrato estático OpenAPI 3.0.3 (`docs/openapi.yaml`) y verificación CI `v1.0.28`

- **Especificación OpenAPI estática (`docs/openapi.yaml`, `1530` líneas, cero dependencias nuevas)**:
  - Modelado completo bajo **OpenAPI `3.0.3`** en español profesional neutro, agrupado en 4 tags (`Sistema`, `Pacientes`, `Analítica`, `Controles Clínicos`), cubriendo las **30 operaciones HTTP** sobre **22 paths únicos** registrados entre `main.go` (`GET /`) y `handlers.SetupRoutes` (incluyendo el alias `GET /pacientes/imc/{id}` junto a `GET /pacientes/{id}/imc` y las descargas CSV `RFC 4180` de `/pacientes/export` y `/pacientes/{id}/controles/export`).
  - **Seguridad y límites HTTP fieles a `main.go`**: declarados `BearerAuth` (`Authorization: Bearer <API_KEY>`) y `ApiKeyHeader` (`X-API-Key`) como autenticación opcional activada por `API_KEY`, con `security: []` en `GET /`, `GET /health` y `GET /ready`; además, se modeló `429 Too Many Requests` (con cabecera `Retry-After`) también en `GET /` cuando `RATE_LIMIT_RPS` está activo, ya que `RateLimiterWithConfig.Skipper` exime solo `OPTIONS`, `GET /health` y `GET /ready`.
  - **Esquemas de dominio, entrada parcial y errores duales**: definidos `Paciente`, `PacienteInput`, `PacientePatchInput`, `ControlClinico`, `ControlClinicoInput`, `ControlClinicoPatchInput`, `ResumenControles`, `RespuestaIMC`, `RespuestaReporte`, `GruposEtarios`, `ClasificacionIMCPoblacion`, `PromediosReporte`, `RespuestaPaginadaPacientes`, `StatsResponse`, `CountResponse`, `HealthResponse`, `ReadyResponse`, `NotReadyResponse`, `ErrorResponse` (`{"error": "..."}`) y `EchoMessageError` (`{"message": "Request Entity Too Large"}` para `413` de `BODY_LIMIT`), junto con parámetros reutilizables (`sort` con `nombre|edad|peso|porcentaje_grasa|altura`, `desde`/`hasta`, `cursor`, `limit`/`offset`).
- **Validación y verificación CI**:
  - Validación estricta mediante parser YAML `go.yaml.in/yaml/v3` en script scratch fuera del repo (`paths=22`, `operations=30`, `code_routes=30`, `unique_operationIds=30`, `unresolved_refs=0`, verificación de `exclusiveMinimum` booleano OpenAPI 3.0.3 y declaración de todos los parámetros `{param}`).
  - Suite completa sin cambios en código Go ni `go.mod`: `go test -cover -count=1 ./...` en verde (`142` tests top-level: `nutricontrol` `77.6%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`; `go vet ./...` y `go build ./...` OK).
  - Confirmada vía `gh run list` la corrida en verde de CI `v1.0.28` (`3a7cb50`, run `47329739598`, `1m1s` en `ubuntu-latest` con Go `1.26.1` y `-race -cover`).
- Commit: `1d26bf6` (`docs: agregar contrato estático OpenAPI 3.0.3 en docs/openapi.yaml`).

**Dificultades encontradas y por qué se construyó así:**

1. **Contrato estático OpenAPI `3.0.3` en YAML frente a generación automática en código (`swaggo`/`kin-openapi`).** Introducir librerías Swagger o comentarios de anotación sobre `handlers/paciente.go` habría añadido dependencias al árbol de producción en `go.mod` (y potencial peso al binario o acoplamiento de capas en contra de `docs/constitution.md §1`). Se eligió un contrato YAML estático bajo `OpenAPI 3.0.3` (evitando `3.1.0` para conservar máxima compatibilidad con Swagger UI, Redoc, Postman y generadores de clientes) y validar la paridad externamente.
2. **Error de sintaxis YAML en escalar sin comillas con `: ` (línea 692).** En el entorno local (`Python 3.15.2` sin `PyYAML`), escribir un validador scratch apoyado en `go.yaml.in/yaml/v3` (presente en la caché de módulos sin alterar `go.mod`) detectó de inmediato que la descripción plana de `/pacientes/{id}/controles/resumen` contenía `` `total_controles: 0` `` sin comillas, provocando `mapping values are not allowed in this context`. Se entrecomilló el escalar y se auditaron todas las líneas `description`/`summary` con `Select-String` antes de confirmar `0` errores.
3. **Diferencias sutiles reales entre el código y un contrato estándar genérico.** Releer íntegramente `handlers/paciente.go` y `main.go` antes de redactar evitó tres imprecisiones contractuales: (a) `BodyLimit` (`413`) retorna `{"message": "Request Entity Too Large"}` vía `echo.ErrStatusRequestEntityTooLarge` (`manejarBindError`), mientras handlers/middlewares propios retornan `{"error": "..."}` (`ErrorResponse`), lo que exigió dos esquemas de error diferenciados; (b) `KeyAuth` exime `GET /`, pero `RateLimiter` solo exime `OPTIONS`, `GET /health` y `GET /ready`; y (c) `ordenarPacientes` incluye `altura` además de `nombre`/`edad`/`peso`/`porcentaje_grasa`, y `PatchPaciente` rechaza `altura: 0` o `null` aunque `POST`/`PUT` admitan omitir o enviar `0`.
4. **Plantillas `:param` en Echo vs `{param}` en OpenAPI y verificación automática de paridad 1:1.** `SetupRoutes` registra pares `:param` (motor radix Echo v4) y `{param}` (retrocompatibilidad), mientras OpenAPI exige `{param}`. Normalizar las rutas reales extraídas de `main.go` y `handlers/paciente.go` en el validador scratch garantizó cobertura exacta de las `30` operaciones (`22` paths, incluyendo el alias `GET /pacientes/imc/{id}`) sin duplicar definiciones artificialmente.

---
## Versión 1.0.28 - 2026-12-04

### Endpoint `GET /ready` (`ReadinessChecker`), exenciones HTTP estrictas y verificación CI `v1.0.27`

- **Puerto y adaptadores (`pkg/firestore/paciente_repo.go`, `repo.go`, `mock.go`)**:
  - Definida la interfaz aditiva opcional `ReadinessChecker` (`Ping(ctx context.Context) error`) manteniendo intactos los 13 métodos de `PacienteRepository`.
  - `PacienteFirestoreRepo.Ping`: valida receptor/colección `nil`, verifica `ctx.Err()` de inicio y ejecuta `r.col.Select(firestore.DocumentID).Limit(1).Documents(ctx)` con `defer iter.Stop()`, considerando `iterator.Done` (colección vacía) como disponible y propagando errores reales de red/credenciales.
  - `MockPacienteRepository.Ping`: valida receptor `nil`, adquiere `m.mu.RLock()` / `defer m.mu.RUnlock()` y respeta `ctx.Err()`.
- **Handler HTTP (`handlers/paciente.go`)**:
  - Extraído el helper compartido `storageMode` (`"unknown"` / `"mock"` / `"firestore"`) para evitar duplicación entre `HealthCheck` y `ReadyCheck`.
  - Agregado `ReadyCheck` (`GET /ready`, registrado en `SetupRoutes` tras `/health`) con `readyCheckTimeout = 2 * time.Second`: invoca `ReadinessChecker.Ping(probeCtx)` o fallback `repo.GetPage(probeCtx, 1, "")`, respondiendo `200 OK` `{"status":"ready","storage":...}` o `503 Service Unavailable` `{"status":"not_ready","storage":...,"error":...}` sin exponer detalles internos GCP.
- **Seguridad y observabilidad en `main.go`**:
  - `RateLimiterWithConfig.Skipper` y `KeyAuthWithConfig.Skipper` eximen únicamente `OPTIONS` y peticiones `GET` a `/health` y `/ready` (`/` también en `KeyAuth`), endureciendo además `/health` en el rate limiter para exigir `GET` (`POST /ready` y `/pacientes*` permanecen bloqueados con `429`/`401`); respuestas `503` se registran a nivel `ERROR` vía `log/slog`.
- **Tests y verificación CI (`mock_test.go`, `repo_test.go`, `handlers/paciente_test.go`, `main_test.go`)**:
  - Nuevos tests: `TestMockPing`, `TestFirestoreRepoPing`, `TestReadyCheckOKYErrores` (con `repoPingError`, `repoSoloInterfaz` y `nil` repo) y `TestNewEchoReadyCheck503YLogging`, más ampliaciones en `TestNewEchoRateLimit` y `TestNewEchoAPIKeyAuth` (`POST /ready` `429`/`401`).
  - Suite completa en verde (`142` tests top-level: `nutricontrol` `77.6%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`; `go vet ./...` y `go build ./...` OK; auditoría independiente read-only `PASS`).
  - Confirmada vía `gh run list` la corrida en verde de CI `v1.0.27` (`c65bb18`, run `47103824268`, `49s` en `ubuntu-latest` con Go `1.26.1` y `-race -cover`).
- Commit: `2908c31` (`feat: agregar endpoint GET /ready y sonda ReadinessChecker`).

**Dificultades encontradas y por qué se construyó así:**

1. **Interfaz opcional `ReadinessChecker` frente a ampliar `PacienteRepository`.** Agregar `Ping` directamente a `PacienteRepository` habría roto compatibilidad con stubs existentes en tests (`repoErrorGetPage`) y cualquier implementación futura mínima; definir `ReadinessChecker` de forma aditiva con fallback `repo.GetPage(probeCtx, 1, "")` conserva la compatibilidad binaria y funcional al 100%.
2. **Lectura mínima segura en `PacienteFirestoreRepo.Ping` (`Select(DocumentID).Limit(1)` + `defer iter.Stop()`).** En Firestore, consultar `Limit(1).Documents(ctx)` sin `Select(DocumentID)` descargaría campos completos de documentos (como `Notas`) y detener la iteración tras el primer documento sin `defer iter.Stop()` dejaría abierto el stream gRPC; además, `iterator.Done` indica colección vacía sana (no indisponibilidad).
3. **Saneamiento de errores en `503 Service Unavailable` y protección de `POST /ready`.** Devolver `err.Error()` directamente en `/ready` público podría filtrar nombres de proyecto GCP, endpoints gRPC o rutas de credenciales; `ReadyCheck` devuelve mensajes genéricos estáticos mientras `newRequestLoggerMiddleware` registra el `503` con `ERROR` interno en `log/slog`. En `main.go`, exigir `c.Request().Method == http.MethodGet` en ambos `Skipper` evita que un atacante use `POST /ready` (o `POST /health`) para esquivar el rate limiter.

---
## Versión 1.0.27 - 2026-12-03

### Cobertura `500` en `GetPacientesPage`, cabecera `Retry-After` en `429` y logging estructurado (`log/slog`)

- **Observabilidad y cumplimiento HTTP en `main.go` (cero dependencias nuevas):**
  - **Logging estructurado JSON (`log/slog`)**: reemplazados `log` estándar y `middleware.Logger()` por `newStructuredLogger` (`slog.NewJSONHandler`) con `slog.SetDefault` al inicio de `main()` y campo opcional `Logger *slog.Logger` en `serverConfig` para tests deterministas sin estado global.
  - **`newRequestLoggerMiddleware` y `RecoverWithConfig`**: `RequestLoggerWithConfig` (`HandleError: true`, `LogURIPath: true`, `LogRoutePath: true`) registra `http_request` omitiendo query strings (evita exponer filtros clínicos como `?nombre=...`) y cabeceras de autenticación; `RecoverWithConfig` emite `panic_recovered` conservando `500` JSON.
  - **Eventos de seguridad y cabecera `Retry-After` (`RFC 9110`)**: `calcRetryAfterSeconds` calcula enteros `>= 1` acotados a `maxRetryAfterSeconds = 86400`; `DenyHandler` fija `Retry-After` (tanto en `GET` como en `HEAD 429`) y registra `rate_limit_exceeded`; `KeyAuth` `ErrorHandler` registra `auth_unauthorized` sin volcar credenciales.
- **Tests y verificación CI (`handlers/paciente_test.go`, `main_test.go`, GitHub Actions):**
  - Agregado `repoErrorGetPage` y `TestGetPacientesPageErrorRepositorio` en `handlers/paciente_test.go`, cubriendo la rama `500` JSON controlada (`"Error al obtener pacientes paginados"`) cuando falla `repo.GetPage`.
  - Agregados `TestCalcRetryAfterSeconds` (8 subcasos incluyendo `1e-12`, `1e-309`, `0` y negativos) y `TestNewEchoStructuredLogging` (`http_request`, `auth_unauthorized` sin fuga de token ni query param, `rate_limit_exceeded` + `Retry-After`), además de `HEAD 429` y ráfaga `15` RPS (`Retry-After: 1`) en `TestNewEchoRateLimit`.
  - Suite completa en verde (`138` tests top-level: `nutricontrol` `77.9%`, `handlers` `88.5%`, `models` `[no statements]`, `pkg/firestore` `90.4%`; `go vet ./...` y `go build ./...` OK; auditoría independiente read-only `PASS`).
  - Confirmada vía `gh run list` la corrida en verde de CI `v1.0.26` (`44d99c0`, run `46864086014`, `26s` en `ubuntu-latest` con Go `1.26.1` y `-race -cover`).
- Commits: `2918228` (`test: cubrir respuesta 500 de repositorio en GetPacientesPage`) y `da488dc` (`feat: agregar Retry-After en 429 y logging estructurado slog en main.go`).

**Dificultades encontradas y por qué se construyó así:**

1. **Clasificación errónea `401` como `ERROR` en `RequestLoggerWithConfig` (detectada en fase RED).** Al revisar `middleware/key_auth.go` y `middleware/rate_limiter.go` en Echo `v4.16.0`, se comprobó una asimetría: `RateLimiterWithConfig` invoca `c.Error(DenyHandler)` y retorna `nil` (`v.Error == nil`), mientras que `KeyAuthWithConfig` retorna el `*echo.HTTPError` de `ErrorHandler` (`v.Error != nil`). Aunque `HandleError: true` escribe el `401`, evaluar inicialmente `if v.Error != nil` elevaba cada rechazo `401` (o `404`/`413`) a nivel `ERROR`. Acotar la condición a `v.Status >= 500 || (v.Error != nil && v.Status < 400)` mantiene `5xx` en `ERROR`, unifica `401`/`429` en `WARN` y deja el resto en `INFO`.
2. **Privacidad clínica y de secretos en los atributos `slog`.** `RequestLoggerConfig` con `LogURI: true` volcaría cadenas de consulta como `?nombre=PacienteSensible` en stdout; usar `LogURIPath: true` + `LogRoutePath: true` (y `c.Request().URL.Path` en `DenyHandler`/`ErrorHandler`, dejando `LogHeaders` en `nil` y omitiendo `err.Error()` en `auth_unauthorized`) protege tanto datos clínicos de búsqueda como tokens o `API_KEY`.
3. **Inyección de `Logger *slog.Logger` en `serverConfig` frente a `slog.Default()` global.** Depender exclusivamente de `slog.SetDefault` habría acoplado los tests de logs a estado global compartido; permitir `cfg.Logger` con fallback a `slog.Default()` posibilita pruebas unitarias aisladas sobre `bytes.Buffer` mientras `main()` inicializa JSON en `os.Stdout` antes de resolver repositorios y variables de entorno.
4. **Cálculo seguro de `Retry-After` entero ante tasas minúsculas.** `calcRetryAfterSeconds` aplica `math.Ceil(1.0/rps)` evitando emitir `0` o decimales no válidos en RFC 9110, y acota a `maxRetryAfterSeconds = 86400` antes de convertir a `int` para prevenir desbordamiento si `1.0/rps` produce `+Inf` con valores subnormales (`1e-309`). Además, `c.Response().Header().Set` previo a devolver `*echo.HTTPError` preserva `Retry-After` tanto en `c.JSON` (`GET 429`) como en `c.NoContent` (`HEAD 429`).

---
## Versión 1.0.26 - 2026-12-02

### Hardening HTTP (`TRUST_PROXY` / `IPExtractor`, tope de rate limit y digest `SHA-256`) y verificación CI `v1.0.25`

- **Hardening fino de red y autenticación en `main.go` (cero dependencias nuevas):**
  - `TRUST_PROXY` (`resolveTrustProxy`, `TrustProxy bool` en `serverConfig`, log de arranque `trust_proxy=%t`): valores vacíos o inválidos recurren de forma segura a `false`. Cuando `TrustProxy == false` (por defecto), `e.IPExtractor` se fija en `echo.ExtractIPDirect()` para ignorar cabeceras `X-Forwarded-For` y `X-Real-IP`; con `TRUST_PROXY=true`, aplica `echo.ExtractIPFromXFFHeader(echo.TrustLoopback(true), echo.TrustLinkLocal(true), echo.TrustPrivateNet(true))` para entornos tras Cloud Run o proxies privados.
  - **Tope entero seguro de rate limiting (`clampRateLimit`)**: definidas `maxRateLimitRPS = 100000` y `maxRateLimitBurst = 100000`, aplicadas de forma uniforme tanto en `resolveRateLimit` (incluyendo desbordamiento positivo `strconv.ErrRange` en `RATE_LIMIT_BURST`) como en `newEchoWithConfig`, evitando overflows silenciosos de `int(math.Ceil(rps))` ante valores astronómicos (`1e308`).
  - **Comparación constante de longitud fija en `API_KEY` (`crypto/sha256`)**: `expectedKeyHash := sha256.Sum256([]byte(apiKey))` precalculado al configurar el middleware y comparado frente a `sha256.Sum256([]byte(key))` mediante `subtle.ConstantTimeCompare(providedKeyHash[:], expectedKeyHash[:]) == 1`.
- **Tests y verificación CI (`main_test.go`, GitHub Actions):**
  - Agregados `TestResolveTrustProxy`, `TestNewEchoIPExtractor` (spoofing con `X-Forwarded-For`/`X-Real-IP`, proxy privado confiable `10.0.0.5`, falsificación a izquierda en `XFF` e IP pública directa) y nuevos casos en `TestLoadServerConfig`, `TestResolveRateLimit` (`±Inf`, `1e308`, `burst` fuera de tope y `ErrRange`), `TestNewEchoRateLimit` (`HEAD 429` sin cuerpo y `serverConfig` directo con `1e308`/burst excedido) y `TestNewEchoAPIKeyAuth` (claves vacías, cortas, prefijo parcial y longitud extendida).
  - Suite completa en verde (`135` tests top-level: `nutricontrol` `76.6%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `90.4%`; `go vet ./...` y `go build ./...` OK; auditoría independiente read-only de seguridad `PASS`).
  - Confirmada vía `gh run list` la corrida en verde de CI `v1.0.25` (`7ae1ab7`, run `46647487239`, `32s` en `ubuntu-latest` con Go `1.26.1` y `-race -cover`), validando `TestMockConcurrencia` sin data races.
- Commit: `71ad56f` (`fix: endurecer IPExtractor, tope de rate limit y comparación SHA-256 en API_KEY`).

**Dificultades encontradas y por qué se construyó así:**

1. **Extractor legacy de Echo v4 frente a `ExtractIPDirect()` por defecto.** Al revisar `ip.go` en Echo `v4.16.0`, se confirmó que omitir `e.IPExtractor` activa por retrocompatibilidad el extractor legacy que confía en `X-Forwarded-For` y `X-Real-IP` aunque no exista proxy inverso delante. Fijar `ExtractIPDirect()` cuando `TRUST_PROXY` está desactivado cierra ese vector de spoofing de IP por defecto, mientras que `TRUST_PROXY=true` habilita `ExtractIPFromXFFHeader` confiando solo en saltos directos loopback, link-local o de red privada *(tradeoff operacional: detrás de Cloud Run u otro balanceador L7 es necesario definir `TRUST_PROXY=true` para aislar cuotas por cliente final).*
2. **Overflow silencioso con `1e308` sin disparar `+Inf` ni error de `ParseFloat`.** `strconv.ParseFloat("1e308", 64)` devuelve `err == nil` y un `float64` finito, de modo que `math.IsInf` no lo filtraba; al convertir `int(math.Ceil(rps))` sin tope, el entero desbordaba a negativo (`-9223372036854775808`), provocando que `rate.Limiter` con `burst < 1` rechazara el 100% de las peticiones con `429`. Centralizar el clamping en `clampRateLimit` y reutilizarlo tanto en `resolveRateLimit` como en `newEchoWithConfig` (junto al manejo de `strconv.ErrRange` positivo en `RATE_LIMIT_BURST`) protege incluso construcciones directas de `serverConfig` manteniendo la duplicación en cero.
3. **Eliminación de fuga teórica de longitud en `subtle.ConstantTimeCompare`.** Aunque `ConstantTimeCompare` opera en tiempo constante cuando las longitudes coinciden, corta en O(1) si la clave recibida difiere en tamaño respecto a `API_KEY`. Precalcular `sha256.Sum256([]byte(apiKey))` al arrancar y comparar ambos digests `[32]byte` garantiza slices de longitud constante (`32` bytes) en cada petición sin sumar dependencias externas.
4. **Cobertura del fallback `X-Real-IP` bajo `TRUST_PROXY=true` verificada en librería.** `ExtractIPFromXFFHeader` procesa únicamente `X-Forwarded-For` (ignorando cabeceras aisladas `X-Real-IP` y cayendo a `directIP` si falta `XFF` o aparece una IP malformada), comportamiento verificado directamente sobre Echo `v4.16.0` (`ip.go`).

---
## Versión 1.0.25 - 2026-12-01

### Concurrencia segura en `MockPacienteRepository` (`sync.RWMutex`) y verificación CI `v1.0.24`

- **Adaptador mock thread-safe (`pkg/firestore/mock.go`)**:
  - Agregado `mu sync.RWMutex` a `MockPacienteRepository` (cierra la deuda técnica #3 de `docs/arquitectura-y-defensa.md`), conservando seguridad en valor cero (`&MockPacienteRepository{}`).
  - Protegidos los **13 métodos** de `PacienteRepository`: `RLock`/`RUnlock` en las 6 lecturas (`GetAll`, `GetPage`, `GetByID`, `GetInactivos`, `GetControles`, `GetControlByID`) y `Lock`/`Unlock` en las 7 escrituras (`Create`, `Update`, `Delete`, `Restore`, `AddControl`, `UpdateControl`, `DeleteControl`).
  - Extraído el helper interno sin lock `getByIDLocked(id string)` para los 5 métodos de controles clínicos, evitando deadlocks por re-entrada de `sync.RWMutex`.
  - Unificados `nextID` y `nextControlID` bajo `m.mu.Lock()` (eliminando la mezcla con `sync/atomic`), agregado `clonarPaciente` para clonar defensivamente `DeletedAt *time.Time` en `Create` y `GetInactivos`, y limpiado el slot final del slice en `DeleteControl`.
- **Tests de concurrencia y verificación CI (`pkg/firestore/mock_test.go`)**:
  - Agregado `TestMockConcurrencia` con 3 subtests (`creacion_y_lectura_concurrente_sin_perdidas`, `controles_y_ciclo_vida_concurrentes_zero_value` y `aislamiento_copia_defensiva_deleted_at`), ejercitando concurrentemente los 13 métodos de `PacienteRepository`.
  - Suite completa en verde (`133` tests top-level: `nutricontrol` `70.2%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `90.4%`; `TestMockConcurrencia -count=20` PASS en `0.265s`; `go vet ./...` con `copylocks` OK; `go build ./...` OK; auditoría independiente read-only de concurrencia `PASS`).
  - Confirmada vía `gh run list` la corrida en verde de CI `v1.0.24` (`4b0bf56`, run `46442775688`, `28s` en `ubuntu-latest` con Go `1.26.1` y `-race -cover`).
- Commit: `b5b6d02` (`feat: proteger concurrencia en MockPacienteRepository con sync.RWMutex`).

**Dificultades encontradas y por qué se construyó así:**

1. **Reproducción determinista en fase RED incluso sin `-race` en Windows.** Antes de incorporar el mutex, `TestMockConcurrencia` perdió `52` altas concurrentes sobre `m.store = append(...)` generando structs en cero (`350` en lugar de `402`) y provocó un cierre fatal del runtime de Go (`fatal error: concurrent map read and map write`) en `UpdateControl` sobre `m.controles`. Esto demostró el riesgo real incluso en ejecución local sin `gcc`/CGO.
2. **Trampa de deadlock por no-reentrancia de `sync.RWMutex` en Go.** Los 5 métodos de controles (`AddControl`, `GetControles`, `GetControlByID`, `UpdateControl` y `DeleteControl`) invocaban internamente `m.GetByID`. Si cada método tomara `Lock()` o `RLock()` y luego `GetByID` volviera a solicitar `RLock()`, se produciría deadlock inmediato (`Lock → RLock` o `RLock → RLock` con un escritor esperando). Extraer `getByIDLocked` (que asume lock retenido por el invocador) elimina toda re-entrada.
3. **Unificación de sincronización bajo `m.mu.Lock()` y compatibilidad zero-value.** Mantener `atomic.AddInt64` junto a `m.mu.Lock()` duplicaba mecanismos sin beneficio; incrementar `m.nextID` y `m.nextControlID` dentro de la sección crítica simplifica el código y deja todos los campos mutables bajo un único invariante de lock. Al ser `sync.RWMutex` válido en su valor cero, `&MockPacienteRepository{}` sigue funcionando sin constructor.
4. **Aislamiento de punteros y slices tras liberar el lock.** Aunque `GetAll`, `GetPage` y `GetControles` ya devolvían slices nuevos, `models.Paciente.DeletedAt` es un puntero `*time.Time`: sin clonación defensiva, mutar `*inactivos[0].DeletedAt` alteraba el estado interno del repositorio. `clonarPaciente` copia el valor del timestamp en `Create` y `GetInactivos`, y `DeleteControl` desplaza con `copy` y limpia el slot final para evitar retención en el backing array.
5. **Limitación local de `-race` en Windows frente a CI Linux.** Al carecer de `gcc`/CGO en Windows local, el cambio se validó combinando ejecución repetida (`-count=20`), `go vet` (`copylocks`) y auditoría independiente read-only, dejando la corrida runtime con `go test -race` cubierta en `.github/workflows/ci.yml` (`ubuntu-latest`) tras el push.

---
## Versión 1.0.24 - 2026-11-30

### Paginación nativa con cursores `StartAfter` (`GetPage` y `GET /pacientes/page`) y verificación CI `v1.0.23`

- **Puerto y adaptadores (`pkg/firestore/paciente_repo.go`, `repo.go`, `mock.go`)**:
  - Agregado método aditivo `GetPage(ctx context.Context, limit int, cursor string) ([]models.Paciente, string, error)` y constante `defaultPageLimit = 10` en `PacienteRepository`, conservando `GetAll` intacto para los endpoints agregados (`reporte`, `stats`, `search`, `count`, `export`, `edad`).
  - `PacienteFirestoreRepo.GetPage`: lee lotes acotados de `limit+1` documentos ordenados por `firestore.DocumentID` ascendente (`__name__`) con `StartAfter(scanCursor)`, filtrando `p.DeletedAt != nil` en Go y avanzando `scanCursor` por cada documento leído hasta reunir `limit+1` activos; emite `nextCursor` únicamente si existe un `(limit+1)`-ésimo paciente activo.
  - `MockPacienteRepository`: asignados `ID: "paciente-001"` y `"paciente-002"` al seed de `NewMockPacienteRepository()` (`nextID: 100`); `GetPage` filtra activos, ordena por `ID` ascendente, omite `p.ID <= cursor` y devuelve copia defensiva (`[]` no `nil`).
- **Endpoint HTTP dedicado (`handlers/paciente.go`)**:
  - Nuevo struct `RespuestaPaginadaPacientes` (`items`, `next_cursor`) y handler `GetPacientesPage` (`GET /pacientes/page?cursor=&limit=`), registrado en `SetupRoutes` antes de `/pacientes/:id` (cubierto automáticamente por `API_KEY`).
  - Recorta `cursor` con `strings.TrimSpace` y rechaza `strings.Contains(cursor, "/")` con `400 Bad Request`; reutiliza `paginacionDesdeQuery` (default `10`) y acota con `maxPageLimit = 100`.
- **Tests y verificación CI (`pkg/firestore/repo_test.go`, `mock_test.go`, `handlers/paciente_test.go`)**:
  - `fakeFirestoreServer.RunQuery` ampliado para soportar `StructuredQuery.OrderBy` (`__name__`), `StartAt` (`ReferenceValue`, `Before: false`) y `Limit`.
  - Nuevos tests: `TestMockGetPage`, `TestFirestoreRepoGetPage`, `TestGetPacientesPageOK` y `TestGetPacientesPageLimitesYCursorInvalido` (`132` tests top-level en verde: `nutricontrol` `70.2%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `86.5%`; `go vet ./...` y `go build ./...` OK; auditoría independiente read-only `PASS`).
  - Confirmada vía `gh run list` la corrida en verde de CI `v1.0.23` (`56b4de2`, run `46133299193`, `25s` en `ubuntu-latest` con `-race -cover`).
- Commit: `07956a7` (`feat: agregar paginación con cursores StartAfter (GetPage y GET /pacientes/page)`).

**Dificultades encontradas y por qué se construyó así:**

1. **Endpoint dedicado `GET /pacientes/page` (`{"items": [...], "next_cursor": "..."}`) frente a modificar `GET /pacientes`.** Cambiar la forma JSON de `GET /pacientes` rompería consumidores que esperan `[Paciente]`, y devolver el cursor solo en una cabecera `X-Next-Cursor` exigiría ampliar `CORS ExposeHeaders` y acoplar la lectura a headers HTTP. Un endpoint dedicado mantiene 100% intacto `GET /pacientes` y ofrece un contrato autocontenido.
2. **Lotes `limit+1` sobre `OrderBy(DocumentID)` en Firestore sin `where(deleted_at == nil)` ni índices compuestos.** Filtrar `DeletedAt == nil` directamente en Firestore excluiría registros creados antes de v1.0.13 sin ese campo, y un único `.Limit(limit+1)` devolvería páginas incompletas o un `next_cursor` falso si la cola contuviera pacientes con soft delete. Actualizar `scanCursor = doc.Ref.ID` en cada documento y acumular hasta `limit+1` activos garantiza páginas completas, ausencia de falsos cursores al final y cero índices compuestos adicionales (`__name__` automático).
3. **Serialización real `ReferenceValue` de `.StartAfter(string)` en `cloud.google.com/go/firestore@v1.28.0`.** Al revisar `fieldValuesToCursorValues` en el SDK se verificó que `OrderBy(DocumentID, Asc).StartAfter(docID)` codifica `StartAt.Values[0]` como `ReferenceValue` (`q.path + "/" + docID`, `Before: false`) y no como `StringValue`. Implementar `OrderBy`, `StartAt` y `Limit` en `fakeFirestoreServer.RunQuery` permitió validar `GetPage` contra el `*firestore.Client` real in-process.
4. **Seed del mock sin IDs (`""`) y orden lexicográfico estable.** Los pacientes semilla `Juan Perez` y `Maria Gomez` en `NewMockPacienteRepository()` tenían `ID: ""`, lo cual rompía el cursor inicial en `GetPage(..., 1, "")`, y usar `"paciente-1"`/`"paciente-2"` habría ordenado `"paciente-101"` antes que `"paciente-2"`. Asignar `"paciente-001"` y `"paciente-002"` (`nextID: 100`) conserva el orden natural hasta `"paciente-999"` sin afectar tests previos *(superando `"paciente-999"`, `"paciente-1000"` ordenará antes que `"paciente-101"` como string estándar)*.
5. **Validación preventiva de `/` en `cursor` HTTP y tope `maxPageLimit = 100`.** Como el SDK concatena `q.path + "/" + docID`, un `cursor` con `/` produciría una referencia de ruta inválida en Firestore real; rechazar `/` en `GetPacientesPage` (`400 Bad Request`) y acotar `limit <= 100` protege el servidor ante peticiones abusivas *(la validación de `/` reside en la capa HTTP; llamadas Go directas a `GetPage` asumen IDs válidos y no se agregó mock de error para la rama `500`)*.

---
## Versión 1.0.23 - 2026-11-28

### Autenticación HTTP opcional por `API_KEY` (`KeyAuthWithConfig`) y verificación CI `v1.0.22`

- **Autenticación opcional por `API_KEY` (`main.go`, `main_test.go`)**:
  - `resolveAPIKey`: normaliza `API_KEY` con `strings.TrimSpace` y desactiva autenticación sin `panic` si falta o solo contiene espacios (emitiendo aviso sin imprimir el valor recibido). En arranque solo se registra `auth_enabled=%t`.
  - `newEchoWithConfig`: cuando `APIKey != ""` registra `middleware.KeyAuthWithConfig` en la cadena `RequestID` → `Logger` → `Recover` → `CORSWithConfig` (opcional, añadiendo `"X-API-Key"` a `AllowHeaders`) → `RateLimiterWithConfig` (opcional) → `KeyAuthWithConfig` (opcional) → `BodyLimit`.
  - `KeyLookup: "header:Authorization,header:X-API-Key"` con `AuthScheme: "Bearer"`, validación mediante `crypto/subtle.ConstantTimeCompare`, `Skipper` acotado exclusivamente a `OPTIONS`, `GET /health` y `GET /` (protegiendo todas las rutas clínicas `/pacientes*` tanto en lectura como en escritura), y `ErrorHandler` devolviendo `echo.NewHTTPError(http.StatusUnauthorized, map[string]string{"error": "No autorizado"})`.
  - Tests nuevos/ampliados en `main_test.go`: `TestLoadServerConfig`, `TestResolveAPIKey` y `TestNewEchoAPIKeyAuth` (`128` tests top-level en verde: `nutricontrol` `70.2%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`; `go vet ./...` y `go build ./...` OK; auditoría independiente read-only de seguridad `PASS`; cero dependencias añadidas en `go.mod`).
- **Verificación de CI `v1.0.22`**: confirmada vía `gh run list` la corrida verde de `.github/workflows/ci.yml` sobre `22d8a7b` (run `45982386942`, `1m17s` en `ubuntu-latest` con Go `1.26.1` y `-race -cover`).
- Commit: `de5c6e5` (`feat: agregar autenticación opcional por API key en main.go`).

**Dificultades encontradas y por qué se construyó así:**

1. **Unificación de respuesta `401` mediante `ErrorHandler` frente al `400 Bad Request` predeterminado de Echo.** Sin `ErrorHandler` personalizado, `middleware.KeyAuthWithConfig` responde `400` cuando falta la cabecera (`ErrKeyAuthMissing`) y `401` cuando la clave es inválida. Retornar `echo.NewHTTPError(http.StatusUnauthorized, map[string]string{"error": "No autorizado"})` unifica ambos rechazos en `401` JSON consistente, conserva `Access-Control-Allow-Origin` y responde `NoContent(401)` en `HEAD`.
2. **`KeyLookup` limpio con `AuthScheme: "Bearer"` y ampliación de `CORSConfig.AllowHeaders`.** Al revisar `createExtractors` en Echo `v4.16.0`, se comprobó que `"header:Authorization,header:X-API-Key"` con `AuthScheme: "Bearer"` recorta `"Bearer "` de forma case-insensitive únicamente sobre `Authorization` (rechazando `"Bearer "` vacío) y lee `X-API-Key` completo sin prefijo; además se incorporó `"X-API-Key"` en `CORSConfig.AllowHeaders` para que preflights `OPTIONS` en navegador no bloqueen clientes que usen esa cabecera.
3. **Protección completa de rutas clínicas (`/pacientes*`) y precedencia `RateLimit` → `KeyAuth` → `BodyLimit`.** Debido a que `GET /pacientes*` y `/export` exponen información clínica sensible, `Skipper` exime únicamente `OPTIONS`, `GET /health` y `GET /` (protegiendo variantes como `/health/`, mayúsculas o `POST /health` gracias a `Router.Find` previo). Colocar `RateLimiter` delante frena fuerza bruta con `429` antes de validar claves, y colocar `KeyAuth` antes de `BodyLimit` evita consumir memoria leyendo cuerpos de peticiones no autenticadas.
4. **Supuestos y tradeoffs operacionales de seguridad.** Se eligió `API_KEY` único frente a `JWT` para mantener cero dependencias externas mientras no haya multi-usuario/roles; `subtle.ConstantTimeCompare` compara en tiempo constante cuando coincide la longitud (un digest SHA-256 previo evitaría filtrar longitud si fuera requerido); en producción requiere terminación HTTPS/TLS externa (Cloud Run/proxy), clave de alta entropía (>= 32 bytes) y el supuesto de proxy confiable para `c.RealIP()` en el rate limiter.

---
## Versión 1.0.22 - 2026-11-27

### Rate limiting opcional por IP en `main.go` y hoja de ruta `plan.md`

- **Rate limiting opcional por IP (`main.go`, `main_test.go`, `go.mod`)**:
  - `resolveRateLimit(rpsEnv, burstEnv)`: lee `RATE_LIMIT_RPS` y `RATE_LIMIT_BURST` de forma segura; valores vacíos, `<= 0`, no numéricos o `NaN`/`Inf` dejan el limitador desactivado sin `panic`, mientras un burst ausente o `<= 0` usa `max(1, ceil(rps))`.
  - `newEchoWithConfig`: registra `middleware.RateLimiterWithConfig` + `middleware.NewRateLimiterMemoryStoreWithConfig` (`defaultRateLimitTTL = 3m` sobre `golang.org/x/time/rate`) en la cadena `RequestID` → `Logger` → `Recover` → `CORSWithConfig` (opcional) → `RateLimiterWithConfig` (opcional) → `BodyLimit`.
  - `Skipper` exime preflights `OPTIONS` y `GET /health` (`c.Path() == "/health"`); `DenyHandler` responde `echo.NewHTTPError(http.StatusTooManyRequests, map[string]string{"error": "Demasiadas peticiones, intente nuevamente más tarde"})` conservando cabeceras CORS en `429` y emitiendo `NoContent` en `HEAD`.
  - `go.mod`: `golang.org/x/time v0.16.0` promovido a `require` directo vía `go mod tidy` sin nuevas dependencias externas.
  - Tests en `main_test.go`: actualizado `TestLoadServerConfig` y añadidos `TestResolveRateLimit` (12 subcasos) y `TestNewEchoRateLimit` (`126` tests top-level en verde: `nutricontrol` `67.3%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`; `go vet ./...` y `go build ./...` OK; auditoría independiente read-only de seguridad `PASS`).
- **Hoja de ruta y verificación previa (`plan.md`, CI `v1.0.21`)**:
  - Creado `plan.md` en la raíz con el plan técnico para las próximas sesiones (Receta A autenticación HTTP `API_KEY`/`JWT`, Receta B paginación `StartAfter` en Firestore + `fakeFirestoreServer.RunQuery`, concurrencia opcional en mock y checklist ODD).
  - Confirmada vía `gh run list` / `gh run view 45799288074` la corrida en verde de CI `v1.0.21` (`564c1c3`, `39s` en `ubuntu-latest` con Go `1.26.1` y `-race`).
- Commit: `76fdb3b` (`feat: agregar rate limiting opcional por IP en main.go`).

**Dificultades encontradas y por qué se construyó así:**

1. **Orden `CORS` → `RateLimit` → `BodyLimit` y uso de `c.Path() == "/health"` en `Skipper`.** Al colocar `CORSWithConfig` antes de `RateLimiterWithConfig`, Echo escribe `Access-Control-Allow-Origin` antes de evaluar la cuota por IP, evitando que clientes web confundan un `429` con un bloqueo CORS; ubicar `BodyLimit` detrás evita leer el cuerpo en peticiones ya rechazadas. Además, como `e.Use(...)` se ejecuta tras `Router.Find`, `c.Path()` ya viene resuelto y permite eximir `/health` y `OPTIONS` sin abrir rutas inexistentes (`c.Path() == ""`).
2. **`echo.NewHTTPError(429, map[string]string{...})` frente a `c.JSON` directo en `DenyHandler`.** `RateLimiterWithConfig` delega el rechazo llamando a `c.Error(config.DenyHandler(...))`. Devolver `*echo.HTTPError` con un mapa evita que `DefaultHTTPErrorHandler` envuelva la respuesta en `{"message": ...}`, mantiene uniforme `{"error": ...}`, registra el error en `Logger` y delega a Echo enviar `NoContent(429)` ante `HEAD`.
3. **Configuración opt-in sin dependencias nuevas ni ruptura de tests.** Mantener el limitador apagado por defecto cuando falta `RATE_LIMIT_RPS` (igual que `CORS_ALLOWED_ORIGINS`) evita romper entornos locales o suites existentes, y promueve a directa la librería `golang.org/x/time/rate` que Echo ya incluía de forma transitiva.
4. **Supuestos operacionales detectados en la auditoría de seguridad (`c.RealIP()` y memoria por instancia).** Sin `e.IPExtractor` explícito, `c.RealIP()` confía en `X-Forwarded-For`/`X-Real-IP` (adecuado tras el balanceador de Cloud Run, pero susceptible a spoofing si la API se expusiera directamente sin proxy confiable), y `RateLimiterMemoryStore` mantiene cuotas por réplica con TTL de `3m` sin cabecera `Retry-After` (un `RATE_LIMIT_RPS` astronómico > `math.MaxInt` también desbordaría `int(math.Ceil(rps))`). Estas limitaciones quedan documentadas en `docs/arquitectura-y-defensa.md`.

---
## Versión 1.0.21 - 2026-11-26

### Filtrado temporal en resumen de controles (`?desde=&hasta=`), verificación CI v7 y `Dockerfile` multi-stage

- **Filtrado temporal opcional en `GET /pacientes/:id/controles/resumen` (`handlers/paciente.go`, `handlers/paciente_test.go`)**:
  - `GetResumenControlesPaciente` reutiliza `obtenerControlesFiltrados(c, repo)` para aceptar `?desde=&hasta=` (`YYYY-MM-DD` inclusivo hasta `23:59:59.999999999 UTC` o `RFC3339`), manteniendo retrocompatibilidad total cuando no se envían query params.
  - Rango sin coincidencias devuelve `200 OK` con `total_controles: 0` (omitiendo `fecha_inicio` y `fecha_fin` vía `omitempty`), rango de un control deja deltas en `0`, paciente inexistente o soft-deleted responde `404` y fechas inválidas o rango invertido (`desde > hasta`) responden `400`.
  - Tests nuevos: `TestGetResumenControlesPacienteFiltroFechas` (5 subcasos) y `TestGetResumenControlesPacienteFiltroFechasInvalidas` (3 subcasos).
- **Verificación de CI v7 y contenerización minimalista (`Dockerfile`, `.dockerignore`)**:
  - Confirmada vía `gh run view 45597881616` la corrida verde de `.github/workflows/ci.yml` sobre `v1.0.20` (`bd622f1`, `1m24s` en `ubuntu-latest`, Go `1.26.1`, `actions/checkout@v7` y `actions/setup-go@v7`, `go test -race -cover`, sin anotaciones de deprecación de Node.js 20).
  - Creado `Dockerfile` multi-stage: compilación estática Linux (`golang:1.26-alpine`, `CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w"`) sobre runtime `gcr.io/distroless/static-debian12:nonroot` (`USER nonroot:nonroot`, `ENV PORT=8080`, `EXPOSE 8080`, `ENTRYPOINT ["/nutricontrol"]`).
  - Creado `.dockerignore` excluyendo `.git/`, `.github/`, `.gitignore`, `.atl/`, `odd/`, `docs/`, `specs/`, `todo`, `*.md`, `*.exe`, `*.dll`, `Dockerfile` y `.dockerignore`.
  - Validados suite Go (`124` tests top-level en verde: `nutricontrol` `59.1%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`; `go vet ./...` y `go build ./...` OK), `docker build` + smoke test de contenedor (`22.049.372 bytes`, `User: nonroot:nonroot`, `GET /health` `200`, `GET /` `200`, `POST /pacientes` `201` y cierre limpio por `SIGTERM` con `"Servidor detenido correctamente"`) y verificación independiente read-only `PASS`.
- Commits: `92f26e3` (`feat: soportar filtro temporal desde/hasta en resumen de controles`) y `714f97a` (`build: agregar Dockerfile multi-stage y .dockerignore`).

**Dificultades encontradas y por qué se construyó así:**

1. **Reutilización directa de `obtenerControlesFiltrados` frente a duplicación en `GetResumenControlesPaciente`.** Antes `GetResumenControlesPaciente` repetía la validación de `:id`, `repo.GetByID` y `repo.GetControles`. Sustituir ese bloque por `obtenerControlesFiltrados` (ya compartido por `GetControlesPaciente` y `ExportControlesPacienteCSV`) unifica la precedencia `404` antes que `400`, el ajuste de `hasta` (`YYYY-MM-DD`) a fin de día UTC y el rechazo de rangos invertidos, sin aplicar paginación al resumen agregado.
2. **Semántica `200 OK` con `total_controles: 0` cuando un rango no devuelve controles.** A diferencia de `GET /pacientes/:id/controles/ultimo` (un recurso puntual que devuelve `404`), `/resumen` representa un agregado evolutivo; responder `200 OK` con `total_controles: 0` y sin `fecha_inicio`/`fecha_fin` mantiene coherencia con el caso base sin controles y evita que un filtro temporal vacío rompa consumidores gráficos.
3. **Elección de `gcr.io/distroless/static-debian12:nonroot` y `ENTRYPOINT` en forma exec.** Un binario Go `CGO_ENABLED=0` podría correr sobre `scratch`, pero el adaptador de Cloud Firestore requiere certificados CA (`/etc/ssl/certs`) para TLS/gRPC y datos de zona horaria además de ejecución sin privilegios `root`. `distroless/static-debian12:nonroot` aporta esa base en ~22 MB sin shell ni utilidades innecesarias, y `ENTRYPOINT ["/nutricontrol"]` en forma exec garantiza que `docker stop` entregue `SIGTERM` directamente al proceso PID 1 (`signal.NotifyContext` en `main.go`).
4. **Aislamiento de contexto Docker y separación del commit `build:` (`Risk: item 5`).** Excluir `.git/`, documentación y binarios Windows en `.dockerignore` evita invalidar la caché de `go mod download` al editar docs y mantiene fuera del contexto de build archivos ajenos al runtime; commitear `Dockerfile`/`.dockerignore` aparte del cambio funcional facilita auditoría y rollback independiente de infraestructura.

---
## Versión 1.0.20 - 2026-11-25

### Hardening de entrada HTTP (`BodyLimit` y `CORS`), endurecimiento de tipos en `PatchPaciente` y propagación estricta de `413`

- **Endurecimiento de `PatchPaciente` y unificación de helpers JSON (`handlers/paciente.go`)**:
  - Extraídos `manejarBindError`, `bindJSONStrict`, `leerBodyPatchJSON`, `extraerStringJSON` y `extraerFloatJSON`.
  - `PatchPaciente`: rechaza payload `null` (`400`), exige tipos JSON exactos en todos los campos (`nombre`, `edad`, `peso`, `porcentaje_grasa`, `altura`, `notas`), rechaza decimales en `edad` (`e != math.Trunc(e)`) y valores `NaN`/`Inf`, eliminando el panic de `notas.(string)` sin `, ok` y los `200 OK` silenciosos ante tipos incorrectos.
  - `bindJSONStrict` sustituye `c.Bind` en `CreatePaciente`, `CreatePacientesBatch`, `UpdatePaciente`, `CreateControlPaciente` y `UpdateControlPaciente` para leer con `io.ReadAll` antes de decodificar JSON y propagar `413` con `manejarBindError`.
- **Middleware `BodyLimit` y `CORS` configurable en `main.go`**:
  - `serverConfig`, `loadServerConfig`, `resolveBodyLimit` (validando `BODY_LIMIT` con `github.com/labstack/gommon/bytes.Parse`, default `"1M"`, revirtiendo valores `<= 0` o inválidos sin panic) y `parseCORSOrigins` (`CORS_ALLOWED_ORIGINS` separado por comas).
  - `newEchoWithConfig`: registra `RequestID` → `Logger` → `Recover` → `CORSWithConfig` (solo si `len(CORSAllowedOrigins) > 0`, `AllowCredentials: false`, seguro por defecto) → `BodyLimit`, e instala `strictJSONSerializer` en `e.JSONSerializer`.
  - `go.mod`: `github.com/labstack/gommon v0.5.0` promovido a `require` directo vía `go mod tidy`.
- **Tests (`handlers/paciente_test.go`, `main_test.go`)**:
  - Agregados `TestPatchPacienteTiposInvalidos`, `TestResolveBodyLimit`, `TestParseCORSOrigins`, `TestLoadServerConfig`, `TestNewEchoBodyLimit` (cubre `Content-Length` y streaming `ContentLength = -1` en los 7 endpoints de escritura), `TestNewEchoCORS` y `TestStrictJSONSerializerDeserializePropaga413` (`122` tests top-level en verde: `nutricontrol` `59.1%`, `handlers` `88.1%`, `pkg/firestore` `85.0%`; `go test -count=50 .` OK; verificación independiente read-only `PASS`).
- **Documentación de arquitectura y defensa (`docs/arquitectura-y-defensa.md`)**:
  - Creada la guía técnica con mapa de capas, decisiones/tradeoffs, preguntas probables de defensa con evidencia exacta y deuda técnica vigente, enlazada en `PROJECT_INDEX.md` y `docs/organizacion-documentacion.md`.
- Commits: `32e92d3` (`fix: endurecer tipos JSON en PatchPaciente y lectura estricta bindJSONStrict`) y `86e94d9` (`feat: agregar BodyLimit, CORS configurable y strictJSONSerializer en main.go`).

**Dificultades encontradas y por qué se construyó así:**

1. **Sustitución de `json.NewDecoder` por lectura estricta (`strictJSONSerializer` y `bindJSONStrict`) para impedir bypass de `BodyLimit` en Go `<= 1.26`.** Durante la auditoría independiente de seguridad, se detectó que `echo.DefaultJSONSerializer` usa `json.NewDecoder(req.Body).Decode`, el cual en `encoding/json` v1 (`Go <= 1.26`, versión declarada en `go.mod` y usada por el runner de CI) escanea el buffer antes de comprobar `err != nil`: si `middleware.BodyLimit` (`limitedReader.Read`) devuelve `(n, echo.ErrStatusRequestEntityTooLarge)` junto con el cierre `}`/`]` de un payload streaming (`ContentLength = -1`), `json.Decoder` podía retornar `nil` descartando el `413`. Al leer localmente con Go `1.27.2` (`json/v2` por defecto) el test pasaba igual, lo que habría ocultado la diferencia con CI. Con `strictJSONSerializer` en `main.go` y `bindJSONStrict` en `handlers/paciente.go` (más `TestStrictJSONSerializerDeserializePropaga413` usando `partialLimitReader`), se garantiza `413` determinista en ambas versiones de Go.
2. **Validación previa de `BODY_LIMIT` para evitar `panic` al iniciar Echo.** `middleware.BodyLimit` lanza `panic` si recibe un string inválido. Validar `BODY_LIMIT` en `resolveBodyLimit` con la misma función `bytes.Parse` de Echo (y rechazar `<= 0`) asegura que una variable mal configurada registre un aviso y caiga de forma segura en `"1M"`.
3. **CORS desactivado por defecto en lugar del `*` predeterminado de Echo.** `middleware.CORSWithConfig` con `AllowOrigins` vacío aplica por defecto `["*"]`. Condicionar su registro a `len(cfg.CORSAllowedOrigins) > 0` con `AllowCredentials: false` mantiene política restrictiva same-origin cuando `CORS_ALLOWED_ORIGINS` no está definida.
4. **Corrección integral de `PatchPaciente` al resolver `notas.(string)`.** En la fase RED de `TestPatchPacienteTiposInvalidos` se confirmó el `panic` al recibir `{"notas": 123}`/`{"notas": null}`, junto con respuestas `200 OK` silenciosas para `null` o tipos inválidos en el resto de campos y truncamiento silencioso de decimales en `edad`. Extraer `extraerStringJSON` y `extraerFloatJSON` unificó las guardas estrictas entre `PatchPaciente` y `PatchControlPaciente`.

---
## Versión 1.0.19 - 2026-11-24

### Actualización de CI a Node.js 24 con reporte de cobertura y endpoint `GET /pacientes/:id/controles/ultimo`

- **Pipeline CI en GitHub Actions (`.github/workflows/ci.yml`)**:
  - Actualizados `actions/checkout@v4` → `actions/checkout@v7` (`v7.0.1`) y `actions/setup-go@v5` → `actions/setup-go@v7` (`v7.1.0`), tras verificar vía `gh api` sus `action.yml` confirmando runtime `node24` y compatibilidad con `go-version-file: go.mod`, eliminando el aviso de deprecación de Node.js 20.
  - Añadido `-cover` al paso de tests: `go test -race -cover -count=1 ./...`.
  - Commit: `894c816 ci: actualizar checkout y setup-go a v7 (Node 24) y sumar cobertura`.
- **Nuevo endpoint `GET /pacientes/:id/controles/ultimo` (`handlers/paciente.go`)**:
  - Handler `GetUltimoControlPaciente`: valida `id` (`400`), verifica paciente activo (`404`, excluyendo registros soft-deleted), obtiene controles cronológicos vía `repo.GetControles` (`500` ante fallo del repositorio), responde `404 Not Found` explícito si el paciente aún no tiene controles registrados (`"No se encontraron controles clínicos para el paciente con ID " + id`) y devuelve `200 OK` con `controles[len(controles)-1]`.
  - Rutas `/pacientes/:id/controles/ultimo` y `/pacientes/{id}/controles/ultimo` registradas en `SetupRoutes` antes de `/pacientes/:id/controles/:controlId` y `/pacientes/{id}/controles/{controlId}`.
  - Tests nuevos en `handlers/paciente_test.go`: `TestGetUltimoControlPacienteOK` (orden cronológico independiente de inserción, actualización tras borrar el más reciente y no colisión con `:controlId`) y `TestGetUltimoControlPacienteErrores` (table-driven: paciente sin controles, inexistente y soft-deleted) — `115` tests top-level en verde (`nutricontrol` `45.0%`, `handlers` `87.7%`, `pkg/firestore` `85.0%`).
  - Commit: `c89e0f5 feat: endpoint GET /pacientes/:id/controles/ultimo`.

**Dificultades encontradas y por qué se construyó así:**

1. **Colisión de Echo v4 entre `/controles/ultimo` y `/controles/:controlId` durante la fase RED.** Al correr `TestGetUltimoControlPaciente` antes de registrar la ruta estática `/ultimo`, Echo v4 capturó `"ultimo"` como parámetro `:controlId` llamando a `GetControlPacienteByID` y devolviendo `404` con `"No se encontró control clínico con ID ultimo"`. Ubicar `/pacientes/:id/controles/ultimo` inmediatamente después de `/export` y antes de `/:controlId` garantizó la prioridad estática del router.
2. **Respuesta `404` frente a struct cero cuando un paciente activo no tiene controles.** A diferencia de `GET /pacientes/:id/controles/resumen` (un agregado estadístico donde `total_controles: 0` es válido), `/ultimo` representa un único recurso `ControlClinico`. Devolver `200 OK` con un struct vacío (`0001-01-01T00:00:00Z`, `peso: 0`) induciría datos clínicos falsos en consumidores; responder `404 Not Found` con mensaje explícito mantiene coherencia REST con `GET /controles/:controlId`.
3. **Verificación contractual de runtime Node.js 24 en acciones de GitHub antes de actualizar el workflow.** En lugar de adivinar tags mayores de `actions/checkout` y `actions/setup-go`, se consultaron los últimos releases (`v7.0.1` y `v7.1.0`) y sus `action.yml` reales vía `gh api`, confirmando `runs.using: node24` y preservación de `go-version-file: go.mod`, validado además por verificación independiente read-only (`PASS`).

---
## Versión 1.0.18 - 2026-11-23

### Hardening HTTP y ciclo de vida en `main.go`, consulta/edición parcial de controles (`GET/PATCH /pacientes/:id/controles/:controlId`) y verificación de CI

- **Hardening HTTP y graceful shutdown (`main.go`, `main_test.go`)**:
  - `resolveAddr(portEnv)`: soporte de variable de entorno `PORT` con normalización (`"9090"` → `":9090"`, `":3000"` preservado, default `":8080"`).
  - `newEcho(repo)`: registra middlewares operativos de Echo v4 en orden `RequestID` → `Logger` → `Recover` (`HideBanner = true`), rutas de dominio vía `handlers.SetupRoutes` y ruta raíz `GET /`.
  - `newServer(addr, repo)`: configura `*http.Server` con timeouts explícitos (`ReadHeaderTimeout: 5s`, `ReadTimeout: 15s`, `WriteTimeout: 15s`, `IdleTimeout: 60s`).
  - `serve` y `runServer`: ciclo de vida con `signal.NotifyContext` (`os.Interrupt`, `syscall.SIGTERM`), apagado ordenado `srv.Shutdown` con timeout de `10s` y drenado garantizado de `errCh` (buffer `1`) para evitar fugas de goroutines.
  - Tests nuevos en `main_test.go`: `TestResolveAddr`, `TestNewEchoMiddlewaresYRoutes` (verificando `X-Request-ID` y captura de `panic` → `500`), `TestNewServerTimeouts` y `TestServeGracefulShutdown` (petición HTTP real sobre `127.0.0.1:0` y apagado ordenado).
  - Commit: `161afbf feat: hardening HTTP, PORT por env var, middlewares y graceful shutdown en main.go`.
- **Consulta puntual y actualización parcial de control clínico (`GET/PATCH /pacientes/:id/controles/:controlId`)**:
  - Puerto y adaptadores (`pkg/firestore/paciente_repo.go`, `mock.go`, `repo.go`): agregado `GetControlByID(ctx, pacienteID, controlID)` con paridad entre `MockPacienteRepository` (`nil`-safe, copia defensiva, exclusión de soft-deleted, `ErrControlNoEncontrado`) y `PacienteFirestoreRepo` (reutilizando `obtenerControlExistente` y normalizando `ID`/`PacienteID`).
  - Handlers (`handlers/paciente.go`):
    - `GetControlPacienteByID` (`GET /pacientes/:id/controles/:controlId`): devuelve `200 OK` con el control, `404` si paciente o control no existen (o pertenecen a otro paciente) y `500` ante fallos internos.
    - `PatchControlPaciente` (`PATCH /pacientes/:id/controles/:controlId`): actualiza únicamente los campos enviados (`fecha` en `YYYY-MM-DD`/`RFC3339`, `peso`, `porcentaje_grasa`, `notas`) con validación estricta de tipos JSON y rangos clínicos (`400`), recalcula `IMC` según `paciente.Altura` vigente y persiste mediante `UpdateControl`.
  - Rutas registradas en `SetupRoutes` ubicando `GET /pacientes/:id/controles/:controlId` explícitamente después de `/resumen` y `/export` para preservar la precedencia estática en Echo v4.
  - Tests nuevos (`handlers/paciente_test.go`, `pkg/firestore/mock_test.go`, `pkg/firestore/repo_test.go`): `TestGetControlPacienteByIDOK`, `TestGetControlPacienteByIDErrores`, `TestPatchControlPacienteOK`, `TestPatchControlPacienteErrores`, `TestMockGetControlByID` y `TestFirestoreRepoGetControlByID` (113 tests top-level en verde).
  - Commit: `db52369 feat: consulta puntual y actualización parcial de controles clínicos (GET/PATCH)`.
- **Verificación de CI en GitHub Actions**:
  - Comprobada vía `gh run view 44898033376` la primera ejecución exitosa de `.github/workflows/ci.yml` sobre `main` (`46e9d59`, `Go Vet, Test (race) & Build` en `1m26s`).
  - Detectada anotación informativa de deprecación de Node.js 20 en `actions/checkout@v4` y `actions/setup-go@v5` (ejecutados en Node.js 24 por el runner).

**Dificultades encontradas y por qué se construyó así:**

1. **Testabilidad determinista del `graceful shutdown` sin puertos fijos ni fugas de goroutines.** `e.Start(":8080")` acopla el enlace TCP y el bucle de servicio dentro de `main()`, impidiendo probar el apagado ordenado en paralelo o sin colisiones de puerto. Separar `newEcho`, `newServer`, `serve(ctx, srv, ln, timeout)` y `runServer` permitió inyectar un `net.Listener` efímero (`127.0.0.1:0`), enviar una petición real a `/health`, cancelar el contexto y drenar `errCh` (buffer `1`) tras `srv.Shutdown`, verificado en `50/50` ejecuciones consecutivas sin flakiness.
2. **Orden de middlewares en `newEcho`.** Registrar `RequestID` → `Logger` → `Recover` asegura que el `X-Request-ID` exista antes de loguear cada petición y que `Recover` capture panics dentro de los handlers devolviendo `500` en lugar de derribar el proceso.
3. **Precedencia de rutas en Echo v4 al introducir `GET /pacientes/:id/controles/:controlId`.** Esta ruta comparte profundidad y método `GET` con `/pacientes/:id/controles/resumen` y `/pacientes/:id/controles/export`. Registrándola después de ambas rutas estáticas en `SetupRoutes` y validando explícitamente las tres rutas dentro de `TestGetControlPacienteByIDOK` se garantiza contractualmente ausencia de colisiones.
4. **Validación estricta de tipos JSON en `PatchControlPaciente`.** Al deserializar en `map[string]any` para distinguir campos omitidos de valores cero, un valor con tipo incorrecto (p. ej. `"notas": 123` o `"peso": "alto"`) causaría panic con un type assertion directo sin coma-ok (como ocurre aún en `PatchPaciente` para `notas`, identificado como mejora pendiente). En `PatchControlPaciente` todos los campos se validan con `ok` devolviendo `400 Bad Request` descriptivo, y `fecha` reutiliza `parseFechaQuery` para aceptar tanto `YYYY-MM-DD` como `RFC3339`.
5. **Validación real de `-race` en GitHub Actions y detección de aviso Node.js 20.** Aunque el host Windows carece de `gcc`/CGO para correr `-race` en local, la corrida `44898033376` confirmó en `ubuntu-latest` que `go test -race -count=1 ./...` pasa sin carreras y sacó a la luz el aviso de deprecación de Node.js 20 en `actions/checkout@v4` y `actions/setup-go@v5`.

---
## Versión 1.0.17 - 2026-11-21

### Edición y eliminación de controles clínicos puntuales (`PUT/DELETE /pacientes/:id/controles/:controlId`) y pipeline CI en GitHub Actions

- **Puerto y adaptadores (`pkg/firestore/`)**:
  - Definido el error centinela `ErrControlNoEncontrado` y los métodos `UpdateControl` y `DeleteControl` en `PacienteRepository` (`pkg/firestore/paciente_repo.go`).
  - `MockPacienteRepository` (`pkg/firestore/mock.go`): valida paciente activo (`GetByID`), aplica protección `nil`-safe sobre `m.controles`, aísla controles por `pacienteID`, conserva la `Fecha` original cuando se envía fecha cero y actualiza o elimina el elemento correspondiente.
  - `PacienteFirestoreRepo` (`pkg/firestore/repo.go`): extrae el helper `obtenerControlExistente` para verificar paciente activo y existencia del documento en `pacientes/{id}/controles/{controlId}`, mapeando `codes.NotFound` / `!doc.Exists()` a `ErrControlNoEncontrado` y ejecutando `Set` o `Delete` sobre la referencia.
  - `go mod tidy` promovió `google.golang.org/grpc` y `google.golang.org/protobuf` a `require` directo en `go.mod` por el uso directo de `grpc/codes` y `grpc/status` en `repo.go`.
- **Handlers HTTP y rutas (`handlers/paciente.go`)**:
  - Extraídos los helpers compartidos `validarControlClinico` y `calcularIMCControl` (reutilizados por `CreateControlPaciente` y `UpdateControlPaciente`).
  - `UpdateControlPaciente` (`PUT /pacientes/:id/controles/:controlId`): valida paciente activo (`404`), valida peso (`>0 && <=500`) y porcentaje de grasa (`0-100`) (`400`), recalcula el `IMC` usando `paciente.Altura` actual y devuelve `200 OK` (`404` si el control no existe o pertenece a otro paciente).
  - `DeleteControlPaciente` (`DELETE /pacientes/:id/controles/:controlId`): valida paciente activo y existencia del control, devolviendo `204 No Content` (`404` si no existe o está aislado en otro paciente).
  - Rutas registradas en `SetupRoutes` con ambas sintaxis (`:id`/`:controlId` y `{id}`/`{controlId}`) antes de `/pacientes/:id`.
- **Pipeline CI (`.github/workflows/ci.yml`)**:
  - Workflow en `ubuntu-latest` activado en `push` y `pull_request` sobre `main`, con permisos mínimos (`contents: read`), `actions/checkout@v4`, `actions/setup-go@v5` (`go-version-file: go.mod`) y ejecución secuencial de `go vet ./...`, `go test -race -count=1 ./...` y `go build ./...`.
- **Tests (`handlers/paciente_test.go`, `pkg/firestore/mock_test.go`, `pkg/firestore/repo_test.go`)**:
  - Agregados `TestUpdateControlPacienteOK`, `TestUpdateControlPacienteErrores`, `TestDeleteControlPacienteOK`, `TestDeleteControlPacienteErrores`, `TestMockUpdateYDeleteControl` y `TestFirestoreRepoUpdateYDeleteControl` (103 tests top-level en verde).
- **Opción 3 (lente `review-readability` en `models.json`)**:
  - Verificado en solo lectura que `C:\Users\alvar\.pi\agent\models.json` únicamente declara `providers` (`strata` y `ollama`) sin configuración de lentes RDD; además, editar configuración externa de agente/host queda fuera del alcance del repositorio (acción manual en el host RDD si se decide reactivar).
- Commits: `027f1af` (`feat: edición y eliminación de controles clínicos puntuales`) y `b3df81f` (`ci: agregar workflow de GitHub Actions con vet, test -race y build`).

**Dificultades encontradas y por qué se construyó así:**

1. **Diferenciación precisa entre `404 Not Found` y errores internos `500` en Firestore.** Si el handler interpretara cualquier error devuelto por `UpdateControl` o `DeleteControl` como `404`, un fallo transitorio de red o permisos en Firestore se ocultaría como "control no encontrado". Al introducir `ErrControlNoEncontrado` en `pkg/firestore` y traducir únicamente `codes.NotFound` o `!doc.Exists()` en `obtenerControlExistente`, los handlers usan `errors.Is(err, firestore.ErrControlNoEncontrado)` para responder `404` y propagan cualquier otro error como `500`.
2. **Preservación de la fecha histórica cuando `PUT` omite el campo `fecha`.** En `ControlClinico`, `Fecha` es `time.Time` (valor cero `0001-01-01` si se omite en JSON). A diferencia de `POST` (donde omitir `fecha` asigna `time.Now().UTC()`), sobrescribir un control existente con la fecha cero o con la fecha actual al corregir un peso histórico distorsionaría el orden cronológico y el resumen evolutivo. Por ello, tanto `MockPacienteRepository` como `PacienteFirestoreRepo` leen el control previo y conservan `existing.Fecha` cuando `control.Fecha.IsZero()`, mientras recalculan siempre `IMC` con la altura vigente del paciente.
3. **Eliminación de duplicación entre alta y edición de controles (`validarControlClinico`, `calcularIMCControl` y `obtenerControlExistente`).** Para evitar divergencias en las cotas clínicas o el redondeo del IMC entre `POST` y `PUT`, y entre `UpdateControl` y `DeleteControl` en `repo.go`, se centralizó la lógica compartida en helpers privados manteniendo el contrato público inalterado.
4. **Limitación local de `go test -race` en Windows y descarga al runner Linux de CI.** Al ejecutar `go test -race -count=1 ./...` localmente en Windows falló por falta de `gcc`/CGO en `PATH` (`go: -race requires cgo`). El workflow `.github/workflows/ci.yml` sobre `ubuntu-latest` resuelve esa cobertura con detector de carreras en cada `push` y `pull_request`, complementado por un bloqueo `sync.Mutex` verificado en `fakeFirestoreServer` y ausencia de estado compartido mutable en `handlers` y tests del mock.
5. **Alcance de configuración externa RDD (`review-readability`).** La clave no existe dentro del proyecto ni en el esquema de proveedores de `models.json` del agente Pi local (`providers.strata`/`ollama`), por lo que queda documentada como ajuste manual exclusivo del entorno RDD del host para respetar los límites del repositorio.

---
## Versión 1.0.16 - 2026-11-20

### Exportación CSV de controles clínicos (`GET /pacientes/:id/controles/export`) e inclusión de `altura` en `ExportPacientesCSV`

- **Helpers compartidos en `handlers/paciente.go`**:
  - `obtenerControlesFiltrados(c echo.Context, repo firestore.PacienteRepository)`: unifica la validación de ID (`400`), existencia de paciente activo (`404`), parseo y orden de fechas `?desde=&hasta=` (`400`) y filtrado cronológico inclusivo para `GetControlesPaciente` y `ExportControlesPacienteCSV`.
  - `escribirCSV(c echo.Context, filename string, header []string, rows [][]string)`: centraliza la serialización RFC 4180 vía `encoding/csv`, las cabeceras `Content-Type: text/csv; charset=utf-8` y `Content-Disposition: attachment; filename="<filename>"`.
- **Actualización de `ExportPacientesCSV` (`GET /pacientes/export`)**:
  - Agrega `altura` como 7.ª columna (`id,nombre,edad,peso,porcentaje_grasa,notas,altura`), emitiendo cadena vacía `""` cuando `Altura <= 0` y formato decimal exacto (`strconv.FormatFloat(..., 'f', -1, 64)`) cuando existe.
- **Nuevo endpoint `GET /pacientes/:id/controles/export` (`ExportControlesPacienteCSV`)**:
  - Exporta en CSV RFC 4180 (`attachment; filename="controles.csv"`) el historial cronológico completo o filtrado por fechas (`?desde=&hasta=`) con columnas `id,paciente_id,fecha,peso,porcentaje_grasa,imc,notas` (`fecha` en `RFC3339` UTC e `imc` vacío cuando `<= 0`).
  - Rutas `/pacientes/:id/controles/export` y `/pacientes/{id}/controles/export` registradas en `SetupRoutes` antes de `/pacientes/:id`.
- **Tests en `handlers/paciente_test.go` (97 tests top-level en verde)**:
  - Actualizados `TestExportPacientesCSVOK` y `TestExportPacientesCSVVacio` verificando la columna `altura` (vacía en seed y `"1.75"` cuando existe).
  - Agregados `TestExportControlesPacienteCSVOK`, `TestExportControlesPacienteCSVFiltroFechasYVacios` y `TestExportControlesPacienteCSVNoEncontradoYSoftDeleted`.
- `go test -count=1 ./...`, `go vet ./...`, `go build ./...` todos verdes.
- Commit: `986116a feat: exportación CSV de controles clínicos y altura en ExportPacientesCSV`.

**Dificultades encontradas y por qué se construyó así:**

1. **Preservación de contratos posicionales al añadir `altura` en `ExportPacientesCSV`.** Insertar `altura` entre `peso` y `porcentaje_grasa` habría desplazado los índices de columna `4` y `5` en hojas de cálculo o consumidores CSV existentes. Al ubicar `altura` como 7.ª columna al final y emitir `""` cuando `Altura <= 0` (en coherencia con `omitempty` en JSON y evitando falsos `"0"` metros), se mantiene retrocompatibilidad posicional y claridad semántica.
2. **Eliminación de duplicación entre listados y exportadores (`obtenerControlesFiltrados` y `escribirCSV`).** En lugar de copiar la lógica de `parseFechaQuery`, validación `400`/`404`, filtrado temporal y generación de `bytes.Buffer` + `csv.NewWriter`, se extrajeron ambos helpers compartidos. `obtenerControlesFiltrados` devuelve `(controles, status, errMsg)` sin escribir en el contexto HTTP para mantener explícito el flujo de errores en cada handler.
3. **Seguridad en `Content-Disposition` y formato temporal determinista en CSV.** Interpolar el parámetro de ruta `id` dentro de `attachment; filename="controles-<id>.csv"` expondría la cabecera HTTP a manipulación si el cliente envía caracteres especiales; por ello se fijó el nombre estático `controles.csv` igual que `pacientes.csv`, formateando las fechas en `UTC().Format(time.RFC3339)` e `IMC == 0` como cadena vacía `""`.
4. **Precedencia de ruta en Echo v4.** `/pacientes/:id/controles/export` se registró junto a `/pacientes/:id/controles/resumen` antes de `/pacientes/:id` para asegurar el match de sub-recursos profundos.

---
## Versión 1.0.15 - 2026-11-19

### Filtrado por rango de fechas y paginación en `GET /pacientes/:id/controles`

- **Helper `parseFechaQuery(valor string, finDeDia bool)` en `handlers/paciente.go`**:
  - Acepta fechas en formato `RFC3339` (`2026-10-15T15:00:00Z`) o `YYYY-MM-DD` (`2026-10-15`).
  - Cuando `finDeDia` es `true` y la entrada viene en formato `YYYY-MM-DD`, ajusta el límite al cierre del día UTC (`23:59:59.999999999`).
  - Rechaza formatos inválidos con `400 Bad Request`.
- **Actualización de `GetControlesPaciente` (`GET /pacientes/:id/controles`)**:
  - Valida paciente activo (`404` si no existe o fue dado de baja lógica).
  - Lee `desde` y `hasta`; si `desde` es posterior a `hasta`, devuelve `400 Bad Request` (`"El parámetro 'desde' no puede ser posterior a 'hasta'"`).
  - Filtra el historial cronológico de forma inclusiva (`!Fecha.Before(*desde)` y `!Fecha.After(*hasta)`).
  - Aplica paginación sobre los resultados filtrados reutilizando `paginacionDesdeQuery(c)` (`limit = 10` y `offset = 0` por defecto), devolviendo `[]` vacío si `offset >= total`.
- **Tests agregados en `handlers/paciente_test.go` (3 nuevos tests / 11 subtests, 94 tests top-level en verde)**:
  - `TestGetControlesPacienteFiltroFechas`: table-driven cubriendo rangos `YYYY-MM-DD` inclusivos hasta fin de día, `RFC3339` exacto, límite superior único (`?hasta=`) y rango sin coincidencias.
  - `TestGetControlesPacienteFiltroFechasInvalidas`: table-driven rechazando `desde` inválido, `hasta` inválido y rango invertido (`desde > hasta`) con `400 Bad Request`.
  - `TestGetControlesPacientePaginacion`: verifica `limit` por defecto en `10`, `limit`/`offset` explícitos, `offset` superior al total y combinación de filtro de fechas + paginación.
- `go test -count=1 ./...`, `go vet ./...`, `go build ./...` todos verdes.
- Commit: `8f4cad4 feat: filtrado por fechas y paginación en GET /pacientes/:id/controles`.

**Dificultades encontradas y por qué se construyó así:**

1. **Rango inclusivo al usar `YYYY-MM-DD` sin hora (`finDeDia`).** `time.Parse("2006-01-02", "2026-11-01")` produce `2026-11-01 00:00:00 UTC`. Si `?hasta=2026-11-01` se comparara directamente con ese instante, cualquier control cargado durante ese día (por ejemplo a las `10:00:00Z`) quedaría excluido. Ajustar `hasta` en formato `YYYY-MM-DD` a `23:59:59.999999999 UTC` hace el extremo superior naturalmente inclusivo sin obligar al cliente a enviar marcas horarias completas.
2. **Precedencia entre existencia del paciente (`404`) y validación de query params (`400`).** `GetControlesPaciente` verifica primero `repo.GetByID` para responder `404` ante un paciente inexistente o eliminado lógicamente, y valida después la sintaxis y orden (`desde <= hasta`) de los parámetros temporales para devolver `400 Bad Request` explícito en lugar de retornar silenciosamente un array vacío ante rangos invertidos.
3. **Paginación posterior al filtrado y preservación del resumen evolutivo.** Al filtrar primero por fechas en `GetControlesPaciente` y aplicar después `paginacionDesdeQuery` (`limit=10`, `offset=0`), las páginas reflejan exactamente el subconjunto buscado; por su parte, `GetResumenControlesPaciente` sigue consultando directamente `repo.GetControles(ctx, id)` sin pasar por la capa HTTP de paginación, garantizando que el resumen evolutivo considere siempre el historial completo aunque el paciente supere 10 controles.

---
## Versión 1.0.14 - 2026-11-18

### Cobertura real de `PacienteFirestoreRepo` sobre gRPC / Emulator y endpoint evolutivo `GET /pacientes/:id/controles/resumen`

- **Tests reales sobre `*firestore.Client` (`pkg/firestore/repo.go` y `pkg/firestore/repo_test.go`)**:
  - `NewPacienteFirestoreRepoWithClient(client *firestore.Client)`: permite inyectar clientes Firestore en tests sin alterar la firma pública existente.
  - `NewPacienteFirestoreRepo(ctx, projectID)`: omite `option.WithEndpoint("firestore.googleapis.com:443")` cuando `FIRESTORE_EMULATOR_HOST` está definido, permitiendo conectar al emulador oficial automáticamente.
  - `fakeFirestoreServer` in-process sobre `cloud.google.com/go/firestore/apiv1/firestorepb` (`Commit`, `BatchGetDocuments`, `RunQuery`) en `pkg/firestore/repo_test.go`: ejercita las llamadas reales del SDK de Firestore sobre loopback `127.0.0.1:0` (o contra `FIRESTORE_EMULATOR_HOST` si está configurado).
  - Tests agregados: `TestFirestoreRepoCRUDYGetAllPaginado`, `TestFirestoreRepoSoftDeleteYRestore`, `TestFirestoreRepoControlesClinicos` (elevando `pkg/firestore` al **81.9%** de cobertura de sentencias y cerrando `Risk: item 6`).
  - Commit: `0660bf5 test: cubrir PacienteFirestoreRepo sobre gRPC in-process y Emulator`.
- **Endpoint evolutivo `GET /pacientes/:id/controles/resumen` (`handlers/paciente.go`)**:
  - Struct `ResumenControles`: expone `paciente_id`, `total_controles`, `fecha_inicio` (`omitempty`), `fecha_fin` (`omitempty`), `peso_inicial`, `peso_actual`, `delta_peso`, `porcentaje_grasa_inicial`, `porcentaje_grasa_actual`, `delta_porcentaje_grasa`, `imc_inicial`, `imc_actual` y `delta_imc`.
  - Handler `GetResumenControlesPaciente` y helper `redondear2`: valida paciente activo (`404` si no existe o fue dado de baja lógica), recupera el historial ordenado cronológicamente vía `repo.GetControles` y calcula la evolución entre el primer y último control registrado.
  - Rutas `/pacientes/:id/controles/resumen` y `/pacientes/{id}/controles/resumen` registradas en `SetupRoutes` antes de `/pacientes/:id`.
  - Tests agregados en `handlers/paciente_test.go` (3 nuevos, **91** ejecuciones `--- PASS:` totales incluyendo subtests): `TestGetResumenControlesPacienteOK`, `TestGetResumenControlesPacienteSinControlesYUnControl`, `TestGetResumenControlesPacienteNoEncontradoYSoftDeleted`.
  - Commit: `e220d1c feat: endpoint GET /pacientes/:id/controles/resumen evolutivo`.
- `go test -count=1 ./...`, `go vet ./...`, `go build ./...` todos verdes.

**Dificultades encontradas y por qué se construyó así:**

1. **Verificación de `PacienteFirestoreRepo` sin depender de Firebase CLI ni Docker en ejecución.** Aunque el código ya utilizaba el SDK oficial `cloud.google.com/go/firestore`, la suite local solo cubría `MockPacienteRepository`. Como el proyecto ya incorpora `google.golang.org/grpc` y `cloud.google.com/go/firestore/apiv1/firestorepb` en `go.mod`, se implementó `fakeFirestoreServer` en memoria con soporte de precondiciones `Exists`, respuestas `Found`/`Missing` y consultas por prefijo de colección/subcolección en `RunQuery`, evitando dependencias externas y logrando 81.9% de cobertura en `pkg/firestore` en milisegundos.
2. **Endpoint hardcodeado en `NewPacienteFirestoreRepo` frente a `FIRESTORE_EMULATOR_HOST`.** Forzar siempre `option.WithEndpoint("firestore.googleapis.com:443")` impide que el SDK oficial redirija tráfico cuando existe `FIRESTORE_EMULATOR_HOST`. Condicionar esa opción a `os.Getenv("FIRESTORE_EMULATOR_HOST") == ""` mantiene el comportamiento de producción y habilita pruebas reales contra el emulador sin cambios adicionales.
3. **Deriva de punto flotante y cálculo condicional de `delta_imc` en `ResumenControles`.** Al restar métricas decimales (`ultimo - primero`) pueden aparecer artefactos IEEE 754, por lo que todos los deltas se redondean con `redondear2` (`math.Round(val*100)/100`). Además, como `Altura` es opcional, un paciente puede tener controles con `IMC == 0`; en ese caso `delta_imc` solo se calcula cuando tanto `primero.IMC > 0` como `ultimo.IMC > 0`, evitando deltas artificiales negativos o positivos cuando falta la altura.
4. **Representación limpia de `0` controles sin serializar fechas cero.** Si el paciente activo aún no tiene controles clínicos, devolver `200 OK` con `total_controles: 0` mantiene consistencia con `GET /pacientes/:id/controles` (`[]`) y `GET /pacientes/reporte` (`total: 0`). Usar `*time.Time` con `omitempty` para `fecha_inicio` y `fecha_fin` evita emitir `"0001-01-01T00:00:00Z"` cuando no hay controles.

---
## Versión 1.0.13 - 2026-11-17

### Soft delete en pacientes e historial de controles clínicos (`GET /pacientes/inactivos`, `POST /pacientes/:id/restore`, `GET/POST /pacientes/:id/controles`)

- **Extensión del modelo de dominio (`models/paciente.go`)**:
  - `Paciente`: incorporación del campo `DeletedAt *time.Time` (`json:"deleted_at,omitempty"`). Cuando es `nil`, el paciente está activo y el campo se omite del JSON.
  - `ControlClinico`: nuevo struct con `ID`, `PacienteID`, `Fecha`, `Peso`, `PorcentajeGrasa`, `IMC` (`omitempty`) y `Notas` (`omitempty`).
- **Extensión del puerto `PacienteRepository` y adaptadores (`pkg/firestore/`)**:
  - `Delete(ctx, id)`: pasa a realizar baja lógica marcando `DeletedAt` con `time.Now().UTC()` (tanto en `MockPacienteRepository` como en `PacienteFirestoreRepo`); devuelve error si el registro no existe o ya está dado de baja.
  - `GetAll(ctx, limit, offset)`, `GetByID(ctx, id)` y `Update(ctx, id, p)`: excluyen automáticamente los registros con `DeletedAt != nil`. En `GetAll`, la paginación (`limit`/`offset`) se aplica sobre los pacientes activos ya filtrados.
  - `Restore(ctx, id)`: limpia `DeletedAt = nil` en pacientes dados de baja; falla si no existe o ya está activo.
  - `GetInactivos(ctx)`: devuelve exclusivamente los pacientes con `DeletedAt != nil`.
  - `AddControl(ctx, pacienteID, control)` y `GetControles(ctx, pacienteID)`: persisten y recuperan controles clínicos ordenados cronológicamente (`Fecha` ascendente) validando previamente que el paciente exista y siga activo (`GetByID`). En Firestore se almacenan en la subcolección `pacientes/{id}/controles`.
- **Nuevos handlers y protección de escritura (`handlers/paciente.go`)**:
  - `GetPacientesInactivos` (`GET /pacientes/inactivos`): lista pacientes dados de baja lógica.
  - `RestorePaciente` (`POST /pacientes/:id/restore` y `{id}/restore`): reactiva un paciente inactivo (`200 OK` o `404 Not Found`).
  - `CreateControlPaciente` (`POST /pacientes/:id/controles` y `{id}/controles`): valida paciente activo (`404`), `peso` (`> 0 y <= 500`) y `porcentaje_grasa` (`0..100`) (`400`), asigna `Fecha` UTC si se omite, calcula automáticamente `IMC` redondeado a 2 decimales si el paciente tiene `Altura > 0` y responde `201 Created`.
  - `GetControlesPaciente` (`GET /pacientes/:id/controles` y `{id}/controles`): devuelve el historial cronológico (`200 OK` o `404`).
  - `CreatePaciente`, `CreatePacientesBatch` y `UpdatePaciente` fuerzan `DeletedAt = nil` para impedir que clientes manipulen la marca de baja en peticiones de alta o actualización.
- **Tests agregados (85 ejecuciones `--- PASS:` incluyendo subtests)**:
  - `models/paciente_test.go`: `TestPacienteJSONSerializacionConDeletedAt`, `TestControlClinicoJSONSerializacion`.
  - `pkg/firestore/mock_test.go`: `TestMockSoftDeleteYRestore`, `TestMockGetAllPaginacionExcluyeSoftDeleted`, `TestMockAddYGetControles`.
  - `handlers/paciente_test.go`: `TestSoftDeleteExcluyeDeListadosYEndpoints`, `TestGetPacientesInactivosOK`, `TestRestorePacienteOK`, `TestRestorePacienteErrores`, `TestCreateControlPacienteOK`, `TestCreateControlPacienteValidaciones` (table-driven), `TestGetControlesPacienteOK`, `TestControlesPacienteNoEncontradoYSoftDeleted`.
- `go test -count=1 ./...`, `go vet ./...`, `go build ./...` todos verdes + verificación independiente read-only (`PASS`).
- Commit: `be4cc9a feat: soft delete en pacientes e historial de controles clínicos`.

**Dificultades encontradas y por qué se construyó así:**

1. **Elección de `DeletedAt *time.Time` con `omitempty` frente a `Activo bool`.** En Go, el valor cero de un booleano es `false`. Introducir `Activo bool` habría provocado que cualquier literal `models.Paciente{Nombre: "X", Edad: 30, Peso: 70}` en los 62 tests existentes o un JSON sin ese campo se interpretara como inactivo. Usar un puntero `*time.Time` (`nil` = activo) mantiene 100% de compatibilidad con la suite previa, conserva la fecha exacta de baja para auditoría y se omite del JSON en pacientes activos.
2. **Sesgo de paginación en `GetAll` tras soft delete.** Originalmente `MockPacienteRepository.GetAll` aplicaba `offset` y `limit` directamente sobre `m.store`, y `PacienteFirestoreRepo.GetAll` pasaba `.Limit`/`.Offset` antes de filtrar. Si el primer registro está dado de baja lógica, `limit=2` habría devuelto solo 1 elemento y en Firestore los documentos históricos sin campo `deleted_at` no coinciden con filtros `== null`. Por eso ambas implementaciones filtran primero los registros con `DeletedAt == nil` y aplican después `offset` y `limit` sobre el conjunto activo.
3. **Seguridad frente a `nil` map en instanciaciones literales `&MockPacienteRepository{}`.** Varios tests previos del repositorio crean el mock mediante `&firestore.MockPacienteRepository{}` sin invocar `NewMockPacienteRepository()`. Al añadir el mapa `controles map[string][]models.ControlClinico`, se inicializó de forma perezosa (`if m.controles == nil`) en `AddControl` y se validó su nulidad en `GetControles` para evitar `panic: assignment to entry in nil map`.
4. **Coherencia de serialización en `PacienteFirestoreRepo` sin etiquetas `firestore:`.** `models.Paciente` solo declara etiquetas `json:"..."`, por lo que el SDK de Firestore persiste las propiedades con el nombre del campo Go (`DeletedAt`). Si `Delete` hubiera usado `docRef.Update` con path `"deleted_at"`, habría escrito un campo distinto al que lee `doc.DataTo(&p)`. Al usar `docRef.Set(ctx, p)` tras mutar `p.DeletedAt` (tanto en `Delete` como en `Restore`), la escritura y la lectura mantienen total simetría.
5. **Precedencia de `/pacientes/inactivos` y blindaje de `DeletedAt` en endpoints de escritura.** `/pacientes/inactivos` se registró en `SetupRoutes` antes de `/pacientes/:id` para evitar que Echo interprete `"inactivos"` como un ID; además, los endpoints de creación y actualización (`POST`, `POST /batch`, `PUT`) limpian `DeletedAt = nil` para evitar bajas simuladas vía payload.
6. **Cálculo condicional de `IMC` y ordenamiento cronológico en controles clínicos.** Dado que `Altura` es opcional en `models.Paciente`, `CreateControlPaciente` calcula y guarda `IMC` redondeado a 2 decimales solo cuando `paciente.Altura > 0` (evitando divisiones por cero) y asigna `time.Now().UTC()` si `Fecha` viene vacía; `GetControles` ordena con `sort.SliceStable` por `Fecha.Before` para asegurar una línea temporal consistente independientemente del orden de inserción.
7. **Brecha de cobertura en `PacienteFirestoreRepo` sin emulador en vivo.** Los tests unitarios ejercitan `MockPacienteRepository`, por lo que la lógica agregada en `pkg/firestore/repo.go` queda verificada por compilación, `go vet` e inspección independiente de paridad contra el mock, quedando la batería de integración contra Firestore Emulator como TODO explícito.

---
## Versión 1.0.12 - 2026-11-16

### Endpoint `GET /pacientes/reporte` (Analítica demográfica y nutricional de la población)

- **Estructuras de respuesta en `handlers/paciente.go`**:
  - `GruposEtarios`: desglosa la población en `menores` (`Edad < 18`), `adultos` (`18 <= Edad <= 65`) y `mayores` (`Edad > 65`).
  - `ClasificacionIMCPoblacion`: contabiliza pacientes por categoría OMS (`bajo_peso`, `normal`, `sobrepeso`, `obesidad`) más `sin_datos` para pacientes sin altura o peso válido registrado.
  - `PromediosReporte`: promedios poblacionales de `edad`, `peso`, `porcentaje_grasa` e `imc` redondeados a 2 decimales (`math.Round(val*100)/100`).
  - `RespuestaReporte`: estructura contenedora con `total`, `grupos_etarios`, `clasificacion_imc` y `promedios`.
- **Handler `ReportePacientes` (`GET /pacientes/reporte`)**:
  - Consulta el universo completo de pacientes mediante `repo.GetAll(c.Request().Context(), 0, 0)`.
  - Reutiliza `clasificarIMC` sobre el IMC redondeado a 2 decimales cuando el paciente posee `Altura > 0` y `Peso > 0`; en caso contrario contabiliza el registro en `sin_datos`.
  - Si el repositorio está vacío (`total == 0`), devuelve `200 OK` con todos los contadores y promedios en `0`.
- **Registro en `SetupRoutes`**: ruta estática `GET /pacientes/reporte` ubicada junto a `/pacientes/stats` y antes de `/pacientes/:id` y `/pacientes/{id}`.
- **Tests agregados en `handlers/paciente_test.go` (3 nuevos, 72 ejecuciones `--- PASS:` incluyendo subtests)**:
  - `TestReportePacientesOK`: verifica el conteo exacto en las 3 franjas etarias, las 4 categorías OMS más `sin_datos` (pacientes del seed sin altura) y los 4 promedios redondeados a 2 decimales.
  - `TestReportePacientesVacio`: verifica respuesta `200 OK` con todos los contadores y promedios en `0` sobre repositorio vacío.
  - `TestReportePacientesRutaRegistrada`: verifica a través de `e.ServeHTTP` que `/pacientes/reporte` se resuelva en el router de Echo antes de `/pacientes/:id`.
- `go test -count=1 ./...`, `go vet ./...`, `go build ./...` todos verdes.
- Commit: `79d9c53 feat: endpoint GET /pacientes/reporte para analítica poblacional`.

**Dificultades encontradas y por qué se construyó así:**

1. **Contabilidad poblacional exacta ante pacientes sin altura (`sin_datos` en `ClasificacionIMCPoblacion`).** Dado que `Altura` se definió como opcional (`json:"altura,omitempty"`) en v1.0.11 para preservar retrocompatibilidad con registros históricos y con el seed inicial de `MockPacienteRepository` (`Juan Perez` y `Maria Gomez` tienen `Altura: 0`), una parte del padrón puede carecer de altura. Si simplemente se omitieran del bloque `clasificacion_imc`, la suma de categorías nutricionales no coincidiría con `total`. Por eso se incorporó el campo explícito `sin_datos`, preservando el invariante `bajo_peso + normal + sobrepeso + obesidad + sin_datos == total`, y el promedio `promedios.imc` se divide únicamente entre los pacientes con IMC calculable (`conIMC > 0`) para no distorsionar la media clínica con ceros ni dividir por cero cuando ningún paciente tiene altura.
2. **Consulta del padrón completo (`repo.GetAll(ctx, 0, 0)`) frente a la paginación por defecto.** A diferencia de `GetPacientes` o `SearchPacientes` que aplican `paginacionDesdeQuery` (`limit = 10` por defecto), un reporte analítico demográfico y nutricional debe reflejar el estado global de la población registrada y no solo la primera página. Por ello `ReportePacientes` invoca `repo.GetAll(c.Request().Context(), 0, 0)`, manteniendo el mismo criterio que `CountPacientes` y `ExportPacientesCSV`.
3. **Consistencia clínica entre el cálculo individual (`GetPacienteIMC`) y el reporte agregado (`ReportePacientes`).** En lugar de reescribir umbrales de comparación en el reporte, se calcula el IMC individual redondeado primero a 2 decimales (`math.Round((p.Peso/(p.Altura*p.Altura))*100) / 100`) y luego se invoca la función existente `clasificarIMC(imc)`. Esto evita discrepancias de punto flotante en valores límite (como `24.999`) y garantiza que la categoría de un paciente en `GET /pacientes/imc/:id` sea idéntica a la que suma en `GET /pacientes/reporte`.
4. **Precedencia de la ruta estática `/pacientes/reporte` en Echo v4.** Siguiendo la convención de rutas estáticas del proyecto, `/pacientes/reporte` se registró en `SetupRoutes` antes de `/pacientes/:id` y `/pacientes/{id}`, y se validó con `TestReportePacientesRutaRegistrada` mediante `e.ServeHTTP` para asegurar que el router no interprete `"reporte"` como un identificador de paciente.

---
## Versión 1.0.11 - 2026-11-14

### Extensión de Dominio con `Altura` y endpoints de cálculo de IMC (`GET /pacientes/imc/{id}` y `GET /pacientes/{id}/imc`)

- **Modelo de dominio (`models.Paciente`)**: incorporación del campo `Altura float64` con etiqueta `json:"altura,omitempty"`. Al utilizar `omitempty`, valores `0` (pacientes creados sin altura previa) no rompen clientes ni esquemas serializados existentes.
- **Validaciones de negocio clínicas en `validarPaciente`**:
  - Constantes `alturaMinima = 0.30` y `alturaMaxima = 2.50` metros.
  - Validación opcional: solo se evalúa si `p.Altura != 0`. Si se envía, debe estar estrictamente en el rango `[0.30, 2.50]`, rechazando valores menores, mayores o negativos con `400 Bad Request` (`"El campo 'altura' debe estar entre 0.30 y 2.50 metros"`).
  - Aplicado automáticamente en `CreatePaciente` (`POST /pacientes`), `CreatePacientesBatch` (`POST /pacientes/batch`), `UpdatePaciente` (`PUT /pacientes/:id`) y `PatchPaciente` (`PATCH /pacientes/:id`).
- **Adaptador Mock**: actualizado `MockPacienteRepository.Update` para persistir `m.store[i].Altura = p.Altura`.
- **Ordenamiento dinámico**: `ordenarPacientes` ampliado con soporte de ordenamiento por `"altura"` en orden ascendente y descendente (`?sort=altura&order=asc|desc`).
- **Endpoints de cálculo clínico de IMC**:
  - `GET /pacientes/imc/{id}` y `GET /pacientes/{id}/imc`: invocan `GetPacienteIMC`.
  - Verifica existencia del paciente (404 Not Found si no existe).
  - Verifica que el paciente posea altura registrada (`altura <= 0` retorna `400 Bad Request` indicando que se requiere registrar la altura) y peso válido (`peso <= 0` retorna 400).
  - Calcula el Índice de Masa Corporal $IMC = \frac{peso}{altura^2}$, redondeado a 2 decimales (`math.Round(imc*100)/100`).
  - Categorización según estándares de la OMS: `< 18.5` "Bajo peso", `18.5 - 24.9` "Normal", `25.0 - 29.9` "Sobrepeso", `>= 30.0` "Obesidad".
  - Retorna `200 OK` con struct `RespuestaIMC` (`id`, `nombre`, `peso`, `altura`, `imc`, `clasificacion`).
- **SetupRoutes y corrección de sintaxis de router Echo**:
  - Mapeo dual para IMC: `/pacientes/imc/:id` y `/pacientes/:id/imc`.
  - Normalización de rutas parametrizadas registradas con sintaxis nativa de Echo (`:id` y `:edad`) además de `{id}` para asegurar el match en peticiones HTTP reales a través del router.
- **Tests agregados (10 nuevos, suite completa en 59 tests)**:
  - `TestPacienteJSONSerializacionConAltura`: verifica serialización de `altura` en `models`.
  - `TestGetPacienteIMCOK`: cálculo correcto de IMC 24.65 ("Normal") con peso 75.5 y altura 1.75.
  - `TestGetPacienteIMCRutasRegistradas`: router Echo respondiendo 200 tanto en `/pacientes/imc/:id` como en `/pacientes/:id/imc`.
  - `TestGetPacienteIMCNoEncontrado`: 404 Not Found con ID inexistente.
  - `TestGetPacienteIMCSinAltura`: 400 Bad Request cuando el paciente no tiene altura registrada (`altura == 0`).
  - `TestGetPacienteIMCClasificaciones`: table-driven cubriendo las 4 categorías OMS (Bajo peso, Normal, Sobrepeso, Obesidad).
  - `TestCreatePacienteAlturaValida`: creación exitosa de paciente con altura informada.
  - `TestCreatePacienteAlturaFueraDeRango`: table-driven rechazando alturas menores a 0.30 m, mayores a 2.50 m y negativas con 400.
  - `TestPatchPacienteAltura`: actualización parcial de altura vía PATCH.
  - `TestPatchPacienteAlturaInvalida`: rechazo 400 ante altura fuera de rango en PATCH.
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes (59 tests pasando).

**Dificultades encontradas y por qué se construyó así:**

1. **Compatibilidad hacia atrás del campo `Altura` en `models.Paciente`.** Se utilizó la etiqueta `json:"altura,omitempty"`. Al ser `Altura` de tipo `float64`, un valor `0` (paciente sin altura cargada) no se emite en el JSON si no se desea alterar contratos preexistentes, y los registros anteriores en Firestore o en tests unitarios no fallan ni requieren migración forzosa.
2. **Sintaxis de parámetros en el router de Echo v4 (`:id` vs `{id}`).** Históricamente las rutas parametrizadas se habían registrado con `{id}` en `SetupRoutes`, lo cual funcionaba en tests unitarios directos gracias al helper de inyección con reflexión `setParam`, pero al invocar `e.ServeHTTP` a través del router de Echo, la sintaxis `{id}` era tratada como un segmento estático literal. Se solucionó registrando las rutas parametrizadas con la sintaxis nativa de Echo (`:id` y `:edad`) garantizando el ruteo real en HTTP sin romper llamadas legacy.
3. **Ruta dual para el cálculo de IMC (`/pacientes/imc/:id` y `/pacientes/:id/imc`).** Se detectó que en especificaciones y notas previas se mencionaba `GET /pacientes/imc/{id}`, mientras que el estándar REST de diseño de APIs prescribe sub-recursos bajo la entidad (`GET /pacientes/{id}/imc`). En lugar de forzar una única convención, `SetupRoutes` mapea limpiamente ambas alternativas hacia el mismo handler `GetPacienteIMC`, maximizando la ergonomía para clientes frontend y consumidores externos.
4. **Validación condicional de altura en `validarPaciente`.** A diferencia del peso y la edad que son de carga obligatoria para crear un paciente, la altura puede no estar disponible en la primera consulta de triage. Por ello, la regla de validación clínica de altura solo se dispara cuando `Altura != 0`. Si se envía, debe estar estrictamente dentro del rango biológico plausible (0.30 a 2.50 metros).

---
## Versión 1.0.10 - 2026-11-13

### Endpoint `POST /pacientes/batch` (Alta masiva de pacientes con validación atómica)

- Handler `CreatePacientesBatch` (`POST /pacientes/batch`) en `handlers/paciente.go`: permite dar de alta una colección de pacientes en una sola llamada HTTP.
- Validación atómica en dos fases:
  1. Si el payload no es un JSON válido o la lista está vacía (`[]`), responde `400 Bad Request` con mensaje explicativo (`"El lote de pacientes no puede estar vacío"`).
  2. Normaliza (`normalizarNombre`) y valida (`validarPaciente`) cada elemento. Si cualquier paciente incumple las reglas clínicas (edad 1–120, peso 0–500, grasa 0–100, nombre requerido), la petición se rechaza de inmediato con `400 Bad Request` señalando el índice fallido (`"Paciente en posición %d inválido: %s"`).
  3. Solo cuando el 100% del lote es válido, se procede con la persistencia secuencial en el repositorio (`repo.Create`), garantizando que no queden pacientes persistidos parcialmente ante errores de validación.
- Devuelve `201 Created` con el slice completo de pacientes y sus identificadores únicos asignados.
- Ruta registrada en `SetupRoutes`.
- Tests agregados en `handlers/paciente_test.go`:
  - `TestCreatePacientesBatchOK`: verifica creación de lote de 2 pacientes válidos con espacios en nombres, confirmando normalización, asignación de IDs y persistencia en el repositorio (total 4 pacientes).
  - `TestCreatePacientesBatchVacio`: verifica que un slice `[]` retorne `400 Bad Request`.
  - `TestCreatePacientesBatchAtomicidadInvalido`: verifica que ante un paciente válido seguido de uno inválido, se retorne `400 Bad Request` y el repositorio conserve estrictamente los registros previos (cero escrituras parciales).
  - `TestCreatePacientesBatchJSONInvalido`: verifica respuesta `400 Bad Request` ante cuerpos no serializables en array de pacientes.
  - `TestCreatePacientesBatchRutaRegistrada`: test router-level que verifica que `POST /pacientes/batch` responda `201 Created` a través del router de Echo.
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes (49 tests totales).

**Dificultades encontradas y por qué se construyó así:**

1. **Garantía de atomicidad sin transacciones distribuidas en storage.** Sin imponer requisitos de soporte transaccional ACID en la interfaz abstracta `PacienteRepository` (que debe soportar tanto Firestore como el Mock en memoria o futuras bases SQL/NoSQL), la atomicidad frente a datos inválidos se resolvió separando la lógica en dos pasadas: (1) validación estricta de todo el lote en memoria, y (2) persistencia efectiva solo tras haber aprobado todos los registros. Si el segundo registro falla, no se llega a insertar el primero.
2. **Compatibilidad de tipos con la firma de `repo.Create`.** `PacienteRepository.Create` retorna `(*models.Paciente, error)`. Al acumular las respuestas para la respuesta HTTP, el slice `creados` se definió como `[]*models.Paciente` para admitir directamente las referencias devueltas por el adaptador sin conversiones redundantes y serializar limpiamente como array JSON en Echo.
3. **Manejo explícito de lotes vacíos.** Enviar un array vacío `[]` no debe generar operaciones vacías ni devolver `201 Created`. Se rechaza explícitamente con `400 Bad Request` y mensaje `"El lote de pacientes no puede estar vacío"`.

---
## Versión 1.0.9 - 2026-11-12

### Ordenamiento dinámico en `GET /pacientes` y `GET /pacientes/search`, y nuevo endpoint `GET /pacientes/export` (CSV)

- Función `ordenarPacientes` en `handlers/paciente.go`: ordena en memoria el slice de pacientes según `sort` (`nombre`, `edad`, `peso`, `porcentaje_grasa`) y `order` (`asc` por defecto, o `desc`). Case-insensitive en nombres y soporte de campos numéricos.
- Integrado ordenamiento en `GetPacientes` y en `SearchPacientes` (aplicado tras los filtros multicriterio).
- Handler `ExportPacientesCSV` (`GET /pacientes/export`) en `handlers/paciente.go`: consulta `repo.GetAll(ctx, 0, 0)`, construye un archivo CSV compatible con RFC 4180 (`encoding/csv`), configura cabecera `Content-Type: text/csv; charset=utf-8` y `Content-Disposition: attachment; filename="pacientes.csv"`.
- Ruta `GET /pacientes/export` registrada en `SetupRoutes` antes de `/pacientes/{id}` para evitar colisiones con el parámetro `{id}`.
- Tests agregados en `handlers/paciente_test.go`:
  - `TestGetPacientesOrdenamiento`: table-driven probando orden por `edad` (asc/desc), `nombre` (desc), `peso` (asc) y `porcentaje_grasa` (desc).
  - `TestSearchPacientesOrdenamiento`: table-driven probando orden en `search` sin filtros y con filtros combinados (`edad_min=20&sort=peso&order=desc`).
  - `TestExportPacientesCSVOK`: verifica cabeceras HTTP, fila de títulos `id,nombre,edad,peso,porcentaje_grasa,notas` y datos de los pacientes.
  - `TestExportPacientesCSVVacio`: verifica generación exclusiva de cabecera cuando no hay registros.
  - `TestExportPacientesCSVRutaRegistrada`: verifica a través del router de Echo que `/pacientes/export` responda 200 CSV y no caiga en el handler de `{id}` (404).
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes.

**Dificultades encontradas y por qué se construyó así:**

1. **Prioridad de rutas en Echo v4 frente a rutas parametrizadas.** Si `/pacientes/export` se registrara después de `/pacientes/{id}`, cualquier petición a `/pacientes/export` sería capturada por `GetPacienteByID` interpretando `"export"` como el ID del paciente (devolviendo `404 Not Found`). Se registró antes y se agregó un test de integración router-level (`TestExportPacientesCSVRutaRegistrada`) que ejecuta `e.ServeHTTP` para garantizar contractualmente que el router respeta la prioridad estática.
2. **Serialización y escape estricto de CSV mediante `encoding/csv`.** En lugar de concatenar strings con comas manualmente (lo cual rompería si un paciente tiene comas o saltos de línea en el campo libre `Notas`), se utilizó `csv.NewWriter` sobre un `bytes.Buffer`. Esto garantiza cumplimiento con RFC 4180 y escape transparente con comillas dobles.
3. **Formateo de números decimales sin pérdida de precisión ni ceros espurios.** Para los campos `peso` y `porcentaje_grasa` se optó por `strconv.FormatFloat(val, 'f', -1, 64)` en vez de `fmt.Sprintf("%.2f", val)`. El flag `-1` produce la representación exacta más corta necesaria (ej. `75.5` en vez de `75.50` y `62` en vez de `62.00`), reduciendo el tamaño del payload y evitando redondeos indeseados.
4. **Estabilidad en el ordenamiento con `sort.SliceStable`.** Se utilizó `sort.SliceStable` para que ante valores idénticos en el campo seleccionado se conserve el ordenamiento original relativo de la colección, evitando alternancias aleatorias en peticiones sucesivas.
5. **Diagnóstico de configuración en la relay de revisión externa (RDD).** Al activar el flujo de revisión nativa con las lentes `review-readability` y `review-reliability`, la infraestructura de relay del host reportó la ausencia de modelo asignado para la clave `review-readability` en `models.json`. Conforme al contrato RDD, el bloqueo de configuración externa no afecta la suite funcional local (`go test ./...` 44/44 pasando) ni interrumpe la entrega ordinaria del repositorio.

---
## Versión 1.0.8 - 2026-11-10

### Endpoints `GET /health`, `GET /pacientes/count` y filtros `porcentaje_grasa_min`/`max` en `GET /pacientes/search`

- Handler `HealthCheck` (`GET /health`) en `handlers/paciente.go`: devuelve `200 OK` con `{"status": "ok", "storage": "mock"|"firestore"}` según la implementación activa de `PacienteRepository`.
- Handler `CountPacientes` (`GET /pacientes/count`) en `handlers/paciente.go`: consulta `repo.GetAll(ctx, 0, 0)` y devuelve `200 OK` con `{"total": <n>}`.
- `SearchPacientes` (`GET /pacientes/search`): agrega filtros por rango inclusivo `porcentaje_grasa_min` y `porcentaje_grasa_max` (`strconv.ParseFloat`).
- `SetupRoutes`: agrupa todas las rutas con segmento estático (`/pacientes/search`, `/pacientes/stats`, `/pacientes/count`, `/pacientes/edad/{edad}`) antes de las rutas parametrizadas `/pacientes/{id}`.
- Tests agregados en `handlers/paciente_test.go`: `TestHealthCheckOK`, `TestCountPacientesOK`, `TestCountPacientesVacio` y `TestSearchPacientesFiltrarPorPorcentajeGrasaMinMax` (table-driven).
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes.
- Commit: `8d32dd6 feat: agregar GET /health, GET /pacientes/count y filtro porcentaje_grasa en search`.

**Dificultades encontradas y por qué se construyó así:**

1. **Elección de `GET /pacientes/count` frente a `GET /pacientes/imc/{id}`.** El modelo de dominio `models.Paciente` no posee campo `Altura`, por lo que calcular el IMC habría exigido alterar la estructura de dominio o recibir parámetros externos en una ruta de lectura. `GET /pacientes/count` respeta la frontera de dominio actual y reutiliza `repo.GetAll(ctx, 0, 0)` sin tocar `pkg/firestore/`.
2. **Detección del modo de almacenamiento en `HealthCheck` sin modificar la interfaz `PacienteRepository`.** Mediante una aserción de tipo `_, isMock := repo.(*firestore.MockPacienteRepository)` se informa si el servidor corre en modo `"mock"` o `"firestore"` manteniendo intacto el contrato del puerto `PacienteRepository`.
3. **Datos seed del mock en `TestSearchPacientesFiltrarPorPorcentajeGrasaMinMax`.** En `NewMockPacienteRepository()`, `Juan Perez` tiene `PorcentajeGrasa: 18.5` y `Maria Gomez` tiene `22.0`; al ejecutar la primera corrida de los tests table-driven se detectó que los nombres esperados estaban invertidos respecto del seed real, corrigiéndose inmediatamente contra `pkg/firestore/mock.go`.
4. **Reordenamiento preventivo de rutas estáticas en `SetupRoutes`.** Al incorporar `/pacientes/count` junto a `/pacientes/search`, `/pacientes/stats` y `/pacientes/edad/{edad}`, todas las rutas con segmento estático bajo `/pacientes/...` se ubicaron explícitamente antes de `/pacientes/{id}` (`GET`, `PUT`, `PATCH`, `DELETE`) para que el orden de declaración refleje la prioridad real de enrutamiento y evite colisiones con el parámetro `{id}`.

---
## Versión 1.0.7 - 2026-11-09

### Validación de `porcentaje_grasa` (0–100), `nombre` en PATCH y cobertura de tests en `DeletePaciente` y `GetPacientesPorEdad`

- `validarPaciente` en `handlers/paciente.go`: agrega validación de `porcentaje_grasa` entre `0` y `100` (`porcentajeGrasaMaximo = 100`).
- `PatchPaciente` en `handlers/paciente.go`: valida que `porcentaje_grasa` esté entre `0` y `100` cuando se envía, usa aserción de tipo segura `nombre.(string)` y rechaza con `400 Bad Request` un `nombre` vacío o compuesto solo por espacios tras `normalizarNombre`.
- Tests agregados en `handlers/paciente_test.go`:
  - `TestCreatePacientePorcentajeGrasaFueraDeRango` (table-driven: negativo y > 100 → `400`).
  - `TestUpdatePacientePorcentajeGrasaFueraDeRango` (> 100 en `PUT` → `400`).
  - `TestPatchPacienteValidacionesExtra` (table-driven: `porcentaje_grasa` negativo, > 100 y `nombre` solo espacios en `PATCH` → `400`).
  - `TestDeletePacienteOK` (`204 No Content` y baja efectiva en el repositorio) y `TestDeletePacienteNoEncontrado` (`404 Not Found`).
  - `TestGetPacientesPorEdadInvalida` (`edad` no numérica → `400 Bad Request`).
- Saneamiento documental: restaurado `PROJECT_INDEX.md` completo, cerrado y archivado `odd/tasks/archive/feature-b-paginacion-firestore.md` y sincronizado `odd/task/estado-actual-proyecto.md` y `todo`.
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes.
- Commits: `a0ad130` (saneamiento documental) y `0fd27a6` (validaciones y tests v1.0.7).

**Dificultades encontradas y por qué se construyó así:**

1. **Pérdida accidental de secciones en `PROJECT_INDEX.md` en el working tree previo.** Al iniciar la sesión, `PROJECT_INDEX.md` tenía 269 líneas menos porque una edición inconclusa había sobrescrito las secciones `1` a `6.7` dejando solo un bloque `6.8` con tokens corruptos en otros idiomas (`keine`, `测试端点`, `接收`). Se recuperó la base desde `git show HEAD:PROJECT_INDEX.md`, se actualizó la firma del puerto `GetAll(ctx, limit, offset int)` y se separó la restauración documental en un commit propio (`a0ad130`) antes de tocar código funcional (`0fd27a6`) para mantener unidades de trabajo limpias y revisables.

2. **Asimetría de invariantes entre `POST`/`PUT` y `PATCH`.** `CreatePaciente` y `UpdatePaciente` pasaban por `normalizarNombre` y luego por `validarPaciente`, rechazando `"   "` como nombre vacío. En cambio, `PatchPaciente` aplicaba `normalizarNombre` sobre el mapa JSON sin verificar si el string resultante quedaba vacío, permitiendo dejar un paciente sin nombre mediante una actualización parcial. Además, `porcentaje_grasa` no tenía cota `[0, 100]`. Se unificó el invariante con la constante `porcentajeGrasaMaximo = 100` en ambos flujos y el chequeo `if existente.Nombre == ""` dentro de `PatchPaciente`, preservando la semántica parcial de `PATCH` (solo se validan los campos efectivamente enviados).

3. **Desajuste de estructura JSON durante la fase RED de los tests.** Al correr los tests nuevos en fase RED (antes de implementar la validación), los handlers devolvían `201 Created` o `200 OK` con el struct `Paciente` (donde `edad` es `int`), lo que hacía fallar el `json.Unmarshal` hacia `map[string]string` en el test. Esto confirmó que el test estaba probando la frontera real HTTP; una vez agregada la validación en fase GREEN, el handler responde `400 Bad Request` con `map[string]string{"error": "..."}` y tanto el código de estado como el mensaje pasan de forma consistente.

4. **Verificación de estado real en `TestDeletePacienteOK`.** Para no limitarse a comprobar el código HTTP `204 No Content`, el test consulta inmediatamente `repo.GetByID(ctx, creado.ID)` y verifica que devuelva error, garantizando que el borrado tuvo efecto real en el almacenamiento en memoria.

---
## Versión 1.0.6 - 2026-11-08

### Nuevo endpoint `GET /pacientes/edad/{edad}` (filtro por edad exacta)

- Handler `GetPacientesPorEdad` en `handlers/paciente.go`: lee `c.Param("edad")`, convierte a entero, consulta `repo.GetAll` y devuelve solo los pacientes cuya edad coincida exactamente. Responde `200 OK` con lista (vacía si no hay coincidencia).
- Ruta `GET /pacientes/edad/{edad}` registrada en `SetupRoutes`, antes de `/pacientes/{id}` para evitar ambigüedad con el parámetro de ruta.
- Validación: `edad` requerido; si no es un número entero válido → `400 Bad Request` con mensaje `"El campo 'edad' debe ser un número entero"`.
- Tests agregados en `handlers/paciente_test.go`: `TestGetPacientesPorEdadOK` (edad 30 → Juan Perez) y `TestGetPacientesPorEdadVacio` (edad 99 → lista vacía).
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes.

**Dificultades encontradas y por qué se construyó así:**

1. **`c.Param("edad")` vacío al invocar el handler directamente desde el test.** Como ocurre con todos los handlers que usan parámetros de ruta (`GetPacienteByID`, `UpdatePaciente`, `DeletePaciente`), Echo v4 almacena `pnames`/`pvalues` en campos no exportados del contexto y solo los llena al pasar por el router. Se reutilizó el helper `setParam` (reflect + unsafe.Pointer) para inyectar `edad` en el contexto de test, manteniendo consistencia con el patrón existente del proyecto.

2. **Orden de rutas en `SetupRoutes`.** Se registró `/pacientes/edad/{edad}` antes que `/pacientes/{id}` para que el segmento estático `edad` tenga prioridad sobre el parámetro `{id}` y el router no intente interpretar `edad` como un ID de paciente.

3. **Límite de paginación `limit=0, offset=0` para devolver todos.** `GetPacientesPorEdad` llama a `repo.GetAll(ctx, 0, 0)` para obtener todos los pacientes y filtrar en memoria, igual que `SearchPacientes` y `StatsPacientes`. El mock acepta `limit=0` (sin límite) y `offset=0`.

4. **Tipo `int` para la edad en el filtro.** La edad del modelo `Paciente` es `int`, por lo que `strconv.Atoi` es suficiente sin `ParseFloat`, manteniendo coherencia con el dominio.

---\n## Versión 1.0.5 - 2026-11-07

### Validaciones de negocio extra y normalización de nombres

- `validarPaciente` en `handlers/paciente.go`: `edad` debe estar entre 1 y 120 (antes solo > 0); `peso` debe ser mayor que 0 y menor o igual a 500 (antes solo > 0). Los mensajes de error incluyen el rango permitido.
- Función `normalizarNombre`: elimina espacios sobrantes (`strings.TrimSpace`) y deja cada palabra con primera letra mayúscula y el resto minúscula (`strings.ToUpper`/`strings.ToLower` + `strings.Join`).
- `CreatePaciente` y `UpdatePaciente`: normalizan el nombre antes de validar y guardar. `PatchPaciente`: normaliza el nombre cuando se envía en el body.
- Nombre compuesto solo por espacios → 400 (`"El campo 'nombre' es requerido"`).
- Edad fuera de rango (ej. 150) → 400 con mensaje que menciona `edad`. Peso fuera de rango (ej. 600) → 400 con mensaje que menciona `peso`.
- Tests agregados en `handlers/paciente_test.go`: `TestCreatePacienteEdadFueraDeRango`, `TestCreatePacientePesoFueraDeRango`, `TestCreatePacienteNombreConEspaciosSeNormaliza`, `TestCreatePacienteNombreSoloEspacios`.
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes.
- Commit: `f21a6a8 feat: validaciones de negocio extra y normalizar nombres en pacientes`.

**Dificultades encontradas y por qué se construyó así:**

1. **Rangos de edad y peso elegidos de forma deliberada.** La validación original solo rechazaba `<= 0`, lo que permitía valores absurdos (edad 999, peso 10000). Se eligió edad 1-120 y peso 0-500 como límites clínicos razonables para un sistema de nutrición, sin ser restrictivos para casos edge reales. El límite de peso usa `%d` (int) en el mensaje porque la constante `pesoMaximo` se declara como `int`, no `float64`.

2. **Normalización solo en crear y actualizar completa, no en PATCH parcial de otros campos.** El nombre se normaliza en `CreatePaciente`, `UpdatePaciente` y `PatchPaciente` (cuando se envía). No se normalizan otros campos (edad, peso) porque son numéricos y no requieren limpieza de texto.

3. **`fmt.Errorf` vs `fmt.Sprintf` en PATCH.** En `validarPaciente` se usa `fmt.Errorf` (retorna `error`); en `PatchPaciente` se usa `fmt.Sprintf` dentro de `c.JSON` porque el valor se interpola directamente en un `map[string]string`, no se retorna como `error`.

4. **El tipo de `pesoMaximo` causó un error de compilación.** Inicialmente se usó `%.0f` con `pesoMaximo` (`int`), lo que falló en `go vet`. Se corrigió a `%d` para coincidir con el tipo `int`.

## Versión 1.0.4 - 2026-11-02

### PATCH `PATCH /pacientes/{id}` (actualización parcial)

- `PatchPaciente` en `handlers/paciente.go`: aplica solo los campos enviados en el body (nombre, edad, peso, porcentaje_grasa, notas). Los campos no enviados se conservan.
- Requiere que el paciente exista (`GetByID`), si no existe devuelve 404.
- Valida `edad > 0` y `peso > 0` solo cuando esos campos se envían; 400 si inválidos.
- Ruta `PATCH /pacientes/{id}` registrada en `SetupRoutes`.
- Tests agregados: `TestPatchPacienteOK`, `TestPatchPacienteSoloPeso`, `TestPatchPacienteNoEncontrado`, `TestPatchPacienteEdadInvalida`.
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes.
- Commit: `9c6f605 feat: agregar PATCH /pacientes/{id} actualización parcial y archivar tracking C.4`.
- Tracking ODD archivado: `odd/tasks/feature-c4-search.md` movido a `odd/tasks/archive/`.
- Estado sincronizado en `odd/task/estado-actual-proyecto.md` (T11 + L10) y `PROJECT_INDEX.md`.

## Versión 1.0.3 - 2026-11-02

### [C.6] Completar `PUT /pacientes/{id}` con tests de éxito y no encontrado

**¿Qué se hizo y por qué:**
El handler `UpdatePaciente` y la ruta `PUT /pacientes/{id}` ya existían desde la versión 1.0.0, con validación de ID (`c.Param("id")`) y delegación al repositorio `Update`. Lo que faltaba para cerrar C.6 eran los **tests de éxito (200) y no encontrado (404)**, porque sin ellos el endpoint no tenía cobertura de su caso principal: actualizar un paciente existente y devolverlo con los datos nuevos, ni el caso de error cuando el ID no existe.

**Tests agregados en `handlers/paciente_test.go`:**
- `TestUpdatePacienteOK`: crea un paciente con `repo.Create` (el mock le asigna `paciente-<n>`), luego llama `UpdatePaciente` con payload nuevo y verifica `200 OK`, que `ID` se conserva y que `nombre`, `edad`, `peso`, `porcentaje_grasa` y `notas` se actualizan.
- `TestUpdatePacienteNoEncontrado`: llama `UpdatePaciente` con ID `inexistente` y verifica `404 Not Found` con mensaje `"No se encontró paciente"`.

**Tests preexistentes que cubren la validación de negocio:**
- `TestUpdatePacienteEdadInvalida`: `edad <= 0` → `400 Bad Request` con mensaje sobre `edad`.
- `TestUpdatePacientePesoInvalido`: `peso <= 0` → `400 Bad Request` con mensaje sobre `peso`.

**Diseño:**
- El mock `Update` modifica el paciente en `m.store` por índice y lo devuelve, así que el handler solo pasa el ID de `c.Param("id")` y el cuerpo parseado. Valida, delega al repo, devuelve el resultado.
- El helper `setParam` (reflect + unsafe.Pointer) inyecta `pnames`/`pvalues` en el contexto de Echo v4 para que `c.Param("id")` funcione cuando el test invoca el handler directo, sin pasar por el router.
- Commit: `85ed67f feat: completar C.6 PUT /pacientes/{id} con tests de éxito y no encontrado`.
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes.

## Versión 1.0.2 - 2026-11-02

### [C.5] Endpoint `GET /pacientes/stats` (resumen de solo lectura)
- `StatsPacientes` devuelve `{total, edad_promedio, peso_promedio, porcentaje_grasa_promedio, edades[], pesos[]}` agregando en memoria sobre `repo.GetAll`. Solo lectura, no modifica datos.
- Ruta `GET /pacientes/stats` registrada en `SetupRoutes`.
- Tests agregados: `TestStatsPacientesOK` y `TestStatsPacientesListaVacia`.
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes.

## Versión 1.0.1 - 2026-10-26

### [C.2] Mock asigne ID autoincremental al crear + GetByID/Delete
- `MockPacienteRepository.Create` ahora asigna `paciente-<n>` automáticamente cuando `p.ID` viene vacío, usando `atomic.AddInt64(&m.nextID, 1)`. Respeta el ID si ya viene seteado.
- Se implementaron `GetByID`, `Update` y `Delete` en el mock para permitir operaciones sobre datos creados en memoria.
- Handler `GetPacienteByID` (GET `/pacientes/{id}`): devuelve 200 con el paciente o 404 si no existe.
- Handler `DeletePaciente` (DELETE `/pacientes/{id}`): devuelve 204 o 404 si no existe.
- Tests agregados: `TestMockCreateAsignaIDCuandoEstaVacio`, `TestMockCreateRespetaIDExistente`, `TestGetPacienteByIDOK`, `TestGetPacienteByIDNoEncontrado`.
- Commit: `65b514d feat: tests de GetPacienteByID y mock asigna ID al crear`.

### [C.3] Endpoint `GET /pacientes?nombre=` (filtro por nombre)
- `GetPacientes` filtra por `c.QueryParam("nombre")` con coincidencia parcial y sin distinción de mayúsculas/minúsculas.
- Test agregado: `TestGetPacientesFiltrarPorNombre`.
- Commit: `9102ca9 feat: filtrar pacientes por nombre en GET /pacientes`.

## Versión 1.0.0 - 2026-10-20

### [A] Añadido endpoint `PUT /pacientes/{id}`
- Implementación del handler `UpdatePaciente` que permite actualizar un paciente por ID.
- Ruta `PUT /pacientes/{id}` ahora funcional con validación del ID.
- Se añadió el campo `ID string` al modelo `Paciente` para mantener la referencia única.
- Se implementó el método `Update` en `MockPacienteRepository` (mock) y se preparó la implementación real en `PacienteFirestoreRepository`.

### [B] Mejoras en el modelo `Paciente`
- Se agregó el campo `ID string` con tag JSON `"id,omitempty"` para asegurar que cada paciente tenga un identificador único.

### [C] Corrección de firmas de repositorio en handlers
- Los handlers y `SetupRoutes` ahora reciben `firestore.PacienteRepository` (interfaz por valor) en lugar de `*firestore.PacienteRepository` (puntero a interfaz).
- Motivo: un puntero a interfaz no expone los métodos de la interfaz, lo que rompía la compilación de `handlers` y `main`.
- `main.go` sigue igual: ya declaraba `var repo firestore.PacienteRepository`.

## Pendiente
- Implementar `Update` real en `pkg/firestore/repo.go` (integración con Firestore).
- Resolver dependencias faltantes (`cloud.google.com/go/firestore`) en `go.mod` (preexistente, no relacionado con Update).
- Agregar pruebas unitarias para `PUT /pacientes/{id}` y verificar con `curl` (servidor requiere módulo Firestore resuelto para arrancar).
- Verificar persistencia tras reinicio del servidor.