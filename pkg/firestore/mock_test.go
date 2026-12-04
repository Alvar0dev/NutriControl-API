package firestore

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"nutricontrol/models"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMockCreateAsignaIDCuandoEstaVacio(t *testing.T) {
	repo := NewMockPacienteRepository()
	p := models.Paciente{Nombre: "Sin ID", Edad: 30, Peso: 70}

	creado, err := repo.Create(context.Background(), p)
	require.NoError(t, err)
	assert.NotEmpty(t, creado.ID)
	assert.Equal(t, "Sin ID", creado.Nombre)
	assert.Equal(t, 30, creado.Edad)
	assert.Equal(t, 70.0, creado.Peso)
}

func TestMockCreateRespetaIDExistente(t *testing.T) {
	repo := NewMockPacienteRepository()
	p := models.Paciente{ID: "mi-id", Nombre: "Con ID", Edad: 30, Peso: 70}

	creado, err := repo.Create(context.Background(), p)
	require.NoError(t, err)
	assert.Equal(t, "mi-id", creado.ID)
}

// TestMockGetAllRespetaLimitYOffset verifica que el mock aplique limit y offset en memoria.
func TestMockGetAllRespetaLimitYOffset(t *testing.T) {
	repo := NewMockPacienteRepository()
	// store inicial: Juan (0), Maria (1)
	for i := 0; i < 3; i++ {
		_, _ = repo.Create(context.Background(), models.Paciente{
			Nombre: fmt.Sprintf("Extra %d", i),
			Edad:   20 + i,
			Peso:   60.0 + float64(i),
		})
	}
	// total 5: Juan, Maria, Extra 0, Extra 1, Extra 2

	// limit=2, offset=1 -> Maria, Extra 0
	res, err := repo.GetAll(context.Background(), 2, 1)
	require.NoError(t, err)
	assert.Len(t, res, 2)
	assert.Equal(t, "Maria Gomez", res[0].Nombre)
	assert.Equal(t, "Extra 0", res[1].Nombre)

	// limit=10, offset=0 -> todos los 5
	res, err = repo.GetAll(context.Background(), 10, 0)
	require.NoError(t, err)
	assert.Len(t, res, 5)

	// offset mayor al total -> vacío
	res, err = repo.GetAll(context.Background(), 5, 100)
	require.NoError(t, err)
	assert.Len(t, res, 0)

	// limit<=0 -> sin límite (todos)
	res, err = repo.GetAll(context.Background(), 0, 0)
	require.NoError(t, err)
	assert.Len(t, res, 5)
}

func TestMockSoftDeleteYRestore(t *testing.T) {
	repo := NewMockPacienteRepository()
	ctx := context.Background()

	creado, err := repo.Create(ctx, models.Paciente{Nombre: "Paciente Temporal", Edad: 28, Peso: 70.0})
	require.NoError(t, err)

	// Soft delete
	err = repo.Delete(ctx, creado.ID)
	require.NoError(t, err)

	// Excluido de GetByID y GetAll
	_, err = repo.GetByID(ctx, creado.ID)
	assert.Error(t, err)

	activos, err := repo.GetAll(ctx, 0, 0)
	require.NoError(t, err)
	assert.Len(t, activos, 2)

	// No se puede eliminar dos veces ni actualizar mientras esté inactivo
	err = repo.Delete(ctx, creado.ID)
	assert.Error(t, err)
	_, err = repo.Update(ctx, creado.ID, models.Paciente{Nombre: "Otro", Edad: 29, Peso: 71.0})
	assert.Error(t, err)

	// Aparece en GetInactivos con DeletedAt seteado
	inactivos, err := repo.GetInactivos(ctx)
	require.NoError(t, err)
	require.Len(t, inactivos, 1)
	assert.Equal(t, creado.ID, inactivos[0].ID)
	assert.NotNil(t, inactivos[0].DeletedAt)

	// Restore vuelve a activarlo
	restaurado, err := repo.Restore(ctx, creado.ID)
	require.NoError(t, err)
	assert.Nil(t, restaurado.DeletedAt)

	recuperado, err := repo.GetByID(ctx, creado.ID)
	require.NoError(t, err)
	assert.Equal(t, "Paciente Temporal", recuperado.Nombre)

	inactivosPost, err := repo.GetInactivos(ctx)
	require.NoError(t, err)
	assert.Len(t, inactivosPost, 0)

	// Restore sobre paciente activo o inexistente falla
	_, err = repo.Restore(ctx, creado.ID)
	assert.Error(t, err)
	_, err = repo.Restore(ctx, "no-existe")
	assert.Error(t, err)
}

func TestMockGetAllPaginacionExcluyeSoftDeleted(t *testing.T) {
	repo := NewMockPacienteRepository()
	ctx := context.Background()

	p1, err := repo.Create(ctx, models.Paciente{Nombre: "P1", Edad: 20, Peso: 60.0})
	require.NoError(t, err)
	_, err = repo.Create(ctx, models.Paciente{Nombre: "P2", Edad: 21, Peso: 61.0})
	require.NoError(t, err)

	// Eliminar P1 (queda en medio de m.store: Juan, Maria, P1(del), P2)
	err = repo.Delete(ctx, p1.ID)
	require.NoError(t, err)

	// limit=2, offset=1 debe saltar a Juan y devolver [Maria Gomez, P2]
	res, err := repo.GetAll(ctx, 2, 1)
	require.NoError(t, err)
	require.Len(t, res, 2)
	assert.Equal(t, "Maria Gomez", res[0].Nombre)
	assert.Equal(t, "P2", res[1].Nombre)
}

func TestMockAddYGetControles(t *testing.T) {
	// Probar también struct literal vacío (nil map safety)
	repoVacio := &MockPacienteRepository{}
	_, err := repoVacio.AddControl(context.Background(), "no-existe", models.ControlClinico{Peso: 70})
	assert.Error(t, err)

	repo := NewMockPacienteRepository()
	ctx := context.Background()
	creado, err := repo.Create(ctx, models.Paciente{Nombre: "Control Test", Edad: 30, Peso: 80.0, Altura: 1.80})
	require.NoError(t, err)

	// Lista vacía inicial
	listaInicial, err := repo.GetControles(ctx, creado.ID)
	require.NoError(t, err)
	assert.Len(t, listaInicial, 0)

	// Agregar 2 controles fuera de orden cronológico para verificar ordenamiento por Fecha asc
	t2 := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC)
	t1 := time.Date(2026, 10, 10, 10, 0, 0, 0, time.UTC)
	c2, err := repo.AddControl(ctx, creado.ID, models.ControlClinico{Fecha: t2, Peso: 78.0, PorcentajeGrasa: 19.0, IMC: 24.07})
	require.NoError(t, err)
	assert.NotEmpty(t, c2.ID)
	assert.Equal(t, creado.ID, c2.PacienteID)

	c1, err := repo.AddControl(ctx, creado.ID, models.ControlClinico{Fecha: t1, Peso: 80.0, PorcentajeGrasa: 20.5, IMC: 24.69})
	require.NoError(t, err)
	assert.NotEmpty(t, c1.ID)

	controles, err := repo.GetControles(ctx, creado.ID)
	require.NoError(t, err)
	require.Len(t, controles, 2)
	assert.True(t, controles[0].Fecha.Equal(t1))
	assert.True(t, controles[1].Fecha.Equal(t2))

	// Paciente eliminado lógicamente no admite lectura/creación de controles
	require.NoError(t, repo.Delete(ctx, creado.ID))
	_, err = repo.GetControles(ctx, creado.ID)
	assert.Error(t, err)
	_, err = repo.AddControl(ctx, creado.ID, models.ControlClinico{Fecha: t2, Peso: 77.0})
	assert.Error(t, err)
}

func TestMockUpdateYDeleteControl(t *testing.T) {
	ctx := context.Background()

	// nil-map safety en struct literal vacío
	repoVacio := &MockPacienteRepository{}
	_, err := repoVacio.UpdateControl(ctx, "no-existe", "c1", models.ControlClinico{Peso: 70})
	assert.Error(t, err)
	assert.Error(t, repoVacio.DeleteControl(ctx, "no-existe", "c1"))

	repo := NewMockPacienteRepository()
	p, err := repo.Create(ctx, models.Paciente{Nombre: "Control CRUD", Edad: 30, Peso: 80, Altura: 1.80})
	require.NoError(t, err)

	t1 := time.Date(2026, 10, 10, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 10, 12, 10, 0, 0, 0, time.UTC)
	c1, err := repo.AddControl(ctx, p.ID, models.ControlClinico{Fecha: t1, Peso: 80.0, PorcentajeGrasa: 20.0, IMC: 24.69, Notas: "Inicial"})
	require.NoError(t, err)

	// Update con fecha cero conserva fecha original
	act1, err := repo.UpdateControl(ctx, p.ID, c1.ID, models.ControlClinico{Peso: 78.0, PorcentajeGrasa: 19.0, IMC: 24.07, Notas: "Ajustado"})
	require.NoError(t, err)
	assert.True(t, act1.Fecha.Equal(t1))
	assert.Equal(t, 78.0, act1.Peso)
	assert.Equal(t, "Ajustado", act1.Notas)

	// Update con fecha explícita reemplaza fecha
	act2, err := repo.UpdateControl(ctx, p.ID, c1.ID, models.ControlClinico{Fecha: t2, Peso: 77.0, PorcentajeGrasa: 18.5, IMC: 23.77, Notas: "Reprogramado"})
	require.NoError(t, err)
	assert.True(t, act2.Fecha.Equal(t2))
	assert.Equal(t, 77.0, act2.Peso)

	// Control inexistente devuelve ErrControlNoEncontrado
	_, err = repo.UpdateControl(ctx, p.ID, "inexistente", models.ControlClinico{Peso: 70})
	assert.True(t, errors.Is(err, ErrControlNoEncontrado))
	err = repo.DeleteControl(ctx, p.ID, "inexistente")
	assert.True(t, errors.Is(err, ErrControlNoEncontrado))

	// Delete elimina el control del historial
	require.NoError(t, repo.DeleteControl(ctx, p.ID, c1.ID))
	lista, err := repo.GetControles(ctx, p.ID)
	require.NoError(t, err)
	assert.Empty(t, lista)

	// Segunda eliminación devuelve ErrControlNoEncontrado
	err = repo.DeleteControl(ctx, p.ID, c1.ID)
	assert.True(t, errors.Is(err, ErrControlNoEncontrado))

	// Soft delete bloquea update y delete de controles
	c2, err := repo.AddControl(ctx, p.ID, models.ControlClinico{Fecha: t1, Peso: 76.0})
	require.NoError(t, err)
	require.NoError(t, repo.Delete(ctx, p.ID))
	_, err = repo.UpdateControl(ctx, p.ID, c2.ID, models.ControlClinico{Peso: 75.0})
	assert.Error(t, err)
	assert.Error(t, repo.DeleteControl(ctx, p.ID, c2.ID))
}

func TestMockGetControlByID(t *testing.T) {
	ctx := context.Background()

	// nil-map safety
	repoVacio := &MockPacienteRepository{}
	_, err := repoVacio.GetControlByID(ctx, "no-existe", "c1")
	assert.Error(t, err)

	repo := NewMockPacienteRepository()
	p1, err := repo.Create(ctx, models.Paciente{Nombre: "Uno", Edad: 30, Peso: 80, Altura: 1.80})
	require.NoError(t, err)
	p2, err := repo.Create(ctx, models.Paciente{Nombre: "Dos", Edad: 32, Peso: 70})
	require.NoError(t, err)

	f1 := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	c1, err := repo.AddControl(ctx, p1.ID, models.ControlClinico{Fecha: f1, Peso: 79.0, PorcentajeGrasa: 19.5, IMC: 24.38, Notas: "OK"})
	require.NoError(t, err)

	obtenido, err := repo.GetControlByID(ctx, p1.ID, c1.ID)
	require.NoError(t, err)
	assert.Equal(t, c1.ID, obtenido.ID)
	assert.Equal(t, p1.ID, obtenido.PacienteID)
	assert.True(t, obtenido.Fecha.Equal(f1))
	assert.Equal(t, 79.0, obtenido.Peso)

	// Inexistente y aislamiento entre pacientes
	_, err = repo.GetControlByID(ctx, p1.ID, "inexistente")
	assert.True(t, errors.Is(err, ErrControlNoEncontrado))
	_, err = repo.GetControlByID(ctx, p2.ID, c1.ID)
	assert.True(t, errors.Is(err, ErrControlNoEncontrado))

	// Paciente eliminado lógicamente bloquea lectura
	require.NoError(t, repo.Delete(ctx, p1.ID))
	_, err = repo.GetControlByID(ctx, p1.ID, c1.ID)
	assert.Error(t, err)
}

func TestMockGetPage(t *testing.T) {
	ctx := context.Background()

	// Repositorio vacío
	repoVacio := &MockPacienteRepository{}
	items, nextCursor, err := repoVacio.GetPage(ctx, 5, "")
	require.NoError(t, err)
	assert.Empty(t, items)
	assert.Equal(t, "", nextCursor)

	// Crear 4 pacientes sobre struct vacío (IDs ordenados: paciente-1..paciente-4)
	var creados []*models.Paciente
	for i := 1; i <= 4; i++ {
		p, createErr := repoVacio.Create(ctx, models.Paciente{
			Nombre: fmt.Sprintf("Paciente %d", i),
			Edad:   20 + i,
			Peso:   65.0,
		})
		require.NoError(t, createErr)
		creados = append(creados, p)
	}

	// Dar de baja lógica al 2.º (paciente-2) y al 4.º (paciente-4) para probar saltos en medio y en la cola
	require.NoError(t, repoVacio.Delete(ctx, creados[1].ID))
	require.NoError(t, repoVacio.Delete(ctx, creados[3].ID))

	// Activos esperados por ID: [paciente-1, paciente-3]
	page1, cursor1, err := repoVacio.GetPage(ctx, 1, "")
	require.NoError(t, err)
	require.Len(t, page1, 1)
	assert.Equal(t, creados[0].ID, page1[0].ID)
	assert.Equal(t, creados[0].ID, cursor1)

	// Siguiente página (limit=2) debe devolver [paciente-3] y nextCursor vacío pese a paciente-4 eliminado
	page2, cursor2, err := repoVacio.GetPage(ctx, 2, cursor1)
	require.NoError(t, err)
	require.Len(t, page2, 1)
	assert.Equal(t, creados[2].ID, page2[0].ID)
	assert.Equal(t, "", cursor2)

	// Cursor posterior al último ID devuelve vacío
	page3, cursor3, err := repoVacio.GetPage(ctx, 5, "zzz-inexistente")
	require.NoError(t, err)
	assert.Empty(t, page3)
	assert.Equal(t, "", cursor3)

	// limit <= 0 aplica tamaño por defecto y NewMockPacienteRepository asigna IDs ordenables en el seed
	repoSeed := NewMockPacienteRepository()
	_, err = repoSeed.Create(ctx, models.Paciente{Nombre: "Nuevo Seed", Edad: 33, Peso: 72})
	require.NoError(t, err)
	seedItems, seedCursor, err := repoSeed.GetPage(ctx, 0, "")
	require.NoError(t, err)
	require.Len(t, seedItems, 3)
	assert.Equal(t, "", seedCursor)
	assert.NotEmpty(t, seedItems[0].ID)
	assert.NotEmpty(t, seedItems[1].ID)
	assert.Equal(t, "Juan Perez", seedItems[0].Nombre)
	assert.Equal(t, "Maria Gomez", seedItems[1].Nombre)
}

func TestMockConcurrencia(t *testing.T) {
	ctx := context.Background()

	t.Run("creacion_y_lectura_concurrente_sin_perdidas", func(t *testing.T) {
		repo := NewMockPacienteRepository()
		const workers = 16
		const perWorker = 25

		var wg sync.WaitGroup
		errCh := make(chan error, workers*perWorker)

		// Escritores concurrentes creando pacientes
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(workerID int) {
				defer wg.Done()
				for i := 0; i < perWorker; i++ {
					_, err := repo.Create(ctx, models.Paciente{
						Nombre: fmt.Sprintf("Paciente W%d-%d", workerID, i),
						Edad:   20 + (i % 40),
						Peso:   65.0 + float64(i%10),
					})
					if err != nil {
						errCh <- err
					}
				}
			}(w)
		}

		// Lectores concurrentes ejerciendo GetAll, GetPage, GetByID y GetInactivos
		for r := 0; r < 6; r++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 40; i++ {
					_, _ = repo.GetAll(ctx, 10, 0)
					_, _, _ = repo.GetPage(ctx, 15, "")
					_, _ = repo.GetByID(ctx, "paciente-001")
					_, _ = repo.GetInactivos(ctx)
				}
			}()
		}

		wg.Wait()
		close(errCh)
		for err := range errCh {
			require.NoError(t, err)
		}

		activos, err := repo.GetAll(ctx, 0, 0)
		require.NoError(t, err)
		expectedTotal := 2 + workers*perWorker
		require.Len(t, activos, expectedTotal)

		ids := make(map[string]struct{}, expectedTotal)
		for _, p := range activos {
			ids[p.ID] = struct{}{}
		}
		assert.Len(t, ids, expectedTotal)

		// Recorrer todas las páginas vía GetPage debe cubrir exactamente el total activo sin duplicados
		vistos := make(map[string]struct{}, expectedTotal)
		cursor := ""
		for {
			page, next, pageErr := repo.GetPage(ctx, 50, cursor)
			require.NoError(t, pageErr)
			for _, p := range page {
				vistos[p.ID] = struct{}{}
			}
			if next == "" {
				break
			}
			cursor = next
		}
		assert.Len(t, vistos, expectedTotal)
	})

	t.Run("controles_y_ciclo_vida_concurrentes_zero_value", func(t *testing.T) {
		// Struct literal vacío para validar zero-value de sync.RWMutex e inicialización perezosa de controles
		repo := &MockPacienteRepository{}

		const numPacientes = 8
		pacientes := make([]*models.Paciente, numPacientes)
		for i := 0; i < numPacientes; i++ {
			p, err := repo.Create(ctx, models.Paciente{
				Nombre: fmt.Sprintf("Clinico %d", i),
				Edad:   30 + i,
				Peso:   70.0,
				Altura: 1.75,
			})
			require.NoError(t, err)
			pacientes[i] = p
		}

		togglePaciente, err := repo.Create(ctx, models.Paciente{
			Nombre: "Toggle SoftDelete",
			Edad:   35,
			Peso:   72.0,
		})
		require.NoError(t, err)

		const controlesPorPaciente = 15
		var wg sync.WaitGroup
		errCh := make(chan error, numPacientes*controlesPorPaciente*4)

		// Goroutines paralelas mezclando CRUD de controles, lectura y actualización de pacientes
		for idx, p := range pacientes {
			wg.Add(2)
			go func(pIdx int, pacienteID string) {
				defer wg.Done()
				baseTime := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
				for i := 0; i < controlesPorPaciente; i++ {
					creado, addErr := repo.AddControl(ctx, pacienteID, models.ControlClinico{
						Fecha:           baseTime.Add(time.Duration(i) * time.Hour),
						Peso:            70.0 + float64(i)*0.1,
						PorcentajeGrasa: 18.0,
					})
					if addErr != nil {
						errCh <- addErr
						continue
					}
					if _, getErr := repo.GetControlByID(ctx, pacienteID, creado.ID); getErr != nil {
						errCh <- getErr
					}
					if _, updErr := repo.UpdateControl(ctx, pacienteID, creado.ID, models.ControlClinico{
						Peso:            71.0 + float64(i)*0.1,
						PorcentajeGrasa: 17.5,
						Notas:           "Actualizado concurrente",
					}); updErr != nil {
						errCh <- updErr
					}
					if i%3 == 0 {
						if delErr := repo.DeleteControl(ctx, pacienteID, creado.ID); delErr != nil {
							errCh <- delErr
						}
					}
				}
				if _, updPErr := repo.Update(ctx, pacienteID, models.Paciente{
					Nombre: fmt.Sprintf("Clinico Actualizado %d", pIdx),
					Edad:   31 + pIdx,
					Peso:   71.5,
					Altura: 1.75,
				}); updPErr != nil {
					errCh <- updPErr
				}
			}(idx, p.ID)

			go func(pacienteID string) {
				defer wg.Done()
				for i := 0; i < 20; i++ {
					if _, getCErr := repo.GetControles(ctx, pacienteID); getCErr != nil {
						errCh <- getCErr
					}
					_, _ = repo.GetByID(ctx, pacienteID)
				}
			}(p.ID)
		}

		// Goroutines paralelas alternando Delete / Restore / GetInactivos sobre un paciente dedicado
		for g := 0; g < 4; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < 25; i++ {
					_ = repo.Delete(ctx, togglePaciente.ID)
					_, _ = repo.GetInactivos(ctx)
					_, _ = repo.Restore(ctx, togglePaciente.ID)
					_, _ = repo.GetByID(ctx, togglePaciente.ID)
				}
			}()
		}

		wg.Wait()
		close(errCh)
		for e := range errCh {
			require.NoError(t, e)
		}

		// Cada paciente activo conservó exactamente 10 controles (15 creados - 5 borrados en i%3==0)
		for _, p := range pacientes {
			controles, getErr := repo.GetControles(ctx, p.ID)
			require.NoError(t, getErr)
			assert.Len(t, controles, 10)
		}
	})

	t.Run("aislamiento_copia_defensiva_deleted_at", func(t *testing.T) {
		repo := NewMockPacienteRepository()
		p, err := repo.Create(ctx, models.Paciente{Nombre: "Inactivo Aislado", Edad: 40, Peso: 75})
		require.NoError(t, err)
		require.NoError(t, repo.Delete(ctx, p.ID))

		inactivos1, err := repo.GetInactivos(ctx)
		require.NoError(t, err)
		require.Len(t, inactivos1, 1)
		require.NotNil(t, inactivos1[0].DeletedAt)
		original := *inactivos1[0].DeletedAt

		// Mutar el puntero recibido no debe alterar el estado interno del repositorio
		*inactivos1[0].DeletedAt = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)

		inactivos2, err := repo.GetInactivos(ctx)
		require.NoError(t, err)
		require.Len(t, inactivos2, 1)
		require.NotNil(t, inactivos2[0].DeletedAt)
		assert.True(t, original.Equal(*inactivos2[0].DeletedAt))
	})
}

func TestMockPing(t *testing.T) {
	var nilRepo *MockPacienteRepository
	assert.Error(t, nilRepo.Ping(context.Background()))

	repo := NewMockPacienteRepository()
	assert.NoError(t, repo.Ping(context.Background()))

	ctxCancelado, cancel := context.WithCancel(context.Background())
	cancel()
	assert.ErrorIs(t, repo.Ping(ctxCancelado), context.Canceled)
}
