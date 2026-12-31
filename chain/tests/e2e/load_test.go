//go:build e2e && load

package e2e

import (
	"context"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// These tests measure; they fail only when the network breaks, not when it is
// slow. All nodes and the generator share one computer, so the numbers say
// nothing about a network of separate machines. docs/operations/LOAD_TEST_REPORT.md
// has the results.

func duration(variable string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(os.Getenv(variable)); err == nil {
		return d
	}
	return fallback
}

// recovery is what a fault test reports.
type recovery struct {
	Step    string  `json:"step"`
	Seconds float64 `json:"recovery_seconds"`
	Note    string  `json:"note,omitempty"`
}

// caughtUp measures the time until a node has the height of the network.
func (n *network) caughtUp(node *node) float64 {
	begin := time.Now()
	n.eventually(func() error {
		s, err := n.status(node)
		if err != nil {
			return err
		}
		if behind := n.height(n.nodes[0]) - s.Height; behind > 1 || s.CatchingUp {
			return fmt.Errorf("%d blocks behind", behind)
		}
		return nil
	}, "%s to catch up", node.name)
	return round(time.Since(begin).Seconds())
}

func TestLoadRates(t *testing.T) {
	step := duration("LOAD_STEP", 20*time.Second)
	n := newNetwork(t, 19000, longWindow)
	l := newLoader(n, 4000)
	for _, rate := range []int{25, 100, 200, 400, 800, 1600} {
		m := l.measure(fmt.Sprintf("%d transfers per second", rate), rate, step, nil)
		l.drain(fmt.Sprintf("%d transfers per second", rate), 3*time.Minute)
		if rate <= 100 {
			require.Less(t, m.ErrorPercent, 1.0, "an easy load must not fail: %v", m.Errors)
		}
	}
	n.requireAgreement(n.nodes...)
}

func TestLoadRPC(t *testing.T) {
	n := newNetwork(t, 20000, longWindow)
	l := newLoader(n, 1000)
	type result struct {
		Step         string  `json:"step"`
		RequestsPerS float64 `json:"requests_per_s"`
		P50          int64   `json:"p50_ms"`
		P95          int64   `json:"p95_ms"`
		P99          int64   `json:"p99_ms"`
		Errors       int64   `json:"errors"`
		BlockMean    int64   `json:"block_time_mean_ms"`
		TPS          float64 `json:"committed_tx_per_s"`
	}
	rest := fmt.Sprintf("http://127.0.0.1:%d/cosmos/bank/v1beta1/balances/", n.basePort+300)
	for _, clients := range []int{1, 10, 50, 200, 800} {
		var lock sync.Mutex
		var times []time.Duration
		var failed atomic.Int64
		length := duration("LOAD_STEP", 20*time.Second) / 2
		// Clients ask for status, blocks and balances while 50 transfers per second go on.
		m := l.measure(fmt.Sprintf("50/s with %d query clients", clients), 50, length, func() {
			ctx, cancel := context.WithTimeout(context.Background(), length)
			defer cancel()
			transport := &http.Transport{MaxIdleConnsPerHost: clients}
			defer transport.CloseIdleConnections()
			web := &http.Client{Transport: transport, Timeout: 10 * time.Second}
			var workers sync.WaitGroup
			for i := range clients {
				workers.Go(func() {
					for k := i; ctx.Err() == nil; k++ {
						url := []string{n.nodes[0].rpc + "/status", n.nodes[0].rpc + "/block", rest + l.accounts[k%1000].address.String()}[k%3]
						begin := time.Now()
						res, err := web.Get(url)
						if err != nil || res.StatusCode != http.StatusOK {
							failed.Add(1)
						}
						if err == nil {
							_, _ = io.Copy(io.Discard, res.Body)
							_ = res.Body.Close()
							lock.Lock()
							times = append(times, time.Since(begin))
							lock.Unlock()
						}
					}
				})
			}
			workers.Wait()
		})
		count := float64(len(times))
		report(t, result{
			Step: fmt.Sprintf("%d query clients", clients), RequestsPerS: round(count / length.Seconds()), P50: percentile(times, .5),
			P95: percentile(times, .95), P99: percentile(times, .99), Errors: failed.Load(), BlockMean: m.BlockMean, TPS: m.TPS,
		})
	}
	n.requireAgreement(n.nodes...)
}

func TestLoadFaults(t *testing.T) {
	n := newNetwork(t, 21000, longWindow)
	l := newLoader(n, 1000)
	last := n.nodes[3] // the generator does not send to this one
	var seconds float64

	l.measure("100/s while a node is killed for 10 s", 100, 40*time.Second, func() {
		time.Sleep(5 * time.Second)
		n.kill(last)
		time.Sleep(10 * time.Second)
		n.start(last)
		seconds = n.caughtUp(last)
	})
	report(t, recovery{Step: "a killed node has caught up", Seconds: seconds, Note: "from the start of the process"})

	l.measure("100/s while a validator is unreachable for 15 s", 100, 40*time.Second, func() {
		time.Sleep(5 * time.Second)
		require.NoError(t, last.cmd.Process.Signal(syscall.SIGSTOP))
		time.Sleep(15 * time.Second)
		require.NoError(t, last.cmd.Process.Signal(syscall.SIGCONT))
		seconds = n.caughtUp(last)
	})
	report(t, recovery{Step: "an unreachable validator has caught up", Seconds: seconds})

	l.measure("100/s while two of four validators are gone for 15 s", 100, 50*time.Second, func() {
		time.Sleep(5 * time.Second)
		require.NoError(t, last.cmd.Process.Signal(syscall.SIGSTOP))
		require.NoError(t, n.nodes[2].cmd.Process.Signal(syscall.SIGSTOP))
		time.Sleep(15 * time.Second)
		halted := n.height(n.nodes[0])
		begin := time.Now()
		require.NoError(t, last.cmd.Process.Signal(syscall.SIGCONT))
		require.NoError(t, n.nodes[2].cmd.Process.Signal(syscall.SIGCONT))
		n.waitHeight(n.nodes[0], halted+1)
		seconds = round(time.Since(begin).Seconds())
	})
	report(t, recovery{Step: "the stopped chain makes blocks again", Seconds: seconds})

	quick := n.addFullNode("quick")
	n.useStateSync(quick)
	l.measure("100/s while a new node restores a snapshot", 100, 40*time.Second, func() {
		n.start(quick)
		seconds = n.caughtUp(quick)
	})
	s, err := n.status(quick)
	require.NoError(t, err)
	require.Greater(t, s.Earliest, int64(1))
	report(t, recovery{Step: "a new node is ready through state sync", Seconds: seconds, Note: fmt.Sprintf("started from height %d", s.Earliest)})

	l.drain("the faults", 2*time.Minute)
	n.requireAgreement(n.nodes...)
}

// TestLoadLimits finds out what happens at the end of each resource.
func TestLoadLimits(t *testing.T) {
	n := newNetwork(t, 22000, longWindow)
	l := newLoader(n, 4000)

	n.step("a transaction above the size limit", func(t *testing.T) {
		code, text, _ := l.broadcast(n.nodes[0], make([]byte, 1<<20+1))
		require.NotZero(t, code)
		require.Contains(t, text, "too large") // the RPC refuses the request before the mempool sees it
	})

	n.step("the mempool fills while the chain is stopped", func(t *testing.T) {
		n.stop(n.nodes[2])
		n.stop(n.nodes[3])
		l.targets = n.nodes[:2]
		full := l.measure("mempool flood on a stopped chain", 1000, 30*time.Second, nil)
		require.Positive(t, full.Errors["mempool is full"], "%v", full.Errors)
		n.start(n.nodes[2])
		n.start(n.nodes[3])
		l.drain("the mempool flood", 5*time.Minute)
		l.targets = n.nodes[:3]
		n.requireAgreement(n.nodes...)
	})

	n.step("more connections than the RPC allows", func(t *testing.T) {
		var open []net.Conn
		for range 1000 { // the limit is 900
			c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", n.basePort), time.Second)
			if err != nil {
				break
			}
			open = append(open, c)
		}
		fresh := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		res, err := fresh.Get(n.nodes[0].rpc + "/health")
		if err == nil {
			_ = res.Body.Close()
		}
		require.Error(t, err, "the RPC of a node can be blocked by idle connections")
		n.requireProgress(n.nodes[1]) // consensus does not depend on it
		begin := time.Now()
		for _, c := range open {
			_ = c.Close()
		}
		n.eventually(func() error { return rpc(n.nodes[0], "health", &struct{}{}) }, "the RPC to answer again")
		report(t, recovery{Step: "RPC answers after idle connections are closed", Seconds: round(time.Since(begin).Seconds()), Note: fmt.Sprintf("%d idle connections blocked it", len(open))})
	})

	n.step("the disk of a node is full", func(t *testing.T) {
		if os.Geteuid() != 0 {
			t.Skip("needs root to mount a small file system")
		}
		small := n.nodes[3]
		n.stop(small)
		data := filepath.Join(small.home, "data")
		moved := data + ".old"
		require.NoError(t, os.Rename(data, moved))
		require.NoError(t, os.Mkdir(data, 0o700))
		used := math.Ceil(float64(n.disk()) / 3 / (1 << 20)) // the others have about the same size
		mount := func(options string, mib float64) {
			out, err := exec.Command("mount", "-t", "tmpfs", "-o", fmt.Sprintf("%ssize=%dm", options, int(mib)), "tmpfs", data).CombinedOutput()
			require.NoError(t, err, string(out))
		}
		free := 25.0
		if v := os.Getenv("LOAD_DISK_MIB"); v != "" { // where exactly the disk gets full decides how the node fails
			var err error
			free, err = strconv.ParseFloat(v, 64)
			require.NoError(t, err)
		}
		mount("", used+free)
		n.t.Cleanup(func() { n.kill(small); _ = exec.Command("umount", data).Run() })
		require.NoError(t, os.CopyFS(data, os.DirFS(moved)))
		n.start(small)
		n.eventually(func() error { return rpc(small, "health", &struct{}{}) }, "the node to start")
		l.measure("400/s until the disk of node3 is full", 400, 45*time.Second, func() {
			select {
			case <-small.exited:
			case <-time.After(45 * time.Second):
			}
		})
		n.requireProgress(n.nodes[0]) // the others do not care
		// Two ways to fail were seen: the consensus log cannot be written and the process stays without making blocks, or the
		// database cannot be written and the process ends. It must recover from both.
		select {
		case <-small.exited:
			t.Logf("the process ended:\n%s", tail(filepath.Join(n.dir, small.name+".log"), 60))
		default:
			n.waitLog(small, "no space left on device")
			t.Log("the process stayed")
		}
		n.kill(small)
		mount("remount,", used+1000)
		n.start(small)
		seconds := n.caughtUp(small)
		l.drain("the full disk", 2*time.Minute)
		n.requireAgreement(n.nodes...)
		report(t, recovery{Step: "node with a full disk is back after it got more space", Seconds: seconds})
		n.kill(small)
	})
}

// TestLoadSoak runs a steady load for a long time and looks for slow changes: memory, block time, errors.
func TestLoadSoak(t *testing.T) {
	length := duration("LOAD_SOAK", 5*time.Minute)
	n := newNetwork(t, 23000, longWindow)
	l := newLoader(n, 4000)
	const parts = 12
	var first, last measurement
	for i := range parts {
		m := l.measure(fmt.Sprintf("soak part %d of %d", i+1, parts), 50, length/parts, nil)
		require.Less(t, m.ErrorPercent, 1.0, "%v", m.Errors)
		require.Greater(t, m.TPS, 45.0)
		if i == 1 { // the first part includes the warm-up
			first = m
		}
		last = m
		n.requireAgreement(n.nodes...)
	}
	require.Less(t, last.BlockMean, first.BlockMean*3/2, "blocks became slower")
	n.requireAgreement(n.nodes...)
}
