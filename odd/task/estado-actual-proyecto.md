# Estado actual del proyecto — NutriControl-API (ODD)

## Objetivo
Documentar el estado actual del proyecto tras la migración a Organic Driven Development (ODD), sin artefactos SDD remanentes, y establecer el punto de partida para la siguiente feature.

Branch: `main` (origin: `https://github.com/Alvar0dev/NutriControl-API.git`)
Delivery strategy: `ask-on-risk` (default)
Test runner: `go test ./...`

## Specs

S1: "abandonamos la metodología Spec Driven Development (SDD) y operaremos estrictamente bajo el contrato de comportamiento Organic Driven Development (ODD)" — el proyecto ya no usa SDD; los artefactos SDD (`specs/archive/001-persistence-layer/`, 156 líneas) fueron eliminados en commit `0fb5efa`; el directorio `openspec/` nunca existió en este repositorio.

S2: "Centraliza el contexto utilizando exclusivamente Engram y un único archivo de definición" — el contexto vivo se mantiene en Engram (proyecto `nutricontrol-api`) y en este archivo `odd/task/estado-actual-proyecto.md` como único archivo de definición del estado actual.

S3: "Crea el archivo `odd/task/<feature>.md` para documentar la funcionalidad o estado actual del proyecto" — satisfecho por este mismo archivo.

## Tasks

| ID | Linked S# | Route | Status | Commit |
|----|-----------|-------|--------|--------|
| T1 | S1 | inline | done | `8a1a47f` feat: validar edad y peso > 0 en crear y actualizar paciente |
| T2 | S1 | inline | done | `95f019e` docs: completar PROJECT_INDEX.md y DEV_RUNBOOK.md (opción B) |
| T3 | S2 | inline | done | Engram registro de trabajo del día (mem_save id 11 y 12) |
| T4 | S3 | inline | done | `odd/task/estado-actual-proyecto.md` (este documento) |
| T5 | S1 | inline | done | `65b514d` feat: tests de GetPacienteByID y mock asigna ID al crear |
| T6 | S1 | inline | done | `9102ca9` feat: filtrar pacientes por nombre en GET /pacientes |
| T7 | S1 | inline | done | `b98f2a5` docs: simplificar organización de documentación según ODD |
| T8 | S1 | inline | done | `a4675bb` feat: endpoint GET /pacientes/search con filtros y paginación (C.4) |
| T9 | S1 | inline | done | `f06b5aa` feat: endpoint GET /pacientes/stats con resumen de solo lectura (C.5) |
| T10 | S1 | inline | done | `85ed67f` feat: completar C.6 PUT /pacientes/{id} con tests de éxito y no encontrado |
| T11 | S1 | inline | done | `9c6f605` feat: agregar PATCH /pacientes/{id} actualización parcial + archivar tracking C.4 |
| T12 | S1 | inline | done | `d4f5c15` feat: paginación nativa GetAll con limit/offset en Firestore y mock |
| T13 | S1 | inline | done | `f21a6a8` feat: validaciones de negocio extra (edad 1-120, peso 0-500) y normalizar nombres en crear/actualizar |
| T14 | S1 | inline | done | `ae00eea` feat: endpoint GET /pacientes/edad/{edad} filtro por edad exacta (handler + ruta + 2 tests) |
| T15 | S1 | inline | done | `a0ad130` docs: restaurar PROJECT_INDEX, archivar feature B y sincronizar estado ODD |
| T16 | S1 | inline | done | `0fd27a6` feat: validar porcentaje_grasa y nombre en PATCH y cubrir Delete y Edad en tests |
| T17 | S1 | inline | done | `8d32dd6` feat: endpoint `GET /health` (`HealthCheck` + `TestHealthCheckOK`) |
| T18 | S1 | inline | done | `8d32dd6` feat: endpoint `GET /pacientes/count` (`CountPacientes` + `TestCountPacientesOK`, `TestCountPacientesVacio`) |
| T19 | S1 | inline | done | `8d32dd6` feat: filtros `porcentaje_grasa_min`/`max` en `GET /pacientes/search` (`TestSearchPacientesFiltrarPorPorcentajeGrasaMinMax`) |
| T20 | S1 | inline | done | `05a97f8` feat: ordenamiento dinámico en pacientes y endpoint GET /pacientes/export (CSV) |
| T21 | S1 | inline | done | `05a97f8` feat: ordenamiento dinámico en pacientes y endpoint GET /pacientes/export (CSV) |
| T22 | S1 | inline | done | `00e49ce` feat: endpoint POST /pacientes/batch para alta masiva validada |
| T23 | S1 | inline | done | `d413d02` feat: extensión de dominio con Altura y endpoints de cálculo de IMC |
| T24 | S1 | inline | done | `79d9c53` feat: endpoint GET /pacientes/reporte para analítica poblacional |
| T25 | S1 | inline | done | `be4cc9a` feat: soft delete en pacientes e historial de controles clínicos |
| T26 | S1 | inline | done | `0660bf5` test: cubrir PacienteFirestoreRepo sobre gRPC in-process y Emulator |
| T27 | S1 | inline | done | `e220d1c` feat: endpoint GET /pacientes/:id/controles/resumen evolutivo |
| T28 | S1 | inline | done | `8f4cad4` feat: filtrado por fechas y paginación en GET /pacientes/:id/controles |
| T29 | S1 | inline | done | `986116a` feat: exportación CSV de controles clínicos y altura en ExportPacientesCSV |
| T30 | S1 | inline | done | `027f1af` feat: edición y eliminación de controles clínicos puntuales |
| T31 | S1 | inline | done | `b3df81f` ci: agregar workflow de GitHub Actions con vet, test -race y build |
| T32 | S1 | inline | done | `161afbf` feat: hardening HTTP, PORT por env var, middlewares y graceful shutdown en main.go |
| T33 | S1 | inline | done | `db52369` feat: consulta puntual y actualización parcial de controles clínicos (GET/PATCH) |
| T34 | S1 | inline | done | `894c816` ci: actualizar checkout y setup-go a v7 (Node 24) y sumar cobertura |
| T35 | S1 | inline | done | `c89e0f5` feat: endpoint GET /pacientes/:id/controles/ultimo |
| T36 | S1 | inline | done | `32e92d3` fix: endurecer tipos JSON en PatchPaciente y lectura estricta bindJSONStrict |
| T37 | S1 | inline | done | `86e94d9` feat: agregar BodyLimit, CORS configurable y strictJSONSerializer en main.go |
| T38 | S1 | inline | done | `docs/arquitectura-y-defensa.md`: guía técnica de arquitectura y defensa Q&A |
| T39 | S1 | inline | done | `92f26e3` feat: soportar filtro temporal desde/hasta en resumen de controles |
| T40 | S1 | inline | done | `714f97a` build: agregar Dockerfile multi-stage y .dockerignore |
| T41 | S1 | inline | done | `76fdb3b` feat: agregar rate limiting opcional por IP en main.go |
| T42 | S1 | inline | done | `de5c6e5` feat: agregar autenticación opcional por API key en main.go |
| T43 | S1 | inline | done | `07956a7` feat: agregar paginación con cursores StartAfter (GetPage y GET /pacientes/page) |
| T44 | S1 | inline | done | `b5b6d02` feat: proteger concurrencia en MockPacienteRepository con sync.RWMutex |
| T45 | S1 | inline | done | `71ad56f` fix: endurecer IPExtractor, tope de rate limit y comparación SHA-256 en API_KEY |
| T46 | S1 | inline | done | `2918228` test: cubrir respuesta 500 de repositorio en GetPacientesPage |
| T47 | S1 | inline | done | `da488dc` feat: agregar Retry-After en 429 y logging estructurado slog en main.go |
| T48 | S1 | inline | done | `2908c31` feat: agregar endpoint GET /ready y sonda ReadinessChecker |
| T49 | S1 | inline | done | `1d26bf6` docs: agregar contrato estático OpenAPI 3.0.3 en docs/openapi.yaml |
| T50 | S1 | inline | done | `ff605f4` test: agregar validación automatizada de paridad OpenAPI 3.0.3 contra router Echo |
| T51 | S1 | inline | done | `891abe4` test: validar payloads y cabeceras HTTP reales contra schemas de openapi.yaml |
| T52 | S1 | inline | done | `549e97d` ci: agregar job docker-smoke para validar contenedor Distroless y graceful shutdown |
| T53 | S1 | inline | done | `cc3ff3b` feat(auth): agregar JWT HS256 opcional, convivencia con API_KEY y RBAC 403 |
| T54 | S1 | inline | done | `aa5fcd9` feat(auth): agregar soporte JWT RS256, JWKS y validacion iss/aud |
| T55 | S1 | inline | done | `7176003` feat(obs): agregar auditoria clinica estructurada y endpoint Prometheus /metrics |
| T56 | S1 | inline | done | `54522ca` docs: agregar dossier tecnico de arquitectura y despliegue |
| T57 | S1 | inline | done | `3310f0e` test(firestore): aislar proyectos y alinear orden __name__ para Firestore Emulator |
| T58 | S1 | inline | done | `e7d3325` ci: agregar job firestore-emulator-smoke en GitHub Actions |

## Log

L1: [usuario] "Actúa como Agente Orquestador. A partir de este momento, abandonamos la metodología Spec Driven Development (SDD) y operaremos estrictamente bajo el contrato de comportamiento Organic Driven Development (ODD). ... Fase 1: Limpieza y Deprecación (SDD)... Fase 2: Nueva Estructura Documental (ODD)... Fase 3: Contrato de Ejecución ODD..."

L2: [asistente] Verificado: `openspec/` no existe; `specs/archive/` está vacío (contenido eliminado en `0fb5efa`); no hay plantillas de especificación sueltas. Creado `odd/task/estado-actual-proyecto.md` como único archivo de definición del estado actual.

L3: [usuario] Hoy: hacer A (GetByID con tests) y B (mock asigne ID al crear), actualizar documentación con lo hecho y dificultades encontradas, simplificar docs y que no parezcan de IA.

L4: [asistente] Implementado en branch `feat/getbyid-tests-y-mock-id`, commit `65b514d`.
- Tests de handler `GetPacienteByID`: 200 OK con paciente existente y 404 cuando no existe.
- `MockPacienteRepository.Create` asigna `paciente-<n>` automáticamente cuando `ID` está vacío; respeta el ID si ya viene.
- Dificultad: ninguna relevante. Los tests de handler necesitan `context.Background()` y `setParam` para inyectar el path param `{id}` directamente en el contexto de Echo v4.
- `go test ./...`, `go vet ./...` y `go build ./...` verdes.

L5: [asistente] Implementado C.3: `GET /pacientes?nombre=` con filtro por nombre (coincidencia parcial, sin distinción de mayúsculas/minúsculas). Commit `9102ca9 feat: filtrar pacientes por nombre en GET /pacientes`. Test: `TestGetPacientesFiltrarPorNombre`.

L6: [usuario] Hoy: documentar todo el proceso (C.2 y C.3) en la documentación del proceso con los errores encontrados como si fuera yo quien lo hubiera hecho, commitear y pushear.
L7: [asistente] Actualizado `PROJECT_INDEX.md` (sección 6 con estado C.2/C.3 + nueva sección 6.2 dificultades encontradas y resoluciones), `docs/CHANGELOG.md` (versión 1.0.1 con entradas C.2 y C.3), `docs/archive/DEV_RUNBOOK.md` (gotcha 4.2 marcado como resuelto), `odd/task/estado-actual-proyecto.md` (tasks T6/T7 y log L5-L7), `AGENTS.md` (Current Architecture). Todos los cambios commiteados y pusheados a `main`.

L8: [asistente] Implementado C.5: `GET /pacientes/stats` resumen de solo lectura (total, edad_promedio, peso_promedio, porcentaje_grasa_promedio, edades[], pesos[]). Handler en `handlers/paciente.go`, ruta registrada en `SetupRoutes`. Tests `TestStatsPacientesOK` y `TestStatsPacientesListaVacia` en `handlers/paciente_test.go`. Documentación: `PROJECT_INDEX.md` (tabla de rutas + sección 6.3), `docs/CHANGELOG.md` (v1.0.2), `AGENTS.md` (Current Architecture), `odd/task/estado-actual-proyecto.md` (task T9). `go test ./...`, `go vet ./...`, `go build ./...` verdes. Commit `f06b5aa` + pusheado a `origin/main`.

L9: [asistente] Completado C.6: `PUT /pacientes/{id}` (actualizar paciente con validación). Handler `UpdatePaciente` y ruta ya existían (v1.0.0). Se agregaron tests faltantes `TestUpdatePacienteOK` (200 con datos actualizados) y `TestUpdatePacienteNoEncontrado` (404 ID inexistente). Tests de validación preexistentes `TestUpdatePacienteEdadInvalida` y `TestUpdatePacientePesoInvalido` (400). `go test ./...`, `go vet ./...`, `go build ./...` verdes. Commit `85ed67f` en local (pendiente de push). Documentación pendiente de commitear (PROJECT_INDEX.md, CHANGELOG.md, AGENTS.md, odd/task/estado-actual-proyecto.md, odd/tasks/feature-c4-search.md).

L10: [usuario] "haz A y B Luego actualiza la documentacion, comitéalo y pusalo."
L10: [asistente] A: movido `odd/tasks/feature-c4-search.md` a `odd/tasks/archive/`. B: implementado `PATCH /pacientes/{id}` (actualización parcial, solo campos enviados) test-first con 4 tests (`TestPatchPacienteOK`, `TestPatchPacienteSoloPeso`, `TestPatchPacienteNoEncontrado`, `TestPatchPacienteEdadInvalida`). `go test ./...`, `go build ./...`, `go vet ./...` verdes. Documentación actualizada: `PROJECT_INDEX.md` (tabla de rutas + sección 6.7), `AGENTS.md` (Current Architecture), `odd/task/estado-actual-proyecto.md` (T11 + L10). Commit `9c6f605 feat: agregar PATCH /pacientes/{id} actualización parcial y archivar tracking C.4` + pusheado a `origin/main`. Rama limpia, working tree limpio.

L11: [usuario] "haz 1" (opción C: validaciones de negocio extra: rangos edad/peso, normalizar nombres)
L11: [asistente] Implementado en `handlers/paciente.go` + tests en `handlers/paciente_test.go`. Commit `f21a6a8 feat: validaciones de negocio extra y normalizar nombres en pacientes`.

L12: [usuario] Implementar Opción C: nuevo endpoint `GET /pacientes/edad/{edad}` (filtro por edad exacta), documentar proceso, commitear y pushear.
L12: [asistente] Implementado `GET /pacientes/edad/{edad}` en `handlers/paciente.go` + 2 tests en `handlers/paciente_test.go` (OK y vacío). Documentación actualizada: `docs/CHANGELOG.md` (v1.0.6), `AGENTS.md` (Current Architecture), `PROJECT_INDEX.md` (tabla de rutas), `odd/task/estado-actual-proyecto.md` (T13 + L12). `go test ./...`, `go vet ./...`, `go build ./...` verdes.
- `validarPaciente`: edad 1-120, peso >0 y <=500; mensajes incluyen el rango.
- `normalizarNombre`: trim + title case, usado en CreatePaciente, UpdatePaciente y PatchPaciente (cuando se envía).
- Nombre solo espacios → 400.
- Tests agregados: `TestCreatePacienteEdadFueraDeRango`, `TestCreatePacientePesoFueraDeRango`, `TestCreatePacienteNombreConEspaciosSeNormaliza`, `TestCreatePacienteNombreSoloEspacios`.
- `go test ./...`, `go vet ./...`, `go build ./...` todos verdes. Commit en `main`, pusheado a `origin/main`.

L13: [usuario] "Perfecto adelante con el 1 y el 2" / "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L13: [asistente] Ejecutados los puntos 1 y 2 en dos unidades de trabajo y documentado el proceso completo:
- Unidad 1 (`a0ad130`): restaurado `PROJECT_INDEX.md` completo desde `HEAD` (se habían perdido las secciones 1–6.7 por un reemplazo accidental previo con texto corrupto), cerrado y archivado `odd/tasks/archive/feature-b-paginacion-firestore.md` (`d4f5c15`) y sincronizados `odd/task/estado-actual-proyecto.md` y `todo`.
- Unidad 2 (`0fd27a6`, v1.0.7): agregada validación de `porcentaje_grasa` en `[0, 100]` (`porcentajeGrasaMaximo = 100`) tanto en `validarPaciente` (`POST`/`PUT`) como en `PatchPaciente`, más rechazo de `nombre` vacío/solo espacios en `PATCH` post-normalización. Agregados tests table-driven (`TestCreatePacientePorcentajeGrasaFueraDeRango`, `TestUpdatePacientePorcentajeGrasaFueraDeRango`, `TestPatchPacienteValidacionesExtra`) y tests faltantes de `DeletePaciente` (`TestDeletePacienteOK`, `TestDeletePacienteNoEncontrado`) y `GetPacientesPorEdad` (`TestGetPacientesPorEdadInvalida`).
- Documentadas todas las dificultades encontradas y decisiones de diseño en `docs/CHANGELOG.md` (v1.0.7) y `PROJECT_INDEX.md` (secciones 6.9 y 6.10). `go test ./...`, `go vet ./...`, `go build ./...` todos verdes y pusheados a `origin/main`.

L14: [usuario] "continua con los 3" / "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L14: [asistente] Implementadas test-first las 3 opciones planteadas (`v1.0.8`, commit `8d32dd6`):
- `GET /health` (`HealthCheck`): devuelve `200 OK` con `{"status": "ok", "storage": "mock"|"firestore"}` mediante aserción de tipo sobre `repo` sin tocar la interfaz `PacienteRepository`. Test: `TestHealthCheckOK`.
- `GET /pacientes/count` (`CountPacientes`): devuelve `200 OK` con `{"total": <n>}` usando `repo.GetAll(ctx, 0, 0)` (elegido frente a IMC porque `models.Paciente` no posee campo `Altura`). Tests: `TestCountPacientesOK` y `TestCountPacientesVacio`.
- `GET /pacientes/search` (`SearchPacientes`): agregados filtros `porcentaje_grasa_min` y `porcentaje_grasa_max`. Test table-driven: `TestSearchPacientesFiltrarPorPorcentajeGrasaMinMax` (ajustado al seed real de `mock.go`: Juan 18.5%, Maria 22.0%).
- Rutas estáticas agrupadas antes de `/pacientes/{id}` en `SetupRoutes`.
- Documentación completa con dificultades y decisiones de diseño actualizada en `AGENTS.md`, `PROJECT_INDEX.md` (secciones 6.10 y 6.11), `docs/CHANGELOG.md` (v1.0.8), `odd/task/estado-actual-proyecto.md` y `todo`. `go test ./...`, `go vet ./...`, `go build ./...` todos verdes y pusheados a `origin/main`.

L15: [usuario] "haz 1 y 2"
L15: [asistente] Implementadas test-first las opciones 1 y 2 (v1.0.9):
- Opción 1: Ordenamiento dinámico en memoria (`sort` por `nombre`, `edad`, `peso`, `porcentaje_grasa`; `order` por `asc` o `desc`) para `GET /pacientes` y `GET /pacientes/search`. Tests: `TestGetPacientesOrdenamiento` y `TestSearchPacientesOrdenamiento`.
- Opción 2: Endpoint `GET /pacientes/export` para volcado completo en formato CSV compatible con RFC 4180 mediante `encoding/csv` y cabeceras de descarga (`attachment; filename="pacientes.csv"`). Tests: `TestExportPacientesCSVOK`, `TestExportPacientesCSVVacio` y `TestExportPacientesCSVRutaRegistrada`.
- Rutas estáticas protegidas registrando `/pacientes/export` antes de `/pacientes/{id}`. `go test ./...`, `go vet ./...`, `go build ./...` verdes.

L16: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L16: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.9 (precedencia de rutas en router Echo v4, escape RFC 4180 con encoding/csv, formateo numérico con strconv.FormatFloat, ordenamiento estable con sort.SliceStable y diagnóstico de configuración RDD en host) en docs/CHANGELOG.md, PROJECT_INDEX.md, odd/task/estado-actual-proyecto.md y todo. Commit documental y push a origin/main completados.

L17: [usuario] "haz 1" (Endpoint POST /pacientes/batch alta masiva validada)
L17: [asistente] Implementado test-first el endpoint `POST /pacientes/batch` (`CreatePacientesBatch`):
- Validación atómica en 2 fases: rechazo de lote vacío `[]` con `400 Bad Request`, normalización de nombres y validación clínica (`validarPaciente`). Si algún elemento es inválido, rechaza inmediatamente con `400 Bad Request` indicando la posición del paciente y no persiste ningún registro en el repositorio (cero escrituras parciales).
- Persistencia secuencial de registros válidos y respuesta `201 Created` con el slice de pacientes y sus IDs generados.
- Ruta registrada en `SetupRoutes`.
- Tests agregados en `handlers/paciente_test.go`: `TestCreatePacientesBatchOK`, `TestCreatePacientesBatchVacio`, `TestCreatePacientesBatchAtomicidadInvalido`, `TestCreatePacientesBatchJSONInvalido` y `TestCreatePacientesBatchRutaRegistrada`.
- `go test ./...`, `go vet ./...` y `go build ./...` todos verdes (49 tests).

L18: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L18: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.10 (garantía de atomicidad sin transacciones distribuidas en storage, compatibilidad con la firma de repo.Create retornando *models.Paciente, rechazo estricto de array vacío) en docs/CHANGELOG.md, PROJECT_INDEX.md (3.2, 6.12 y dificultad 14), AGENTS.md, odd/task/estado-actual-proyecto.md y todo.
- Commiteado y pusheado a origin/main.
- Planteado el estado actual y los TODOs para la próxima sesión (Opción 1: Extensión de Dominio con Altura e IMC; Opción 2: Agrupación analítica por rangos etarios/nutricionales; Opción 3: Configuración de host RDD).

L19: [usuario] "haz el 1" (Opción 1: Extensión de Dominio con Altura y cálculo de IMC)
L19: [asistente] Implementada test-first la extensión de dominio con `Altura` y cálculo clínico de IMC (v1.0.11):
- `models.Paciente` ampliado con `Altura float64` (`json:"altura,omitempty"`).
- Reglas clínicas en `validarPaciente` y `PatchPaciente`: rango de `alturaMinima = 0.30` a `alturaMaxima = 2.50` metros si se envía altura (`p.Altura != 0`).
- Endpoint dual `GET /pacientes/imc/{id}` y `GET /pacientes/{id}/imc` (`GetPacienteIMC`): calcula $IMC = peso / altura^2$ (redondeado a 2 decimales) y clasifica según OMS (`Bajo peso`, `Normal`, `Sobrepeso`, `Obesidad`). Responde 200 con `RespuestaIMC`, 404 si el ID no existe, o 400 si el paciente no tiene altura registrada (`altura <= 0`) o peso válido (`peso <= 0`).
- Soporte para ordenamiento por altura en `ordenarPacientes` (`?sort=altura&order=asc|desc`) y actualización en `MockPacienteRepository.Update`.
- Normalización en `SetupRoutes` registrando rutas parametrizadas con `:id` y `:edad` para compatibilidad con el router nativo de Echo v4.
- 10 tests nuevos agregados: 59 tests totales en verde (`go test ./...`, `go vet ./...` y `go build ./...`). Commit `d413d02`.

L20: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L20: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.11 (compatibilidad hacia atrás con omitempty en Altura, sintaxis nativa de router Echo v4 :id vs {id}, ruta dual semántica /pacientes/imc/:id y sub-recurso /pacientes/:id/imc, y validación condicional de altura) en docs/CHANGELOG.md, PROJECT_INDEX.md (6.13 y dificultad 15), AGENTS.md, odd/task/estado-actual-proyecto.md y todo.
- Commiteado y pusheado a origin/main.
- Planteado el estado actual y los TODOs para mañana (Opción 1: Endpoint GET /pacientes/reporte; Opción 2: Configuración host RDD).

L21: [usuario] "haz el todo 1" (Endpoint GET /pacientes/reporte analítica poblacional)
L21: [asistente] Implementado test-first el endpoint `GET /pacientes/reporte` (`ReportePacientes`, v1.0.12):
- Estructuras `RespuestaReporte`, `GruposEtarios` (`menores` <18, `adultos` 18–65, `mayores` >65), `ClasificacionIMCPoblacion` (`bajo_peso`, `normal`, `sobrepeso`, `obesidad`, `sin_datos`) y `PromediosReporte` (`edad`, `peso`, `porcentaje_grasa`, `imc` redondeados a 2 decimales).
- Consulta del padrón completo con `repo.GetAll(ctx, 0, 0)`, reutilización de `clasificarIMC` y cálculo de promedio de IMC únicamente sobre pacientes con altura y peso válidos (`conIMC > 0`), contabilizando en `sin_datos` los registros sin altura.
- Ruta estática `GET /pacientes/reporte` registrada en `SetupRoutes` antes de `/pacientes/:id` y `/pacientes/{id}`.
- 3 tests nuevos agregados en `handlers/paciente_test.go`: `TestReportePacientesOK`, `TestReportePacientesVacio` y `TestReportePacientesRutaRegistrada`.
- `go test -count=1 ./...`, `go vet ./...` y `go build ./...` todos verdes. Commit `79d9c53`.

L22: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L22: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.12 (invariante contable con `sin_datos` para pacientes sin altura, promedio condicional de IMC sobre `conIMC > 0`, consulta del padrón completo con `GetAll(ctx, 0, 0)`, reutilización de `clasificarIMC` con redondeo previo a 2 decimales y precedencia de ruta estática `/pacientes/reporte` en Echo v4) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.2, 6.14 y dificultad 16), `AGENTS.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Commiteado y pusheado a `origin/main`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: Soft delete en pacientes; Opción 2: Historial de seguimiento clínico por paciente; Opción 3: Configuración host RDD).

L23: [usuario] "haz 1 y 2" (Soft delete en pacientes + Historial de controles clínicos por paciente)
L23: [asistente] Implementadas test-first las opciones 1 y 2 (v1.0.13):
- Soft delete: agregado `DeletedAt *time.Time` (`json:"deleted_at,omitempty"`) en `models.Paciente`; `Delete` marca `DeletedAt` UTC; `GetAll`, `GetByID` y `Update` excluyen registros con `DeletedAt != nil` (filtrando activos antes de `limit`/`offset`); agregados `Restore` y `GetInactivos` junto con `GET /pacientes/inactivos` y `POST /pacientes/:id/restore`.
- Historial de controles clínicos: nuevo struct `models.ControlClinico`, métodos `AddControl` y `GetControles` (subcolección `pacientes/{id}/controles` en Firestore, mapa `nil`-safe en mock) y endpoints `POST /pacientes/:id/controles` (valida peso/grasa, fecha UTC por defecto, cálculo automático de IMC si `Altura > 0`) y `GET /pacientes/:id/controles` (orden cronológico ascendente).
- `go test -count=1 ./...` (85 ejecuciones `--- PASS:` incluyendo subtests), `go vet ./...` y `go build ./...` verdes; verificación independiente read-only `PASS` sobre paridad `repo.go`/`mock.go`. Commit `be4cc9a`.

L24: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L24: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.13 (`DeletedAt *time.Time` con `omitempty` frente a `Activo bool`, filtrado de activos previo a `limit`/`offset` en `GetAll`, inicialización perezosa `nil`-safe de `controles` en `MockPacienteRepository`, simetría `Set` vs `Update` sin tags `firestore:` en `PacienteFirestoreRepo`, precedencia de `/pacientes/inactivos`, cálculo condicional de IMC y brecha de tests en vivo para `repo.go`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md`, `AGENTS.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Commiteado y pusheado a `origin/main`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: Tests de integración Firestore Emulator; Opción 2: Resumen evolutivo de controles clínicos; Opción 3: Configuración host RDD).

L25: [usuario] "pues haz los risk" (cierre `Risk: item 6` sobre `pkg/firestore/repo.go`)
L25: [asistente] Agregado `NewPacienteFirestoreRepoWithClient` y soporte condicional para `FIRESTORE_EMULATOR_HOST` en `pkg/firestore/repo.go`, más `pkg/firestore/repo_test.go` con `fakeFirestoreServer` gRPC in-process sobre `firestorepb` (`Commit`, `BatchGetDocuments`, `RunQuery`).
- Cubiertos CRUD, paginación `GetAll`, soft delete + `Restore` + `GetInactivos` y subcolección `controles` sobre `*firestore.Client` real (81.9% cobertura en `pkg/firestore`). Commit `0660bf5`.

L26: [usuario] "haz el 1 y el 2" (`GET /pacientes/:id/controles/resumen` + consolidación documental, commit y push)
L26: [asistente] Implementado test-first `GET /pacientes/:id/controles/resumen` (`GetResumenControlesPaciente`, struct `ResumenControles`, helper `redondear2`) en `handlers/paciente.go` y 3 tests en `handlers/paciente_test.go` (`TestGetResumenControlesPacienteOK`, `TestGetResumenControlesPacienteSinControlesYUnControl`, `TestGetResumenControlesPacienteNoEncontradoYSoftDeleted`).
- `go test -count=1 ./...` (91 ejecuciones `--- PASS:` incluyendo subtests), `go vet ./...` y `go build ./...` verdes. Commit `e220d1c`.
- Documentación consolidada en `docs/CHANGELOG.md` (v1.0.14), `PROJECT_INDEX.md` (3.2, 4.2, 6.16 y dificultades 19-20), `AGENTS.md`, `odd/task/estado-actual-proyecto.md` y `todo`, commiteado y pusheado a `origin/main`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: Exportación CSV de controles clínicos o inclusión de `altura` en `ExportPacientesCSV`; Opción 2: Paginación / filtro por rango de fechas en `GET /pacientes/:id/controles`; Opción 3: Configuración host RDD).

L27: [usuario] "haz todo 1" (Filtrado por rango de fechas `?desde=&hasta=` y paginación en `GET /pacientes/:id/controles`)
L27: [asistente] Implementado test-first en `handlers/paciente.go` (`parseFechaQuery` y actualización de `GetControlesPaciente`) y `handlers/paciente_test.go` (`TestGetControlesPacienteFiltroFechas`, `TestGetControlesPacienteFiltroFechasInvalidas`, `TestGetControlesPacientePaginacion`, v1.0.15):
- Soporte dual `RFC3339` y `YYYY-MM-DD` (ajustando `hasta` en `YYYY-MM-DD` a `23:59:59.999999999 UTC`), rechazo `400` ante formato inválido o rango `desde > hasta` y paginación posterior al filtrado vía `paginacionDesdeQuery` (`limit=10`, `offset=0` por defecto).
- `go test -count=1 ./...` (94 tests top-level en verde), `go vet ./...` y `go build ./...` verdes. Commit `8f4cad4`.

L28: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L28: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.15 (rango inclusivo `YYYY-MM-DD` hasta fin de día UTC, precedencia `404` vs `400`, paginación posterior al filtro sin afectar `GetResumenControlesPaciente`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.2, 6.17 y dificultad 21), `AGENTS.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Commiteado y pusheado a `origin/main`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: Exportación CSV de controles clínicos e inclusión de `altura` en `ExportPacientesCSV`; Opción 2: Eliminar/editar control clínico puntual `PUT/DELETE /pacientes/:id/controles/:controlId`; Opción 3: Configuración host RDD).

L29: [usuario] "haz el todo 1" (Exportación CSV de controles clínicos `GET /pacientes/:id/controles/export` e inclusión de `altura` en `ExportPacientesCSV`)
L29: [asistente] Implementado test-first en `handlers/paciente.go` (`obtenerControlesFiltrados`, `escribirCSV`, actualización de `ExportPacientesCSV`, `ExportControlesPacienteCSV` y rutas `/pacientes/:id/controles/export` + `{id}/controles/export`) y `handlers/paciente_test.go` (actualizados `TestExportPacientesCSVOK` y `TestExportPacientesCSVVacio`; agregados `TestExportControlesPacienteCSVOK`, `TestExportControlesPacienteCSVFiltroFechasYVacios` y `TestExportControlesPacienteCSVNoEncontradoYSoftDeleted`, v1.0.16).
- `go test -count=1 ./...` (97 tests top-level en verde), `go vet ./...` y `go build ./...` verdes. Commit `986116a`.

L30: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L30: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.16 (`altura` al final en CSV preservando índices `0..5`, cadena vacía `""` cuando falta `altura`/`imc`, extracción de `obtenerControlesFiltrados` y `escribirCSV`, filename estático `controles.csv` por seguridad en cabeceras HTTP y precedencia de ruta en Echo v4) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.2, 6.18 y dificultad 22), `AGENTS.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Commiteado y pusheado a `origin/main`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: Edición y eliminación de controles clínicos puntuales `PUT/DELETE /pacientes/:id/controles/:controlId`; Opción 2: Pipeline CI en GitHub Actions con `go test -race ./...`, `go vet` y `go build`; Opción 3: Configuración host RDD).

L31: [usuario] "haz los 3"
L31: [asistente] Implementadas test-first la Opción 1 (`027f1af`) y la Opción 2 (`b3df81f`), y verificado el bloqueo externo de la Opción 3 (v1.0.17):
- Opción 1 (`027f1af`): agregado `ErrControlNoEncontrado`, `UpdateControl` y `DeleteControl` en `PacienteRepository`, `MockPacienteRepository` y `PacienteFirestoreRepo` (`obtenerControlExistente` con `codes.NotFound`/`!doc.Exists()`), `go mod tidy`, helpers `validarControlClinico`/`calcularIMCControl`, handlers `UpdateControlPaciente` (`200 OK` recalculando IMC y preservando `Fecha` si es cero) y `DeleteControlPaciente` (`204 No Content`), rutas en `SetupRoutes`, y 6 tests nuevos en `handlers/paciente_test.go`, `pkg/firestore/mock_test.go` y `pkg/firestore/repo_test.go` (`103` tests top-level en verde).
- Opción 2 (`b3df81f`): creado `.github/workflows/ci.yml` (`ubuntu-latest`, `permissions: contents: read`, `go vet`, `go test -race -count=1 ./...`, `go build ./...`); verificación independiente read-only `PASS` (riesgo ítem 5).
- Opción 3 (bloqueada / fuera de alcance): constatado en solo lectura que `C:\Users\alvar\.pi\agent\models.json` solo declara `providers` (`strata`, `ollama`) sin lentes RDD y que la configuración de agente/host es externa al repositorio.

L32: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L32: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.17 (`ErrControlNoEncontrado` vs errores internos `500`, preservación de `Fecha` histórica en `PUT` cuando se omite, eliminación de duplicación en helpers compartidos, limitación local de `go test -race` en Windows sin CGO/`gcc` vs runner Linux de CI, y bloqueo externo de `review-readability` en host) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (2, 3.2, 4.1, 6, 6.19 y dificultades 23-26 en 6.20), `AGENTS.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: Hardening HTTP y ciclo de vida en `main.go` — `PORT` env var, middlewares `Logger`/`Recover`, timeouts y `graceful shutdown`; Opción 2: Consulta puntual `GET /pacientes/:id/controles/:controlId` o actualización parcial `PATCH /pacientes/:id/controles/:controlId`; Opción 3: Verificación del workflow CI `-race` en GitHub Actions y configuración manual de RDD en el host si se desea reactivar).

L33: [usuario] "haz los todo de hoy"
L33: [asistente] Implementadas test-first la Opción 1 (`161afbf`) y la Opción 2 (`db52369`), y verificada la corrida de CI en GitHub Actions (Opción 3, v1.0.18):
- Opción 1 (`161afbf`): refactorizado `main.go` en `resolveAddr`, `newEcho` (`RequestID` → `Logger` → `Recover`, `HideBanner = true`), `newServer` (timeouts `5s`/`15s`/`15s`/`60s`), `serve` y `runServer` con `signal.NotifyContext` y apagado ordenado de `10s`; agregados 4 tests en `main_test.go` (`50/50` iteraciones sin flakiness y verificación independiente read-only `PASS` por concurrencia / ítem 4).
- Opción 2 (`db52369`): agregado `GetControlByID` en `PacienteRepository`, `MockPacienteRepository` y `PacienteFirestoreRepo` (reutilizando `obtenerControlExistente`), handlers `GetControlPacienteByID` y `PatchControlPaciente` (validación estricta de tipos JSON y recálculo de `IMC`), registro en `SetupRoutes` respetando precedencia estática de `/resumen` y `/export`, y 6 tests nuevos (`113` tests top-level en verde).
- Opción 3: confirmada vía `gh run view 44898033376` la corrida exitosa de `.github/workflows/ci.yml` en `ubuntu-latest` (`1m26s`, incluyendo `go test -race`), detectando aviso de deprecación de Node.js 20 en `actions/checkout@v4` y `actions/setup-go@v5`.

L34: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L34: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.18 (testabilidad determinista de `graceful shutdown` con `net.Listener` efímero y `errCh` bufferizado, orden de middlewares `RequestID`→`Logger`→`Recover`, precedencia estática de `/resumen` y `/export` frente a `GET .../controles/:controlId`, validación estricta de tipos JSON en `PatchControlPaciente` y hallazgo de `notas.(string)` en `PatchPaciente`, más verificación de CI `44898033376` con aviso Node.js 20) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md`, `AGENTS.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: `BodyLimit`, `CORS` configurable y endurecer `PatchPaciente` contra tipos JSON inválidos; Opción 2: actualizar acciones CI a Node.js 24 y sumar `-cover` en `.github/workflows/ci.yml`; Opción 3: endpoint `GET /pacientes/:id/controles/ultimo` para consulta rápida del último control clínico).

L35: [usuario] "haz opcion 2 y 3"
L35: [asistente] Implementadas test-first la Opción 2 (`894c816`) y la Opción 3 (`c89e0f5`) en v1.0.19:
- Opción 2 (`894c816`): actualizado `.github/workflows/ci.yml` a `actions/checkout@v7` (`v7.0.1`) y `actions/setup-go@v7` (`v7.1.0`, runtime `node24` verificado vía `gh api`), y añadido `-cover` en `go test -race -cover -count=1 ./...`. Verificación independiente read-only `PASS` (riesgo ítem 5).
- Opción 3 (`c89e0f5`): implementado test-first `GetUltimoControlPaciente` (`GET /pacientes/:id/controles/ultimo`) en `handlers/paciente.go` y registrado en `SetupRoutes` antes de `:controlId` (tras observar RED donde Echo capturaba `"ultimo"` como `:controlId`), devolviendo `404` cuando paciente o controles faltan y `200 OK` con el control cronológicamente más reciente. Agregados `TestGetUltimoControlPacienteOK` y `TestGetUltimoControlPacienteErrores` (`115` tests top-level en verde; cobertura `nutricontrol` `45.0%`, `handlers` `87.7%`, `pkg/firestore` `85.0%`).

L36: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L36: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.19 (colisión Echo v4 en RED con `:controlId`, semántica `404` ante 0 controles frente a struct cero, y verificación de `node24` en `checkout@v7` y `setup-go@v7` vía `gh api`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.2, 6, 6.21 y dificultades 31-33 en 6.22), `AGENTS.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: `BodyLimit`, `CORS` configurable y endurecer tipos JSON en `PatchPaciente` — `notas.(string)` sin `, ok`; Opción 2: filtrado opcional `?desde=&hasta=` en `GET /pacientes/:id/controles/resumen` reutilizando `obtenerControlesFiltrados`; Opción 3: verificar corrida de CI v7 sin aviso Node 20 y añadir `Dockerfile` multi-stage minimalista para despliegue).

L37: [usuario] "planea bien la opcion 1" → "ejecuta y registra todo porque se ha hecho asi en la documentacion"
L37: [asistente] Implementada test-first la Opción 1 completa (`32e92d3` y `86e94d9`, v1.0.20):
- Endurecimiento de `PatchPaciente` (`32e92d3`, `handlers/paciente.go`, `handlers/paciente_test.go`): extraídos `manejarBindError`, `bindJSONStrict`, `leerBodyPatchJSON`, `extraerStringJSON` y `extraerFloatJSON`; corregido `notas.(string)` sin `, ok` (RED confirmó panic con `{"notas":123}` y `{"notas":null}`), rechazados `null`, decimales en `edad`, `NaN`/`Inf` y tipos inválidos con `TestPatchPacienteTiposInvalidos`.
- Hardening HTTP en `main.go` (`86e94d9`, `main_test.go`, `go.mod`): `BodyLimit` (`BODY_LIMIT`, default `"1M"` validado con `gommon/bytes.Parse`) y `CORS` configurable (`CORS_ALLOWED_ORIGINS`, desactivado por defecto con `AllowCredentials: false`).
- Hallazgo crítico en auditoría independiente read-only (`FAIL` → fix → `PASS`): en `encoding/json` v1 (Go `<= 1.26` usado en CI), `json.Decoder` podía descartar `echo.ErrStatusRequestEntityTooLarge` en streaming (`ContentLength = -1`) cuando el JSON cierra en el mismo `Read` (oculto en Windows bajo Go `1.27.2` `json/v2`). Resuelto con `strictJSONSerializer` (`main.go`) y `bindJSONStrict` (`handlers/paciente.go`), cubriendo los 7 endpoints streaming y `partialLimitReader` en `TestStrictJSONSerializerDeserializePropaga413` (`122` tests top-level en verde: `59.1%` / `88.1%` / `85.0%`; `go test -count=50 .` OK).

L38: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L38: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.20 + `docs/arquitectura-y-defensa.md` en `docs/CHANGELOG.md`, `PROJECT_INDEX.md`, `AGENTS.md`, `docs/organizacion-documentacion.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: filtrado temporal opcional `?desde=&hasta=` en `GET /pacientes/:id/controles/resumen` reutilizando `obtenerControlesFiltrados`; Opción 2: verificar corrida CI v7 con Go 1.26 en GitHub y añadir `Dockerfile` multi-stage minimalista para despliegue; Opción 3: paginación nativa/cursores en Firestore o rate limiting por IP en `main.go`).

L39: [usuario] "Planifica bien como hacer los todo y como reflejarlos en la documentacion" → "haz opcion 1 y 2 si"
L39: [asistente] Planificadas las 3 opciones y ejecutadas test-first las Opciones 1 y 2 (v1.0.21):
- Opción 1 (`92f26e3`, `Risk: none`): `GetResumenControlesPaciente` (`handlers/paciente.go`) reutiliza `obtenerControlesFiltrados` para soportar `?desde=&hasta=` (`YYYY-MM-DD` inclusivo hasta `23:59:59.999999999 UTC` o `RFC3339`), respondiendo `200 OK` (`total_controles: 0` si el rango está vacío), `400` si formato inválido o `desde > hasta` y `404` si paciente ausente/eliminado; agregados `TestGetResumenControlesPacienteFiltroFechas` y `TestGetResumenControlesPacienteFiltroFechasInvalidas` tras observar `RED` inicial.
- Opción 2 (`714f97a`, `Risk: item 5`): verificada corrida CI v7 `45597881616` en verde (`1m24s` sobre `bd622f1`, cero avisos de Node.js 20); creados `Dockerfile` multi-stage (`golang:1.26-alpine` → `gcr.io/distroless/static-debian12:nonroot`, `CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w"`, `PORT=8080`, `USER nonroot:nonroot`, `ENTRYPOINT ["/nutricontrol"]`) y `.dockerignore`.
- Verificación completa: `go vet ./...`, `go build ./...`, `go test -cover -count=1 ./...` (`124` tests top-level: `nutricontrol` `59.1%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`; `-race` no disponible localmente en Windows sin `gcc`), build Docker real + smoke test (`22.049.372 bytes`, `User: nonroot:nonroot`, `/health`, `/`, `POST /pacientes` y apagado por `SIGTERM` con `"Servidor detenido correctamente"`), más auditoría independiente read-only `PASS` (incluyendo compilación cruzada estática Linux).

L40: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L40: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.21 (reutilización de `obtenerControlesFiltrados`, semántica `200 OK` en rango vacío para `/resumen`, `distroless:nonroot` por certificados CA de Cloud Firestore TLS/gRPC y `ENTRYPOINT` exec para `SIGTERM`, exclusión de contexto `.dockerignore` y separación del commit `build:`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (2, 3.2, 5.2, 6, 6.23 y 6.24), `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: rate limiting opcional por IP en `main.go` configurable por env var; Opción 2: paginación nativa con cursores `StartAfter` en `PacienteFirestoreRepo`; Opción 3: autenticación HTTP mediante middleware JWT/API key configurable).

L41: [usuario] "Planifica bien como hacer los todo y como reflejarlos en la documentacion" → "haz el todo 1 y guarda en plan.md para los proximos dias como continuar   para no tener que volver a procesar el plan"
L41: [asistente] Verificada corrida CI v7 `45799288074` (`v1.0.21`) en verde (`39s`) y ejecutado test-first el TODO 1 (`v1.0.22`, commit `76fdb3b`, `Risk: item 2 y item 5`):
- `main.go`: agregado `resolveRateLimit` (`RATE_LIMIT_RPS`, `RATE_LIMIT_BURST`) y registrado `middleware.RateLimiterWithConfig` + `middleware.NewRateLimiterMemoryStoreWithConfig` (`defaultRateLimitTTL = 3m`, `golang.org/x/time/rate`) entre `CORSWithConfig` y `BodyLimit`, con `Skipper` para `OPTIONS` y `/health` (`c.Path() == "/health"`) y `DenyHandler` devolviendo `echo.NewHTTPError(429, map[string]string{"error": ...})`.
- `go.mod`: `golang.org/x/time v0.16.0` promovido a `require` directo vía `go mod tidy` sin nuevas dependencias.
- `main_test.go`: actualizado `TestLoadServerConfig` y agregados `TestResolveRateLimit` (12 subcasos) y `TestNewEchoRateLimit` (`126` tests top-level en verde: `nutricontrol` `67.3%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`; auditoría independiente read-only `PASS`).
- `plan.md`: guardada hoja de ruta técnica para próximos días (Receta A autenticación HTTP `API_KEY` vs `JWT`, Receta B cursores `StartAfter` en Firestore + `fakeFirestoreServer.RunQuery`, concurrencia opcional en mock y checklist ODD).

L42: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L42: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.22 (orden `CORS`→`RateLimit`→`BodyLimit`, resolución temprana de `c.Path()` en `Router.Find` para `Skipper`, `echo.NewHTTPError` vs `c.JSON` en `DenyHandler` para preservar formato `{"error":...}` y soporte `HEAD`, configuración opt-in y supuestos operacionales de `c.RealIP()` / cuota en memoria por instancia) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (2, 3.1, 5.4, 6, 6.24 y 6.25), `AGENTS.md`, `docs/organizacion-documentacion.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: autenticación HTTP opcional en `main.go` según `plan.md` Receta A; Opción 2: paginación nativa con cursores `StartAfter` en Firestore según `plan.md` Receta B; Opción 3: `sync.RWMutex` en `MockPacienteRepository` y/o `IPExtractor` + tope entero en rate limiting).

L43: [usuario] "hacemos el todo 1" → respuestas `ask_question`: `API_KEY` (`KeyAuthWithConfig`, cero deps) protegiendo toda la API clínica (`/pacientes*`, lectura y escritura; públicos solo `OPTIONS`, `GET /health` y `GET /`).
L43: [asistente] Verificada corrida CI `45982386942` (`v1.0.22`) en verde (`1m17s`) e implementado test-first el TODO 1 (`v1.0.23`, commit `de5c6e5`, `Risk: item 2`):
- `main.go`: agregado `resolveAPIKey` (`API_KEY`), ampliado `CORSConfig.AllowHeaders` con `"X-API-Key"`, registrado `middleware.KeyAuthWithConfig` opt-in tras `RateLimiterWithConfig` y antes de `BodyLimit` (`KeyLookup: "header:Authorization,header:X-API-Key"`, `AuthScheme: "Bearer"`, validación `crypto/subtle.ConstantTimeCompare`, `Skipper` únicamente para `OPTIONS`, `GET /health` y `GET /`, `ErrorHandler` devolviendo `echo.NewHTTPError(401, {"error": "No autorizado"})`) y log seguro `auth_enabled=%t`.
- `main_test.go`: ampliado `TestLoadServerConfig` y agregados `TestResolveAPIKey` y `TestNewEchoAPIKeyAuth` (`128` tests top-level en verde: `nutricontrol` `70.2%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `85.0%`; auditoría independiente read-only `PASS`).

L44: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L44: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.23 (unificación `401` frente a `400` `ErrKeyAuthMissing`, `createExtractors` + `"X-API-Key"` en `CORSConfig.AllowHeaders`, protección integral de datos clínicos `/pacientes*` con precedencia `RateLimit`→`KeyAuth`→`BodyLimit`, y supuestos de longitud/TLS/entropía y `c.RealIP()`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.1, 5.4, 6, 6.25 y 6.26), `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: cursores `StartAfter` en Firestore según `plan.md` Receta B; Opción 2: `sync.RWMutex` en `MockPacienteRepository` y/o `IPExtractor` + tope entero en rate limit; Opción 3: JWT o hash SHA-256 fijo si evolucionan roles/clientes).

L45: [usuario] "Lee engram,establece el estado del proyecto y los todo que podemos hacer hoy" → "opcion 1" (contrato HTTP elegido vía `ask_question`: `GET /pacientes/page?cursor=&limit=`).
L45: [asistente] Verificada corrida CI `46133299193` (`v1.0.23`) en verde (`25s`) e implementada test-first la Opción 1 (`v1.0.24`, commit `07956a7`, `Risk: item 3`):
- `pkg/firestore/paciente_repo.go`: agregado método aditivo `GetPage(ctx, limit, cursor) ([]models.Paciente, string, error)` y `defaultPageLimit = 10` sin romper `GetAll`.
- `pkg/firestore/repo.go` y `mock.go`: `PacienteFirestoreRepo.GetPage` lee lotes `limit+1` sobre `OrderBy(DocumentID, Asc)` + `StartAfter(scanCursor)` filtrando `DeletedAt != nil` en Go (sin índices compuestos ni falsos cursores al final); `NewMockPacienteRepository()` asigna `ID: "paciente-001"` / `"paciente-002"` (`nextID: 100`) y `MockPacienteRepository.GetPage` mantiene paridad con copia defensiva y slice no `nil`.
- `pkg/firestore/repo_test.go` y `mock_test.go`: `fakeFirestoreServer.RunQuery` ampliado con `OrderBy(__name__)`, `StartAt` (`ReferenceValue`, `Before: false`) y `Limit`; agregados `TestMockGetPage` y `TestFirestoreRepoGetPage`.
- `handlers/paciente.go` y `handlers/paciente_test.go`: agregado `GET /pacientes/page` (`GetPacientesPage`, `RespuestaPaginadaPacientes`, validación `cursor` sin `/` -> `400`, `default 10`, `maxPageLimit = 100`), registrado antes de `/pacientes/:id`, con `TestGetPacientesPageOK` y `TestGetPacientesPageLimitesYCursorInvalido` (`132` tests top-level en verde: `nutricontrol` `70.2%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `86.5%`; auditoría independiente read-only `PASS`).

L46: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L46: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.24 (endpoint dedicado `GET /pacientes/page` vs alterar `[Paciente]`/`CORS`, lotes `limit+1` sin `where(deleted_at == nil)` ni índices compuestos, serialización `ReferenceValue` de `StartAfter(string)` en `firestore@v1.28.0` y `fakeFirestoreServer.RunQuery`, IDs semilla `paciente-001`/`paciente-002` y validación de `/` + `maxPageLimit = 100`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.2, 4.1, 4.2, 6, 6.26 y 6.27), `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: `sync.RWMutex` en `MockPacienteRepository`; Opción 2: `IPExtractor` + tope `RPS` / SHA-256 en `API_KEY`; Opción 3: JWT si se suman roles/clientes).

L47: [usuario] "Planifica bien como hacer los todo y como reflejarlos en la documentacion" → "hacer solo la opcion 1"
L47: [asistente] Verificada corrida CI `46442775688` (`v1.0.24`, `4b0bf56`) en verde (`28s`) e implementada test-first la Opción 1 (`v1.0.25`, commit `b5b6d02`, `Risk: item 4`):
- Fase RED reproducida sin `-race` en Windows: `TestMockConcurrencia` perdió 52 altas concurrentes con structs corruptos (`350` vs `402`) y produjo `fatal error: concurrent map read and map write` en `UpdateControl`.
- `pkg/firestore/mock.go`: agregado `mu sync.RWMutex` protegiendo los 13 métodos de `PacienteRepository` (`RLock` en 6 lecturas, `Lock` en 7 escrituras), extraído `getByIDLocked` para evitar deadlocks no-reentrantes en los 5 métodos de controles, unificados `nextID`/`nextControlID` bajo `Lock`, agregado `clonarPaciente` (aislamiento defensivo de `DeletedAt *time.Time`) y limpiado el slot final en `DeleteControl`.
- `pkg/firestore/mock_test.go`: agregado `TestMockConcurrencia` (`creacion_y_lectura_concurrente_sin_perdidas`, `controles_y_ciclo_vida_concurrentes_zero_value`, `aislamiento_copia_defensiva_deleted_at`), validado en `20/20` corridas (`0.265s`), `133` tests top-level en verde (`nutricontrol` `70.2%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `90.4%`), `go vet ./...` (`copylocks`), `go build ./...` y auditoría independiente read-only `PASS` (`-race` queda en CI `ubuntu-latest`).

L48: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L48: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.25 (reproducción RED sin `-race`, no-reentrancia de `sync.RWMutex` resuelta con `getByIDLocked`, unificación bajo `Lock` y zero-value safety, aislamiento `clonarPaciente` de `DeletedAt` y limpieza de backing array en `DeleteControl`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (4.2, 6, 6.27 y 6.28), `AGENTS.md`, `docs/arquitectura-y-defensa.md` (deuda #3 cerrada), `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: hardening fino `TRUST_PROXY`/`e.IPExtractor` + tope entero en `resolveRateLimit` + `SHA-256` en `API_KEY`; Opción 2: evolución a `JWT` si se suman usuarios/roles; Opción 3: cobertura de rama `500` en `GetPacientesPage` + `Retry-After`/observabilidad en `429`).

L49: [usuario] "Planifica bien como hacer los todo y como reflejarlos en la documentacion" → "solo opcion 1"
L49: [asistente] Verificada corrida CI `46647487239` (`v1.0.25`, `7ae1ab7`) en verde (`32s`, confirmando `TestMockConcurrencia` con `-race`) e implementada test-first la Opción 1 (`v1.0.26`, commit `71ad56f`, `Risk: item 2`, cero deps nuevas):
- `main.go`: agregados `TRUST_PROXY` (`resolveTrustProxy` default `false`, `echo.ExtractIPDirect()` por defecto vs `echo.ExtractIPFromXFFHeader(TrustLoopback, TrustLinkLocal, TrustPrivateNet)` cuando `true`), `maxRateLimitRPS = 100000` / `maxRateLimitBurst = 100000` mediante el helper compartido `clampRateLimit` aplicado en `resolveRateLimit` (incluyendo `ErrRange` positivo) y `newEchoWithConfig` (eliminando overflow de `1e308`), y comparación fija de `32` bytes vía `crypto/sha256` previo a `subtle.ConstantTimeCompare` en `API_KEY`.
- `main_test.go`: agregados `TestResolveTrustProxy`, `TestNewEchoIPExtractor` y ampliación de `TestLoadServerConfig`, `TestResolveRateLimit`, `TestNewEchoRateLimit` (`HEAD 429` y `serverConfig` directo `1e308`/burst excedido) y `TestNewEchoAPIKeyAuth` (`135` tests top-level en verde: `nutricontrol` `76.6%`, `handlers` `88.3%`, `models` `[no statements]`, `pkg/firestore` `90.4%`, `go vet ./...`, `go build ./...` y auditoría independiente read-only de seguridad `PASS`).

L50: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L50: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.26 (extractor legacy de Echo v4 vs `ExtractIPDirect` seguro por defecto y `TRUST_PROXY=true` en Cloud Run, overflow silencioso de `1e308` evitando desbordamiento de `Burst` negativo vía `clampRateLimit`, digest `SHA-256` de 32 bytes sin filtrar longitud de clave, y comportamiento de `X-Real-IP` bajo `ExtractIPFromXFFHeader`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.1, 5.4, 6, 6.28 y 6.29), `AGENTS.md`, `docs/arquitectura-y-defensa.md` (limpiando deuda #1), `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: cobertura de rama `500` en `GetPacientesPage` + cabecera `Retry-After` en `429` + logging estructurado `log/slog`; Opción 2: evolución a `JWT` si se suman usuarios/roles; Opción 3: readiness `/ready` o especificación OpenAPI 3).

L51: [usuario] "continua con la opcion 1"
L51: [asistente] Verificada corrida CI `46864086014` (`v1.0.26`, `44d99c0`) en verde (`26s` con `-race`) e implementada test-first la Opción 1 (`v1.0.27`, commits `2918228` y `da488dc`, `Risk: item 2`, cero deps nuevas):
- `handlers/paciente_test.go`: agregados `repoErrorGetPage` y `TestGetPacientesPageErrorRepositorio` cubriendo la rama `500` JSON controlada de `GetPacientesPage` (`handlers` subió a `88.5%`).
- `main.go`: agregado `calcRetryAfterSeconds` (entero RFC 9110 `>= 1`, tope `maxRetryAfterSeconds = 86400`), cabecera `Retry-After` en `DenyHandler` (`GET 429` y `HEAD 429`), reemplazo de `log` estándar y `middleware.Logger()` por `log/slog` JSON (`newStructuredLogger`, `slog.SetDefault` al inicio de `main()`, `Logger *slog.Logger` en `serverConfig`, `newRequestLoggerMiddleware` con `LogURIPath`/`LogRoutePath` sin query strings y `RecoverWithConfig`) además de eventos `rate_limit_exceeded`, `auth_unauthorized` y `panic_recovered`.
- `main_test.go`: agregados `TestCalcRetryAfterSeconds` y `TestNewEchoStructuredLogging` y ampliado `TestNewEchoRateLimit` (`138` tests top-level en verde: `nutricontrol` `77.9%`, `handlers` `88.5%`, `models` `[no statements]`, `pkg/firestore` `90.4%`, `go vet ./...`, `go build ./...` y auditoría independiente read-only `PASS`).

L52: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L52: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.27 (asimetría `KeyAuth` retornando `err` vs `RateLimiter` invocando `c.Error` que clasificaba `401` como `ERROR`, privacidad clínica/secretos con `LogURIPath` y sin tokens, inyección de `Logger` en `serverConfig`, y acotado `maxRetryAfterSeconds = 86400` para evitar `+Inf` en `1e-309`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.1, 5.4, 6, 6.29 y 6.30), `AGENTS.md`, `docs/arquitectura-y-defensa.md` (deuda #1 limpia), `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: readiness `/ready` contra Firestore o especificación OpenAPI 3; Opción 2: evolución a `JWT` si se suman usuarios/roles; Opción 3: cuotas distribuidas o índices compuestos en Firestore si crece la escala).

L53: [usuario] "haz la opcion 1" → respuesta `ask_question`: `(Recomendado) Solo GET /ready (sonda real a Firestore/mock con timeout, 200/503 y exención pública como /health)`.
L53: [asistente] Verificada corrida CI `47103824268` (`v1.0.27`, `c65bb18`) en verde (`49s` con `-race`) e implementada test-first la Opción 1 (`v1.0.28`, commit `2908c31`, `Risk: item 2 y item 3`, cero deps nuevas):
- `pkg/firestore/`: agregada interfaz aditiva opcional `ReadinessChecker` (`Ping(ctx) error`), implementada en `PacienteFirestoreRepo` (`Select(DocumentID).Limit(1)`, `defer iter.Stop()`, `iterator.Done` -> `nil`) y `MockPacienteRepository` (`RLock`/`RUnlock` + `ctx.Err()`), con `TestMockPing` y `TestFirestoreRepoPing`.
- `handlers/`: extraído `storageMode` compartido por `HealthCheck` y `ReadyCheck`; agregado `GET /ready` con `readyCheckTimeout = 2s` y fallback a `repo.GetPage(probeCtx, 1, "")`, respondiendo `200 ready` o `503 not_ready` genérico sin filtrar errores GCP (`TestReadyCheckOKYErrores`).
- `main.go` y `main_test.go`: exención estricta de `OPTIONS` y `GET` sobre `/health` y `/ready` (`/` también en `KeyAuth`), endureciendo `POST /ready` (`429`/`401`) y cubriendo `TestNewEchoReadyCheck503YLogging` (`503` logueado como `ERROR` en `log/slog`). Suite verde (`142` tests top-level: `nutricontrol` `77.6%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`; `go vet ./...`, `go build ./...` y auditoría independiente read-only `PASS`).

L54: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L54: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.28 (interfaz aditiva `ReadinessChecker` vs alterar `PacienteRepository`, `Select(DocumentID).Limit(1)` + `defer iter.Stop()` + `iterator.Done` en Firestore, saneamiento de `503` y exención estricta a `GET /ready`) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (3.1, 3.2, 4.1, 4.2, 6, 6.30 y 6.31), `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: contrato estático `docs/openapi.yaml` para clientes externos; Opción 2: evolución a `JWT` si se suman usuarios/roles; Opción 3: cuotas distribuidas o índices compuestos en Firestore si crece la escala).

L55: [usuario] "haz opcion 1"
L55: [asistente] Verificada corrida CI `47329739598` (`v1.0.28`, `3a7cb50`) en verde (`1m1s` con `-race -cover`) e implementada la Opción 1 (`v1.0.29`, commit `1d26bf6`, `Risk: none`, cero dependencias nuevas):
- `docs/openapi.yaml` (`1530` líneas, OpenAPI `3.0.3`): contrato completo con las `30` operaciones sobre `22` paths entre `main.go` (`GET /`) y `handlers.SetupRoutes`, tags (`Sistema`, `Pacientes`, `Analítica`, `Controles Clínicos`), autenticación opt-in (`BearerAuth` + `ApiKeyHeader`) y exenciones reales (`security: []` en `GET /`, `/health`, `/ready`, con `429` + `Retry-After` aplicable en `GET /`), errores duales (`ErrorResponse` `{"error": ...}` y `EchoMessageError` `{"message": ...}` para `413` BodyLimit), parámetros reutilizables (`sort` incluyendo `altura`, `desde`/`hasta`, `cursor`, `limit`/`offset`), CSV RFC 4180 y esquemas de pacientes, analítica y controles clínicos.
- Validación estricta en scratch con `go.yaml.in/yaml/v3` (tras corregir escalar plain con `: ` en línea 692): `paths=22`, `operations=30`, `code_routes=30`, `unique_operationIds=30`, `unresolved_refs=0`. Suite completa en verde (`142` tests top-level: `nutricontrol` `77.6%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`; `go vet ./...` y `go build ./...` OK).

L56: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L56: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.29 (contrato estático OpenAPI `3.0.3` vs codegen en runtime, detección YAML de escalar con `: ` en línea 692, modelado de `413` `EchoMessageError` vs `ErrorResponse` y asimetría `KeyAuth` vs `RateLimiter` en `GET /`, y validador scratch 1:1 router↔contrato) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (2, 3.2, 6, 6.31 y 6.32), `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: test/check automatizado de paridad `docs/openapi.yaml`↔router en Go o CI sin nuevas deps externas; Opción 2: evolución a `JWT` si se suman usuarios/roles; Opción 3: cuotas distribuidas Redis/Cloud Armor o índices compuestos en Firestore para `SearchPacientes`).

L57: [usuario] "Planifica bien como hacer los todo y como reflejarlos en la documentacion" → "si dale caña"
L57: [asistente] Verificada corrida CI `47847782005` (`v1.0.29`, `eaf406f`) en verde (`1m12s` con `-race -cover`) e implementada `RED → GREEN → refactor` la Opción 1 (`v1.0.30`, commit `ff605f4`, `Risk: item 5`):
- `openapi_test.go`: agregados `TestOpenAPIContratoParidadRouter` y `TestValidarContratoOpenAPIErrores` (`1` válido + `14` casos negativos table-driven) verificando YAML/claves duplicadas, `map[any]any`, versión `3.0.3`, `$ref` locales, `operationId` únicos, `{param}` / `required: true`, `exclusiveMinimum` bool, formato `:param` en Echo (`extraerRutasRouter`) y derivación en vivo de rutas públicas (`detectarRutasPublicasAuth` contra `newEchoWithConfig` con `APIKey` activa y `io.Discard`).
- `go.mod`: `go mod tidy` promovió únicamente `go.yaml.in/yaml/v3 v3.0.5` desde `// indirect` a `require` directo sin modificar `go.sum`; `go list -f '{{.Imports}}'` y `go mod why` confirman alcance exclusivo en `nutricontrol.test` (cero YAML en el binario de producción).
- Auditoría independiente read-only `PASS`, seguida de refactor de las 3 observaciones menores y re-verificación completa (`go vet ./...`, `go build ./...`, `go test -v -run OpenAPI .`, `go test -cover -count=1 ./...` con `144` tests top-level: `77.6%` / `88.7%` / `[no statements]` / `90.7%`).

L58: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L58: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.30 (promoción solo-test de `go.yaml.in/yaml/v3` sin tocar `go.sum` ni binario productivo, derivación dinámica de `Skipper` vía `detectarRutasPublicasAuth`, rechazo de `map[any]any` y preservación de `:param` en Echo, más ejecución automática en CI sin cambios al workflow) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (2, 6, 6.32 y 6.33), `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado el estado actual y los TODOs para mañana (Opción 1: evolución a `JWT` con `golang-jwt/jwt/v5` si entran usuarios/roles; Opción 2: cuotas distribuidas Redis/Cloud Armor o índices compuestos en Firestore para `SearchPacientes`; Opción 3: validación de esquema OpenAPI completo o smoke test de arranque/despliegue con `env` de producción).

L59: [usuario] "haz los todo de hoy" → aclaración "3" (Opción 3: payloads JSON reales vs `docs/openapi.yaml` + smoke test Docker en CI)
L59: [asistente] Verificada corrida CI `48282790390` (`v1.0.30`, `6531606`) en verde (`1m33s` con `-race -cover`) e implementada `RED → GREEN` la Opción 3 (`v1.0.31`, commits `891abe4` y `549e97d`, `Risk: item 5` y `item 6`):
- `openapi_test.go` (`891abe4`): agregados `TestValidarSchemaJSONErrores` (`8` subtests) y `TestOpenAPIRespuestasHandlersContraSchemas` validando respuestas reales de las `30` operaciones (`validadas == 30`, incluyendo `200`/`201`/`204`/`400`/`401`/`404`/`413`/`429` + `Retry-After`/`503` con `repoReadyFailingContrato`, `text/plain` y `text/csv` + `Content-Disposition`), normalización numérica `aFloat64` (`int`/`int64`/`float64`) y rechazo de propiedades extra.
- `.github/workflows/ci.yml` (`549e97d`): agregado job `docker-smoke` (`needs: test`, `actions/checkout@v7` en `ubuntu-latest`) con build de `Dockerfile`, arranque mock + `API_KEY`, smoke `/health`, `/ready`, `401`/`200`/`201`, `docker stop -t 5`, `docker wait == 0` y log `"servidor detenido correctamente"` evitando `SIGPIPE` con variables intermedias.
- Auditoría independiente read-only `PASS`, sintaxis YAML de `ci.yml` validada en scratch (`CI YAML PASS: jobs=2`), `go vet ./...`, `go build ./...` y `go test -cover -count=1 ./...` verdes (`146` tests top-level: `77.6%` / `88.7%` / `[no statements]` / `90.7%`). Docker daemon no activo en Windows local, por lo que `docker-smoke` queda pendiente de su primera ejecución real en CI tras el push.

L60: [usuario] "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L60: [asistente] Documentación consolidada con todas las dificultades y decisiones de diseño v1.0.31 (`aFloat64` y rechazo de claves extra en `openapi_test.go`, garantía `validadas == 30` con `repoReadyFailingContrato`, mitigación `SIGPIPE` y verificación `docker wait`/`SIGTERM` en `ci.yml`, más verificación offline de YAML por falta de Docker daemon local) en `docs/CHANGELOG.md`, `PROJECT_INDEX.md` (2, 6, 6.33 y 6.34), `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo` (commit `4bd5a29`).
- Confirmado CI real v1.0.31 en verde (`gh run view 48527573369`, `1m12s` con `Go Vet, Test (race) & Build` + `Docker Build & Smoke Test`).
L61: [usuario] "haz opcion 1" / "si me parece bien asi" / "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L62: [asistente] Implementada y verificada Opción 1 (v1.0.32, commit `cc3ff3b`): autenticación JWT `HS256` opcional (`JWT_SECRET` con `github.com/golang-jwt/jwt/v5 v5.4.0`), convivencia dual con `API_KEY` (`isBearerCredential` evitando JWT en `X-API-Key` y asignando `admin` a `API_KEY`), RBAC `403 Forbidden` previo a `BodyLimit` (`viewer` solo `GET`/`HEAD`; `nutricionista`/`admin` todo; `auth_forbidden` y status `403` en `WARN`), actualización de `docs/openapi.yaml` (`BearerAuth` JWT + `#/components/responses/Forbidden` en las 27 operaciones protegidas), `main_test.go` (`TestResolveJWTSecret`, `TestNewEchoJWTAuthYRBAC`) y `openapi_test.go` (`TestOpenAPIContratoParidadRouter` + respuesta `403` real en `TestOpenAPIRespuestasHandlersContraSchemas`). Documentado proceso, dificultades y decisiones v1.0.32 en `docs/CHANGELOG.md`, `PROJECT_INDEX.md`, `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado estado actual y TODOs para mañana: 1.º verificar corrida CI `v1.0.32` en GitHub Actions; Opción 1: JWT `RS256`/JWKS (si un IdP externo emite tokens); Opción 2: cuotas distribuidas (Redis/Cloud Armor) o índices compuestos en Firestore para `SearchPacientes`; Opción 3: observabilidad avanzada / auditoría clínica.
L63: [usuario] "Haz el control rápido inicial y la opción uno." → "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L64: [asistente] Verificada corrida CI `48811679197` (`v1.0.32`, `a09aa9c`) en verde (`Go Vet, Test (race) & Build` + `Docker Build & Smoke Test`) e implementada `RED → GREEN → refactor` la Opción 1 (`v1.0.33`, commit `aa5fcd9`, `Risk: item 2` y `item 5`):
- `auth_jwt.go` + `main.go`: soporte JWT `RS256` sin nuevas dependencias (`JWT_PUBLIC_KEY` PEM RSA >= 2048 bits, `JWKS_URL` RFC 7517 `https`/loopback con caché `sync.RWMutex` + single-flight + cooldown `30s` + límite `1 MiB` sin redirects + purga tras TTL), `JWT_ISSUER`/`JWT_AUDIENCE` opcionales, aislamiento estricto de algoritmos (`HS256` vs `RS256`), fail-closed `401` ante PEM/URL inválidos, convivencia triple con `API_KEY` y RBAC `403` + logs booleanos `jwt_enabled` / `jwks_enabled`.
- `docs/openapi.yaml`, `openapi_test.go` y `auth_jwt_test.go`: actualización de `info.description`, `getRoot`, `BearerAuth` y `Unauthorized`; `6` tests top-level nuevos en `auth_jwt_test.go` + paridad pública con `JWT_PUBLIC_KEY`/`JWKS_URL` y respuesta `403` real con `RS256` en `openapi_test.go`. Auditoría independiente read-only `PASS` (`6f6e7b15`) y verificación posterior (`154` tests top-level: `nutricontrol` `85.3%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`). Documentado en `docs/CHANGELOG.md`, `PROJECT_INDEX.md`, `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado estado actual y TODOs para mañana: 1.º verificar corrida CI `v1.0.33` en GitHub Actions; Opción 1: cuotas distribuidas (Redis/Cloud Armor) o índices compuestos en Firestore para `SearchPacientes`; Opción 2: auditoría estructurada por `auth_subject` en mutaciones clínicas o métricas operativas (`/metrics`/OpenTelemetry); Opción 3: pruebas de integración en CI contra Firebase/Firestore Emulator real en Docker.
L65: [usuario] "Planifica bien como hacer los todo y como reflejarlos en la documentacion" → "haz prioridad 1" → "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L66: [asistente] Verificada corrida CI `48968659633` (`v1.0.33`, `b3b7e57`) en verde (`Go Vet, Test (race) & Build` + `Docker Build & Smoke Test`), planificada la priorización ODD e implementada `RED → GREEN` la Prioridad 1 (`v1.0.34`, commit `7176003`, `Risk: item 2` y `item 3`):
- `observability.go` + `main.go`: `serverMetrics` lock-free (`12` `atomic.Int64` fijos sin mapas ni cardinalidad dinámica) expuesto en `GET /metrics` (`text/plain; version=0.0.4; charset=utf-8`, protegido por `KeyAuth`/RBAC y `RateLimiter`), `newMetricsInFlightMiddleware` + `recordHTTPStatus(v.Status)` dentro de `newRequestLoggerMiddleware` (capturando rechazos `401`/`403`/`413`/`429` y panics `500`), y `newClinicalAuditMiddleware` tras `BodyLimit` (`POST`/`PUT`/`PATCH`/`DELETE`, `strings.HasPrefix(route, "/pacientes")`, `err == nil`, `200 <= status < 300`) emitiendo `clinical_audit` con `9` metadatos libres de PII.
- `docs/openapi.yaml`, `openapi_test.go` y `observability_test.go`: añadido `GET /metrics` (`23` paths / `31` operaciones verificadas `31/31`), `3` tests top-level nuevos (`TestServerMetricsUnidadYConcurrencia`, `TestClinicalAuditMiddlewareYMetricasHTTP`, `TestRateLimitMetricsYSinAuthAuditAnonimo`) y auditoría independiente read-only `PASS` (`2914ad7c`). Verificación posterior (`157` tests top-level: `nutricontrol` `87.1%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`). Documentado en `docs/CHANGELOG.md`, `PROJECT_INDEX.md`, `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado estado actual y TODOs para mañana: Control rápido: verificar CI `v1.0.34` en GitHub Actions; Opción 1: smoke test en CI contra Firestore Emulator real; Opción 2: cuotas distribuidas (Redis/Cloud Armor) o índices compuestos en Firestore para `SearchPacientes`; Opción 3: tracing distribuido OpenTelemetry / perfilado protegido según necesidad de producción.
L67: [usuario] solicitud de dossier técnico exhaustivo verificando código real → "crea el dosier tecnico si" → "si" (indexar y pushear) → "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L68: [asistente] Auditado el árbol completo (`git ls-files`, `go.mod`, `models/paciente.go`, `handlers/paciente.go`, `pkg/firestore/*`, `Dockerfile`, `.dockerignore`, `.github/workflows/ci.yml`, `README.md`) verificando explícitamente las brechas reales frente al brief (sin frontend HTML5/JS ni IaC GCP en repo, y dominio clínico de nutrición), creado [`docs/dossier-tecnico.md`](file:///G:/Proyectos%20OpenCode/ExytControl/NutriControl-API/docs/dossier-tecnico.md) e indexado en `PROJECT_INDEX.md` y `docs/organizacion-documentacion.md` (commit `54522ca`). Confirmadas en verde las corridas CI `49261813492` (`0956705`, `v1.0.34`) y `49266763999` (`54522ca`), `go vet ./...` y `go test -count=1 ./...` (`157` tests top-level), consolidado cierre documental `v1.0.35` en `docs/CHANGELOG.md`, `PROJECT_INDEX.md`, `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado estado actual y TODOs para mañana: Control rápido: verificar CI `v1.0.35` en GitHub Actions; Opción 1: smoke test en CI contra Firestore Emulator real (`FIRESTORE_EMULATOR_HOST`); Opción 2: cuotas distribuidas (`Redis`/`Cloud Armor`) o índices compuestos en Firestore para `SearchPacientes`; Opción 3: tracing distribuido OpenTelemetry o histogramas de latencia si escala el ecosistema.
L69: [usuario] "Lee engram,establece el estado del proyecto y los todo que podemos hacer hoy" → "haz opcion 1" → "Guarda todo el proceso en la documentacion con todas las dificultades encontradas y el porque se ha construido asi, commitealo y pushealo. y plantea el estado y los todo para mañana continuar con el proyecto."
L70: [asistente] Confirmado en verde el run CI `49276586671` del cierre `v1.0.35` (`4f4aa77`, `Go Vet, Test (race) & Build` `28s` + `Docker Build & Smoke Test` `39s`), e implementada `RED → GREEN` la Opción 1 (`v1.0.36`, `Risk: item 5`):
- `pkg/firestore/repo_test.go` (`3310f0e`): `fakeFirestoreServer.RunQuery` alineado al orden `__name__` ascendente cuando no hay `OrderBy` explícito (reproduciendo `RED` en los 2 tests con supuesto de inserción); agregado `nextEmulatorProjectID()` (`emulatorProjectSeq` `atomic.Int64`) para aislar cada test en un proyecto único con `FIRESTORE_EMULATOR_HOST` (`TestNextEmulatorProjectIDUnicoYValido`), y actualizados `TestFirestoreRepoCRUDYGetAllPaginado` y `TestFirestoreRepoSoftDeleteYRestore` con `assert.ElementsMatch` y cortes relativos sobre `todos`/`activos`.
- `.github/workflows/ci.yml` (`e7d3325`): agregado job `firestore-emulator-smoke` (`needs: test`, `ubuntu-latest`, `permissions: contents: read`, `actions/checkout@v7` + `actions/setup-go@v7`) que levanta `gcr.io/google.com/cloudsdktool/google-cloud-cli:emulators` (`gcloud emulators firestore start --host-port=0.0.0.0:8080`) con `trap cleanup EXIT`, ejecuta `go test -v -race -count=1 ./pkg/firestore/...` con `FIRESTORE_EMULATOR_HOST=127.0.0.1:8080`, y corre el binario con `NUTRICONTROL_USE_MOCK=false`, `GCP_PROJECT_ID=nutricontrol-ci-smoke` y `API_KEY=ci-emu-key` validando `/health` y `/ready` (`"storage":"firestore"`), `401`, `POST /pacientes` (`201` + `jq -er`), `GET /pacientes/page`, `POST`/`GET .../controles` (`"imc":20`), `DELETE` (`204`), `GET` (`404`), `POST .../restore` (`200`) y `SIGTERM` (`"servidor detenido correctamente"`).
- Auditoría independiente read-only `PASS` (`Risk: item 5`, incorporando mejoras no bloqueantes en `docker inspect` y `jq` sin pipes `grep -q`), `go vet ./...`, `go build ./...`, `go mod verify`, `go test -cover -count=1 ./...` (`158` tests top-level: `nutricontrol` `87.1%`, `handlers` `88.7%`, `models` `[no statements]`, `pkg/firestore` `90.7%`) y validación YAML (`CI YAML PASS: jobs=3`) verdes. Consolidado cierre documental `v1.0.36` en `docs/CHANGELOG.md`, `PROJECT_INDEX.md`, `AGENTS.md`, `docs/arquitectura-y-defensa.md`, `plan.md`, `odd/task/estado-actual-proyecto.md` y `todo`.
- Planteado estado actual y TODOs para mañana: Control rápido: confirmar corrida CI `v1.0.36` (`test`, `docker-smoke`, `firestore-emulator-smoke`) en GitHub Actions; Opción 1: cuotas distribuidas (`Redis`/`Cloud Armor`) o índices compuestos Firestore (`firestore.indexes.json`); Opción 2: tracing distribuido OpenTelemetry o histogramas de latencia; Opción 3: manifiestos IaC / pipeline de despliegue Cloud Run (`cloudbuild.yaml` o Terraform).






