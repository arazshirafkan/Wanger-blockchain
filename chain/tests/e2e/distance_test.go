//go:build e2e

package e2e

import (
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// wires carries every connection between nodes, so that a test can make them slow or cut them. Each node knows the others only
// through its own entrances: port base + 10*from + to.
type wires struct {
	delay atomic.Int64 // one way, in nanoseconds
	mu    sync.Mutex
	cut   func(a, b int) bool
	open  map[net.Conn][2]int
}

// newWires puts the wires between the nodes of a stopped network.
func newWires(n *network) *wires {
	w := &wires{cut: func(int, int) bool { return false }, open: map[net.Conn][2]int{}}
	base := n.basePort + 600
	for from, node := range n.nodes {
		path := filepath.Join(node.home, "config", "config.toml")
		data, err := os.ReadFile(path)
		require.NoError(n.t, err)
		text := regexp.MustCompile(`(?m)^pex = .*$`).ReplaceAllString(string(data), "pex = false")
		peers := regexp.MustCompile(`(?m)^persistent_peers = .*$`).FindString(text)
		require.NotEmpty(n.t, peers)
		changed := peers
		for to := range n.nodes {
			target := regexp.MustCompile(`(?m)^laddr = "tcp://(.*)"$`).FindAllStringSubmatch(readConfig(n, to), -1)
			address := strings.Replace(target[1][1], "0.0.0.0", "127.0.0.1", 1) // the second one is p2p
			entrance := fmt.Sprintf("127.0.0.1:%d", base+10*from+to)
			changed = strings.ReplaceAll(changed, address, entrance)
			if from == to {
				continue
			}
			l, err := net.Listen("tcp", entrance)
			require.NoError(n.t, err)
			n.t.Cleanup(func() { _ = l.Close() })
			go w.accept(l, address, [2]int{from, to})
		}
		require.NotEqual(n.t, peers, changed)
		require.NoError(n.t, os.WriteFile(path, []byte(strings.Replace(text, peers, changed, 1)), 0o600))
	}
	return w
}

func readConfig(n *network, i int) string {
	data, err := os.ReadFile(filepath.Join(n.nodes[i].home, "config", "config.toml"))
	require.NoError(n.t, err)
	return string(data)
}

func (w *wires) accept(l net.Listener, address string, ends [2]int) {
	for {
		in, err := l.Accept()
		if err != nil {
			return
		}
		out, err := net.Dial("tcp", address)
		if err != nil {
			_ = in.Close()
			continue
		}
		w.mu.Lock()
		if w.cut(ends[0], ends[1]) {
			w.mu.Unlock()
			_, _ = in.Close(), out.Close()
			continue
		}
		w.open[in], w.open[out] = ends, ends
		w.mu.Unlock()
		go w.carry(in, out)
		go w.carry(out, in)
	}
}

type parcel struct {
	data []byte
	due  time.Time
}

// carry delivers bytes in order and as late as the wire is long. It does not limit how much is on the way, up to 4,096 pieces.
func (w *wires) carry(from, to net.Conn) {
	queue := make(chan parcel, 4096)
	go func() {
		defer close(queue)
		for {
			data := make([]byte, 16<<10)
			k, err := from.Read(data)
			if k > 0 {
				queue <- parcel{data[:k], time.Now().Add(time.Duration(w.delay.Load()))}
			}
			if err != nil {
				return
			}
		}
	}()
	for p := range queue {
		time.Sleep(time.Until(p.due))
		if _, err := to.Write(p.data); err != nil {
			_ = from.Close()
			_, _ = io.Copy(io.Discard, from)
		}
	}
	_ = to.Close()
	w.mu.Lock()
	delete(w.open, from)
	w.mu.Unlock()
}

// split cuts the wires between nodes for which cut says so, and lets the others work.
func (w *wires) split(cut func(a, b int) bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.cut = cut
	for c, ends := range w.open {
		if cut(ends[0], ends[1]) {
			_ = c.Close()
		}
	}
}

func (n *network) secondsPerBlock(node *node) float64 {
	n.t.Helper()
	from, start := n.height(node), time.Now()
	n.waitHeight(node, from+8)
	return time.Since(start).Seconds() / float64(n.height(node)-from)
}

// TestDistance simulates validators in different places, with real programs on one computer. It is no test of the internet.
func TestDistance(t *testing.T) {
	t.Parallel()
	n := newNetwork(t, 26000, longWindow)
	for _, node := range n.nodes {
		n.stop(node)
	}
	w := newWires(n)
	for _, node := range n.nodes {
		n.start(node)
	}
	n.waitHeight(n.nodes[0], 5)

	n.step("validators on different continents: slower blocks, same chain", func(t *testing.T) {
		near := n.secondsPerBlock(n.nodes[0])
		w.delay.Store(int64(150 * time.Millisecond))
		time.Sleep(time.Second)
		far := n.secondsPerBlock(n.nodes[0])
		w.delay.Store(0)
		time.Sleep(time.Second)
		again := n.secondsPerBlock(n.nodes[0]) // so that a computer that was busy only in the middle does not pass for a delay
		w.delay.Store(int64(150 * time.Millisecond))
		t.Logf("one block takes %.2f s without delay, %.2f s with 150 ms in each direction, and %.2f s without it again", near, far, again)
		// A block needs a proposal and two rounds of votes, each once over the wire, after the pause of 0.5 s: at least 0.95 s
		// however fast the computer is. The border leaves 0.05 s for measuring. Without delay a block must stay below it.
		const border = 0.9
		require.Less(t, max(near, again), border, "the computer is too slow to see the delay")
		require.Greater(t, far, border, "the delay does not work")
		n.mustTx(n.nodes[0], n.accounts(), "alice", "bank", "send", "alice", n.address(n.accounts(), "bob"), "1uwang")
		n.requireAgreement(n.nodes...)
		w.delay.Store(int64(20 * time.Millisecond))
	})

	n.step("the network is split into two halves: both stop, neither forks", func(t *testing.T) {
		w.split(func(a, b int) bool { return a/2 != b/2 })
		time.Sleep(4 * time.Second)
		left, right := n.height(n.nodes[0]), n.height(n.nodes[2])
		time.Sleep(8 * time.Second)
		require.Equal(t, left, n.height(n.nodes[0]))
		require.Equal(t, right, n.height(n.nodes[2]))
		w.split(func(int, int) bool { return false })
		n.waitHeight(n.nodes[0], max(left, right)+3)
		n.requireAgreement(n.nodes...)
	})

	n.step("one validator is cut off: the others go on, and it catches up", func(t *testing.T) {
		w.split(func(a, b int) bool { return a == 3 || b == 3 })
		n.requireProgress(n.nodes[0])
		alone := n.height(n.nodes[3])
		n.waitHeight(n.nodes[0], alone+6)
		require.LessOrEqual(t, n.height(n.nodes[3]), alone+1)
		w.split(func(int, int) bool { return false })
		n.requireAgreement(n.nodes...)
	})

	n.step("peers that do not exist or are somebody else do no harm", func(t *testing.T) {
		n.stop(n.nodes[3])
		path := filepath.Join(n.nodes[3].home, "config", "config.toml")
		text := readConfig(n, 3)
		stranger := strings.Repeat("ab", 20)
		_, port, err := net.SplitHostPort(strings.TrimPrefix(n.nodes[0].rpc, "http://"))
		require.NoError(t, err)
		more := fmt.Sprintf(`persistent_peers = "%s@127.0.0.1:9,%s@127.0.0.1:%s,`, stranger, strings.Repeat("cd", 20), port)
		changed := strings.Replace(text, `persistent_peers = "`, more, 1)
		require.NotEqual(t, text, changed)
		require.NoError(t, os.WriteFile(path, []byte(changed), 0o600))
		n.start(n.nodes[3])
		n.requireAgreement(n.nodes...)

		n.stop(n.nodes[3])
		require.NoError(t, os.WriteFile(path, []byte(strings.Replace(text, `persistent_peers = "`, `persistent_peers = "not-an-address,`, 1)), 0o600))
		n.requireExit(n.nodes[3], "not-an-address")
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
		n.start(n.nodes[3])
		n.requireAgreement(n.nodes...)
	})
}

// TestClockDrift gives one validator a wrong clock. The program for it is a test build in which only the clock of the consensus
// engine reads an offset from the environment.
func TestClockDrift(t *testing.T) {
	t.Parallel()
	wrong := buildWithWrongClock(t)
	// A node waits when its clock says that the genesis is in the future, so the genesis must be older than the offset.
	n := newNetwork(t, 24000, longWindow, func(genesis string) string {
		return regexp.MustCompile(`"genesis_time": "[^"]*"`).ReplaceAllString(genesis, `"genesis_time": "2026-01-01T00:00:00Z"`)
	})
	blockTime := func() time.Time {
		var got struct {
			Header struct {
				Time time.Time `json:"time"`
			} `json:"header"`
		}
		require.NoError(t, rpc(n.nodes[0], "header", &got))
		return got.Header.Time
	}
	for _, offset := range []time.Duration{time.Hour, -time.Hour} {
		n.step(fmt.Sprintf("the clock of one validator is wrong by %s", offset), func(t *testing.T) {
			n.stop(n.nodes[3])
			cmd := exec.Command(wrong, "start", "--home", n.nodes[3].home, "--log_no_color")
			cmd.Env = append(os.Environ(), "TEST_CLOCK_OFFSET="+offset.String())
			n.launch(n.nodes[3], cmd)
			n.requireAgreement(n.nodes...)
			n.waitHeight(n.nodes[0], n.height(n.nodes[0])+8) // every validator proposes twice
			require.InDelta(t, 0, time.Since(blockTime()).Seconds(), 10, "one validator must not move the time of the chain")
			address := n.consensusAddress(n.nodes[3])
			n.requireSigning(n.nodes[0], address)
			n.requireAgreement(n.nodes...)
		})
	}
}

// buildWithWrongClock builds wangerd with a changed copy of the consensus engine. Nothing in the repository or the module cache changes.
func buildWithWrongClock(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	const module = "github.com/cometbft/cometbft"
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", module).Output()
	require.NoError(t, err)
	engine := filepath.Join(dir, "cometbft")
	require.NoError(t, os.CopyFS(engine, os.DirFS(strings.TrimSpace(string(out)))))
	path := filepath.Join(engine, "types", "time", "time.go")
	source, err := os.ReadFile(path)
	require.NoError(t, err)
	text := strings.Replace(string(source), "return Canonical(time.Now())", "return Canonical(time.Now().Add(testOffset))", 1)
	text = strings.Replace(text, "import (\n", "import (\n\t\"os\"\n", 1)
	text += "\nvar testOffset = func() time.Duration { d, err := time.ParseDuration(os.Getenv(\"TEST_CLOCK_OFFSET\")); if err != nil { panic(err) }; return d }()\n"
	require.Contains(t, text, "Add(testOffset)")
	require.NoError(t, os.Chmod(path, 0o600)) // #nosec G302
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))

	mod := filepath.Join(dir, "go.mod")
	for _, name := range []string{"go.mod", "go.sum"} {
		data, err := os.ReadFile("../../" + name)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), data, 0o600))
	}
	out, err = exec.Command("go", "mod", "edit", "-replace", module+"="+engine, mod).CombinedOutput()
	require.NoError(t, err, string(out))
	bin := filepath.Join(dir, "wangerd-wrong-clock")
	cmd := exec.Command("go", "build", "-modfile", mod, "-mod", "mod", "-o", bin, "./cmd/wangerd")
	cmd.Dir = "../.."
	out, err = cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return bin
}
