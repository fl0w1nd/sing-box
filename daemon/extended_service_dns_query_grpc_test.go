// The tests are outside of the package as the registries of include import it.
package daemon_test

import (
	"bytes"
	"context"
	"fmt"
	"hash/fnv"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dnsquerylog"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	dnsLogOff        = "off"
	dnsLogMemory     = "memory"
	dnsLogPersistent = "persistent"
)

// dnsTestAddress is the address the test servers answer domain with, which
// tells the answers of different domains apart.
func dnsTestAddress(domain string) string {
	digest := fnv.New32a()
	digest.Write([]byte(dns.Fqdn(domain)))
	sum := digest.Sum32()
	return netip.AddrFrom4([4]byte{10, byte(sum >> 16), byte(sum >> 8), byte(sum)}).String()
}

// startDNSServer runs a server on the loopback. Domains starting with nx,
// servfail and silent get NXDOMAIN, SERVFAIL and no answer; others get the
// address of the server when it has one, or of the domain.
func startDNSServer(t *testing.T, delay time.Duration, address string) int {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	started := make(chan struct{})
	server := &dns.Server{
		PacketConn:        conn,
		NotifyStartedFunc: func() { close(started) },
		Handler: dns.HandlerFunc(func(writer dns.ResponseWriter, request *dns.Msg) {
			question := request.Question[0]
			response := new(dns.Msg)
			response.SetReply(request)
			answer := address
			if answer == "" {
				answer = dnsTestAddress(question.Name)
			}
			var record string
			switch {
			case strings.HasPrefix(question.Name, "silent"):
				return
			case strings.HasPrefix(question.Name, "nx"):
				response.Rcode = dns.RcodeNameError
			case strings.HasPrefix(question.Name, "servfail"):
				response.Rcode = dns.RcodeServerFailure
			case question.Qtype == dns.TypeA && strings.HasPrefix(question.Name, "short"):
				record = "1 IN A " + answer
			case question.Qtype == dns.TypeA:
				record = "60 IN A " + answer
			case question.Qtype == dns.TypeAAAA && address == "":
				record = "60 IN AAAA 2001:db8::1"
			case question.Qtype == dns.TypeMX:
				record = "60 IN MX 10 mail.test."
			}
			if record != "" {
				rr, parseErr := dns.NewRR(question.Name + " " + record)
				if parseErr != nil {
					panic(parseErr)
				}
				response.Answer = append(response.Answer, rr)
			}
			time.Sleep(delay)
			_ = writer.WriteMsg(response)
		}),
	}
	go func() { _ = server.ActivateAndServe() }()
	<-started
	t.Cleanup(func() { _ = server.Shutdown() })
	return conn.LocalAddr().(*net.UDPAddr).Port
}

type dnsTestCore struct {
	box       *box.Box
	router    adapter.DNSRouter
	client    daemon.ExtendedServiceClient
	mainPort  int
	directory string
	logPath   string
}

// startDNSTestCore runs a core with a query log of the mode, served by gRPC.
// The working directory is empty, so files written by default show up in it.
func startDNSTestCore(t *testing.T, mode string) *dnsTestCore {
	t.Helper()
	core := &dnsTestCore{directory: t.TempDir()}
	t.Chdir(core.directory)
	core.logPath = filepath.Join(core.directory, "log")
	bootPort := startDNSServer(t, 0, "127.0.0.1")
	core.mainPort = startDNSServer(t, 0, "")
	slowPort := startDNSServer(t, time.Second, "")
	experimental := `{}`
	switch mode {
	case dnsLogMemory:
		experimental = `{"dns_query_log": {"enabled": true, "memory_only": true}}`
	case dnsLogPersistent:
		experimental = fmt.Sprintf(`{"dns_query_log": {"enabled": true, "path": %q}}`, core.logPath)
	}
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "experimental": %s,
  "outbounds": [{"type": "direct", "tag": "direct"}, {"type": "direct", "tag": "dns-out", "connect_timeout": "5s"}],
  "dns": {
    "optimistic": {"enabled": true},
    "servers": [
      {"type": "udp", "tag": "boot", "server": "127.0.0.1", "server_port": %d},
      {"type": "udp", "server": "127.0.0.1", "server_port": %d},
      {"type": "udp", "tag": "named", "server": "dns.upstream.test", "server_port": %d, "domain_resolver": "boot", "detour": "dns-out"},
      {"type": "udp", "tag": "slow", "server": "127.0.0.1", "server_port": %d},
      {"type": "fakeip", "tag": "fake", "inet4_range": "198.18.0.0/15", "inet6_range": "fc00::/18"}
    ],
    "rules": [
      {"domain_suffix": "named.test", "server": "named"},
      {"domain_suffix": "fake.test", "server": "fake"},
      {"domain_suffix": "blocked.test", "action": "reject"},
      {"domain_suffix": "dropped.test", "action": "reject", "method": "drop"},
      {"domain_suffix": "timeout.test", "server": "1", "timeout": "300ms"},
      {"domain_suffix": "twice.test", "action": "evaluate", "server": "boot"},
      {"domain_suffix": "twice.test", "match_response": true, "ip_cidr": "127.0.0.0/8", "server": "1"},
      {"domain_suffix": "race.test", "action": "evaluate", "server": "slow", "tag": "slow"},
      {"domain_suffix": "race.test", "action": "evaluate", "server": "1", "tag": "fast"},
      {"domain_suffix": "race.test", "match_response": "slow", "ip_accept_any": true, "race": true, "action": "respond"},
      {"domain_suffix": "race.test", "match_response": "fast", "ip_accept_any": true, "race": true, "action": "respond"},
      {"inbound": "tun-in", "domain_suffix": "inbound.test", "action": "reject"}
    ],
    "final": "1"
  }
}`, experimental, bootPort, core.mainPort, core.mainPort, slowPort)
	ctx, cancel := context.WithCancel(service.ExtendContext(include.Context(context.Background())))
	t.Cleanup(cancel)
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, err)
	core.box, err = box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	t.Cleanup(func() { core.box.Close() })
	require.NoError(t, core.box.Start())
	core.router = service.FromContext[adapter.DNSRouter](ctx)
	require.Equal(t, mode == dnsLogOff, service.PtrFromContext[dnsquerylog.Store](ctx) == nil)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := daemon.NewServer(daemon.NewAttachedService(ctx), "")
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	clientConn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { clientConn.Close() })
	core.client = daemon.NewExtendedServiceClient(clientConn)
	return core
}

func (c *dnsTestCore) query(t *testing.T, domain string, queryType string) *daemon.DNSQueryLogEntry {
	t.Helper()
	entry, err := c.client.QueryDNS(t.Context(), &daemon.DNSQueryRequest{Domain: domain, QueryType: queryType})
	require.NoError(t, err)
	require.Equal(t, "exchange", entry.Method)
	require.Equal(t, domain, entry.Domain)
	require.NotZero(t, entry.Time)
	require.Empty(t, entry.Inbound)
	require.Empty(t, entry.Source)
	return entry
}

func (c *dnsTestCore) history(t *testing.T, request *daemon.DNSQueryLogRequest) []*daemon.DNSQueryLogEntry {
	t.Helper()
	request.Limit = 1000
	page, err := c.client.QueryDNSQueryLog(t.Context(), request)
	require.NoError(t, err)
	require.Zero(t, page.Next)
	return page.Entries
}

func ruleIndexes(entry *daemon.DNSQueryLogEntry) []int32 {
	var indexes []int32
	for _, rule := range entry.Rules {
		indexes = append(indexes, rule.Index)
	}
	return indexes
}

func upstreamServers(entry *daemon.DNSQueryLogEntry) []string {
	var servers []string
	for _, upstream := range entry.Upstreams {
		servers = append(servers, upstream.Server)
	}
	return servers
}

func TestQueryDNS(t *testing.T) {
	for _, mode := range []string{dnsLogOff, dnsLogMemory, dnsLogPersistent} {
		t.Run(mode, func(t *testing.T) {
			core := startDNSTestCore(t, mode)
			mainAddress := fmt.Sprintf("udp://127.0.0.1:%d", core.mainPort)
			var results []*daemon.DNSQueryLogEntry
			query := func(domain string, queryType string) *daemon.DNSQueryLogEntry {
				t.Helper()
				entry := core.query(t, domain, queryType)
				results = append(results, entry)
				return entry
			}

			// The final server, which has no tag, then its cache.
			entry := query("plain.test", "")
			require.Equal(t, "upstream", entry.Status)
			require.Equal(t, "A", entry.QueryType)
			require.Equal(t, "NOERROR", entry.Rcode)
			require.Equal(t, []string{"A " + dnsTestAddress("plain.test")}, entry.Answers)
			require.Equal(t, uint32(60), entry.Ttl)
			require.NotZero(t, entry.Duration)
			require.Empty(t, entry.Rules)
			require.Len(t, entry.Upstreams, 1)
			require.Equal(t, "1", entry.Upstreams[0].Server)
			require.Equal(t, "udp", entry.Upstreams[0].Type)
			require.Equal(t, mainAddress, entry.Upstreams[0].Address)
			require.Equal(t, entry.Answers, entry.Upstreams[0].Answers)
			require.NotZero(t, entry.Upstreams[0].Duration)
			entry = query("plain.test", "a")
			require.Equal(t, "cached", entry.Status)
			require.True(t, entry.Cached)
			require.Empty(t, entry.Upstreams)

			entry = query("plain.test", "AAAA")
			require.Equal(t, []string{"AAAA 2001:db8::1"}, entry.Answers)
			entry = query("plain.test", "MX")
			require.Equal(t, []string{"MX 10 mail.test."}, entry.Answers)
			require.Equal(t, "MX", entry.Upstreams[0].QueryType)

			// Looking up the address of the server is not a part of the query.
			entry = query("www.named.test", "A")
			require.Equal(t, []int32{0}, ruleIndexes(entry))
			require.Equal(t, "route", entry.Rules[0].ActionType)
			require.Equal(t, []string{"named"}, upstreamServers(entry))
			require.Equal(t, fmt.Sprintf("udp://dns.upstream.test:%d", core.mainPort), entry.Upstreams[0].Address)
			require.Equal(t, "dns-out", entry.Upstreams[0].Detour)

			// Several exchanges.
			entry = query("www.twice.test", "A")
			require.Equal(t, []int32{5, 6}, ruleIndexes(entry))
			require.Equal(t, []string{"boot", "1"}, upstreamServers(entry))
			require.Equal(t, []string{"A 127.0.0.1"}, entry.Upstreams[0].Answers)
			require.Equal(t, []string{"A " + dnsTestAddress("www.twice.test")}, entry.Answers)

			// The loser of a race is canceled and left out.
			entry = query("www.race.test", "A")
			require.Equal(t, []int32{7, 8, 10}, ruleIndexes(entry))
			require.Equal(t, []string{"1"}, upstreamServers(entry))
			require.Equal(t, "NOERROR", entry.Rcode)

			entry = query("www.fake.test", "A")
			require.Equal(t, "fakeip", entry.Status)
			require.Len(t, entry.Answers, 1)
			require.True(t, strings.HasPrefix(entry.Answers[0], "A 198.18."), entry.Answers[0])

			entry = query("nx.test", "A")
			require.Equal(t, "upstream", entry.Status)
			require.Equal(t, "NXDOMAIN", entry.Rcode)
			require.Empty(t, entry.Error)
			entry = query("servfail.test", "A")
			require.Equal(t, "SERVFAIL", entry.Rcode)
			require.Equal(t, "SERVFAIL", entry.Upstreams[0].Rcode)

			entry = query("www.blocked.test", "A")
			require.Equal(t, "rejected", entry.Status)
			require.Equal(t, "REFUSED", entry.Rcode)
			require.Equal(t, []int32{2}, ruleIndexes(entry))
			require.Empty(t, entry.Upstreams)
			entry = query("www.dropped.test", "A")
			require.Equal(t, "rejected", entry.Status)
			require.NotEmpty(t, entry.Error)

			// The timeout of the core is a result, unlike that of the caller.
			entry = query("silent.timeout.test", "A")
			require.Equal(t, "error", entry.Status)
			require.NotEmpty(t, entry.Error)
			require.Equal(t, []string{"1"}, upstreamServers(entry))
			require.NotEmpty(t, entry.Upstreams[0].Error)
			require.GreaterOrEqual(t, entry.Upstreams[0].Duration, int64(300*time.Millisecond/time.Microsecond))

			// The rule needs an inbound, which the query has not.
			entry = query("www.inbound.test", "A")
			require.Equal(t, "upstream", entry.Status)
			require.Empty(t, entry.Rules)

			ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
			_, err := core.client.QueryDNS(ctx, &daemon.DNSQueryRequest{Domain: "silent.test"})
			cancel()
			require.Equal(t, codes.DeadlineExceeded, status.Code(err))

			if mode == dnsLogOff {
				for _, result := range results {
					require.Zero(t, result.Id)
				}
				logStatus, err := core.client.GetDNSQueryLogStatus(t.Context(), &emptypb.Empty{})
				require.NoError(t, err)
				require.False(t, logStatus.Enabled)
				_, err = core.client.QueryDNSQueryLog(t.Context(), &daemon.DNSQueryLogRequest{})
				require.Equal(t, codes.FailedPrecondition, status.Code(err))
				require.NoError(t, core.box.Close())
				files, err := os.ReadDir(core.directory)
				require.NoError(t, err)
				require.Empty(t, files)
				return
			}
			// The query the caller gave up on is in the history as well.
			require.Eventually(t, func() bool {
				return len(core.history(t, &daemon.DNSQueryLogRequest{Search: "silent.test"})) == 1
			}, 5*time.Second, 10*time.Millisecond)
			history := core.history(t, &daemon.DNSQueryLogRequest{Method: "exchange"})
			require.Len(t, history, len(results)+1)
			for i, result := range results {
				require.NotZero(t, result.Id)
				// Newest first, after the one given up on.
				recorded := history[len(results)-i]
				require.True(t, proto.Equal(result, recorded), "returned %v, recorded %v", result, recorded)
			}
			lookups := core.history(t, &daemon.DNSQueryLogRequest{Method: "lookup"})
			require.Len(t, lookups, 1)
			require.Equal(t, "dns.upstream.test", lookups[0].Domain)
			require.NoError(t, core.box.Close())
			if mode == dnsLogPersistent {
				require.Equal(t, 1, countLogged(t, core.logPath, `"domain":"www.named.test"`))
			} else {
				require.NoDirExists(t, core.logPath)
			}
		})
	}
}

func countLogged(t *testing.T, path string, text string) int {
	t.Helper()
	files, err := os.ReadDir(path)
	require.NoError(t, err)
	var count int
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(path, file.Name()))
		require.NoError(t, err)
		count += bytes.Count(content, []byte(text))
	}
	return count
}

// An optimistic answer does not carry the refresh it starts, which is recorded
// on its own when the log is enabled.
func TestQueryDNSOptimistic(t *testing.T) {
	for _, mode := range []string{dnsLogOff, dnsLogMemory} {
		t.Run(mode, func(t *testing.T) {
			core := startDNSTestCore(t, mode)
			require.Equal(t, "upstream", core.query(t, "short.test", "A").Status)
			time.Sleep(1200 * time.Millisecond)
			entry := core.query(t, "short.test", "A")
			require.Equal(t, "optimistic", entry.Status)
			require.True(t, entry.Optimistic)
			require.Empty(t, entry.Upstreams)
			if mode == dnsLogOff {
				return
			}
			var refreshes []*daemon.DNSQueryLogEntry
			require.Eventually(t, func() bool {
				refreshes = core.history(t, &daemon.DNSQueryLogRequest{Method: "background"})
				return len(refreshes) > 0
			}, 5*time.Second, 10*time.Millisecond)
			require.Len(t, refreshes, 1)
			require.Equal(t, []string{"1"}, upstreamServers(refreshes[0]))
			require.Len(t, core.history(t, &daemon.DNSQueryLogRequest{Method: "exchange"}), 2)
		})
	}
}

// Queries of clients and through QueryDNS run at the same time, for the same
// and for different domains, without mixing up their records.
func TestQueryDNSConcurrent(t *testing.T) {
	const (
		domains = 24
		repeats = 4
	)
	for _, mode := range []string{dnsLogOff, dnsLogMemory} {
		t.Run(mode, func(t *testing.T) {
			core := startDNSTestCore(t, mode)
			clientCtx := adapter.WithContext(context.Background(), &adapter.InboundContext{Inbound: "tun-in"})
			var (
				group   sync.WaitGroup
				access  sync.Mutex
				entries []*daemon.DNSQueryLogEntry
				errs    []error
			)
			start := make(chan struct{})
			for i := range domains {
				domain := fmt.Sprintf("d%d.%s.test", i, []string{"named", "twice", "plain", "inbound"}[i%4])
				for range repeats {
					group.Add(2)
					go func() {
						defer group.Done()
						<-start
						entry, err := core.client.QueryDNS(t.Context(), &daemon.DNSQueryRequest{Domain: domain})
						access.Lock()
						defer access.Unlock()
						if err != nil {
							errs = append(errs, err)
							return
						}
						entries = append(entries, entry)
					}()
					go func() {
						defer group.Done()
						<-start
						message := new(dns.Msg)
						message.SetQuestion(dns.Fqdn(domain), dns.TypeA)
						_, err := core.router.Exchange(clientCtx, message, adapter.DNSQueryOptions{})
						if err != nil {
							access.Lock()
							errs = append(errs, err)
							access.Unlock()
						}
					}()
				}
			}
			close(start)
			group.Wait()
			require.Empty(t, errs)
			require.Len(t, entries, domains*repeats)
			byID := make(map[uint64]*daemon.DNSQueryLogEntry)
			for _, entry := range entries {
				require.Empty(t, entry.Inbound)
				require.Equal(t, []string{"A " + dnsTestAddress(entry.Domain)}, entry.Answers, entry.Domain)
				var (
					rules   []int32
					servers []string
				)
				switch strings.Split(entry.Domain, ".")[1] {
				case "named":
					rules, servers = []int32{0}, []string{"named"}
				case "twice":
					rules, servers = []int32{5, 6}, []string{"boot", "1"}
				default:
					// The reject rule of inbound.test is for the inbound only.
					servers = []string{"1"}
				}
				require.Equal(t, rules, ruleIndexes(entry), entry.Domain)
				// An exchange another query of the domain has made comes from
				// the cache, so the servers are some of those, in order.
				require.Subset(t, servers, upstreamServers(entry), entry.Domain)
				require.LessOrEqual(t, len(entry.Upstreams), len(servers), entry.Domain)
				if len(entry.Upstreams) < len(servers) {
					require.True(t, entry.Cached, entry.Domain)
				}
				byID[entry.Id] = entry
			}
			if mode == dnsLogOff {
				require.Len(t, byID, 1)
				require.Contains(t, byID, uint64(0))
				return
			}
			require.Len(t, byID, len(entries))
			history := core.history(t, &daemon.DNSQueryLogRequest{Method: "exchange"})
			require.Len(t, history, 2*len(entries))
			var matched int
			for _, recorded := range history {
				entry, loaded := byID[recorded.Id]
				if !loaded {
					require.Equal(t, "tun-in", recorded.Inbound)
					continue
				}
				matched++
				require.True(t, proto.Equal(entry, recorded))
			}
			require.Equal(t, len(entries), matched)
		})
	}
}

// Closing the core ends a query waiting for a server.
func TestQueryDNSWhileClosing(t *testing.T) {
	for _, mode := range []string{dnsLogOff, dnsLogPersistent} {
		t.Run(mode, func(t *testing.T) {
			core := startDNSTestCore(t, mode)
			type result struct {
				entry *daemon.DNSQueryLogEntry
				err   error
			}
			done := make(chan result, 1)
			go func() {
				entry, err := core.client.QueryDNS(t.Context(), &daemon.DNSQueryRequest{Domain: "silent.test"})
				done <- result{entry, err}
			}()
			time.Sleep(200 * time.Millisecond)
			require.NoError(t, core.box.Close())
			select {
			case got := <-done:
				require.NoError(t, got.err)
				require.Equal(t, "error", got.entry.Status)
				require.NotEmpty(t, got.entry.Error)
				if mode == dnsLogOff {
					require.Zero(t, got.entry.Id)
					return
				}
				// The query may end before or after the log is closed. It has an
				// ID only when it is in the log.
				var logged int
				if got.entry.Id != 0 {
					logged = 1
				}
				require.Equal(t, logged, countLogged(t, core.logPath, `"domain":"silent.test"`))
			case <-time.After(5 * time.Second):
				t.Fatal("the query did not end")
			}
		})
	}
}
