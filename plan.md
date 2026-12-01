# Plan de Continuación — NutriControl API

Hoja de ruta operativa para retomar las siguientes sesiones sin reprocesar análisis ni arquitectura. Parte del estado posterior a **v1.0.25** (concurrencia segura en `MockPacienteRepository` en commit `b5b6d02`, CI v1.0.24 run `46442775688` PASS `28s`) tras completar **Receta A (`API_KEY`)**, **Receta B (`GetPage` + `GET /pacientes/page`)** y la deuda de concurrencia del mock.

---

## 1. Orden recomendado para los próximos días

| Prioridad | Qué hacer | Riesgo ODD / Verificador | Notas clave |
|---|---|---|---|
| **Completada (`de5c6e5`)** | **Autenticación HTTP en `main.go` (`API_KEY`)** | `Risk: item 2` (seguridad) — auditoría `PASS` | Cubre toda la API clínica (`/pacientes*`), exime `OPTIONS`, `GET /health` y `GET /`. *(Si en el futuro hay roles/multi-usuario, evaluar Variante JWT abajo).* |
| **Completada (`07956a7`)** | **Paginación con cursores `StartAfter` en Firestore** (`GetPage` + `GET /pacientes/page`) | `Risk: item 3` (puerto y contrato) — auditoría `PASS` | `OrderBy(__name__)` sin índices compuestos, lotes `limit+1` filtrando soft delete, `fakeFirestoreServer.RunQuery` extendido y tope `maxPageLimit = 100`. |
| **Completada (`b5b6d02`)** | **Concurrencia en `MockPacienteRepository`** (`sync.RWMutex` en `pkg/firestore/mock.go`) | `Risk: item 4` (concurrencia) — auditoría `PASS` | Protege los 13 métodos con `RLock`/`Lock`, `getByIDLocked` (sin deadlocks), `clonarPaciente` (`DeletedAt`) y `TestMockConcurrencia` (`pkg/firestore` `90.4%`). Cierra deuda #3. |
| **Día siguiente (1.º)** | **Hardening fino de red/auth en `main.go`** (`TRUST_PROXY`/`e.IPExtractor`, tope entero en `resolveRateLimit` y digest `SHA-256` en `API_KEY`) | `Risk: item 2` (seguridad) → verificador read-only | Cero dependencias nuevas. `ExtractIPDirect()` por defecto y `ExtractIPFromXFFHeader(...)` con `TRUST_PROXY=true`, tope `maxRateLimitRPS/Burst = 100000` contra overflow, y `crypto/sha256` antes de `ConstantTimeCompare`. |
| **Opcional (2.º)** | **Evolución a `JWT` (`golang-jwt/jwt/v5`)** | `Risk: item 2` y `item 5` → verificador read-only | Solo si entran múltiples usuarios o roles (`sub`/`role`/`exp`, `HS256` vs `RS256`/JWKS). |
| **Opcional (3.º)** | **Cobertura de errores `500` y observabilidad HTTP** | `Risk: none` o `item 2` | Mock de error para rama `500` en `GetPacientesPage`, cabecera `Retry-After` en `429` y logging estructurado (`slog`). |

Cadena activa de middlewares en `newEchoWithConfig` (`main.go`):

```text
RequestID → Logger → Recover → CORS (opcional) → RateLimit (opcional) → KeyAuth (opcional) → BodyLimit
```

---

## 2. Receta A — Hardening fino de red y auth en `main.go` (próximo recomendado, cero dependencias nuevas)

- **Ya implementado (`v1.0.23`, `de5c6e5`):** `resolveAPIKey`, `KeyAuthWithConfig` opt-in (`Authorization: Bearer` y `X-API-Key`), `ConstantTimeCompare`, `"X-API-Key"` en `CORSConfig.AllowHeaders`, `ErrorHandler` `401` JSON y exención únicamente de `OPTIONS`, `GET /health` y `GET /`.
- **Siguiente incremento (`main.go` + `main_test.go`):**
  1. **`TRUST_PROXY` → `e.IPExtractor`:** por defecto (`false`/ausente) usar `echo.ExtractIPDirect()` para evitar spoofing de `X-Forwarded-For` sobre el rate limiter; con `TRUST_PROXY=true` (detrás de Cloud Run/proxy inverso) usar `echo.ExtractIPFromXFFHeader(echo.TrustLoopback(true), echo.TrustLinkLocal(true), echo.TrustPrivateNet(true))`.
  2. **Tope entero seguro en `resolveRateLimit` y `newEchoWithConfig`:** constantes `maxRateLimitRPS = 100000` / `maxRateLimitBurst = 100000` contra desbordamiento de `int(math.Ceil(rps))` con valores como `1e308`, más tests de `+Inf`/`-Inf`/overflow y `HEAD 429`.
  3. **Digest `SHA-256` (`crypto/sha256`) previo a `subtle.ConstantTimeCompare`:** precalcular `expectedHash := sha256.Sum256([]byte(apiKey))` al inicializar el middleware y comparar contra `sha256.Sum256([]byte(key))` (32 bytes constantes).
- **Evolución futura (solo si aparecen múltiples usuarios/roles):** migrar o convivir con **JWT** (`golang-jwt/jwt/v5`, `HS256` o JWKS, claims `sub`/`role`).

---

## 3. Receta B — Paginación con cursores `StartAfter` en Firestore (`✅ implementada en 07956a7`)

- **Implementado (`v1.0.24`, `07956a7`):** método aditivo `GetPage(ctx, limit, cursor)` en `PacienteRepository` (`defaultPageLimit = 10`), lotes `limit+1` sobre `OrderBy(DocumentID, Asc).StartAfter(scanCursor)` filtrando `DeletedAt != nil` sin índices compuestos, IDs semilla `"paciente-001"`/`"paciente-002"` en el mock, extensión de `fakeFirestoreServer.RunQuery` (`OrderBy`, `StartAt` `ReferenceValue`, `Limit`) y endpoint dedicado `GET /pacientes/page?cursor=&limit=` (`maxPageLimit = 100`, validación `cursor` sin `/`).
- **Pendiente opcional futuro:** cubrir explícitamente la rama `500` de `GetPacientesPage` con mock de error y llevar paginación por cursores también a `SearchPacientes` solo si el volumen superase las consultas clínicas en memoria.

---

## 4. Cómo reflejar cada cierre en la documentación (Checklist ODD)

Siguiendo `docs/organizacion-documentacion.md`, **primero commitear las unidades de código** (para capturar hashes y cobertura reales), verificar, y luego hacer **un único commit `docs:`**:

- [ ] **Verificación previa al cierre:**
  - `go mod tidy` (si cambió `go.mod`), `go vet ./...`, `go build ./...`, `go test -cover -count=1 ./...`.
  - Si el cambio toca seguridad (`item 2`), contratos públicos (`item 3`), concurrencia (`item 4`) o entrega/deps (`item 5`): ejecutar subagente auditor read-only (`research`) y aislar su commit.
  - Recordar que `go test -race` no corre en Windows local sin `gcc`; validar en CI (`ubuntu-latest`) tras el push.
- [ ] **`docs/CHANGELOG.md`:** nueva sección de versión (`v1.0.26+`) con features, hashes exactos, cobertura/tests y bloque **"Dificultades encontradas y por qué se construyó así"**.
- [ ] **`PROJECT_INDEX.md`:** actualizar árbol (si aplica), §3.1/§3.2/§4.1 según corresponda, tabla §5.4 de variables de entorno, tabla §6 de estado, agregar subsección `§6.xx` de feature, desplazar/renumerar `### Dificultades acumuladas y decisiones de diseño` (actualmente `§6.28`) y añadir los nuevos aprendizajes.
- [ ] **`AGENTS.md`:** resumen operativo corto en `Current Architecture` (sin duplicar el detalle del changelog).
- [ ] **`docs/arquitectura-y-defensa.md`:** actualizar conteo total de tests, sección 4 (evolución), sección 5 (Q&A afectada) y **limpiar §6 Deuda técnica** retirando lo resuelto.
- [ ] **`odd/task/estado-actual-proyecto.md`:** añadir filas `Txx` con hashes en `## Tasks` y entradas `Lxx` en `## Log`.
- [ ] **`todo` y este `plan.md`:** marcar lo completado en `todo`, actualizar fecha/estado base y retirar o marcar como hechas las recetas ejecutadas en `plan.md`.
- [ ] **No tocar:** `README.md` (bitácora histórica congelada) ni crear `odd/tasks/<feature>.md` salvo tareas `large` que no quepan en un `git diff`.
- [ ] **Engram (`nutricontrol-api`):** `mem_save` con las decisiones clave, actualizar `nutricontrol-api/estado-para-manana` y ejecutar `mem_session_summary` antes de cerrar.
