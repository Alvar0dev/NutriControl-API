# Plan de Continuación — NutriControl API

Hoja de ruta operativa para retomar las siguientes sesiones sin reprocesar análisis ni arquitectura. Parte del estado posterior a **v1.0.26** (hardening fino HTTP en commit `71ad56f`, CI v1.0.25 run `46647487239` PASS `32s` con `-race`) tras completar **Receta A (`API_KEY` + `TRUST_PROXY`/`IPExtractor` + clamping `RPS` + `SHA-256`)**, **Receta B (`GetPage` + `GET /pacientes/page`)** y la concurrencia de `MockPacienteRepository`.

---

## 1. Orden recomendado para los próximos días

| Prioridad | Qué hacer | Riesgo ODD / Verificador | Notas clave |
|---|---|---|---|
| **Completada (`de5c6e5`)** | **Autenticación HTTP en `main.go` (`API_KEY`)** | `Risk: item 2` (seguridad) — auditoría `PASS` | Cubre toda la API clínica (`/pacientes*`), exime `OPTIONS`, `GET /health` y `GET /`. *(Si en el futuro hay roles/multi-usuario, evaluar Opción JWT abajo).* |
| **Completada (`07956a7`)** | **Paginación con cursores `StartAfter` en Firestore** (`GetPage` + `GET /pacientes/page`) | `Risk: item 3` (puerto y contrato) — auditoría `PASS` | `OrderBy(__name__)` sin índices compuestos, lotes `limit+1` filtrando soft delete, `fakeFirestoreServer.RunQuery` extendido y tope `maxPageLimit = 100`. |
| **Completada (`b5b6d02`)** | **Concurrencia en `MockPacienteRepository`** (`sync.RWMutex` en `pkg/firestore/mock.go`) | `Risk: item 4` (concurrencia) — auditoría `PASS` | Protege los 13 métodos con `RLock`/`Lock`, `getByIDLocked` (sin deadlocks), `clonarPaciente` (`DeletedAt`) y `TestMockConcurrencia` (`pkg/firestore` `90.4%`, confirmado con `-race` en CI `46647487239`). |
| **Completada (`71ad56f`)** | **Hardening fino de red/auth en `main.go`** (`TRUST_PROXY`/`e.IPExtractor`, clamping `100000` en `RPS`/`Burst` y digest `SHA-256` en `API_KEY`) | `Risk: item 2` (seguridad) — auditoría `PASS` | Cero dependencias nuevas. `ExtractIPDirect()` por defecto y `ExtractIPFromXFFHeader(...)` con `TRUST_PROXY=true`; `clampRateLimit` evita overflows en ambos caminos; `nutricontrol` `76.6%`. |
| **Día siguiente (1.º)** | **Cobertura de errores `500` y observabilidad HTTP** (rama `500` en `GetPacientesPage`, `Retry-After` en `429`, logging estructurado `log/slog`) | `Risk: item 2` (si modifica middleware `DenyHandler`/`ErrorHandler`) → verificador read-only | Cero dependencias nuevas (`log/slog` stdlib + RFC 9110 `Retry-After`); validar con `echo.Logger` / formato JSON sin romper respuestas `{"error": ...}`. |
| **Opcional (2.º)** | **Evolución a `JWT` (`golang-jwt/jwt/v5`)** | `Risk: item 2` y `item 5` → verificador read-only | Solo si entran múltiples usuarios o roles (`sub`/`role`/`exp`, `HS256` vs `RS256`/JWKS, convivencia opcional con `API_KEY`). |
| **Opcional (3.º)** | **Resiliencia Cloud Run / Swagger u observabilidad (`/ready`, OpenAPI)** | `Risk: none` o `item 3` | Distinguir readiness contra Firestore de liveness (`/health`) o publicar contrato OpenAPI 3 si se suman clientes externos. |

Cadena activa de middlewares en `newEchoWithConfig` (`main.go`):

```text
IPExtractor (ExtractIPDirect | ExtractIPFromXFFHeader si TRUST_PROXY=true) → RequestID → Logger → Recover → CORS (opcional) → RateLimit (opcional, max 100000) → KeyAuth (opcional, SHA-256) → BodyLimit
```

---

## 2. Receta A — Autenticación y hardening HTTP en `main.go` (`✅ base y hardening fino completados`)

- **Implementado (`v1.0.23` `de5c6e5` + `v1.0.26` `71ad56f`):** `resolveAPIKey`, `KeyAuthWithConfig` opt-in (`Authorization: Bearer` y `X-API-Key`), comparación sobre digests `SHA-256` de 32 bytes con `ConstantTimeCompare`, `"X-API-Key"` en `CORSConfig.AllowHeaders`, `ErrorHandler` `401` JSON, exención exclusiva de `OPTIONS`/`GET /health`/`GET /`, `TRUST_PROXY` (`ExtractIPDirect` por defecto o `ExtractIPFromXFFHeader`), y `clampRateLimit` (`100000`) en `resolveRateLimit` y `newEchoWithConfig`.
- **Evolución futura (solo si aparecen múltiples usuarios/roles):** migrar o convivir con **JWT** (`golang-jwt/jwt/v5`, `HS256` o JWKS, claims `sub`/`role`/`exp`).

---

## 3. Receta B — Paginación con cursores `StartAfter` en Firestore (`✅ implementada en 07956a7`)

- **Implementado (`v1.0.24`, `07956a7`):** método aditivo `GetPage(ctx, limit, cursor)` en `PacienteRepository` (`defaultPageLimit = 10`), lotes `limit+1` sobre `OrderBy(DocumentID, Asc).StartAfter(scanCursor)` filtrando `DeletedAt != nil` sin índices compuestos, IDs semilla `"paciente-001"`/`"paciente-002"` en el mock, extensión de `fakeFirestoreServer.RunQuery` (`OrderBy`, `StartAt` `ReferenceValue`, `Limit`) y endpoint dedicado `GET /pacientes/page?cursor=&limit=` (`maxPageLimit = 100`, validación `cursor` sin `/`).
- **Pendiente para próxima sesión:** cubrir explícitamente la rama `500` de `GetPacientesPage` con mock de error (y `SearchPacientes` por cursores solo si el volumen superase las consultas clínicas en memoria).

---

## 4. Cómo reflejar cada cierre en la documentación (Checklist ODD)

Siguiendo `docs/organizacion-documentacion.md`, **primero commitear las unidades de código** (para capturar hashes y cobertura reales), verificar, y luego hacer **un único commit `docs:`**:

- [ ] **Verificación previa al cierre:**
  - `go mod tidy` (si cambió `go.mod`), `go vet ./...`, `go build ./...`, `go test -cover -count=1 ./...`.
  - Si el cambio toca seguridad (`item 2`), contratos públicos (`item 3`), concurrencia (`item 4`) o entrega/deps (`item 5`): ejecutar subagente auditor read-only (`research`) y aislar su commit.
  - Recordar que `go test -race` no corre en Windows local sin `gcc`; validar en CI (`ubuntu-latest`) tras el push.
- [ ] **`docs/CHANGELOG.md`:** nueva sección de versión (`v1.0.27+`) con features, hashes exactos, cobertura/tests y bloque **"Dificultades encontradas y por qué se construyó así"**.
- [ ] **`PROJECT_INDEX.md`:** actualizar árbol (si aplica), §3.1/§3.2/§4.1 según corresponda, tabla §5.4 de variables de entorno, tabla §6 de estado, agregar subsección `§6.xx` de feature, desplazar/renumerar `### Dificultades acumuladas y decisiones de diseño` (actualmente `§6.29`) y añadir los nuevos aprendizajes.
- [ ] **`AGENTS.md`:** resumen operativo corto en `Current Architecture` (sin duplicar el detalle del changelog).
- [ ] **`docs/arquitectura-y-defensa.md`:** actualizar conteo total de tests, sección 4 (evolución), sección 5 (Q&A afectada) y **limpiar §6 Deuda técnica** retirando lo resuelto.
- [ ] **`odd/task/estado-actual-proyecto.md`:** añadir filas `Txx` con hashes en `## Tasks` y entradas `Lxx` en `## Log`.
- [ ] **`todo` y este `plan.md`:** marcar lo completado en `todo`, actualizar fecha/estado base y retirar o marcar como hechas las recetas ejecutadas en `plan.md`.
- [ ] **No tocar:** `README.md` (bitácora histórica congelada) ni crear `odd/tasks/<feature>.md` salvo tareas `large` que no quepan en un `git diff`.
- [ ] **Engram (`nutricontrol-api`):** `mem_save` con las decisiones clave, actualizar `nutricontrol-api/estado-para-manana` y ejecutar `mem_session_summary` antes de cerrar.
