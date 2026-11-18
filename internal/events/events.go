package events

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

// EventType representa o tipo de evento
type EventType string

const (
	EventPracaChamada     EventType = "PRACA_CHAMADA"
	EventPracaRechamada   EventType = "PRACA_RECHAMADA"
	EventPracaRetirada    EventType = "PRACA_RETIRADA"
	EventTicketFinalizado EventType = "TICKET_FINALIZADO"
	// EventTicketCancelado é publicado uma única vez por ticket, após o commit
	// do cancelamento. Carrega ticket_id e loja_id; praca_id e ticket_praca_id
	// são UUIDs zero, pois o cancelamento atinge o ticket inteiro.
	EventTicketCancelado EventType = "TICKET_CANCELADO"
)

// Event representa um evento do sistema
type Event struct {
	Evento        EventType  `json:"evento"`
	LojaID        uuid.UUID  `json:"loja_id"`
	TicketID      uuid.UUID  `json:"ticket_id"`
	TicketPracaID uuid.UUID  `json:"ticket_praca_id"`
	PracaID       uuid.UUID  `json:"praca_id"`
	PracaNome     string     `json:"praca_nome"`
	NumeroSenha   string     `json:"numero_senha"`
	Status        string     `json:"status"`
	ChamadoEm     *time.Time `json:"chamado_em,omitempty"`
	RechamadoEm   *time.Time `json:"rechamado_em,omitempty"`
	Timestamp     time.Time  `json:"timestamp"`
}

// EventHub gerencia a distribuição de eventos por loja
type EventHub struct {
	mu          sync.RWMutex
	subscribers map[uuid.UUID]map[chan *Event]bool
}

// NewEventHub cria um novo hub de eventos
func NewEventHub() *EventHub {
	return &EventHub{
		subscribers: make(map[uuid.UUID]map[chan *Event]bool),
	}
}

// Subscribe registra um canal para receber eventos de uma loja específica
func (h *EventHub) Subscribe(lojaID uuid.UUID) chan *Event {
	h.mu.Lock()
	defer h.mu.Unlock()

	ch := make(chan *Event, 100) // buffer para evitar bloqueio
	if h.subscribers[lojaID] == nil {
		h.subscribers[lojaID] = make(map[chan *Event]bool)
	}
	h.subscribers[lojaID][ch] = true
	return ch
}

// Unsubscribe remove um canal da lista de subscritores
func (h *EventHub) Unsubscribe(lojaID uuid.UUID, ch chan *Event) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if subs, ok := h.subscribers[lojaID]; ok {
		delete(subs, ch)
		close(ch)
		if len(subs) == 0 {
			delete(h.subscribers, lojaID)
		}
	}
}

// Publish publica um evento para todos os subscritores de uma loja
func (h *EventHub) Publish(lojaID uuid.UUID, event *Event) {
	h.mu.RLock()
	subs := h.subscribers[lojaID]
	h.mu.RUnlock()

	for ch := range subs {
		select {
		case ch <- event:
		default:
			// Canal cheio, descartar evento para não bloquear
			log.Warn().Str("loja_id", lojaID.String()).Msg("Event channel full, dropping event")
		}
	}
}

// PublishEvent cria e publica um evento
func (h *EventHub) PublishEvent(lojaID, ticketID, ticketPracaID, pracaID uuid.UUID, pracaNome, numeroSenha, status string, eventType EventType, chamadoEm, rechamadoEm *time.Time) {
	event := &Event{
		Evento:        eventType,
		LojaID:        lojaID,
		TicketID:      ticketID,
		TicketPracaID: ticketPracaID,
		PracaID:       pracaID,
		PracaNome:     pracaNome,
		NumeroSenha:   numeroSenha,
		Status:        status,
		ChamadoEm:     chamadoEm,
		RechamadoEm:   rechamadoEm,
		Timestamp:     time.Now(),
	}
	h.Publish(lojaID, event)
}

// SSEClient representa um cliente SSE conectado
type SSEClient struct {
	LojaID    uuid.UUID
	Channel   chan *Event
	Done      chan struct{}
	LastEvent time.Time
}

// SSEHub gerencia conexões SSE ativas
type SSEHub struct {
	mu       sync.RWMutex
	clients  map[uuid.UUID]map[*SSEClient]bool
	eventHub *EventHub
}

// NewSSEHub cria um novo hub SSE
func NewSSEHub(eventHub *EventHub) *SSEHub {
	hub := &SSEHub{
		clients:  make(map[uuid.UUID]map[*SSEClient]bool),
		eventHub: eventHub,
	}
	go hub.cleanupRoutine()
	return hub
}

// AddClient adiciona um novo cliente SSE
func (h *SSEHub) AddClient(lojaID uuid.UUID) *SSEClient {
	client := &SSEClient{
		LojaID:    lojaID,
		Channel:   h.eventHub.Subscribe(lojaID),
		Done:      make(chan struct{}),
		LastEvent: time.Now(),
	}

	h.mu.Lock()
	if h.clients[lojaID] == nil {
		h.clients[lojaID] = make(map[*SSEClient]bool)
	}
	h.clients[lojaID][client] = true
	h.mu.Unlock()

	return client
}

// RemoveClient remove um cliente SSE
func (h *SSEHub) RemoveClient(client *SSEClient) {
	h.mu.Lock()
	if clients, ok := h.clients[client.LojaID]; ok {
		delete(clients, client)
		if len(clients) == 0 {
			delete(h.clients, client.LojaID)
		}
	}
	h.mu.Unlock()

	h.eventHub.Unsubscribe(client.LojaID, client.Channel)
	close(client.Done)
}

// cleanupRoutine remove clientes inativos periodicamente
func (h *SSEHub) cleanupRoutine() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		h.mu.Lock()
		now := time.Now()
		for lojaID, clients := range h.clients {
			for client := range clients {
				// Se o cliente não recebeu eventos por mais de 2 minutos, considerar desconectado
				if now.Sub(client.LastEvent) > 2*time.Minute {
					h.eventHub.Unsubscribe(lojaID, client.Channel)
					close(client.Done)
					delete(clients, client)
				}
			}
			if len(clients) == 0 {
				delete(h.clients, lojaID)
			}
		}
		h.mu.Unlock()
	}
}

// GetClientCount retorna o número de clientes conectados para uma loja
func (h *SSEHub) GetClientCount(lojaID uuid.UUID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients[lojaID])
}

// EventToSSE converte um evento para formato SSE
func EventToSSE(event *Event) (string, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return "", err
	}
	return "data: " + string(data) + "\n\n", nil
}

// HeartbeatEvent cria um evento de heartbeat
func HeartbeatEvent() string {
	return ": heartbeat\n\n"
}

// InitialStateEvent cria um evento com o estado inicial
func InitialStateEvent(data interface{}) (string, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return "event: initial\ndata: " + string(jsonData) + "\n\n", nil
}

// ContextWithSSEClient adiciona o cliente SSE ao contexto
type sseClientKey struct{}

func ContextWithSSEClient(ctx context.Context, client *SSEClient) context.Context {
	return context.WithValue(ctx, sseClientKey{}, client)
}

// SSEClientFromContext obtém o cliente SSE do contexto
func SSEClientFromContext(ctx context.Context) (*SSEClient, bool) {
	client, ok := ctx.Value(sseClientKey{}).(*SSEClient)
	return client, ok
}
