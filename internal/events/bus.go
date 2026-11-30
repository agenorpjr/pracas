package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"
)

// DeliverFunc entrega um evento já sequenciado aos assinantes locais da
// instância. É chamado pelo Bus tanto para eventos publicados localmente
// quanto para eventos recebidos de outras instâncias.
type DeliverFunc func(lojaID uuid.UUID, event *Event)

// Bus atribui o seq monotônico por loja e distribui eventos entre instâncias.
//
// A implementação in-memory (MemoryBus) mantém o comportamento de instância
// única. A implementação Redis (RedisBus) permite que múltiplas réplicas da
// API entreguem o mesmo evento ao painel: o seq é atribuído por um contador
// atômico no Redis (INCR) e o evento é difundido por pub/sub.
type Bus interface {
	// Publish atribui o seq e entrega o evento a todas as instâncias.
	Publish(ctx context.Context, lojaID uuid.UUID, event *Event) error
	// CurrentSeq retorna o último seq atribuído à loja.
	CurrentSeq(lojaID uuid.UUID) uint64
	// Ping verifica a saúde do backend de distribuição (no-op em memória).
	Ping(ctx context.Context) error
	// Close libera os recursos do bus.
	Close() error
}

// ---------------------------------------------------------------------------
// MemoryBus — instância única (default quando REDIS_URL não é definido)
// ---------------------------------------------------------------------------

type memoryBus struct {
	mu      sync.Mutex
	seq     map[uuid.UUID]uint64
	deliver DeliverFunc
}

func newMemoryBus(deliver DeliverFunc) *memoryBus {
	return &memoryBus{
		seq:     make(map[uuid.UUID]uint64),
		deliver: deliver,
	}
}

func (b *memoryBus) Publish(_ context.Context, lojaID uuid.UUID, event *Event) error {
	b.mu.Lock()
	b.seq[lojaID]++
	event.Seq = b.seq[lojaID]
	b.mu.Unlock()

	b.deliver(lojaID, event)
	return nil
}

func (b *memoryBus) CurrentSeq(lojaID uuid.UUID) uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seq[lojaID]
}

func (b *memoryBus) Ping(context.Context) error { return nil }

func (b *memoryBus) Close() error { return nil }

// ---------------------------------------------------------------------------
// RedisBus — múltiplas instâncias
// ---------------------------------------------------------------------------

const (
	// redisEventsChannel é o canal único de pub/sub. Cada instância recebe
	// todos os eventos e faz fan-out apenas para os assinantes locais da loja.
	redisEventsChannel = "chamada_pracas:sse:events"
	// redisSeqKeyPrefix prefixa o contador atômico por loja (INCR).
	redisSeqKeyPrefix = "chamada_pracas:sse:seq:"
	// defaultSeqTTL é o TTL aplicado ao contador de seq de cada loja. Sem ele,
	// uma chave por loja ficaria no Redis para sempre (vazamento lento). O TTL
	// é renovado a cada evento (sliding), então só expira em lojas ociosas.
	defaultSeqTTL = 24 * time.Hour
)

// incrSeqScript incrementa o contador e renova o TTL na mesma operação
// atômica, evitando uma janela em que a chave exista sem expiração.
var incrSeqScript = redis.NewScript(`
local seq = redis.call('INCR', KEYS[1])
redis.call('PEXPIRE', KEYS[1], ARGV[1])
return seq
`)

// redisEnvelope é o payload publicado no canal. Origin identifica a instância
// publicadora para que ela não entregue o próprio evento duas vezes (uma pela
// entrega local imediata e outra pela mensagem devolvida pelo pub/sub).
type redisEnvelope struct {
	Origin string `json:"origin"`
	Event  *Event `json:"event"`
}

type redisBus struct {
	client  *redis.Client
	pubsub  *redis.PubSub
	deliver DeliverFunc
	origin  string
	seqTTL  time.Duration

	mu  sync.Mutex
	seq map[uuid.UUID]uint64

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// newRedisBus conecta ao Redis, confirma a assinatura do canal e inicia a
// rotina de escuta. A assinatura é confirmada antes do retorno para que
// nenhum evento publicado logo após a criação seja perdido.
func newRedisBus(ctx context.Context, redisURL string, seqTTL time.Duration, deliver DeliverFunc) (*redisBus, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	if seqTTL <= 0 {
		seqTTL = defaultSeqTTL
	}

	client := redis.NewClient(opts)

	pingCtx, cancelPing := context.WithTimeout(ctx, 5*time.Second)
	defer cancelPing()
	if err := client.Ping(pingCtx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis ping: %w", err)
	}

	subCtx, cancel := context.WithCancel(context.Background())
	pubsub := client.Subscribe(subCtx, redisEventsChannel)
	// Receive bloqueia até a confirmação da assinatura (ou erro).
	if _, err := pubsub.Receive(subCtx); err != nil {
		cancel()
		_ = pubsub.Close()
		_ = client.Close()
		return nil, fmt.Errorf("redis subscribe: %w", err)
	}

	b := &redisBus{
		client:  client,
		pubsub:  pubsub,
		deliver: deliver,
		origin:  uuid.NewString(),
		seqTTL:  seqTTL,
		seq:     make(map[uuid.UUID]uint64),
		cancel:  cancel,
	}

	b.wg.Add(1)
	go b.listen(subCtx)

	return b, nil
}

func (b *redisBus) listen(ctx context.Context) {
	defer b.wg.Done()

	ch := b.pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var env redisEnvelope
			if err := json.Unmarshal([]byte(msg.Payload), &env); err != nil {
				log.Warn().Err(err).Msg("Invalid SSE bus message")
				continue
			}
			if env.Event == nil || env.Origin == b.origin {
				// Evento próprio: já entregue localmente em Publish.
				continue
			}
			b.observeSeq(env.Event.LojaID, env.Event.Seq)
			b.deliver(env.Event.LojaID, env.Event)
		}
	}
}

func (b *redisBus) Publish(ctx context.Context, lojaID uuid.UUID, event *Event) error {
	// INCR + PEXPIRE atômicos: o contador por loja nunca fica sem TTL.
	seq, err := incrSeqScript.Run(ctx, b.client,
		[]string{redisSeqKeyPrefix + lojaID.String()},
		b.seqTTL.Milliseconds(),
	).Int64()
	if err != nil {
		return fmt.Errorf("redis incr: %w", err)
	}
	event.Seq = uint64(seq)
	b.observeSeq(lojaID, event.Seq)

	payload, err := json.Marshal(redisEnvelope{Origin: b.origin, Event: event})
	if err != nil {
		return fmt.Errorf("marshal event: %w", err)
	}

	// Entrega local imediata: garante que a instância que publicou não dependa
	// do round-trip do pub/sub (e continue funcionando se o fan-out remoto
	// falhar). O listener ignora a própria origem, evitando duplicidade.
	b.deliver(lojaID, event)

	if err := b.client.Publish(ctx, redisEventsChannel, payload).Err(); err != nil {
		return fmt.Errorf("redis publish: %w", err)
	}
	return nil
}

// CurrentSeq lê o contador global no Redis. Um cache local é mantido como
// fallback para indisponibilidade momentânea. O valor retornado é sempre o
// ponto de corte do snapshot: nunca pode ser maior que o seq real, por isso
// o cache (que pode ficar atrasado) é seguro como fallback.
func (b *redisBus) CurrentSeq(lojaID uuid.UUID) uint64 {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	val, err := b.client.Get(ctx, redisSeqKeyPrefix+lojaID.String()).Uint64()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return 0
		}
		log.Warn().Err(err).Str("loja_id", lojaID.String()).Msg("Failed to read SSE seq from Redis, using cache")
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.seq[lojaID]
	}

	b.observeSeq(lojaID, val)
	return val
}

func (b *redisBus) observeSeq(lojaID uuid.UUID, seq uint64) {
	b.mu.Lock()
	if seq > b.seq[lojaID] {
		b.seq[lojaID] = seq
	}
	b.mu.Unlock()
}

func (b *redisBus) Ping(ctx context.Context) error {
	return b.client.Ping(ctx).Err()
}

func (b *redisBus) Close() error {
	b.cancel()
	b.wg.Wait()
	_ = b.pubsub.Close()
	return b.client.Close()
}
