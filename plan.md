# Plan de Continuación — NutriControl API

Hoja de ruta operativa para retomar las siguientes sesiones sin reprocesar análisis ni arquitectura. Parte del estado posterior a **v1.0.39** (CI `v1.0.38` `50023698791` **PASS** en los 3 jobs + primera corrida real en verde de `cloudbuild.yaml` en GCP `nutricontrol-api-dev` `us-central1` build `ae217800-58b1-43f6-9617-9a62f0aa034c` y smoke HTTP real contra Cloud Run + Firestore Native) con la suite de seguridad, observabilidad, contrato OpenAPI (`23` paths / `31` operaciones), pipeline Cloud Build y documentación técnica verificados.

---

## 1. Orden recomendado para los próximos días

| Prioridad | Qué hacer | Riesgo ODD / Verificador | Notas clave |
|---|---|---|---|
| **Completada (`de5c6e5`)** | **Autenticación HTTP en `main.go` (`API_KEY`)** | `Risk: item 2` (seguridad) — auditoría `PASS` | Cubre toda la API clínica (`/pacientes*`), exime `OPTIONS`, `GET /health` y `GET /`. *(Si en el futuro hay roles/multi-usuario, evaluar Opción JWT abajo).* |
| **Completada (`07956a7`, `2918228`)** | **Paginación con cursores `StartAfter` en Firestore** (`GetPage` + `GET /pacientes/page` + rama `500`) | `Risk: item 3` (puerto y contrato) — auditoría `PASS` | `OrderBy(__name__)` sin índices compuestos, lotes `limit+1` filtrando soft delete, `fakeFirestoreServer.RunQuery`, tope `maxPageLimit = 100` y cobertura `500` (`repoErrorGetPage`). |
| **Completada (`b5b6d02`)** | **Concurrencia en `MockPacienteRepository`** (`sync.RWMutex` en `pkg/firestore/mock.go`) | `Risk: item 4` (concurrencia) — auditoría `PASS` | Protege los 13 métodos + `Ping` con `RLock`/`Lock`, `getByIDLocked` (sin deadlocks), `clonarPaciente` (`DeletedAt`) y `TestMockConcurrencia` (`pkg/firestore` `90.7%`, confirmado con `-race` en CI `46647487239`). |
| **Completada (`71ad56f`, `da488dc`)** | **Hardening fino + observabilidad HTTP en `main.go`** (`TRUST_PROXY`/`e.IPExtractor`, clamping `100000`, `SHA-256`, `Retry-After` en `429` y `log/slog`) | `Risk: item 2` (seguridad/observabilidad) — auditoría `PASS` | Cero dependencias nuevas. `ExtractIPDirect()` por defecto y `ExtractIPFromXFFHeader(...)` con `TRUST_PROXY=true`; `Retry-After` entero (`calcRetryAfterSeconds`), logging JSON `log/slog` sin query strings ni tokens (`nutricontrol` `77.6%`). |
| **Completada (`2908c31`)** | **Endpoint `GET /ready` (`ReadinessChecker.Ping`)** | `Risk: item 2 y item 3` — auditoría `PASS` | Sonda real a Firestore (`Select(DocumentID).Limit(1)`, `defer iter.Stop()`) o mock con timeout `2s`; `200 ready` / `503 not_ready` sin fugas; exención estricta solo a `GET /ready` (y `/health`). |
| **Completada (`1d26bf6`)** | **Contrato OpenAPI 3 estático (`docs/openapi.yaml`)** | `Risk: none` | Cero dependencias nuevas; `1530` líneas en OpenAPI `3.0.3`, `30` operaciones sobre `22` paths, `BearerAuth`/`ApiKeyHeader`, errores duales (`ErrorResponse` y `EchoMessageError`) y paridad verificada en scratch con `go.yaml.in/yaml/v3`. |
| **Completada (`ff605f4`)** | **Test automático de paridad `docs/openapi.yaml` ↔ router (`openapi_test.go`)** | `Risk: item 5` (promoción `go.mod`) — auditoría `PASS` | Verifica en `go test` / CI paridad 1:1 (`22` paths, `30` ops, `:param`), `$ref`, `operationId`, `map[any]any`, `exclusiveMinimum` bool y `Skipper` en vivo (`detectarRutasPublicasAuth`). `go.yaml.in/yaml/v3` solo en tests (`go.sum` intacto). |
| **Completada (`891abe4`, `549e97d`)** | **Validación de payloads JSON contra `openapi.yaml` y smoke test Docker en CI** | `Risk: item 5` y `item 6` — auditoría `PASS` | `TestOpenAPIRespuestasHandlersContraSchemas` valida las `30` operaciones reales + errores `400/401/404/413/429/503` + cabeceras (`Retry-After`, `Content-Disposition`); `docker-smoke` en `.github/workflows/ci.yml` verifica imagen `Dockerfile`, auth y `SIGTERM` en `ubuntu-latest` tras el push. |
| `v1.0.31` | Confirmar primera corrida en verde de `docker-smoke` en GitHub Actions | `Risk: none` | **Completada** (run `48527573369` PASS en `1m12s` con `Go Vet, Test (race) & Build` y `Docker Build & Smoke Test`). |
| `v1.0.32` | **Autenticación JWT `HS256` (`golang-jwt/jwt/v5`), convivencia `API_KEY` y RBAC `403`** | `Risk: item 2` y `item 5` → auditoría PASS (`63ee773d`) | **Completada** (`cc3ff3b` + CI `48811679197` PASS): `JWT_SECRET`, `sub`/`role`/`exp`, `viewer`/`nutricionista`/`admin`, `BearerAuth` JWT + `403` en OpenAPI `30/30`. |
| `v1.0.33` | **Soporte JWT asimétrico `RS256` / JWKS (`JWT_PUBLIC_KEY`, `JWKS_URL`, `JWT_ISSUER`, `JWT_AUDIENCE`)** | `Risk: item 2` y `item 5` → auditoría PASS (`6f6e7b15`) | **Completada** (`aa5fcd9` + CI `48968659633` PASS): `auth_jwt.go` stdlib sin deps nuevas, caché TTL `sync.RWMutex` + cooldown `30s`, fail-closed `401` y paridad OpenAPI `30/30`. |
| `v1.0.34` | **Auditoría estructurada `clinical_audit` y métricas Prometheus `GET /metrics`** | `Risk: item 2` y `item 3` → auditoría PASS (`2914ad7c`) | **Completada** (`7176003` + CI `49261813492` PASS): `observability.go` lock-free (`12` `atomic.Int64` fijos), mutaciones `2xx` en `/pacientes*` libres de PII, `/metrics` protegido por auth + `RateLimiter` y OpenAPI `31/31`. |
| `v1.0.35` | **Dossier técnico de arquitectura, API y despliegue GCP (`docs/dossier-tecnico.md`)** | `Risk: none` | **Completada** (`54522ca` + `4f4aa77` + CI `49266763999` y `49276586671` PASS): documento integral verificado contra código real, brechas explícitas (sin frontend ni IaC GCP en repo) e indexado en `PROJECT_INDEX.md` / `docs/organizacion-documentacion.md`. |
| `v1.0.36` | **Smoke test de integración contra Firestore Emulator real en CI (`FIRESTORE_EMULATOR_HOST`)** | `Risk: item 5` → auditoría PASS | **Completada parcialmente en `3310f0e` + `e7d3325`** (run `49512782936`: `test` `23s` y `docker-smoke` `50s` `PASS`, `firestore-emulator-smoke` falló en `go build ... ./main.go`). |
| `v1.0.37` | **Fix `go build .` en `firestore-emulator-smoke` + pipeline Cloud Build → Cloud Run (`cloudbuild.yaml`)** | `Risk: item 5` → auditoría PASS | **Completada** (`be5fb71` + `aff9662`, CI run `49771609737` PASS en `1m28s`: `test`, `firestore-emulator-smoke` y `docker-smoke` en verde). |
| `v1.0.38` | **Histograma de latencia HTTP Prometheus lock-free en `GET /metrics` (Opción 1A)** | `Risk: item 4` → auditoría PASS | **Completada** (`067cc50`, CI run `50023698791` PASS: `test` `-race` `1m4s`, `docker-smoke` `51s`, `firestore-emulator-smoke` `1m22s`). |
| `v1.0.39` | **Validación real de `cloudbuild.yaml` en GCP Always Free (`nutricontrol-api-dev`, `us-central1`)** | `Risk: item 5` y `item 2` (infra GCP) | **Completada** (CI `50278642264` PASS `2m14s`; build `ae217800-58b1-43f6-9617-9a62f0aa034c` `SUCCESS` `5m01s`, Firestore `freeTier: true`, AR cleanup `keepCount: 2`, presupuesto `1.00 EUR`, binding `allUsers` + smoke HTTP `/health`, `/ready`, `/pacientes` y `/metrics`). |
| **Opcional (1.º)** | **Correlación `traceparent` W3C en `slog` (`1A`) o OpenTelemetry SDK opt-in (`1B`)** | `Risk: item 3` / `item 5` | `1A`: propagar `trace_id`/`span_id` en `log/slog` sin deps nuevas; `1B`: `otel/sdk` + `otlptracehttp` solo cuando `OTEL_EXPORTER_OTLP_ENDPOINT` esté definido. |
| **Opcional (2.º)** | **Índices compuestos en Firestore (`firestore.indexes.json`) o cuotas distribuidas** | `Risk: item 1` / `item 2` / `item 5` | Declarar `firestore.indexes.json` acoplado a una consulta real de rango/filtro, o evaluar Cloud Armor/Redis si escala multi-réplica (considerando impacto en Always Free). |
| **Opcional (3.º)** | **Segundo deploy sobre Cloud Run existente / higiene de exposición** | `Risk: item 5` | Verificar que el segundo `gcloud builds submit` reutiliza el binding `allUsers` sin warnings, o borrar el servicio Cloud Run si se desea 0 exposición pública hasta producción. |

Cadena activa de middlewares en `newEchoWithConfig` (`main.go`):

```text
IPExtractor (ExtractIPDirect | ExtractIPFromXFFHeader si TRUST_PROXY=true) → RequestID → MetricsInFlight → RequestLoggerWithConfig (log/slog JSON + status_class) → RecoverWithConfig → CORS (opcional) → RateLimit (opcional, max 100000, Retry-After) → KeyAuth (opcional, API_KEY SHA-256 + JWT HS256/RS256 PEM/JWKS) → RBAC 403 (opcional con JWT) → BodyLimit → ClinicalAudit (2xx en /pacientes*)
```

---

## 2. Receta A — Autenticación, hardening y observabilidad HTTP (`✅ completada en main.go + auth_jwt.go + observability.go`)

- **Implementado (`v1.0.23` `de5c6e5` + `v1.0.26` `71ad56f` + `v1.0.27` `da488dc` + `v1.0.32` `cc3ff3b` + `v1.0.33` `aa5fcd9` + `v1.0.34` `7176003` + `v1.0.38` `067cc50`):** `resolveAPIKey`, `resolveJWTSecret`, `resolveJWTPublicKey`, `resolveJWKSURL`, `resolveJWKSCacheTTL`, `resolveJWTIssuer`, `resolveJWTAudience`, `KeyAuthWithConfig` opt-in (`Authorization: Bearer` para `API_KEY` y `jwtValidator` vía `isBearerCredential`, y `X-API-Key` exclusivo de `API_KEY`), `jwtValidator.ParseAndValidate` (`HS256` con `JWT_SECRET` y/o `RS256` con `JWT_PUBLIC_KEY` PEM >= 2048 bits o `JWKS_URL` RFC 7517 con caché `sync.RWMutex` + cooldown `30s` + fail-closed, `exp`, `sub`, `role` e `iss`/`aud` opcionales), middleware RBAC `403` (`canAccessMethod`: `viewer` solo `GET`/`HEAD`; `nutricionista`/`admin` todo) previo a `BodyLimit`, comparación `SHA-256` + `ConstantTimeCompare`, `"X-API-Key"` en `CORSConfig.AllowHeaders`, `ErrorHandler` `401` JSON, `TRUST_PROXY` (`ExtractIPDirect` por defecto o `ExtractIPFromXFFHeader`), `clampRateLimit` (`100000`), cabecera `Retry-After` en `429` (`calcRetryAfterSeconds`), logging estructurado JSON vía `log/slog` (`http_request` con `401`/`403`/`429` en `WARN`, `rate_limit_exceeded`, `auth_unauthorized`, `auth_forbidden`, `panic_recovered`), auditoría clínica libre de PII (`newClinicalAuditMiddleware` emitiendo `clinical_audit` en `2xx` de `/pacientes*`) y métricas lock-free Prometheus `0.0.4` en `GET /metrics` (`serverMetrics`: contadores atómicos + histograma `nutricontrol_http_request_duration_seconds` vía `recordHTTPDuration` en `newRequestLoggerMiddleware`).

---

## 3. Receta B — Paginación con cursores `StartAfter` en Firestore (`✅ completada en 07956a7 + 2918228`)

- **Implementado (`v1.0.24` `07956a7` + `v1.0.27` `2918228`):** método aditivo `GetPage(ctx, limit, cursor)` en `PacienteRepository` (`defaultPageLimit = 10`), lotes `limit+1` sobre `OrderBy(DocumentID, Asc).StartAfter(scanCursor)` filtrando `DeletedAt != nil` sin índices compuestos, IDs semilla `"paciente-001"`/`"paciente-002"` en el mock, `fakeFirestoreServer.RunQuery` extendido, endpoint dedicado `GET /pacientes/page?cursor=&limit=` (`maxPageLimit = 100`, validación `cursor` sin `/`) y cobertura de rama `500` (`TestGetPacientesPageErrorRepositorio`).
- **Pendiente opcional futuro:** llevar paginación por cursores también a `SearchPacientes` solo si el volumen clínico superase el filtrado en memoria.

---

## 4. Receta C — Contrato estático OpenAPI 3.0.3, validación de schemas y smoke test Docker (`✅ completada y verificada en CI`)

- **Implementado (`v1.0.29` `1d26bf6` + `v1.0.30` `ff605f4` + `v1.0.31` `891abe4` y `549e97d` + `v1.0.32` `cc3ff3b` + `v1.0.33` `aa5fcd9` + `v1.0.34` `7176003`):** archivo `docs/openapi.yaml` (`OpenAPI 3.0.3`, `23` paths y `31` operaciones con `GET /metrics`, `BearerAuth` JWT `HS256`/`RS256` + `#/components/responses/Forbidden` en las `28` rutas protegidas) protegido doblemente en `openapi_test.go` (paridad de rutas/métodos/`Skipper` con `API_KEY`, `JWT_SECRET`, `JWT_PUBLIC_KEY` y `JWKS_URL`, más validación estricta de payloads JSON y cabeceras de las `31` operaciones reales incluyendo `403` con `HS256`/`RS256` y `GET /metrics`), más job `docker-smoke` en `.github/workflows/ci.yml` sobre `Dockerfile`.
- **Verificación CI y GCP:** `test` (`-race`), `firestore-emulator-smoke` y `docker-smoke` confirmados en verde hasta `v1.0.39` (runs `48527573369`..`50023698791` y `50278642264` `2m14s` con los 3 jobs `PASS`); pipeline `cloudbuild.yaml` verificado en GCP real (`nutricontrol-api-dev` `us-central1`, build `ae217800-58b1-43f6-9617-9a62f0aa034c` `SUCCESS` + smoke HTTP sobre Firestore Native).

---

## 5. Cómo reflejar cada cierre en la documentación (Checklist ODD)

Siguiendo `docs/organizacion-documentacion.md`, **primero commitear las unidades de código** (para capturar hashes y cobertura reales), verificar, y luego hacer **un único commit `docs:`**:

- [ ] **Verificación previa al cierre:**
  - `go mod tidy` (si cambió `go.mod`), `go vet ./...`, `go build ./...`, `go test -cover -count=1 ./...`.
  - Si el cambio toca seguridad (`item 2`), contratos públicos (`item 3`), concurrencia (`item 4`) o entrega/deps (`item 5`): ejecutar subagente auditor read-only (`research`) y aislar su commit.
  - Recordar que `go test -race` no corre en Windows local sin `gcc`; validar en CI (`ubuntu-latest`) tras el push.
- [ ] **`docs/CHANGELOG.md`:** nueva sección de versión (`v1.0.40+`) con features, hashes exactos, cobertura/tests y bloque **"Dificultades encontradas y por qué se construyó así"**.
- [ ] **`PROJECT_INDEX.md`:** actualizar árbol (si aplica), §3.1/§3.2/§4.1 según corresponda, tabla §5.4 de variables de entorno, tabla §6 de estado, agregar subsección `§6.xx` de feature, desplazar/renumerar `### Dificultades acumuladas y decisiones de diseño` (actualmente `§6.42`) y añadir los nuevos aprendizajes.
- [ ] **`AGENTS.md`:** resumen operativo corto en `Current Architecture` (sin duplicar el detalle del changelog).
- [ ] **`docs/arquitectura-y-defensa.md`:** actualizar conteo total de tests, sección 4 (evolución), sección 5 (Q&A afectada) y **limpiar §6 Deuda técnica** retirando lo resuelto.
- [ ] **`odd/task/estado-actual-proyecto.md`:** añadir filas `Txx` con hashes en `## Tasks` y entradas `Lxx` en `## Log`.
- [ ] **`todo` y este `plan.md`:** marcar lo completado en `todo`, actualizar fecha/estado base y retirar o marcar como hechas las recetas ejecutadas en `plan.md`.
- [ ] **No tocar:** `README.md` (bitácora histórica congelada) ni crear `odd/tasks/<feature>.md` salvo tareas `large` que no quepan en un `git diff`.
- [ ] **Engram (`nutricontrol-api`):** `mem_save` con las decisiones clave, actualizar `nutricontrol-api/estado-para-manana` y ejecutar `mem_session_summary` antes de cerrar.
