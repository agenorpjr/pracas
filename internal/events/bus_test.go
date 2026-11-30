package events

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// newTestRedisHubs sobe um Redis em processo (miniredis) e cria duas
// instâncias independentes do hub, simulando duas réplicas da API.
func newTestRedisHubs(t *testing.T) (*EventHub, *EventHub) {
	t.Helper()

	mr := miniredis.RunT(t)
	url := "redis://" + mr.Addr() + "/0"

	ctx := context.Background()
	hubA, err := NewRedisEventHub(ctx, url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = hubA.Close() })

	hubB, err := NewRedisEventHub(ctx, url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = hubB.Close() })

	return hubA, hubB
}

func recvEvent(t *testing.T, ch chan *Event) *Event {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("timeout aguardando evento")
		return nil
	}
}

// TestRedisBusDeliversAcrossInstances é o aceite do 5.7: duas réplicas da API
// entregam o mesmo evento ao painel.
func TestRedisBusDeliversAcrossInstances(t *testing.T) {
	hubA, hubB := newTestRedisHubs(t)
	loja := uuid.New()

	chA := hubA.Subscribe(loja)
	defer hubA.Unsubscribe(loja, chA)
	chB := hubB.Subscribe(loja)
	defer hubB.Unsubscribe(loja, chB)

	ticketID := uuid.New()
	hubA.PublishEvent(loja, ticketID, uuid.New(), uuid.New(), "Praça 1", "A001", "CHAMADO", EventPracaChamada, nil, nil)

	evA := recvEvent(t, chA)
	evB := recvEvent(t, chB)

	require.Equal(t, uint64(1), evA.Seq)
	require.Equal(t, uint64(1), evB.Seq, "a outra instância deve receber o mesmo seq")
	require.Equal(t, ticketID, evA.TicketID)
	require.Equal(t, ticketID, evB.TicketID)
	require.Equal(t, EventPracaChamada, evB.Evento)
}

// TestRedisBusCurrentSeqIsGlobal garante que o ponto de corte do snapshot é
// lido do contador global, não de um cache local defasado.
func TestRedisBusCurrentSeqIsGlobal(t *testing.T) {
	hubA, hubB := newTestRedisHubs(t)
	loja := uuid.New()

	hubA.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A001", "CHAMADO", EventPracaChamada, nil, nil)
	hubA.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A002", "CHAMADO", EventPracaChamada, nil, nil)

	require.Equal(t, uint64(2), hubA.CurrentSeq(loja))
	require.Equal(t, uint64(2), hubB.CurrentSeq(loja), "instância sem eventos locais enxerga o seq global")
}

// TestRedisBusDoesNotDoubleDeliverOwnEvent garante que a instância que
// publicou não entrega o próprio evento duas vezes (entrega local + eco do
// pub/sub).
func TestRedisBusDoesNotDoubleDeliverOwnEvent(t *testing.T) {
	hubA, _ := newTestRedisHubs(t)
	loja := uuid.New()

	chA := hubA.Subscribe(loja)
	defer hubA.Unsubscribe(loja, chA)

	hubA.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A001", "CHAMADO", EventPracaChamada, nil, nil)

	first := recvEvent(t, chA)
	require.Equal(t, uint64(1), first.Seq)

	select {
	case dup := <-chA:
		t.Fatalf("evento entregue em duplicidade: %+v", dup)
	case <-time.After(300 * time.Millisecond):
		// Sem duplicata: correto.
	}
}

// TestRedisBusSeqIsMonotonicAcrossInstances verifica que o seq continua
// crescente mesmo alternando a instância publicadora.
func TestRedisBusSeqIsMonotonicAcrossInstances(t *testing.T) {
	hubA, hubB := newTestRedisHubs(t)
	loja := uuid.New()

	chB := hubB.Subscribe(loja)
	defer hubB.Unsubscribe(loja, chB)

	hubA.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A001", "CHAMADO", EventPracaChamada, nil, nil)
	hubB.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A002", "CHAMADO", EventPracaChamada, nil, nil)
	hubA.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A003", "CHAMADO", EventPracaChamada, nil, nil)

	// hubB recebe o próprio evento (seq 2) e os de hubA (seq 1 e 3).
	seen := map[uint64]bool{}
	for i := 0; i < 3; i++ {
		ev := recvEvent(t, chB)
		seen[ev.Seq] = true
	}
	require.True(t, seen[1] && seen[2] && seen[3], "seqs esperados: %v", seen)
	require.Equal(t, uint64(3), hubA.CurrentSeq(loja))
}

// TestRedisBusSeqKeyHasTTL garante que o contador por loja não fica no Redis
// para sempre: cada INCR renova o TTL da chave (5.46).
func TestRedisBusSeqKeyHasTTL(t *testing.T) {
	mr := miniredis.RunT(t)
	url := "redis://" + mr.Addr() + "/0"

	ctx := context.Background()
	hub, err := NewRedisEventHubWithSeqTTL(ctx, url, 90*time.Second)
	require.NoError(t, err)
	t.Cleanup(func() { _ = hub.Close() })

	loja := uuid.New()
	hub.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A001", "CHAMADO", EventPracaChamada, nil, nil)

	key := redisSeqKeyPrefix + loja.String()
	value, err := mr.Get(key)
	require.NoError(t, err)
	require.Equal(t, "1", value, "contador deve ser incrementado")

	ttl := mr.TTL(key)
	require.Greater(t, ttl, time.Duration(0), "chave de seq deve ter TTL")
	require.LessOrEqual(t, ttl, 90*time.Second, "TTL não pode exceder o configurado")
}

// TestRedisBusSeqKeyUsesDefaultTTL cobre o fallback quando nenhum TTL é
// informado (NewRedisEventHub).
func TestRedisBusSeqKeyUsesDefaultTTL(t *testing.T) {
	mr := miniredis.RunT(t)
	url := "redis://" + mr.Addr() + "/0"

	ctx := context.Background()
	hub, err := NewRedisEventHub(ctx, url)
	require.NoError(t, err)
	t.Cleanup(func() { _ = hub.Close() })

	loja := uuid.New()
	hub.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A001", "CHAMADO", EventPracaChamada, nil, nil)

	ttl := mr.TTL(redisSeqKeyPrefix + loja.String())
	require.Greater(t, ttl, time.Duration(0), "chave de seq deve ter TTL default")
	require.LessOrEqual(t, ttl, defaultSeqTTL)
}

// TestRedisBusRealRedis exercita o caminho real contra um Redis externo
// (ex.: o do stack de dev). Roda apenas quando TEST_REDIS_URL está definido.
func TestRedisBusRealRedis(t *testing.T) {
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		t.Skip("TEST_REDIS_URL não definido")
	}

	ctx := context.Background()
	hubA, err := NewRedisEventHub(ctx, url)
	require.NoError(t, err)
	defer hubA.Close()
	hubB, err := NewRedisEventHub(ctx, url)
	require.NoError(t, err)
	defer hubB.Close()

	loja := uuid.New()
	chB := hubB.Subscribe(loja)
	defer hubB.Unsubscribe(loja, chB)

	hubA.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A001", "CHAMADO", EventPracaChamada, nil, nil)

	ev := recvEvent(t, chB)
	require.Equal(t, EventPracaChamada, ev.Evento)
	require.GreaterOrEqual(t, ev.Seq, uint64(1))
	require.Equal(t, hubA.CurrentSeq(loja), hubB.CurrentSeq(loja))
}

// TestMemoryBusSingleInstance garante que o default (sem Redis) mantém o
// comportamento de instância única.
func TestMemoryBusSingleInstance(t *testing.T) {
	hub := NewEventHub()
	loja := uuid.New()

	ch := hub.Subscribe(loja)
	defer hub.Unsubscribe(loja, ch)

	hub.PublishEvent(loja, uuid.New(), uuid.New(), uuid.New(), "Praça 1", "A001", "CHAMADO", EventPracaChamada, nil, nil)

	ev := recvEvent(t, ch)
	require.Equal(t, uint64(1), ev.Seq)
	require.Equal(t, uint64(1), hub.CurrentSeq(loja))
	require.NoError(t, hub.Ping(context.Background()))
}
