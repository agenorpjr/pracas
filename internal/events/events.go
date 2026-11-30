package events

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"sync/atomic"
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
	// Seq é o número de sequência monotônico por loja. É atribuído pelo
	// EventHub no momento da publicação, sempre após o commit da transação.
	// O cliente descarta eventos com seq <= último seq aplicado e
	// ressincroniza quando detecta um salto (gap).
	Seq           uint64     `json:"seq"`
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

// EventHub gerencia a distribuição de eventos por loja.
//
// A atribuição do seq e a difusão entre instâncias são delegadas ao Bus. O
// hub mantém apenas o registro dos assinantes locais e faz o fan-out para
// eles. Com o MemoryBus (default) o comportamento é de instância única; com
// o RedisBus, múltiplas réplicas entregam o mesmo evento ao painel.
type EventHub struct {
	mu          sync.RWMutex
	subscribers map[uuid.UUID]map[chan *Event]bool
	bus         Bus
}

// NewEventHub cria um hub de eventos de instância única (bus in-memory).
func NewEventHub() *EventHub {
	h := &EventHub{
		subscribers: make(map[uuid.UUID]map[chan *Event]bool),
	}
	h.bus = newMemoryBus(h.fanout)
	return h
}

// NewRedisEventHub cria um hub de eventos distribuído via Redis pub/sub.
// Múltiplas réplicas da API passam a entregar o mesmo evento ao painel,
// mantendo o seq monotônico por loja (contador atômico no Redis).
func NewRedisEventHub(ctx context.Context, redisURL string) (*EventHub, error) {
	return NewRedisEventHubWithSeqTTL(ctx, redisURL, 0)
}

// NewRedisEventHubWithSeqTTL é igual a NewRedisEventHub, mas define o TTL das
// chaves de seq por loja (renovado a cada evento). TTL <= 0 usa o default.
func NewRedisEventHubWithSeqTTL(ctx context.Context, redisURL string, seqTTL time.Duration) (*EventHub, error) {
	h := &EventHub{
		subscribers: make(map[uuid.UUID]map[chan *Event]bool),
	}
	bus, err := newRedisBus(ctx, redisURL, seqTTL, h.fanout)
	if err != nil {
		return nil, err
	}
	h.bus = bus
	return h, nil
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

// Unsubscribe remove um canal da lista de subscritores.
//
// O canal NÃO é fechado aqui. Fechar o canal a partir do hub permitiria
// "send on closed channel" em Publish. O encerramento do stream é sinalizado
// exclusivamente por SSEClient.Done, fechado uma única vez por closeDone.
func (h *EventHub) Unsubscribe(lojaID uuid.UUID, ch chan *Event) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if subs, ok := h.subscribers[lojaID]; ok {
		delete(subs, ch)
		if len(subs) == 0 {
			delete(h.subscribers, lojaID)
		}
	}
}

// CurrentSeq retorna o último seq publicado para a loja.
//
// Usado pelo handler do stream para capturar o ponto de corte do snapshot:
// todo evento com seq <= CurrentSeq já está refletido nas leituras feitas
// depois desta chamada (commit -> publish -> leitura).
func (h *EventHub) CurrentSeq(lojaID uuid.UUID) uint64 {
	return h.bus.CurrentSeq(lojaID)
}

// Publish publica um evento para todos os subscritores de uma loja.
//
// O seq é atribuído pelo Bus (contador local ou INCR no Redis) e a entrega
// aos assinantes locais é feita por fanout, que é o DeliverFunc injetado no
// Bus. Erros de distribuição são registrados; o evento local já foi entregue
// quando possível.
func (h *EventHub) Publish(lojaID uuid.UUID, event *Event) {
	if err := h.bus.Publish(context.Background(), lojaID, event); err != nil {
		log.Error().Err(err).Str("loja_id", lojaID.String()).Msg("Failed to publish event")
	}
}

// fanout entrega o evento aos assinantes locais da loja. A cópia da lista de
// assinantes é feita sob RLock e o envio ocorre fora do lock, de modo que
// Subscribe/Unsubscribe concorrentes não corrompem a iteração.
func (h *EventHub) fanout(lojaID uuid.UUID, event *Event) {
	h.mu.RLock()
	subs := make([]chan *Event, 0, len(h.subscribers[lojaID]))
	for ch := range h.subscribers[lojaID] {
		subs = append(subs, ch)
	}
	h.mu.RUnlock()

	for _, ch := range subs {
		select {
		case ch <- event:
		default:
			// Canal cheio: descartar para não bloquear. O salto no seq
			// permite ao cliente detectar o gap e ressincronizar.
			log.Warn().
				Str("loja_id", lojaID.String()).
				Uint64("seq", event.Seq).
				Msg("Event channel full, dropping event")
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

// Ping verifica a saúde do backend de distribuição de eventos.
func (h *EventHub) Ping(ctx context.Context) error {
	return h.bus.Ping(ctx)
}

// Close libera os recursos do bus (fecha a assinatura Redis, se houver).
func (h *EventHub) Close() error {
	return h.bus.Close()
}

// SSEClient representa um cliente SSE conectado.
//
// lastEventNano é acessado atomicamente (escrita pelo handler do stream,
// leitura pela rotina de cleanup). closeOnce garante que Done seja fechado
// exatamente uma vez, mesmo com RemoveClient e cleanup concorrentes.
type SSEClient struct {
	LojaID  uuid.UUID
	Channel chan *Event
	Done    chan struct{}

	lastEventNano atomic.Int64
	closeOnce     sync.Once
}

// Touch registra atividade do cliente (evento entregue ou heartbeat).
func (c *SSEClient) Touch() {
	c.lastEventNano.Store(time.Now().UnixNano())
}

// LastEvent retorna o instante da última atividade registrada.
func (c *SSEClient) LastEvent() time.Time {
	return time.Unix(0, c.lastEventNano.Load())
}

// closeDone fecha Done no máximo uma vez.
func (c *SSEClient) closeDone() {
	c.closeOnce.Do(func() { close(c.Done) })
}

// SSEHubOptions permite ajustar os intervalos do hub (usado em testes).
// Valores zero recebem os defaults de produção.
type SSEHubOptions struct {
	CleanupInterval time.Duration
	IdleTimeout     time.Duration
}

const (
	defaultCleanupInterval = 30 * time.Second
	defaultIdleTimeout     = 2 * time.Minute
)

// SSEHub gerencia conexões SSE ativas
type SSEHub struct {
	mu              sync.RWMutex
	clients         map[uuid.UUID]map[*SSEClient]bool
	eventHub        *EventHub
	cleanupInterval time.Duration
	idleTimeout     time.Duration
	stop            chan struct{}
	stopOnce        sync.Once
}

// NewSSEHub cria um novo hub SSE com os intervalos padrão.
func NewSSEHub(eventHub *EventHub) *SSEHub {
	return NewSSEHubWithOptions(eventHub, SSEHubOptions{})
}

// NewSSEHubWithOptions cria um hub SSE com intervalos configuráveis.
func NewSSEHubWithOptions(eventHub *EventHub, opts SSEHubOptions) *SSEHub {
	if opts.CleanupInterval <= 0 {
		opts.CleanupInterval = defaultCleanupInterval
	}
	if opts.IdleTimeout <= 0 {
		opts.IdleTimeout = defaultIdleTimeout
	}

	hub := &SSEHub{
		clients:         make(map[uuid.UUID]map[*SSEClient]bool),
		eventHub:        eventHub,
		cleanupInterval: opts.CleanupInterval,
		idleTimeout:     opts.IdleTimeout,
		stop:            make(chan struct{}),
	}
	go hub.cleanupRoutine()
	return hub
}

// Close encerra a rotina de cleanup. Idempotente.
func (h *SSEHub) Close() {
	h.stopOnce.Do(func() { close(h.stop) })
}

// AddClient adiciona um novo cliente SSE
func (h *SSEHub) AddClient(lojaID uuid.UUID) *SSEClient {
	client := &SSEClient{
		LojaID:  lojaID,
		Channel: h.eventHub.Subscribe(lojaID),
		Done:    make(chan struct{}),
	}
	client.Touch()

	h.mu.Lock()
	if h.clients[lojaID] == nil {
		h.clients[lojaID] = make(map[*SSEClient]bool)
	}
	h.clients[lojaID][client] = true
	h.mu.Unlock()

	return client
}

// RemoveClient remove um cliente SSE. Idempotente.
func (h *SSEHub) RemoveClient(client *SSEClient) {
	h.removeClient(client)
}

// removeClient é o caminho único e idempotente de remoção, usado tanto pelo
// handler do stream quanto pela rotina de cleanup. Não fecha o canal de
// eventos (o hub nunca o fecha) e fecha Done no máximo uma vez.
func (h *SSEHub) removeClient(client *SSEClient) {
	h.mu.Lock()
	if clients, ok := h.clients[client.LojaID]; ok {
		if _, exists := clients[client]; exists {
			delete(clients, client)
			if len(clients) == 0 {
				delete(h.clients, client.LojaID)
			}
		}
	}
	h.mu.Unlock()

	h.eventHub.Unsubscribe(client.LojaID, client.Channel)
	client.closeDone()
}

// cleanupRoutine remove clientes inativos periodicamente
func (h *SSEHub) cleanupRoutine() {
	ticker := time.NewTicker(h.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-h.stop:
			return
		case <-ticker.C:
			h.cleanupIdle()
		}
	}
}

// cleanupIdle coleta os clientes ociosos sob RLock e os remove pelo caminho
// idempotente, fora do lock.
func (h *SSEHub) cleanupIdle() {
	now := time.Now()

	var idle []*SSEClient
	h.mu.RLock()
	for _, clients := range h.clients {
		for client := range clients {
			if now.Sub(client.LastEvent()) > h.idleTimeout {
				idle = append(idle, client)
			}
		}
	}
	h.mu.RUnlock()

	for _, client := range idle {
		h.removeClient(client)
	}
}

// GetClientCount retorna o número de clientes conectados para uma loja
func (h *SSEHub) GetClientCount(lojaID uuid.UUID) int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients[lojaID])
}

// EventToSSE converte um evento para formato SSE, incluindo o id de
// sequência para que o cliente possa descartar duplicatas e detectar gaps.
func EventToSSE(event *Event) (string, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return "", err
	}
	return "id: " + strconv.FormatUint(event.Seq, 10) + "\ndata: " + string(data) + "\n\n", nil
}

// HeartbeatEvent cria um evento de heartbeat
func HeartbeatEvent() string {
	return ": heartbeat\n\n"
}

// InitialStateEvent cria um evento com o estado inicial.
//
// O id do frame é o seq do snapshot: o cliente usa esse valor como ponto de
// corte e descarta qualquer evento com seq <= snapshotSeq.
func InitialStateEvent(seq uint64, data interface{}) (string, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	return "id: " + strconv.FormatUint(seq, 10) + "\nevent: initial\ndata: " + string(jsonData) + "\n\n", nil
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
