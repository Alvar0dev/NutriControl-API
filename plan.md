# Plan de Continuación — NutriControl API

Hoja de ruta operativa para retomar las siguientes sesiones sin reprocesar análisis ni arquitectura. Parte del estado posterior a **v1.0.31** (validación de payloads JSON reales `30/30` en `openapi_test.go` commit `891abe4` + job `docker-smoke` en `.github/workflows/ci.yml` commit `549e97d`, CI v1.0.30 run `48282790390` PASS `1m33s` con `-race`) con la suite de contrato OpenAPI y smoke test de contenedor completos.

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
| **Verificación rápida (inicio día siguiente)** | **Confirmar primera corrida en verde de `docker-smoke` en GitHub Actions** | `Risk: none` | Revisar `gh run list --limit 3` sobre `v1.0.31` (al no haber daemon Docker activo en Windows local). |
| **Opcional (1.º)** | **Evolución a `JWT` (`golang-jwt/jwt/v5`)** | `Risk: item 2` y `item 5` → verificador read-only | Solo si entran múltiples usuarios o roles (`sub`/`role`/`exp`, `HS256` vs `RS256`/JWKS, convivencia opcional con `API_KEY`) + actualización de `BearerAuth` en `docs/openapi.yaml`. |
| **Opcional (2.º)** | **Cuotas distribuidas o índices compuestos en Firestore** | `Risk: item 5` o `item 1` | Redis/Cloud Armor para rate limit multi-réplica, o `firestore.indexes.json` + cursores si el volumen de `SearchPacientes` supera la escala en memoria. |

Cadena activa de middlewares en `newEchoWithConfig` (`main.go`):

```text
IPExtractor (ExtractIPDirect | ExtractIPFromXFFHeader si TRUST_PROXY=true) → RequestID → RequestLoggerWithConfig (log/slog JSON) → RecoverWithConfig → CORS (opcional) → RateLimit (opcional, max 100000, Retry-After) → KeyAuth (opcional, SHA-256) → BodyLimit
```

---

## 2. Receta A — Autenticación, hardening y observabilidad HTTP en `main.go` (`✅ completada`)

- **Implementado (`v1.0.23` `de5c6e5` + `v1.0.26` `71ad56f` + `v1.0.27` `da488dc`):** `resolveAPIKey`, `KeyAuthWithConfig` opt-in (`Authorization: Bearer` y `X-API-Key`), comparación `SHA-256` + `ConstantTimeCompare`, `"X-API-Key"` en `CORSConfig.AllowHeaders`, `ErrorHandler` `401` JSON, `TRUST_PROXY` (`ExtractIPDirect` por defecto o `ExtractIPFromXFFHeader`), `clampRateLimit` (`100000`), cabecera `Retry-After` en `429` (`calcRetryAfterSeconds`) y logging estructurado JSON vía `log/slog` (`http_request`, `rate_limit_exceeded`, `auth_unauthorized`, `panic_recovered`).
- **Evolución futura (solo si aparecen múltiples usuarios/roles):** migrar o convivir con **JWT** (`golang-jwt/jwt/v5`, `HS256` o JWKS, claims `sub`/`role`/`exp`).

---

## 3. Receta B — Paginación con cursores `StartAfter` en Firestore (`✅ completada en 07956a7 + 2918228`)

- **Implementado (`v1.0.24` `07956a7` + `v1.0.27` `2918228`):** método aditivo `GetPage(ctx, limit, cursor)` en `PacienteRepository` (`defaultPageLimit = 10`), lotes `limit+1` sobre `OrderBy(DocumentID, Asc).StartAfter(scanCursor)` filtrando `DeletedAt != nil` sin índices compuestos, IDs semilla `"paciente-001"`/`"paciente-002"` en el mock, `fakeFirestoreServer.RunQuery` extendido, endpoint dedicado `GET /pacientes/page?cursor=&limit=` (`maxPageLimit = 100`, validación `cursor` sin `/`) y cobertura de rama `500` (`TestGetPacientesPageErrorRepositorio`).
- **Pendiente opcional futuro:** llevar paginación por cursores también a `SearchPacientes` solo si el volumen clínico superase el filtrado en memoria.

---

## 4. Receta C — Contrato estático OpenAPI 3.0.3, validación de schemas y smoke test Docker (`✅ completada en 1d26bf6 + ff605f4 + 891abe4 + 549e97d`)

- **Implementado (`v1.0.29` `1d26bf6` + `v1.0.30` `ff605f4` + `v1.0.31` `891abe4` y `549e97d`):** archivo `docs/openapi.yaml` (`OpenAPI 3.0.3`, `1530` líneas, `22` paths y `30` operaciones) protegido doblemente en `openapi_test.go` (paridad de rutas/métodos/`Skipper` y validación estricta de payloads JSON + cabeceras de las `30` operaciones reales), más job `docker-smoke` en `.github/workflows/ci.yml` sobre `Dockerfile`.
- **Pendiente de verificación post-push:** confirmar vía `gh run list` la primera corrida real de `docker-smoke` en `ubuntu-latest`.

---

## 5. Cómo reflejar cada cierre en la documentación (Checklist ODD)

Siguiendo `docs/organizacion-documentacion.md`, **primero commitear las unidades de código** (para capturar hashes y cobertura reales), verificar, y luego hacer **un único commit `docs:`**:

- [ ] **Verificación previa al cierre:**
  - `go mod tidy` (si cambió `go.mod`), `go vet ./...`, `go build ./...`, `go test -cover -count=1 ./...`.
  - Si el cambio toca seguridad (`item 2`), contratos públicos (`item 3`), concurrencia (`item 4`) o entrega/deps (`item 5`): ejecutar subagente auditor read-only (`research`) y aislar su commit.
  - Recordar que `go test -race` no corre en Windows local sin `gcc`; validar en CI (`ubuntu-latest`) tras el push.
- [ ] **`docs/CHANGELOG.md`:** nueva sección de versión (`v1.0.32+`) con features, hashes exactos, cobertura/tests y bloque **"Dificultades encontradas y por qué se construyó así"**.
- [ ] **`PROJECT_INDEX.md`:** actualizar árbol (si aplica), §3.1/§3.2/§4.1 según corresponda, tabla §5.4 de variables de entorno, tabla §6 de estado, agregar subsección `§6.xx` de feature, desplazar/renumerar `### Dificultades acumuladas y decisiones de diseño` (actualmente `§6.34`) y añadir los nuevos aprendizajes.
- [ ] **`AGENTS.md`:** resumen operativo corto en `Current Architecture` (sin duplicar el detalle del changelog).
- [ ] **`docs/arquitectura-y-defensa.md`:** actualizar conteo total de tests, sección 4 (evolución), sección 5 (Q&A afectada) y **limpiar §6 Deuda técnica** retirando lo resuelto.
- [ ] **`odd/task/estado-actual-proyecto.md`:** añadir filas `Txx` con hashes en `## Tasks` y entradas `Lxx` en `## Log`.
- [ ] **`todo` y este `plan.md`:** marcar lo completado en `todo`, actualizar fecha/estado base y retirar o marcar como hechas las recetas ejecutadas en `plan.md`.
- [ ] **No tocar:** `README.md` (bitácora histórica congelada) ni crear `odd/tasks/<feature>.md` salvo tareas `large` que no quepan en un `git diff`.
- [ ] **Engram (`nutricontrol-api`):** `mem_save` con las decisiones clave, actualizar `nutricontrol-api/estado-para-manana` y ejecutar `mem_session_summary` antes de cerrar.
