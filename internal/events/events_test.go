package events

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func publishN(hub *EventHub, lojaID uuid.UUID, n int) {
	for i := 0; i < n; i++ {
		hub.PublishEvent(lojaID, uuid.Nil, uuid.Nil, uuid.Nil, "", "A001", "CHAMADO", EventPracaChamada, nil, nil)
	}
}

func TestPublishAssignsMonotonicSeqPerLoja(t *testing.T) {
	hub := NewEventHub()
	lojaA, lojaB := uuid.New(), uuid.New()

	chA := hub.Subscribe(lojaA)
	defer hub.Unsubscribe(lojaA, chA)
	chB := hub.Subscribe(lojaB)
	defer hub.Unsubscribe(lojaB, chB)

	publishN(hub, lojaA, 5)
	publishN(hub, lojaB, 1)

	require.Equal(t, uint64(5), hub.CurrentSeq(lojaA))
	require.Equal(t, uint64(1), hub.CurrentSeq(lojaB))

	for want := uint64(1); want <= 5; want++ {
		ev := <-chA
		require.Equal(t, want, ev.Seq, "seq deve ser estritamente crescente por loja")
	}

	evB := <-chB
	require.Equal(t, uint64(1), evB.Seq, "contador é independente por loja")
}

func TestPublishConcurrentAssignsUniqueContiguousSeq(t *testing.T) {
	hub := NewEventHub()
	loja := uuid.New()

	ch := hub.Subscribe(loja)
	defer hub.Unsubscribe(loja, ch)

	const n = 100 // igual à capacidade do buffer: nenhum evento é descartado

	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hub.PublishEvent(loja, uuid.Nil, uuid.Nil, uuid.Nil, "", "A001", "CHAMADO", EventPracaChamada, nil, nil)
		}()
	}
	wg.Wait()

	require.Equal(t, uint64(n), hub.CurrentSeq(loja))

	seen := make(map[uint64]bool, n)
	for i := 0; i < n; i++ {
		ev := <-ch
		require.False(t, seen[ev.Seq], "seq duplicado: %d", ev.Seq)
		seen[ev.Seq] = true
	}
	require.Len(t, seen, n)
	for want := uint64(1); want <= n; want++ {
		require.True(t, seen[want], "seq %d ausente", want)
	}
}

func TestPublishDoesNotBlockWhenChannelFull(t *testing.T) {
	hub := NewEventHub()
	loja := uuid.New()

	ch := hub.Subscribe(loja)
	defer hub.Unsubscribe(loja, ch)

	done := make(chan struct{})
	go func() {
		defer close(done)
		publishN(hub, loja, 150)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish bloqueou com canal cheio")
	}

	require.Equal(t, uint64(150), hub.CurrentSeq(loja), "seq avança mesmo com descarte")
	require.Len(t, ch, 100, "buffer deve permanecer na capacidade máxima")
}

func TestUnsubscribeDoesNotCloseChannel(t *testing.T) {
	hub := NewEventHub()
	loja := uuid.New()

	ch := hub.Subscribe(loja)
	hub.Unsubscribe(loja, ch)

	require.NotPanics(t, func() {
		publishN(hub, loja, 1)
	}, "Publish não pode enviar em canal fechado")

	select {
	case ev := <-ch:
		t.Fatalf("canal não deveria receber após Unsubscribe: %+v", ev)
	default:
		// Canal aberto e vazio: correto.
	}
}

func TestRemoveClientIsIdempotent(t *testing.T) {
	hub := NewEventHub()
	sse := NewSSEHub(hub)
	defer sse.Close()

	loja := uuid.New()
	client := sse.AddClient(loja)
	require.Equal(t, 1, sse.GetClientCount(loja))

	require.NotPanics(t, func() {
		sse.RemoveClient(client)
		sse.RemoveClient(client)
	}, "remoção deve ser idempotente")

	require.Equal(t, 0, sse.GetClientCount(loja))

	select {
	case <-client.Done:
	default:
		t.Fatal("Done deveria estar fechado após RemoveClient")
	}
}

func TestCleanupRemovesIdleClient(t *testing.T) {
	hub := NewEventHub()
	sse := NewSSEHubWithOptions(hub, SSEHubOptions{
		CleanupInterval: 5 * time.Millisecond,
		IdleTimeout:     20 * time.Millisecond,
	})
	defer sse.Close()

	loja := uuid.New()
	client := sse.AddClient(loja)

	require.Eventually(t, func() bool {
		return sse.GetClientCount(loja) == 0
	}, 2*time.Second, 5*time.Millisecond, "cliente ocioso deveria ser removido")

	select {
	case <-client.Done:
	default:
		t.Fatal("Done deveria estar fechado pelo cleanup")
	}
}

func TestCleanupKeepsActiveClient(t *testing.T) {
	hub := NewEventHub()
	sse := NewSSEHubWithOptions(hub, SSEHubOptions{
		CleanupInterval: 5 * time.Millisecond,
		IdleTimeout:     50 * time.Millisecond,
	})
	defer sse.Close()

	loja := uuid.New()
	client := sse.AddClient(loja)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				client.Touch()
			}
		}
	}()

	require.Never(t, func() bool {
		return sse.GetClientCount(loja) == 0
	}, 200*time.Millisecond, 5*time.Millisecond, "cliente ativo não deve ser removido")

	close(stop)
	wg.Wait()
}

func TestEventToSSEIncludesID(t *testing.T) {
	ev := &Event{Seq: 42, Evento: EventPracaChamada}

	frame, err := EventToSSE(ev)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(frame, "id: 42\ndata: "), "frame: %q", frame)
	require.True(t, strings.HasSuffix(frame, "\n\n"))
}

func TestInitialStateEventIncludesID(t *testing.T) {
	frame, err := InitialStateEvent(7, map[string]any{"seq": 7})
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(frame, "id: 7\n"), "frame: %q", frame)
	require.Contains(t, frame, "event: initial\n")
	require.True(t, strings.HasSuffix(frame, "\n\n"))
}

// TestConcurrentPublishAndUnsubscribe exercita o caminho que antes iterava o
// mapa compartilhado fora do lock. Deve rodar com -race.
func TestConcurrentPublishAndUnsubscribe(t *testing.T) {
	hub := NewEventHub()
	loja := uuid.New()

	const (
		workers    = 4
		iterations = 500
	)

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				hub.PublishEvent(loja, uuid.Nil, uuid.Nil, uuid.Nil, "", "A001", "CHAMADO", EventPracaChamada, nil, nil)
			}
		}()
	}

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < iterations; j++ {
				ch := hub.Subscribe(loja)
				hub.Unsubscribe(loja, ch)
			}
		}()
	}

	wg.Wait()

	require.Equal(t, uint64(workers*iterations), hub.CurrentSeq(loja))
}
