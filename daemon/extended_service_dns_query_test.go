package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dnsquerylog"
	"github.com/sagernet/sing/service"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// dnsQueryTestRouter answers only when the caller gives up.
type dnsQueryTestRouter struct {
	adapter.DNSRouter
	called chan struct{}
}

func (r *dnsQueryTestRouter) Exchange(ctx context.Context, message *dns.Msg, options adapter.DNSQueryOptions) (*dns.Msg, error) {
	close(r.called)
	<-ctx.Done()
	return nil, ctx.Err()
}

func newDNSQueryTestService(t *testing.T, serviceStatus *ServiceStatus) (*ExtendedService, *dnsQueryTestRouter) {
	started := NewStartedService(ServiceOptions{Context: t.Context()})
	router := &dnsQueryTestRouter{called: make(chan struct{})}
	started.serviceStatus = serviceStatus
	started.instance = &Instance{ctx: service.ContextWith[adapter.DNSRouter](
		service.ExtendContext(t.Context()), dnsquerylog.NewRouter(router, nil, nil),
	)}
	return NewExtendedService(started), router
}

func TestQueryDNSInvalidArgument(t *testing.T) {
	// Arguments are checked first, whatever the state of the core.
	extended, _ := newDNSQueryTestService(t, &ServiceStatus{Status: ServiceStatus_IDLE})
	for _, request := range []*DNSQueryRequest{
		{},
		{QueryType: "A"},
		{Domain: "a..test"},
		{Domain: string(make([]byte, 64)) + ".test"},
		{Domain: "example.com", QueryType: "BOGUS"},
		{Domain: "example.com", QueryType: "None"},
		{Domain: "example.com", QueryType: "Reserved"},
		{Domain: "example.com", QueryType: "OPT"},
		{Domain: "example.com", QueryType: "axfr"},
	} {
		_, err := extended.QueryDNS(t.Context(), request)
		require.Equal(t, codes.InvalidArgument, status.Code(err), "%v: %v", request, err)
	}
	for name, expected := range map[string]uint16{
		"": dns.TypeA, "aaaa": dns.TypeAAAA, "HTTPS": dns.TypeHTTPS, "nsap-ptr": dns.TypeNSAPPTR, "ANY": dns.TypeANY,
	} {
		queryType, err := parseDNSQueryType(name)
		require.NoError(t, err)
		require.Equal(t, expected, queryType)
	}
}

func TestQueryDNSUnavailable(t *testing.T) {
	request := &DNSQueryRequest{Domain: "example.com"}
	for _, serviceStatus := range []ServiceStatus_Type{ServiceStatus_IDLE, ServiceStatus_STOPPING, ServiceStatus_FATAL} {
		extended, _ := newDNSQueryTestService(t, &ServiceStatus{Status: serviceStatus})
		_, err := extended.QueryDNS(t.Context(), request)
		require.Equal(t, codes.Unavailable, status.Code(err), serviceStatus)
	}

	extended, _ := newDNSQueryTestService(t, &ServiceStatus{Status: ServiceStatus_STARTED})
	extended.started.instance = nil
	_, err := extended.QueryDNS(t.Context(), request)
	require.Equal(t, codes.Unavailable, status.Code(err))

	// The core fails to start while the caller waits for it.
	extended, _ = newDNSQueryTestService(t, &ServiceStatus{Status: ServiceStatus_STARTING})
	done := make(chan error, 1)
	go func() {
		_, err := extended.QueryDNS(t.Context(), request)
		done <- err
	}()
	for {
		// Repeated until the call has subscribed.
		extended.started.serviceStatusSubscriber.Emit(&ServiceStatus{Status: ServiceStatus_FATAL, ErrorMessage: "bad config"})
		select {
		case err = <-done:
		case <-time.After(10 * time.Millisecond):
			continue
		}
		break
	}
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Contains(t, err.Error(), "bad config")
}

// The caller's own cancellation and deadline are reported as such, whether the
// core is starting or the query is running.
func TestQueryDNSCallerStops(t *testing.T) {
	request := &DNSQueryRequest{Domain: "example.com"}
	for _, serviceStatus := range []ServiceStatus_Type{ServiceStatus_STARTING, ServiceStatus_STARTED} {
		extended, _ := newDNSQueryTestService(t, &ServiceStatus{Status: serviceStatus})
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		_, err := extended.QueryDNS(ctx, request)
		cancel()
		require.Equal(t, codes.DeadlineExceeded, status.Code(err), serviceStatus)

		extended, router := newDNSQueryTestService(t, &ServiceStatus{Status: serviceStatus})
		ctx, cancel = context.WithCancel(t.Context())
		if serviceStatus == ServiceStatus_STARTED {
			go func() {
				<-router.called
				cancel()
			}()
		} else {
			time.AfterFunc(50*time.Millisecond, cancel)
		}
		_, err = extended.QueryDNS(ctx, request)
		cancel()
		require.Equal(t, codes.Canceled, status.Code(err), serviceStatus)
	}
}
