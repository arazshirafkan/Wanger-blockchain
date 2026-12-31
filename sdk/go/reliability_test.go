package wanger

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

// end is what a client believes about one transaction.
type end struct {
	tx   *Signed
	code Code // "" is committed
}

// reliability is one line of the report.
type reliability struct {
	Step          string         `json:"step"`
	OfferedRate   int            `json:"offered_tx_per_s"`
	Seconds       float64        `json:"seconds"`
	Signed        int            `json:"signed"`
	Submissions   map[string]int `json:"first_answer_of_the_node"`
	Ends          map[string]int `json:"final_status"`
	NoEnd         int            `json:"without_final_status"`
	DroppedByNode int64          `json:"node_metric_rejected_txs"`
	Blocks        int            `json:"blocks_checked"`
	InBlocks      int            `json:"executed_in_a_block"`
	RefusedThere  int            `json:"refused_inside_a_block"`
	Twice         int            `json:"executed_twice"`
	WrongEnds     int            `json:"final_status_differs_from_the_blocks"`
	WrongBalances int            `json:"accounts_with_a_wrong_balance_or_sequence"`
	CommittedTPS  float64        `json:"committed_tx_per_s"`
	LatencyP50    int64          `json:"until_the_client_knows_p50_ms"`
	LatencyP99    int64          `json:"until_the_client_knows_p99_ms"`
	NotOffered    int            `json:"clients_too_busy"`
}

// TestReliability lets many clients pay at a rate, also far above what the network can do, and then compares what each client was
// told with all blocks: every transaction needs an end, the end must be true, and nothing may be paid twice.
//
// RELIABILITY="25,400,1600" are the rates. Run it with make test-reliability.
func TestReliability(t *testing.T) {
	if os.Getenv("RELIABILITY") == "" {
		t.Skip("make test-reliability")
	}
	client, alice, _ := dial(t)
	length := 30 * time.Second
	if d, err := time.ParseDuration(os.Getenv("RELIABILITY_STEP")); err == nil {
		length = d
	}
	const accounts, chained = 6000, 3 // a client has up to three payments under way that depend on each other
	var clients []*Client
	for i := range 3 {
		endpoint := os.Getenv("WANGER_GRPC")
		host, port, _ := strings.Cut(endpoint, ":")
		c, err := Dial(t.Context(), Config{ChainID: client.chainID, Endpoint: fmt.Sprintf("%s:%d", host, atoi(t, port)+i), Insecure: true})
		require.NoError(t, err)
		clients = append(clients, c)
		defer c.Close()
	}
	keys := make([]Key, accounts)
	for i := range keys {
		keys[i] = Key{secp256k1.GenPrivKeyFromSecret(fmt.Appendf(nil, "reliability %d", i))}
	}
	const start = 3_000_000
	for from := 0; from < accounts; from += 200 {
		msg := &banktypes.MsgMultiSend{Inputs: []banktypes.Input{{Address: alice.Address(), Coins: sdk.NewCoins(sdk.NewInt64Coin(app.BaseDenom, 200*start))}}}
		for _, k := range keys[from : from+200] {
			msg.Outputs = append(msg.Outputs, banktypes.Output{Address: k.Address(), Coins: sdk.NewCoins(sdk.NewInt64Coin(app.BaseDenom, start))})
		}
		_, err := client.Send(t.Context(), alice, []sdk.Msg{msg}, Options{GasLimit: 20_000_000})
		require.NoError(t, err)
	}
	sink := Key{secp256k1.GenPrivKeyFromSecret([]byte("sink"))}

	free := make(chan int, accounts)
	for i := range keys {
		free <- i
	}
	spent, used := make([]int64, accounts), make([]uint64, accounts)
	for _, text := range strings.Split(os.Getenv("RELIABILITY"), ",") {
		rate, err := strconv.Atoi(text)
		require.NoError(t, err)
		first, _, err := client.Height(t.Context())
		require.NoError(t, err)
		dropped := rejectedTxs(t)
		r := reliability{
			Step: fmt.Sprintf("%d transfers per second with recovery", rate), OfferedRate: rate, Submissions: map[string]int{}, Ends: map[string]int{},
		}
		var lock sync.Mutex
		var ends []end
		var waits []time.Duration
		var notOffered atomic.Int64
		var group sync.WaitGroup
		begin := time.Now()
		for sent := 0; time.Since(begin) < length; {
			for due := int(time.Since(begin).Seconds() * float64(rate)); sent+chained <= due; sent += chained {
				select {
				case i := <-free:
					group.Go(func() {
						defer func() { free <- i }()
						batch, took := payThree(t, clients[i%3], keys[i], sink, chained, &lock, r.Submissions)
						lock.Lock()
						defer lock.Unlock()
						ends, waits = append(ends, batch...), append(waits, took...)
						for _, e := range batch {
							if e.code == "" {
								spent[i] += e.tx.Fee + 1
								used[i]++
							}
						}
					})
				default:
					notOffered.Add(chained)
				}
			}
			time.Sleep(5 * time.Millisecond)
		}
		group.Wait() // every client waits until it knows the end
		r.Seconds = time.Since(begin).Round(10 * time.Millisecond).Seconds()
		r.NotOffered = int(notOffered.Load())
		r.DroppedByNode = rejectedTxs(t) - dropped

		last, _, err := client.Height(t.Context())
		require.NoError(t, err)
		executed := map[string]int{}
		for h := first + 1; h <= last; h++ {
			done, refused := executedIn(t, h)
			r.Blocks++
			r.RefusedThere += refused
			for _, hash := range done {
				executed[hash]++
			}
		}
		for _, e := range ends {
			r.Signed++
			name := string(e.code)
			if name == "" {
				name = "committed"
			}
			r.Ends[name]++
			n := executed[e.tx.Hash]
			r.InBlocks += min(n, 1)
			if n > 1 {
				r.Twice++
			}
			switch e.code {
			case "", Failed:
				if n != 1 {
					r.WrongEnds++
				}
			case Uncertain, Unavailable:
				r.NoEnd++
			default:
				if n != 0 {
					r.WrongEnds++
				}
			}
		}
		r.CommittedTPS = float64(int(float64(r.InBlocks)/r.Seconds*10)) / 10
		r.LatencyP50, r.LatencyP99 = part(waits, .5), part(waits, .99)
		r.WrongBalances = wrongAccounts(t, clients, keys, start, spent, used)
		line, err := json.Marshal(r)
		require.NoError(t, err)
		t.Logf("%s", line)
		if path := os.Getenv("LOAD_OUT"); path != "" {
			f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			require.NoError(t, err)
			_, err = fmt.Fprintf(f, "%s\n", line)
			require.NoError(t, err)
			require.NoError(t, f.Close())
		}
		require.Zero(t, r.NoEnd, "transactions without an end")
		if r.Submissions["mempool_full"] > 0 {
			require.Positive(t, r.DroppedByNode, "the alert TransactionsLost uses a metric that does not count")
		}
		require.Zero(t, r.WrongEnds, "a client was told something wrong")
		require.Zero(t, r.Twice)
		require.Zero(t, r.WrongBalances)
	}
}

func part(values []time.Duration, p float64) int64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	return values[int(float64(len(values)-1)*p)].Milliseconds()
}

// payThree signs payments with following sequences, submits all of them and waits for the end of each.
func payThree(
	t *testing.T, c *Client, key, to Key, count int, lock *sync.Mutex, answers map[string]int,
) (ends []end, took []time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
	defer cancel()
	msgs := []sdk.Msg{Transfer(key.Address(), to.Address(), 1)}
	var txs []*Signed
	for len(txs) < count {
		s, err := c.signAhead(ctx, key, msgs, Options{GasLimit: 120_000, Fee: 3_000}, uint64(len(txs)))
		if err != nil {
			if ctx.Err() != nil {
				return ends, took
			}
			time.Sleep(time.Second) // nothing was sent yet
			continue
		}
		txs = append(txs, s)
	}
	begin := time.Now()
	for _, s := range txs {
		err := c.Submit(ctx, s)
		name := string(CodeOf(err))
		if name == "" {
			name = "accepted"
		}
		lock.Lock()
		answers[name]++
		lock.Unlock()
	}
	for _, s := range txs { // whatever the node said: only the blocks decide
		_, err := c.Wait(ctx, s)
		ends = append(ends, end{tx: s, code: CodeOf(err)})
		took = append(took, time.Since(begin))
	}
	return ends, took
}

// rejectedTxs adds up what the mempools of three nodes say about transactions that they did not take. CometBFT counts there also
// those that it dropped after a good answer.
func rejectedTxs(t *testing.T) (total int64) {
	t.Helper()
	for i := range 3 {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/metrics", atoi(t, os.Getenv("WANGER_METRICS_PORT"))+i))
		require.NoError(t, err)
		body, err := io.ReadAll(res.Body)
		require.NoError(t, errors.Join(err, res.Body.Close()))
		if m := regexp.MustCompile(`(?m)^cometbft_mempool_rejected_txs\{.*} (\S+)$`).FindSubmatch(body); m != nil {
			n, err := strconv.ParseFloat(string(m[1]), 64)
			require.NoError(t, err)
			total += int64(n)
		}
	}
	return total
}

func atoi(t *testing.T, text string) int {
	t.Helper()
	n, err := strconv.Atoi(text)
	require.NoError(t, err)
	return n
}

func get(t *testing.T, path string, out any) {
	t.Helper()
	res, err := http.Get(os.Getenv("WANGER_RPC") + path)
	require.NoError(t, err)
	defer res.Body.Close()
	var envelope struct{ Result, Error json.RawMessage }
	require.NoError(t, json.NewDecoder(res.Body).Decode(&envelope))
	require.Empty(t, envelope.Error, "%s: %s", path, envelope.Error)
	require.NoError(t, json.Unmarshal(envelope.Result, out))
}

// executedIn reads the hashes of the executed transactions of a block from CometBFT, not with the code under test.
func executedIn(t *testing.T, height int64) (done []string, refused int) {
	t.Helper()
	var block struct {
		Block struct{ Data struct{ Txs [][]byte } }
	}
	get(t, fmt.Sprintf("/block?height=%d", height), &block)
	if len(block.Block.Data.Txs) == 0 {
		return nil, 0
	}
	var results struct {
		Txs []struct {
			Code   int
			Events []struct {
				Type       string
				Attributes []struct{ Key string }
			}
		} `json:"txs_results"`
	}
	get(t, fmt.Sprintf("/block_results?height=%d", height), &results)
	require.Len(t, results.Txs, len(block.Block.Data.Txs))
	for i, raw := range block.Block.Data.Txs {
		paid := false
		for _, e := range results.Txs[i].Events {
			for _, a := range e.Attributes {
				paid = paid || e.Type == "tx" && a.Key == "acc_seq"
			}
		}
		if paid {
			done = append(done, fmt.Sprintf("%X", sha256.Sum256(raw)))
		} else {
			refused++
		}
	}
	return done, refused
}

// wrongAccounts counts accounts that did not pay exactly what their client was told.
func wrongAccounts(t *testing.T, clients []*Client, keys []Key, start int64, spent []int64, used []uint64) int {
	t.Helper()
	var wrong atomic.Int64
	var group sync.WaitGroup
	for w := range 16 {
		group.Go(func() {
			for i := w; i < len(keys); i += 16 {
				_, sequence, err := clients[0].Account(t.Context(), keys[i].Address())
				balance, err2 := clients[0].Balance(t.Context(), keys[i].Address())
				if errors.Join(err, err2) != nil || sequence != used[i] || !balance.Equal(sdkmath.NewInt(start-spent[i])) {
					wrong.Add(1)
				}
			}
		})
	}
	group.Wait()
	return int(wrong.Load())
}
