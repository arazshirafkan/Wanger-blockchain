//go:build e2e

// Package e2e runs real wangerd processes and checks what a user, an operator
// and an attacker of the network would see. Run it with "make test-e2e".
package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const (
	chainID  = "wanger-integration-1"
	fees     = "5000uwang"
	patience = 45 * time.Second
)

type node struct {
	name, home string
	rpc        string
	bin        string // another version of wangerd, if not empty
	cmd        *exec.Cmd
	exited     chan struct{}
	logStart   int64 // size of the log file at the last start
}

type network struct {
	t        *testing.T
	bin, dir string
	basePort int
	id       string
	nodes    []*node
	extra    int
}

// longWindow lets a validator miss many blocks before it is jailed, for tests
// that stop one validator again and again and look at something else.
func longWindow(genesis string) string {
	return strings.Replace(genesis, `"signed_blocks_window": "20"`, `"signed_blocks_window": "1000"`, 1)
}

// newNetwork creates and starts four validators with their own ports.
func newNetwork(t *testing.T, basePort int, changeGenesis ...func(string) string) *network {
	t.Helper()
	return newNetworkOf(t, otherBinary(t, "WANGERD"), basePort, changeGenesis...)
}

// newNetworkOf starts the network with a certain version of wangerd.
func newNetworkOf(t *testing.T, bin string, basePort int, changeGenesis ...func(string) string) *network {
	t.Helper()
	return newNetworkIn(t, "integration", bin, basePort, changeGenesis...)
}

// newNetworkIn also chooses the profile of the network, and with it the chain id.
func newNetworkIn(t *testing.T, profile, bin string, basePort int, changeGenesis ...func(string) string) *network {
	t.Helper()
	n := &network{t: t, bin: bin, dir: t.TempDir(), basePort: basePort, id: "wanger-" + profile + "-1"}

	// Linux gives ports from 32768 on to outgoing connections, which could take one of ours.
	require.LessOrEqual(t, basePort, 32000)
	script, err := filepath.Abs("../../../devnet/scripts/init.sh")
	require.NoError(t, err)
	cmd := exec.Command("sh", script)
	cmd.Env = append(os.Environ(), "WANGERD="+bin, "NETWORK="+profile, "LAYOUT=native", "OUT="+n.dir, "BASE_PORT="+strconv.Itoa(basePort))
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))

	for i := range 4 {
		node := n.newNode(i, fmt.Sprintf("node%d", i))
		n.nodes = append(n.nodes, node)
		for _, change := range changeGenesis {
			path := filepath.Join(node.home, "config", "genesis.json")
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			changed := change(string(data))
			require.NotEqual(t, string(data), changed)
			require.NoError(t, os.WriteFile(path, []byte(changed), 0o600))
		}
	}
	t.Cleanup(func() {
		for _, node := range n.nodes {
			if t.Failed() { // read all logs before the shutdown adds its own noise
				t.Logf("last log lines of %s:\n%s", node.name, tail(filepath.Join(n.dir, node.name+".log"), 25))
			}
		}
		for _, node := range n.nodes {
			n.kill(node)
		}
	})
	for _, node := range n.nodes {
		n.start(node)
	}
	n.waitHeight(n.nodes[0], 2)
	return n
}

// step runs a named part of a scenario. The parts build on each other, so the
// scenario ends when one fails.
func (n *network) step(name string, body func(t *testing.T)) {
	n.t.Helper()
	parent := n.t
	defer func() { n.t = parent }()
	ok := parent.Run(name, func(t *testing.T) {
		n.t = t
		body(t)
	})
	if !ok {
		parent.FailNow()
	}
}

func (n *network) newNode(index int, name string) *node {
	return &node{name: name, home: filepath.Join(n.dir, name), rpc: fmt.Sprintf("http://127.0.0.1:%d", n.basePort+index)}
}

func (n *network) start(node *node, args ...string) {
	n.t.Helper()
	bin := n.bin
	if node.bin != "" {
		bin = node.bin
	}
	n.launch(node, exec.Command(bin, append([]string{"start", "--home", node.home, "--log_no_color"}, args...)...))
}

// launch starts a process that writes to the log file of the node or signer.
func (n *network) launch(node *node, cmd *exec.Cmd) {
	n.t.Helper()
	log, err := os.OpenFile(filepath.Join(n.dir, node.name+".log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(n.t, err)
	info, err := log.Stat()
	require.NoError(n.t, err)
	node.logStart = info.Size()
	cmd.Stdout, cmd.Stderr = log, log
	node.cmd, node.exited = cmd, make(chan struct{})
	require.NoError(n.t, cmd.Start())
	go func(done chan struct{}) {
		_ = cmd.Wait()
		_ = log.Close()
		close(done)
	}(node.exited)
}

// kill ends a node without warning, like a power cut.
func (n *network) kill(node *node) { n.signal(node, syscall.SIGKILL) }

// stop asks a node to shut down cleanly.
func (n *network) stop(node *node) { n.signal(node, syscall.SIGTERM) }

func (n *network) signal(node *node, sig syscall.Signal) {
	if node.cmd == nil {
		return
	}
	_ = node.cmd.Process.Signal(sig)
	select {
	case <-node.exited:
	case <-time.After(20 * time.Second):
		_ = node.cmd.Process.Kill()
		n.t.Errorf("%s did not stop after signal %s", node.name, sig)
	}
	node.cmd = nil
}

// run calls the wangerd command line as the given home and returns its output.
func (n *network) run(home string, args ...string) ([]byte, error) {
	cmd := n.command(append(args, "--home", home)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("wangerd %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return out, nil
}

func otherBinary(t *testing.T, variable string) string {
	t.Helper()
	path := os.Getenv(variable)
	require.NotEmpty(t, path, "set %s, or run the test with make", variable)
	return path
}

func (n *network) command(args ...string) *exec.Cmd { return exec.Command(n.bin, args...) }

func (n *network) must(home string, args ...string) string {
	n.t.Helper()
	out, err := n.run(home, args...)
	require.NoError(n.t, err)
	return strings.TrimSpace(string(out))
}

func (n *network) accounts() string { return filepath.Join(n.dir, "accounts") }

func (n *network) address(home, key string, extra ...string) string {
	n.t.Helper()
	return n.must(home, append([]string{"keys", "show", key, "-a", "--keyring-backend", "test"}, extra...)...)
}

// query runs a query against one node and decodes the JSON answer.
func (n *network) query(node *node, into any, args ...string) error {
	out, err := n.run(n.accounts(), append(append([]string{"query"}, args...), "-o", "json", "--node", tcp(node))...)
	if err != nil {
		return err
	}
	return json.Unmarshal(out, into)
}

type txResult struct {
	Height string `json:"height"`
	TxHash string `json:"txhash"`
	Code   int    `json:"code"`
	RawLog string `json:"raw_log"`
}

// tx signs and sends a transaction through one node and waits until it is in a block.
func (n *network) tx(node *node, home, from string, args ...string) txResult {
	n.t.Helper()
	args = append(append([]string{"tx"}, args...), "--from", from, "--fees", fees, "--gas", "200000", "--yes", "-o", "json",
		"--keyring-backend", "test", "--chain-id", n.id, "--node", tcp(node))
	var res txResult
	require.NoError(n.t, json.Unmarshal([]byte(n.must(home, args...)), &res))
	if res.Code != 0 { // refused by the mempool
		return res
	}
	hash := res.TxHash
	n.eventually(func() error { return n.query(node, &res, "tx", hash) }, "transaction %s in a block", hash)
	return res
}

func (n *network) mustTx(node *node, home, from string, args ...string) txResult {
	n.t.Helper()
	res := n.tx(node, home, from, args...)
	require.Zero(n.t, res.Code, res.RawLog)
	return res
}

func (n *network) balance(node *node, address string) int64 {
	n.t.Helper()
	var res struct {
		Balance struct {
			Amount string `json:"amount"`
		} `json:"balance"`
	}
	require.NoError(n.t, n.query(node, &res, "bank", "balance", address, "uwang"))
	return atoi(res.Balance.Amount)
}

type status struct {
	Height, Earliest int64
	CatchingUp       bool
	Power            int64
}

func (n *network) status(node *node) (status, error) {
	var res struct {
		SyncInfo struct {
			Latest     string `json:"latest_block_height"`
			Earliest   string `json:"earliest_block_height"`
			CatchingUp bool   `json:"catching_up"`
		} `json:"sync_info"`
		ValidatorInfo struct {
			Power string `json:"voting_power"`
		} `json:"validator_info"`
	}
	if err := rpc(node, "status", &res); err != nil {
		return status{}, err
	}
	return status{
		Height: atoi(res.SyncInfo.Latest), Earliest: atoi(res.SyncInfo.Earliest),
		CatchingUp: res.SyncInfo.CatchingUp, Power: atoi(res.ValidatorInfo.Power),
	}, nil
}

func (n *network) height(node *node) int64 {
	n.t.Helper()
	s, err := n.status(node)
	require.NoError(n.t, err)
	return s.Height
}

func (n *network) waitHeight(node *node, height int64) {
	n.t.Helper()
	n.eventually(func() error {
		s, err := n.status(node)
		if err != nil {
			return err
		}
		if s.Height < height || s.CatchingUp {
			return fmt.Errorf("at height %d, catching up: %t", s.Height, s.CatchingUp)
		}
		return nil
	}, "%s at height %d", node.name, height)
}

// requireProgress checks that a node commits new blocks.
func (n *network) requireProgress(node *node) {
	n.t.Helper()
	n.waitHeight(node, n.height(node)+3)
}

// requireAgreement checks that the nodes have the same block and state at a recent height.
func (n *network) requireAgreement(nodes ...*node) {
	n.t.Helper()
	height := n.height(nodes[0])
	type header struct {
		Header struct {
			Height         string `json:"height"`
			AppHash        string `json:"app_hash"`
			ValidatorsHash string `json:"validators_hash"`
			LastBlockID    struct {
				Hash string `json:"hash"`
			} `json:"last_block_id"`
		} `json:"header"`
	}
	var want header
	for i, node := range nodes {
		n.waitHeight(node, height)
		var got header
		require.NoError(n.t, rpc(node, fmt.Sprintf("header?height=%d", height), &got))
		require.NotEmpty(n.t, got.Header.AppHash)
		if i == 0 {
			want = got
		}
		require.Equal(n.t, want, got, "%s and %s disagree", nodes[0].name, node.name)
	}
}

func (n *network) eventually(check func() error, what string, args ...any) {
	n.t.Helper()
	deadline := time.Now().Add(patience)
	for {
		err := check()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			require.NoError(n.t, err, "waited for: %s", fmt.Sprintf(what, args...))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// addFullNode creates the home of one more node that knows the genesis file and the peers.
func (n *network) addFullNode(name string) *node {
	n.t.Helper()
	n.extra++
	index := 3 + n.extra
	node := n.newNode(index, name)
	n.must(node.home, "init", name, "--chain-id", chainID)
	for _, file := range []string{"genesis.json", "config.toml", "app.toml", "client.toml"} {
		data, err := os.ReadFile(filepath.Join(n.nodes[0].home, "config", file))
		require.NoError(n.t, err)
		text := string(data)
		if file != "genesis.json" {
			for _, offset := range []int{0, 100, 200, 300, 400} { // see init.sh; the peer list keeps its ports
				old, repl := fmt.Sprintf("127.0.0.1:%d\"", n.basePort+offset), fmt.Sprintf("127.0.0.1:%d\"", n.basePort+offset+index)
				text = strings.ReplaceAll(text, old, repl)
			}
		}
		require.NoError(n.t, os.WriteFile(filepath.Join(node.home, "config", file), []byte(text), 0o600))
	}
	n.nodes = append(n.nodes, node)
	return node
}

func rpc(node *node, path string, into any) error {
	client := http.Client{Timeout: 3 * time.Second}
	res, err := client.Get(node.rpc + "/" + path)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return err
	}
	if len(envelope.Error) > 0 {
		return fmt.Errorf("rpc %s: %s", path, envelope.Error)
	}
	return json.Unmarshal(envelope.Result, into)
}

func tcp(node *node) string { return strings.Replace(node.rpc, "http", "tcp", 1) }

func atoi(s string) int64 {
	v, _ := strconv.ParseInt(s, 10, 64)
	return v
}

func tail(path string, lines int) string {
	data, _ := os.ReadFile(path)
	all := strings.Split(strings.TrimSpace(string(data)), "\n")
	return strings.Join(all[max(0, len(all)-lines):], "\n")
}

// waitLog waits until a node writes a text after its last start.
func (n *network) waitLog(node *node, text string) {
	n.t.Helper()
	n.eventually(func() error {
		data, err := os.ReadFile(filepath.Join(n.dir, node.name+".log"))
		if err != nil {
			return err
		}
		if !strings.Contains(string(data[node.logStart:]), text) {
			return fmt.Errorf("not in the log of %s", node.name)
		}
		return nil
	}, "%q in the log of %s", text, node.name)
}
