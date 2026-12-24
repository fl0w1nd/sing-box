package dnsquerylog

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/miekg/dns"
)

var _ adapter.DNSRouter = (*Router)(nil)

// Router records the queries of the DNS router it wraps in the store. Without
// a store, only the queries made with Query are recorded.
type Router struct {
	adapter.DNSRouter
	store   *Store
	servers serverTable
}

// NewRouter wraps router. store is nil when the query log is disabled;
// otherwise it must not be started yet.
func NewRouter(router adapter.DNSRouter, store *Store, servers []option.DNSServerOptions) *Router {
	table := newServerTable(servers)
	if store != nil {
		// Background queries are recorded without the router.
		store.servers = table
	}
	return &Router{DNSRouter: router, store: store, servers: table}
}

// Query exchanges a query as one of a client without an inbound, and returns
// its entry. The entry is in the store too, with the same ID, or has no ID
// when there is no store or it is closed.
func (r *Router) Query(ctx context.Context, domain string, queryType uint16) Entry {
	activeRecorders.Add(1)
	defer activeRecorders.Add(-1)
	message := new(dns.Msg)
	message.SetQuestion(dns.Fqdn(domain), queryType)
	ctx, rec := beginRecord(ctx, r.store, r.servers, MethodExchange, domain, dns.Type(queryType).String())
	response, err := r.DNSRouter.Exchange(ctx, message, adapter.DNSQueryOptions{})
	return rec.finish(response, nil, err)
}

func (r *Router) Exchange(ctx context.Context, message *dns.Msg, options adapter.DNSQueryOptions) (*dns.Msg, error) {
	if r.store == nil || len(message.Question) == 0 {
		return r.DNSRouter.Exchange(withoutRecord(ctx), message, options)
	}
	question := message.Question[0]
	ctx, rec := r.store.beginRecord(ctx, MethodExchange, question.Name, dns.Type(question.Qtype).String())
	response, err := r.DNSRouter.Exchange(ctx, message, options)
	rec.finish(response, nil, err)
	return response, err
}

func (r *Router) ExchangeAsync(ctx context.Context, message *dns.Msg, options adapter.DNSQueryOptions, callback func(response *dns.Msg, err error)) {
	if r.store == nil || len(message.Question) == 0 {
		r.DNSRouter.ExchangeAsync(withoutRecord(ctx), message, options, callback)
		return
	}
	question := message.Question[0]
	ctx, rec := r.store.beginRecord(ctx, MethodExchange, question.Name, dns.Type(question.Qtype).String())
	r.DNSRouter.ExchangeAsync(ctx, message, options, func(response *dns.Msg, err error) {
		rec.finish(response, nil, err)
		callback(response, err)
	})
}

func (r *Router) Lookup(ctx context.Context, domain string, options adapter.DNSQueryOptions) ([]netip.Addr, error) {
	if r.store == nil {
		return r.DNSRouter.Lookup(withoutRecord(ctx), domain, options)
	}
	ctx, rec := r.store.beginRecord(ctx, MethodLookup, domain, lookupQueryType(options))
	addresses, err := r.DNSRouter.Lookup(ctx, domain, options)
	recorded := addresses
	if recorded == nil && err == nil {
		recorded = []netip.Addr{}
	}
	rec.finish(nil, recorded, err)
	return addresses, err
}

// lookupQueryType is the query type of a lookup when the strategy fixes it.
// Otherwise it is left to the exchanges made.
func lookupQueryType(options adapter.DNSQueryOptions) string {
	strategy := options.LookupStrategy
	if strategy == C.DomainStrategyAsIS {
		strategy = options.Strategy
	}
	switch strategy {
	case C.DomainStrategyIPv4Only:
		return "A"
	case C.DomainStrategyIPv6Only:
		return "AAAA"
	default:
		return ""
	}
}
