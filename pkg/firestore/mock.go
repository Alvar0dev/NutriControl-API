package firestore

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"nutricontrol/models"
)

// MockPacienteRepository implementa PacienteRepository sin llamar Firestore.
// Usado en tests y desarrollo local; es seguro para acceso concurrente mediante sync.RWMutex.
type MockPacienteRepository struct {
	mu            sync.RWMutex
	store         []models.Paciente
	nextID        int64
	controles     map[string][]models.ControlClinico
	nextControlID int64
}

func clonarPaciente(p models.Paciente) models.Paciente {
	if p.DeletedAt != nil {
		ts := *p.DeletedAt
		p.DeletedAt = &ts
	}
	return p
}

// getByIDLocked busca un paciente activo por ID; requiere que el invocador mantenga m.mu.RLock o m.mu.Lock.
func (m *MockPacienteRepository) getByIDLocked(id string) (*models.Paciente, error) {
	for _, p := range m.store {
		if p.ID == id && p.DeletedAt == nil {
			copia := clonarPaciente(p)
			return &copia, nil
		}
	}
	return nil, fmt.Errorf("no se encontró paciente con ID %s", id)
}

func NewMockPacienteRepository() *MockPacienteRepository {
	return &MockPacienteRepository{
		store: []models.Paciente{
			{ID: "paciente-001", Nombre: "Juan Perez", Edad: 30, Peso: 75.5, PorcentajeGrasa: 18.5, Notas: "Primera consulta"},
			{ID: "paciente-002", Nombre: "Maria Gomez", Edad: 25, Peso: 62.0, PorcentajeGrasa: 22.0, Notas: "Seguimiento mensual"},
		},
		nextID:    100,
		controles: make(map[string][]models.ControlClinico),
	}
}

func (m *MockPacienteRepository) Create(ctx context.Context, p models.Paciente) (*models.Paciente, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if p.ID == "" {
		m.nextID++
		p.ID = fmt.Sprintf("paciente-%d", m.nextID)
	}
	stored := clonarPaciente(p)
	m.store = append(m.store, stored)
	copia := clonarPaciente(stored)
	return &copia, nil
}

func (m *MockPacienteRepository) GetAll(ctx context.Context, limit, offset int) ([]models.Paciente, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	activos := make([]models.Paciente, 0, len(m.store))
	for _, p := range m.store {
		if p.DeletedAt == nil {
			activos = append(activos, p)
		}
	}
	total := len(activos)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return []models.Paciente{}, nil
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	result := make([]models.Paciente, end-offset)
	copy(result, activos[offset:end])
	return result, nil
}

// GetPage recupera pacientes activos ordenados lexicográficamente por ID aplicando paginación por cursor.
func (m *MockPacienteRepository) GetPage(ctx context.Context, limit int, cursor string) ([]models.Paciente, string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if limit <= 0 {
		limit = defaultPageLimit
	}
	activos := make([]models.Paciente, 0, len(m.store))
	for _, p := range m.store {
		if p.DeletedAt == nil {
			activos = append(activos, p)
		}
	}
	sort.Slice(activos, func(i, j int) bool {
		return activos[i].ID < activos[j].ID
	})

	filtrados := make([]models.Paciente, 0, limit+1)
	for _, p := range activos {
		if cursor != "" && p.ID <= cursor {
			continue
		}
		filtrados = append(filtrados, p)
		if len(filtrados) > limit {
			break
		}
	}

	if len(filtrados) > limit {
		page := make([]models.Paciente, limit)
		copy(page, filtrados[:limit])
		return page, page[len(page)-1].ID, nil
	}
	page := make([]models.Paciente, len(filtrados))
	copy(page, filtrados)
	return page, "", nil
}

// GetByID recupera un paciente activo por ID desde el mock.
func (m *MockPacienteRepository) GetByID(ctx context.Context, id string) (*models.Paciente, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.getByIDLocked(id)
}

// Update modifica un paciente activo existente por ID.
func (m *MockPacienteRepository) Update(ctx context.Context, id string, p models.Paciente) (*models.Paciente, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, existing := range m.store {
		if existing.ID == id && existing.DeletedAt == nil {
			m.store[i].Nombre = p.Nombre
			m.store[i].Edad = p.Edad
			m.store[i].Peso = p.Peso
			m.store[i].Altura = p.Altura
			m.store[i].PorcentajeGrasa = p.PorcentajeGrasa
			m.store[i].Notas = p.Notas
			copia := m.store[i]
			return &copia, nil
		}
	}
	return nil, fmt.Errorf("no se encontró paciente con ID %s", id)
}

// Delete realiza baja lógica (soft delete) marcando DeletedAt en el paciente.
func (m *MockPacienteRepository) Delete(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, p := range m.store {
		if p.ID == id && p.DeletedAt == nil {
			now := time.Now().UTC()
			m.store[i].DeletedAt = &now
			return nil
		}
	}
	return fmt.Errorf("no se encontró paciente con ID %s", id)
}

// Restore reactiva un paciente dado de baja lógica limpiando DeletedAt.
func (m *MockPacienteRepository) Restore(ctx context.Context, id string) (*models.Paciente, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i, p := range m.store {
		if p.ID == id && p.DeletedAt != nil {
			m.store[i].DeletedAt = nil
			copia := m.store[i]
			return &copia, nil
		}
	}
	return nil, fmt.Errorf("no se encontró paciente inactivo con ID %s", id)
}

// GetInactivos devuelve todos los pacientes dados de baja lógica.
func (m *MockPacienteRepository) GetInactivos(ctx context.Context) ([]models.Paciente, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	inactivos := make([]models.Paciente, 0)
	for _, p := range m.store {
		if p.DeletedAt != nil {
			inactivos = append(inactivos, clonarPaciente(p))
		}
	}
	return inactivos, nil
}

// AddControl registra un nuevo control clínico asociado a un paciente activo en el mock.
func (m *MockPacienteRepository) AddControl(ctx context.Context, pacienteID string, control models.ControlClinico) (*models.ControlClinico, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, err := m.getByIDLocked(pacienteID); err != nil {
		return nil, err
	}
	if m.controles == nil {
		m.controles = make(map[string][]models.ControlClinico)
	}
	if control.ID == "" {
		m.nextControlID++
		control.ID = fmt.Sprintf("control-%d", m.nextControlID)
	}
	control.PacienteID = pacienteID
	m.controles[pacienteID] = append(m.controles[pacienteID], control)
	copia := control
	return &copia, nil
}

// GetControles devuelve los controles clínicos de un paciente activo ordenados cronológicamente (Fecha ascendente).
func (m *MockPacienteRepository) GetControles(ctx context.Context, pacienteID string) ([]models.ControlClinico, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if _, err := m.getByIDLocked(pacienteID); err != nil {
		return nil, err
	}
	if m.controles == nil || len(m.controles[pacienteID]) == 0 {
		return []models.ControlClinico{}, nil
	}
	res := make([]models.ControlClinico, len(m.controles[pacienteID]))
	copy(res, m.controles[pacienteID])
	sort.SliceStable(res, func(i, j int) bool {
		return res[i].Fecha.Before(res[j].Fecha)
	})
	return res, nil
}

// GetControlByID recupera un control clínico puntual de un paciente activo en el mock.
func (m *MockPacienteRepository) GetControlByID(ctx context.Context, pacienteID, controlID string) (*models.ControlClinico, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if _, err := m.getByIDLocked(pacienteID); err != nil {
		return nil, err
	}
	if m.controles != nil {
		for _, existing := range m.controles[pacienteID] {
			if existing.ID == controlID {
				copia := existing
				return &copia, nil
			}
		}
	}
	return nil, fmt.Errorf("%w con ID %s", ErrControlNoEncontrado, controlID)
}

// UpdateControl actualiza un control clínico existente de un paciente activo en el mock.
// Si control.Fecha es cero, conserva la fecha original del control.
func (m *MockPacienteRepository) UpdateControl(ctx context.Context, pacienteID, controlID string, control models.ControlClinico) (*models.ControlClinico, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, err := m.getByIDLocked(pacienteID); err != nil {
		return nil, err
	}
	if m.controles != nil {
		for i, existing := range m.controles[pacienteID] {
			if existing.ID == controlID {
				if control.Fecha.IsZero() {
					control.Fecha = existing.Fecha
				}
				control.ID = controlID
				control.PacienteID = pacienteID
				m.controles[pacienteID][i] = control
				copia := control
				return &copia, nil
			}
		}
	}
	return nil, fmt.Errorf("%w con ID %s", ErrControlNoEncontrado, controlID)
}

// DeleteControl elimina un control clínico puntual de un paciente activo en el mock.
func (m *MockPacienteRepository) DeleteControl(ctx context.Context, pacienteID, controlID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, err := m.getByIDLocked(pacienteID); err != nil {
		return err
	}
	if m.controles != nil {
		lista := m.controles[pacienteID]
		for i, existing := range lista {
			if existing.ID == controlID {
				copy(lista[i:], lista[i+1:])
				lista[len(lista)-1] = models.ControlClinico{}
				m.controles[pacienteID] = lista[:len(lista)-1]
				return nil
			}
		}
	}
	return fmt.Errorf("%w con ID %s", ErrControlNoEncontrado, controlID)
}

// Ping verifica disponibilidad en memoria respetando la cancelación del contexto.
func (m *MockPacienteRepository) Ping(ctx context.Context) error {
	if m == nil {
		return fmt.Errorf("repositorio mock no inicializado")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	return ctx.Err()
}
