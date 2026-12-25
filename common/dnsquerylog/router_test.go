package dnsquerylog

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// forwardRouter reports what the wrapped router is called with.
type forwardRouter struct {
	adapter.DNSRouter
	onCall func(ctx context.Context) error
}

func (r *forwardRouter) Exchange(ctx context.Context, message *dns.Msg, options adapter.DNSQueryOptions) (*dns.Msg, error) {
	err := r.onCall(ctx)
	if err != nil {
		return nil, err
	}
	return answer(message, "1.2.3.4"), nil
}

func (r *forwardRouter) ExchangeAsync(ctx context.Context, message *dns.Msg, options adapter.DNSQueryOptions, callback func(response *dns.Msg, err error)) {
	callback(r.Exchange(ctx, message, options))
}

func (r *forwardRouter) Lookup(ctx context.Context, domain string, options adapter.DNSQueryOptions) ([]netip.Addr, error) {
	err := r.onCall(ctx)
	if err != nil {
		return nil, err
	}
	return []netip.Addr{netip.MustParseAddr("1.2.3.4")}, nil
}

// callAll makes a query through every method of router that makes one.
func callAll(t *testing.T, ctx context.Context, router *Router) {
	t.Helper()
	message := new(dns.Msg)
	message.SetQuestion("nested.test.", dns.TypeA)
	_, err := router.Exchange(ctx, message, adapter.DNSQueryOptions{})
	require.NoError(t, err)
	var called bool
	router.ExchangeAsync(ctx, message, adapter.DNSQueryOptions{}, func(response *dns.Msg, err error) {
		called = true
		require.NoError(t, err)
		require.NotNil(t, response)
	})
	require.True(t, called)
	addresses, err := router.Lookup(ctx, "nested.test", adapter.DNSQueryOptions{})
	require.NoError(t, err)
	require.Len(t, addresses, 1)
}

// Without a store the router only forwards, with the context it was given.
func TestRouterWithoutStoreForwards(t *testing.T) {
	ctx := context.WithValue(context.Background(), recordContextKey{}, "not a record")
	var calls int
	router := NewRouter(&forwardRouter{onCall: func(callCtx context.Context) error {
		calls++
		require.Equal(t, ctx, callCtx)
		require.Nil(t, recordFromContext(callCtx))
		return nil
	}}, nil, nil)
	callAll(t, ctx, router)
	require.Equal(t, 3, calls)
	require.Zero(t, activeRecorders.Load())
}

// Without a store a query is recorded for its caller only, with the servers
// described, and queries made to answer it are left out.
func TestQueryWithoutStore(t *testing.T) {
	remote := &testTransport{tag: "remote", transportType: C.DNSTypeUDP}
	nested := &testTransport{tag: "nested", transportType: C.DNSTypeUDP}
	var router *Router
	inner := &forwardRouter{}
	var inQuery bool
	inner.onCall = func(ctx context.Context) error {
		message := new(dns.Msg)
		if inQuery {
			// A nested query: the hooks must not find the outer record.
			message.SetQuestion("nested.test.", dns.TypeA)
			Rule(ctx, 9, &testRule{action: &testAction{actionType: C.RuleActionTypeReject}})
			BeginUpstream(ctx, nested, message)(answer(message, "9.9.9.9"), nil)
			MarkOptimistic(ctx, nil)
			MarkRejected(ctx, nil)
			MarkStrategyRejected(ctx)
			return nil
		}
		inQuery = true
		require.Equal(t, int32(1), activeRecorders.Load())
		message.SetQuestion("outer.test.", dns.TypeA)
		Rule(ctx, 3, &testRule{action: &testAction{actionType: C.RuleActionTypeRoute}})
		finish := BeginUpstream(ctx, remote, message)
		callAll(t, ctx, router)
		finish(answer(message, "1.2.3.4"), nil)
		return nil
	}
	router = NewRouter(inner, nil, []option.DNSServerOptions{
		remoteServer(C.DNSTypeUDP, "remote", "192.0.2.1", 0, "dns-out"),
	})
	entry := router.Query(context.Background(), "outer.test.", dns.TypeA)
	require.Zero(t, activeRecorders.Load())
	require.Zero(t, entry.ID)
	require.Equal(t, MethodExchange, entry.Method)
	require.Equal(t, "outer.test", entry.Domain)
	require.Equal(t, "A", entry.QueryType)
	require.Equal(t, StatusUpstream, entry.Status)
	require.Equal(t, []string{"A 1.2.3.4"}, entry.Answers)
	require.False(t, entry.Cached)
	require.False(t, entry.Rejected)
	require.Len(t, entry.Rules, 1)
	require.Equal(t, 3, entry.Rules[0].Index)
	require.Len(t, entry.Upstreams, 1)
	require.Equal(t, "remote", entry.Upstreams[0].Server)
	require.Equal(t, "udp://192.0.2.1", entry.Upstreams[0].Address)
	require.Equal(t, "dns-out", entry.Upstreams[0].Detour)
}

// The count of recorders is given back however a query ends.
func TestQueryReleasesRecorder(t *testing.T) {
	inner := &forwardRouter{}
	router := NewRouter(inner, nil, nil)
	inner.onCall = func(context.Context) error { return errors.New("failed") }
	entry := router.Query(context.Background(), "failed.test", dns.TypeA)
	require.Equal(t, StatusError, entry.Status)
	require.Equal(t, "failed", entry.Error)
	require.Zero(t, activeRecorders.Load())

	ctx, cancel := context.WithCancel(context.Background())
	inner.onCall = func(ctx context.Context) error {
		cancel()
		<-ctx.Done()
		return ctx.Err()
	}
	entry = router.Query(ctx, "canceled.test", dns.TypeA)
	require.Equal(t, StatusError, entry.Status)
	require.Zero(t, activeRecorders.Load())

	inner.onCall = func(context.Context) error { panic("query") }
	require.Panics(t, func() { router.Query(context.Background(), "panic.test", dns.TypeA) })
	require.Zero(t, activeRecorders.Load())
}

// With a store the entry returned is the one stored, and queries made to
// answer it have their own.
func TestQueryWithStore(t *testing.T) {
	for _, memoryOnly := range []bool{true, false} {
		store := newTestStore(t, option.DNSQueryLogOptions{MemoryOnly: memoryOnly})
		addEntries(store, 3, "before")
		inner := &forwardRouter{}
		router := NewRouter(inner, store, nil)
		var nested bool
		inner.onCall = func(ctx context.Context) error {
			if !nested {
				nested = true
				callAll(t, ctx, router)
			}
			return nil
		}
		entry := router.Query(context.Background(), "outer.test", dns.TypeAAAA)
		require.Equal(t, uint64(7), entry.ID)
		require.Equal(t, []Entry{entry}, queryAll(t, store, Filter{Search: "outer.test"}))
		require.Len(t, queryAll(t, store, Filter{Search: "nested.test"}), 3)
		require.Len(t, queryAll(t, store, Filter{}), 7)
	}
}

// A query that ends after the store is closed still returns its entry, without
// an ID, as it is not in the log.
func TestQueryEndsAfterClose(t *testing.T) {
	directory := t.TempDir()
	store := newTestStore(t, option.DNSQueryLogOptions{Path: directory})
	remote := &testTransport{tag: "remote", transportType: C.DNSTypeUDP}
	router := NewRouter(&forwardRouter{onCall: func(ctx context.Context) error {
		message := new(dns.Msg)
		message.SetQuestion("closing.test.", dns.TypeA)
		finish := BeginUpstream(ctx, remote, message)
		require.NoError(t, store.Close())
		finish(answer(message, "1.2.3.4"), nil)
		return nil
	}}, store, nil)
	entry := router.Query(context.Background(), "closing.test", dns.TypeA)
	require.Zero(t, entry.ID)
	require.Equal(t, StatusUpstream, entry.Status)
	require.Equal(t, []string{"A 1.2.3.4"}, entry.Answers)
	require.Len(t, entry.Upstreams, 1)
	require.Empty(t, queryAll(t, newTestStore(t, option.DNSQueryLogOptions{Path: directory}), Filter{}))
}

// The IDs returned while the store closes are exactly those of the entries
// written.
func TestQueryWhileClosing(t *testing.T) {
	for range 20 {
		directory := t.TempDir()
		store := newTestStore(t, option.DNSQueryLogOptions{Path: directory})
		router := NewRouter(&forwardRouter{onCall: func(context.Context) error { return nil }}, store, nil)
		var (
			group  sync.WaitGroup
			access sync.Mutex
			ids    []uint64
		)
		running := make(chan struct{}, 8)
		for range 8 {
			group.Go(func() {
				for i := range 200 {
					entry := router.Query(context.Background(), "closing.test", dns.TypeA)
					if i == 0 {
						running <- struct{}{}
					}
					if entry.ID == 0 {
						return
					}
					access.Lock()
					ids = append(ids, entry.ID)
					access.Unlock()
				}
			})
		}
		<-running
		require.NoError(t, store.Close())
		group.Wait()
		var written []uint64
		for _, entry := range queryAll(t, newTestStore(t, option.DNSQueryLogOptions{Path: directory}), Filter{}) {
			written = append(written, entry.ID)
		}
		slices.Sort(ids)
		slices.Sort(written)
		require.Equal(t, ids, written)
	}
}
