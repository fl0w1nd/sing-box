package daemon

import (
	"context"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dnsquerylog"
	"github.com/sagernet/sing/service"

	"github.com/miekg/dns"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const DNSQueryExtensionVersion = 1

// QueryDNS makes a query with the DNS router of the running instance, as the
// Clash API /dns/query does, and returns how it was answered. A failed query is
// a result too: errors are only for requests that are invalid or were stopped
// by the caller, and for an instance that is not running.
func (s *ExtendedService) QueryDNS(ctx context.Context, request *DNSQueryRequest) (*DNSQueryLogEntry, error) {
	if _, isDomain := dns.IsDomainName(request.Domain); !isDomain {
		return nil, status.Error(codes.InvalidArgument, "invalid domain: "+request.Domain)
	}
	queryType, err := parseDNSQueryType(request.QueryType)
	if err != nil {
		return nil, err
	}
	err = s.started.waitForStarted(ctx)
	if err != nil {
		return nil, dnsQueryUnavailable(ctx, err)
	}
	s.started.serviceAccess.RLock()
	instance := s.started.instance
	s.started.serviceAccess.RUnlock()
	if instance == nil {
		return nil, status.Error(codes.Unavailable, "service is unavailable")
	}
	router, loaded := service.FromContext[adapter.DNSRouter](instance.ctx).(*dnsquerylog.Router)
	if !loaded {
		return nil, status.Error(codes.Unavailable, "DNS router is unavailable")
	}
	entry := router.Query(ctx, request.Domain, queryType)
	if ctx.Err() != nil {
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	return newDNSQueryLogEntry(&entry), nil
}

func parseDNSQueryType(name string) (uint16, error) {
	if name == "" {
		return dns.TypeA, nil
	}
	queryType, loaded := dns.StringToType[strings.ToUpper(name)]
	if !loaded {
		return 0, status.Error(codes.InvalidArgument, "unknown query type: "+name)
	}
	switch queryType {
	case dns.TypeOPT, dns.TypeTSIG, dns.TypeTKEY, dns.TypeNXNAME, dns.TypeAXFR, dns.TypeIXFR:
		// Pseudo types and zone transfers are not queries for records.
		return 0, status.Error(codes.InvalidArgument, "unsupported query type: "+name)
	}
	return queryType, nil
}

// dnsQueryUnavailable reports an error of waitForStarted: the caller's own
// cancellation or deadline as such, and anything else as unavailable.
func dnsQueryUnavailable(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err()
	}
	if startStatus, isStatus := status.FromError(err); isStatus {
		return status.Error(codes.Unavailable, startStatus.Message())
	}
	return status.Error(codes.Unavailable, "service is unavailable")
}
