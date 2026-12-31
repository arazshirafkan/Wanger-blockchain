//go:build e2e && load

package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"

	"github.com/cosmos/cosmos-sdk/client"
	clienttx "github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

const gasPerTransfer = 120_000

type account struct {
	key      *secp256k1.PrivKey
	address  sdk.AccAddress
	number   uint64
	sequence uint64
	lock     sync.Mutex
}

// loader sends signed transfers and notes when each one appears in a block.
type loader struct {
	n        *network
	txConfig client.TxConfig
	accounts []*account
	targets  []*node // get the transactions
	next     atomic.Int64
	height   int64 // last block that watch has seen
	http     *http.Client

	lock     sync.Mutex
	sent     map[string]time.Time
	latency  []time.Duration
	blocks   []blockSeen
	accepted int
	errors   map[string]int

	stop context.CancelFunc
	done sync.WaitGroup
}

type blockSeen struct {
	height int64
	time   time.Time // block time
	txs    int
}

func newLoader(n *network, accounts int) *loader {
	n.t.Helper()
	temp := app.New(log.NewNopLogger(), dbm.NewMemDB(), true, simtestutil.NewAppOptionsWithFlagHome(n.t.TempDir()))
	l := &loader{
		n: n, targets: n.nodes[:3], txConfig: temp.TxConfig(), sent: map[string]time.Time{}, errors: map[string]int{},
		http: &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 512, MaxConnsPerHost: 512}},
	}
	raw, err := hex.DecodeString(n.exportKey("alice"))
	require.NoError(n.t, err)
	alice := &account{key: &secp256k1.PrivKey{Key: raw}}
	alice.address = sdk.AccAddress(alice.key.PubKey().Address())
	l.lookUp(alice)
	for i := range accounts {
		key := secp256k1.GenPrivKeyFromSecret(fmt.Appendf(nil, "load test account %d", i))
		l.accounts = append(l.accounts, &account{key: key, address: sdk.AccAddress(key.PubKey().Address())})
	}
	for group := range slices.Chunk(l.accounts, 200) {
		coins := func(count int) sdk.Coins {
			return sdk.NewCoins(sdk.NewInt64Coin(app.BaseDenom, int64(count)*20_000_000))
		}
		msg := &banktypes.MsgMultiSend{Inputs: []banktypes.Input{banktypes.NewInput(alice.address, coins(len(group)))}}
		for _, a := range group {
			msg.Outputs = append(msg.Outputs, banktypes.NewOutput(a.address, coins(1)))
		}
		code, text, hash := l.broadcast(n.nodes[0], l.sign(alice, msg, 20_000_000))
		require.Zero(n.t, code, text)
		alice.sequence++
		n.eventually(func() error {
			var res struct{}
			return rpc(n.nodes[0], "tx?hash=0x"+hash, &res)
		}, "the accounts to be funded")
	}
	var workers sync.WaitGroup
	for group := range slices.Chunk(l.accounts, max(1, accounts/16)) {
		workers.Go(func() {
			for _, a := range group {
				l.lookUp(a)
			}
		})
	}
	workers.Wait()
	l.height = n.height(n.nodes[0])
	return l
}

func (n *network) exportKey(name string) string {
	cmd := n.command("keys", "export", name, "--unarmored-hex", "--unsafe", "--keyring-backend", "test", "--home", n.accounts())
	cmd.Stdin = strings.NewReader("y\n")
	out, err := cmd.CombinedOutput()
	require.NoError(n.t, err)
	return regexp.MustCompile(`[0-9a-f]{64}`).FindString(string(out))
}

// lookUp reads the number and the sequence of an account from the chain.
func (l *loader) lookUp(a *account) {
	req, _ := http.NewRequest(http.MethodGet, strings.Replace(l.n.nodes[0].rpc, strconv.Itoa(l.n.basePort), strconv.Itoa(l.n.basePort+300), 1)+
		"/cosmos/auth/v1beta1/account_info/"+a.address.String(), nil)
	res, err := l.http.Do(req)
	require.NoError(l.n.t, err)
	defer res.Body.Close()
	var info struct {
		Info struct {
			Number   string `json:"account_number"`
			Sequence string `json:"sequence"`
		} `json:"info"`
	}
	require.NoError(l.n.t, json.NewDecoder(res.Body).Decode(&info))
	a.number, err = strconv.ParseUint(info.Info.Number, 10, 64) // numbers of new accounts are hashes and use all 64 bits
	require.NoError(l.n.t, err)
	a.sequence = uint64(atoi(info.Info.Sequence))
}

func (l *loader) sign(a *account, msg sdk.Msg, gas uint64) []byte {
	b := l.txConfig.NewTxBuilder()
	_ = b.SetMsgs(msg)
	b.SetGasLimit(gas)
	b.SetFeeAmount(sdk.NewCoins(sdk.NewInt64Coin(app.BaseDenom, int64(gas)/40)))
	mode := signing.SignMode_SIGN_MODE_DIRECT
	_ = b.SetSignatures(signing.SignatureV2{PubKey: a.key.PubKey(), Data: &signing.SingleSignatureData{SignMode: mode}, Sequence: a.sequence})
	data := authsigning.SignerData{ChainID: chainID, AccountNumber: a.number, Sequence: a.sequence, Address: a.address.String(), PubKey: a.key.PubKey()}
	sig, err := clienttx.SignWithPrivKey(context.Background(), mode, data, b, a.key, l.txConfig, a.sequence)
	require.NoError(l.n.t, err)
	_ = b.SetSignatures(sig)
	raw, err := l.txConfig.TxEncoder()(b.GetTx())
	require.NoError(l.n.t, err)
	return raw
}

// broadcast returns the code of the node, its message and the hash. Code -1 means that the node did not answer.
func (l *loader) broadcast(node *node, tx []byte) (int, string, string) {
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "broadcast_tx_sync", "params": map[string]any{"tx": tx}})
	res, err := l.http.Post(node.rpc, "application/json", bytes.NewReader(body))
	if err != nil {
		return -1, "no answer", ""
	}
	defer res.Body.Close()
	var out struct {
		Result struct {
			Code int    `json:"code"`
			Log  string `json:"log"`
			Hash string `json:"hash"`
		} `json:"result"`
		Error *struct {
			Data string `json:"data"`
		} `json:"error"`
	}
	data, _ := io.ReadAll(res.Body)
	if json.Unmarshal(data, &out) != nil {
		return -1, "no JSON", ""
	}
	if out.Error != nil {
		return -2, out.Error.Data, ""
	}
	return out.Result.Code, out.Result.Log, out.Result.Hash
}

var expectedSequence = regexp.MustCompile(`expected (\d+), got`)

func (l *loader) sendOne() {
	i := l.next.Add(1)
	a := l.accounts[i%int64(len(l.accounts))]
	a.lock.Lock()
	defer a.lock.Unlock()
	to := l.accounts[(i+7)%int64(len(l.accounts))].address
	tx := l.sign(a, banktypes.NewMsgSend(a.address, to, sdk.NewCoins(sdk.NewInt64Coin(app.BaseDenom, 1))), gasPerTransfer)
	hash := fmt.Sprintf("%X", sha256.Sum256(tx))
	l.lock.Lock()
	l.sent[hash] = time.Now()
	l.lock.Unlock()
	// One account always uses the same node, so that its transactions stay in order.
	code, text, _ := l.broadcast(l.targets[i%int64(len(l.accounts))%int64(len(l.targets))], tx)
	if code == 0 {
		a.sequence++
	} else if strings.Contains(text, "already exists in cache") { // accepted before, but the answer was lost
		a.sequence++
	} else if m := expectedSequence.FindStringSubmatch(text); m != nil {
		a.sequence, _ = strconv.ParseUint(m[1], 10, 64)
	}
	l.lock.Lock()
	defer l.lock.Unlock()
	if code == 0 {
		l.accepted++
		return
	}
	delete(l.sent, hash)
	switch {
	case strings.Contains(text, "signature verification failed"):
		text = "invalid signature"
	case strings.Contains(text, "mempool is full"):
		text = "mempool is full"
	case strings.Contains(text, "sequence"):
		text = "wrong sequence"
	}
	l.errors[text]++
}

// watch follows the blocks of the first node.
func (l *loader) watch(ctx context.Context) {
	for ctx.Err() == nil {
		var res struct {
			Block struct {
				Header struct {
					Time time.Time `json:"time"`
				} `json:"header"`
				Data struct {
					Txs []string `json:"txs"`
				} `json:"data"`
			} `json:"block"`
		}
		if rpc(l.n.nodes[0], fmt.Sprintf("block?height=%d", l.height+1), &res) != nil || res.Block.Header.Time.IsZero() {
			time.Sleep(25 * time.Millisecond)
			continue
		}
		l.height++
		now := time.Now()
		l.lock.Lock()
		l.blocks = append(l.blocks, blockSeen{l.height, res.Block.Header.Time, len(res.Block.Data.Txs)})
		for _, tx := range res.Block.Data.Txs {
			raw, _ := base64.StdEncoding.DecodeString(tx)
			hash := fmt.Sprintf("%X", sha256.Sum256(raw))
			if at, ok := l.sent[hash]; ok {
				l.latency = append(l.latency, now.Sub(at))
				delete(l.sent, hash)
			}
		}
		l.lock.Unlock()
	}
}

func (l *loader) start(rate int) {
	ctx, cancel := context.WithCancel(context.Background())
	l.stop = cancel
	l.done.Go(func() { l.watch(ctx) })
	if rate == 0 {
		return
	}
	work := make(chan struct{}, rate) // at most a second behind; what does not fit is not offered
	for range min(256, max(16, rate/2)) {
		l.done.Go(func() {
			for range work {
				l.sendOne()
			}
		})
	}
	l.done.Go(func() {
		defer close(work)
		begin, offered := time.Now(), 0
		for ctx.Err() == nil {
			for due := int(time.Since(begin).Seconds() * float64(rate)); offered < due; offered++ {
				select {
				case work <- struct{}{}:
				default:
					l.lock.Lock()
					l.errors["the generator could not keep up"]++
					l.lock.Unlock()
				}
			}
			time.Sleep(5 * time.Millisecond)
		}
	})
}

// measurement is what one step of a load test reports. All times are in milliseconds.
type measurement struct {
	Step          string         `json:"step"`
	Seconds       float64        `json:"seconds"`
	OfferedRate   int            `json:"offered_tx_per_s"`
	Accepted      int            `json:"accepted"`
	Errors        map[string]int `json:"errors,omitempty"`
	ErrorPercent  float64        `json:"error_percent"`
	Committed     int            `json:"committed"`
	TPS           float64        `json:"committed_tx_per_s"`
	Waiting       int            `json:"not_yet_in_a_block"`
	Blocks        int            `json:"blocks"`
	BlockMean     int64          `json:"block_time_mean_ms"`
	BlockMax      int64          `json:"block_time_max_ms"`
	LatencyMedian int64          `json:"latency_p50_ms"`
	LatencyP95    int64          `json:"latency_p95_ms"`
	LatencyP99    int64          `json:"latency_p99_ms"`
	CPU           float64        `json:"cpu_cores_per_node"`
	MemoryMiB     int64          `json:"memory_max_mib"`
	DiskMiB       float64        `json:"disk_growth_mib_per_node"`
	Note          string         `json:"note,omitempty"`
}

func percentile(values []time.Duration, p float64) int64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[int(float64(len(values)-1)*p)].Milliseconds()
}

// measure offers a rate for some time and reports what the network made of it.
func (l *loader) measure(step string, rate int, length time.Duration, during func()) measurement {
	l.lock.Lock()
	l.latency, l.blocks, l.accepted, l.errors = nil, nil, 0, map[string]int{}
	l.lock.Unlock()
	cpu, disk, begin := l.n.cpu(), l.n.disk(), time.Now()
	var memory int64
	l.start(rate)
	sampled := make(chan struct{})
	go func() {
		defer close(sampled)
		for time.Since(begin) < length {
			memory = max(memory, l.n.memory())
			time.Sleep(500 * time.Millisecond)
		}
	}()
	if during != nil {
		during()
	}
	<-sampled
	seconds := time.Since(begin).Seconds()
	cpuUsed := l.n.cpu() - cpu
	l.stop()
	l.done.Wait()

	l.lock.Lock()
	defer l.lock.Unlock()
	m := measurement{
		Step: step, Seconds: round(seconds), OfferedRate: rate, Accepted: l.accepted, Errors: l.errors, Waiting: len(l.sent),
		Blocks: len(l.blocks), LatencyMedian: percentile(l.latency, .5), LatencyP95: percentile(l.latency, .95), LatencyP99: percentile(l.latency, .99),
		CPU: round(cpuUsed / seconds / 4), MemoryMiB: memory >> 20, DiskMiB: round(float64(l.n.disk()-disk) / 4 / (1 << 20)),
	}
	failed := 0
	for _, count := range l.errors {
		failed += count
	}
	if total := failed + l.accepted; total > 0 {
		m.ErrorPercent = round(100 * float64(failed) / float64(total))
	}
	for i, b := range l.blocks {
		m.Committed += b.txs
		if i > 0 {
			m.BlockMax = max(m.BlockMax, b.time.Sub(l.blocks[i-1].time).Milliseconds())
		}
	}
	m.TPS = round(float64(m.Committed) / seconds)
	if k := len(l.blocks) - 1; k > 0 {
		m.BlockMean = l.blocks[k].time.Sub(l.blocks[0].time).Milliseconds() / int64(k)
	}
	report(l.n.t, m)
	return m
}

// drained is how the network works off a backlog.
type drained struct {
	Step    string  `json:"step"`
	Backlog int     `json:"backlog"`
	Seconds float64 `json:"recovery_seconds"`
	Lost    int     `json:"accepted_but_never_in_a_block"`
}

// drain waits until all mempools are empty, and counts what was accepted but is gone.
func (l *loader) drain(step string, limit time.Duration) drained {
	begin, idle := time.Now(), 0
	l.lock.Lock()
	d := drained{Step: "backlog after " + step, Backlog: len(l.sent)}
	left := d.Backlog
	l.lock.Unlock()
	l.start(0)
	for left > 0 && idle < 20 && time.Since(begin) < limit {
		time.Sleep(100 * time.Millisecond)
		l.lock.Lock()
		before := left
		left = len(l.sent)
		l.lock.Unlock()
		if left < before {
			d.Seconds = round(time.Since(begin).Seconds())
		}
		idle++
		for _, node := range l.n.nodes[:4] {
			if left < before || l.n.waiting(node) > 0 {
				idle = 0
			}
		}
	}
	l.stop()
	l.done.Wait()
	require.Less(l.n.t, time.Since(begin), limit, "the mempools do not empty")
	l.lock.Lock()
	defer l.lock.Unlock()
	d.Lost = len(l.sent)
	clear(l.sent)
	report(l.n.t, d)
	return d
}

// waiting is the number of transactions in the mempool of a node.
func (n *network) waiting(node *node) int64 {
	var size struct {
		Txs string `json:"n_txs"`
	}
	if rpc(node, "num_unconfirmed_txs", &size) != nil {
		return 0
	}
	return atoi(size.Txs)
}

func round(v float64) float64 { return float64(int64(v*100+.5)) / 100 }

// report prints a result and appends it to the file LOAD_OUT, one JSON object per line.
func report(t testing.TB, result any) {
	t.Helper()
	line, err := json.Marshal(result)
	require.NoError(t, err)
	t.Logf("%s", line)
	if path := os.Getenv("LOAD_OUT"); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		require.NoError(t, err)
		_, err = fmt.Fprintf(f, "%s\n", line)
		require.NoError(t, errors.Join(err, f.Close()))
	}
}

// cpu is the processor time that the running nodes have used, in seconds.
func (n *network) cpu() float64 {
	total := 0.0
	for _, node := range n.nodes[:4] {
		if node.cmd == nil {
			continue
		}
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", node.cmd.Process.Pid))
		if err != nil {
			continue
		}
		fields := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
		total += float64(atoi(fields[11])+atoi(fields[12])) / 100 // clock ticks
	}
	return total
}

// memory is the resident memory of the biggest node.
func (n *network) memory() int64 {
	var biggest int64
	for _, node := range n.nodes[:4] {
		cmd := node.cmd
		if cmd == nil {
			continue
		}
		data, _ := os.ReadFile(fmt.Sprintf("/proc/%d/statm", cmd.Process.Pid))
		if fields := strings.Fields(string(data)); len(fields) > 1 {
			biggest = max(biggest, atoi(fields[1])*int64(os.Getpagesize()))
		}
	}
	return biggest
}

// disk is the size of the data directories of the four validators.
func (n *network) disk() int64 {
	var total int64
	for _, node := range n.nodes[:4] {
		_ = filepath.WalkDir(filepath.Join(node.home, "data"), func(_ string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				if info, err := entry.Info(); err == nil {
					total += info.Size()
				}
			}
			return nil // databases delete files while we look
		})
	}
	return total
}
