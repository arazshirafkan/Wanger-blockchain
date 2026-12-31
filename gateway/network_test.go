// Package gateway tests the two programs as processes against a real network.
package gateway

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"

	wanger "github.com/arazshirafkan/Wanger-blockchain/sdk/go"
)

type gateway struct {
	t         *testing.T
	bin, base string
	args      []string
	cmd       *exec.Cmd
}

func (g *gateway) start() {
	g.cmd = exec.Command(g.bin, g.args...)
	g.cmd.Stderr = os.Stderr
	require.NoError(g.t, g.cmd.Start())
	require.Eventually(g.t, func() bool {
		res, err := http.Get(g.base + "/readyz")
		if err != nil {
			return false
		}
		defer res.Body.Close()
		return res.StatusCode == 200
	}, 30*time.Second, 200*time.Millisecond)
}

func (g *gateway) stop(signal os.Signal) {
	require.NoError(g.t, g.cmd.Process.Signal(signal))
	_ = g.cmd.Wait()
}

type object = map[string]any

func (g *gateway) call(method, path string, body any, headers ...string) (int, object) {
	g.t.Helper()
	data, err := json.Marshal(body)
	require.NoError(g.t, err)
	req, err := http.NewRequestWithContext(g.t.Context(), method, g.base+path, bytes.NewReader(data))
	require.NoError(g.t, err)
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := http.DefaultClient.Do(req)
	require.NoError(g.t, err)
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	require.NoError(g.t, err)
	var answer object
	require.NoError(g.t, json.Unmarshal(raw, &answer), "%s %s: %s", method, path, raw)
	return res.StatusCode, answer
}

func (g *gateway) get(path string) object {
	g.t.Helper()
	status, answer := g.call("GET", path, nil)
	require.Equal(g.t, 200, status, "%s: %v", path, answer)
	return answer
}

func (g *gateway) state(hash string) object {
	_, answer := g.call("GET", "/v1/transactions/"+hash, nil)
	return answer
}

func (g *gateway) waitFor(hash, want string) object {
	g.t.Helper()
	var last object
	require.Eventually(g.t, func() bool { last = g.state(hash); return last["state"] == want }, 60*time.Second, 250*time.Millisecond, "%v", &last)
	return last
}

func errorCode(answer object) any {
	e, _ := answer["error"].(object)
	return e["code"]
}

func TestGateway(t *testing.T) {
	if os.Getenv("WANGER_GRPC") == "" {
		t.Skip("needs a network: make test-gateway")
	}
	dir := t.TempDir()
	out, err := exec.Command("go", "build", "-o", dir+"/", "./cmd/...").CombinedOutput()
	require.NoError(t, err, string(out))
	g := &gateway{t: t, bin: dir + "/wanger-gateway", base: "http://127.0.0.1:18080"}
	chainID, db := os.Getenv("WANGER_CHAIN_ID"), dir+"/g.db"
	g.args = []string{
		"serve", "--db", db, "--listen", "127.0.0.1:18080", "--metrics", "127.0.0.1:18082", "--chain-id", chainID, "--rate", "1000",
		"--rpc", os.Getenv("WANGER_RPC"), "--grpc", os.Getenv("WANGER_GRPC"), "--rest", os.Getenv("WANGER_REST"), "--origins", "https://wallet.example",
	}
	g.start()
	defer func() { g.stop(syscall.SIGTERM) }()

	c, err := wanger.Dial(t.Context(), wanger.Config{ChainID: chainID, Endpoint: os.Getenv("WANGER_GRPC"), Insecure: true})
	require.NoError(t, err)
	defer c.Close()
	key := func(name string) wanger.Key {
		data, err := os.ReadFile(filepath.Join(os.Getenv("WANGER_HOME"), name+".mnemonic"))
		require.NoError(t, err)
		k, err := wanger.KeyFromMnemonic(strings.TrimSpace(string(data)), 0)
		require.NoError(t, err)
		return k
	}
	alice, bob := key("alice"), key("bob")
	pay := func(amount int64, o wanger.Options) (*wanger.Signed, object) {
		s, err := c.Sign(t.Context(), alice, []sdk.Msg{wanger.Transfer(alice.Address(), bob.Address(), amount)}, o)
		require.NoError(t, err)
		return s, object{"tx_bytes": base64.StdEncoding.EncodeToString(s.Bytes)}
	}

	t.Run("a submitted transaction is followed into its block", func(t *testing.T) {
		s, body := pay(1000, wanger.Options{Memo: "hello"})
		status, answer := g.call("POST", "/v1/transactions", body, "Idempotency-Key", "order-1")
		require.Equal(t, 202, status, answer)
		require.Equal(t, "submitted", answer["state"])
		require.Equal(t, false, answer["final"])
		status, again := g.call("POST", "/v1/transactions", body, "Idempotency-Key", "order-1")
		require.Equal(t, 202, status)
		require.Equal(t, s.Hash, again["hash"])
		done := g.waitFor(s.Hash, "committed")
		require.Equal(t, true, done["final"])
		tx := done["transaction"].(object)
		require.Equal(t, "hello", tx["memo"])
		require.Contains(t, fmt.Sprint(tx["messages"]), bob.Address())
		_, other := pay(1000, wanger.Options{})
		status, answer = g.call("POST", "/v1/transactions", other, "Idempotency-Key", "order-1")
		require.Equal(t, 409, status)
		require.Equal(t, "idempotency_conflict", errorCode(answer))
	})
	t.Run("refused, failed, replaced and expired", func(t *testing.T) {
		_, cheap := pay(1, wanger.Options{Fee: 1, GasLimit: 200_000})
		status, answer := g.call("POST", "/v1/transactions", cheap)
		require.Equal(t, 422, status)
		require.Equal(t, "insufficient_fee", errorCode(answer))

		first, body := pay(1<<60, wanger.Options{GasLimit: 200_000})
		second, late := pay(2, wanger.Options{Lifetime: 8})
		status, _ = g.call("POST", "/v1/transactions", body)
		require.Equal(t, 202, status)
		require.Equal(t, "failed", g.waitFor(first.Hash, "failed")["code"])
		status, answer = g.call("POST", "/v1/transactions", late)
		require.Equal(t, 409, status)
		require.Equal(t, "sequence_mismatch", errorCode(answer))
		require.Equal(t, "rejected", g.state(second.Hash)["state"])

		status, answer = g.call("POST", "/v1/transactions", object{"tx_bytes": "AAAA"})
		require.Equal(t, 422, status)
		require.Equal(t, "invalid_transaction", errorCode(answer))
		status, _ = g.call("POST", "/v1/transactions", object{"tx": 1})
		require.Equal(t, 400, status)
	})
	t.Run("the node is away, then the gateway crashes", func(t *testing.T) {
		pattern := "start --home " + os.Getenv("WANGER_DIR") + "/node0"
		s, body := pay(5, wanger.Options{Lifetime: 1000})
		dead, deadBody := pay(6, wanger.Options{Lifetime: 1})
		require.NoError(t, exec.Command("pkill", "-STOP", "-f", pattern).Run())
		defer func() { _ = exec.Command("pkill", "-CONT", "-f", pattern).Run() }()
		status, answer := g.call("POST", "/v1/transactions", body)
		require.Equal(t, 202, status, answer)
		status, _ = g.call("POST", "/v1/transactions", deadBody)
		require.Equal(t, 202, status)
		status, _ = g.call("GET", "/v1/fees", nil)
		require.Equal(t, 502, status)
		res, err := http.Get(g.base + "/readyz")
		require.NoError(t, err)
		require.NoError(t, res.Body.Close())
		require.Equal(t, 503, res.StatusCode)
		require.Equal(t, "submitted", g.state(s.Hash)["state"], "nobody claims success")
		g.stop(syscall.SIGKILL)
		require.NoError(t, exec.Command("pkill", "-CONT", "-f", pattern).Run())
		g.start()
		g.waitFor(s.Hash, "committed")
		require.Contains(t, []any{"expired", "replaced"}, func() any {
			require.Eventually(t, func() bool { return g.state(dead.Hash)["final"] == true }, 30*time.Second, 200*time.Millisecond)
			return g.state(dead.Hash)["state"]
		}())
	})
	t.Run("the index is complete", func(t *testing.T) {
		require.NoError(t, exec.Command(g.bin, "add-key", "--db", db, "--rate", "1", "tmp").Run())
		var count float64
		next, blocks := "", int64(0)
		for {
			page := g.get("/v1/blocks?limit=100&before=" + next)
			for _, b := range page["blocks"].([]any) {
				count += b.(object)["tx_count"].(float64)
				blocks++
			}
			if page["next"] == nil {
				break
			}
			next = page["next"].(string)
		}
		network := g.get("/v1/network")
		require.GreaterOrEqual(t, fmt.Sprint(network["tx_count"]), fmt.Sprint(int(count)))
		require.Equal(t, "1", network["first_height"])
		require.Positive(t, blocks)
		var chain struct {
			Block struct {
				Header struct {
					AppHash string `json:"app_hash"`
				}
			}
		}
		res, err := http.Get(os.Getenv("WANGER_REST") + "/cosmos/base/tendermint/v1beta1/blocks/5")
		require.NoError(t, err)
		defer res.Body.Close()
		require.NoError(t, json.NewDecoder(res.Body).Decode(&chain))
		raw, err := base64.StdEncoding.DecodeString(chain.Block.Header.AppHash)
		require.NoError(t, err)
		require.Equal(t, fmt.Sprintf("%X", raw), g.get("/v1/blocks/5")["block"].(object)["app_hash"])

		history := g.get("/v1/accounts/" + bob.Address() + "/transactions?limit=2")
		require.Len(t, history["transactions"], 2)
	})
	t.Run("questions", func(t *testing.T) {
		require.Equal(t, "5000", g.get("/v1/fees?gas_limit=200000")["fee"])
		account := g.get("/v1/accounts/" + alice.Address())
		require.Equal(t, true, account["exists"])
		validators := g.get("/v1/validators")["validators"].([]any)
		require.Len(t, validators, 4)
		operator := validators[0].(object)["address"].(string)
		require.Equal(t, validators[0], any(g.get("/v1/validators/"+operator)))
		var bonded int
		for _, v := range validators { // the one that was away may be jailed by now
			if v.(object)["status"] == "bonded" {
				bonded++
			}
		}
		require.GreaterOrEqual(t, bonded, 3)
		require.Empty(t, g.get("/v1/proposals")["proposals"])
		for q, kind := range map[string]string{"3": "block", operator: "validator", alice.Address(): "account"} {
			require.Equal(t, kind, g.get("/v1/search?q=" + q)["kind"])
		}
		for path, want := range map[string]int{
			"/v1/search?q=nothing": 404, "/v1/blocks/99999999": 404, "/v1/transactions/12": 400, "/v1/accounts/cosmos1x": 400, "/v1/blocks?limit=1000": 400,
			"/v1/nothing": 404, "/v1/proposals/77": 404, "/v1/usage": 401, "/node/cosmos/tx/v1beta1/txs?query=x": 403, "/node/../metrics": 404,
		} {
			status, answer := g.call("GET", path, nil)
			require.Equal(t, want, status, "%s %v", path, answer)
			require.NotEmpty(t, errorCode(answer), path)
		}
		status, _ := g.call("GET", "/v1/usage", nil, "Authorization", "Bearer wk_wrong")
		require.Equal(t, 401, status)
		require.Contains(t, fmt.Sprint(g.get("/node/wanger/fees/v1/params")), "0.025")
		status, _ = g.call("POST", "/node/cosmos/tx/v1beta1/simulate", object{"tx_bytes": strings.Repeat("A", 300<<10)})
		require.Equal(t, 413, status)
	})
	t.Run("keys, limits and pages of others", func(t *testing.T) {
		out, err := exec.Command(g.bin, "add-key", "--db", db, "--rate", "2", "shop").Output()
		require.NoError(t, err)
		auth := []string{"Authorization", "Bearer " + strings.TrimSpace(string(out))}
		codes := map[int]int{}
		for range 20 {
			status, _ := g.call("GET", "/v1/blocks/1", nil, auth...)
			codes[status]++
		}
		require.Positive(t, codes[429])
		require.Positive(t, codes[200])
		require.NoError(t, exec.Command(g.bin, "revoke-key", "--db", db, "shop").Run())
		status, _ := g.call("GET", "/v1/blocks/1", nil, auth...)
		require.Equal(t, 401, status)
		for origin, want := range map[string]string{"https://wallet.example": "https://wallet.example", "https://evil.example": ""} {
			req, err := http.NewRequestWithContext(t.Context(), "GET", g.base+"/node/wanger/fees/v1/params", nil)
			require.NoError(t, err)
			req.Header.Set("Origin", origin)
			res, err := http.DefaultClient.Do(req)
			require.NoError(t, err)
			require.NoError(t, res.Body.Close())
			require.Equal(t, want, res.Header.Get("Access-Control-Allow-Origin"))
		}
		res, err := http.Get("http://127.0.0.1:18082/metrics")
		require.NoError(t, err)
		defer res.Body.Close()
		text, err := io.ReadAll(res.Body)
		require.NoError(t, err)
		require.Contains(t, string(text), `wanger_gateway_requests_total{route="refused",status="429"}`)
		require.Contains(t, string(text), "wanger_gateway_index_broken 0")
	})
	t.Run("the faucet pays once", func(t *testing.T) {
		f := &gateway{t: t, base: "http://127.0.0.1:18081"}
		cmd := exec.Command(dir+"/wanger-faucet", "--listen", "127.0.0.1:18081", "--chain-id", chainID, "--grpc", os.Getenv("WANGER_GRPC"),
			"--db", dir+"/f.db", "--mnemonic-file", os.Getenv("WANGER_HOME")+"/bob.mnemonic", "--per-client", "2", "--amount", "1000000")
		cmd.Stderr = os.Stderr
		require.NoError(t, cmd.Start())
		defer func() { _ = cmd.Process.Signal(syscall.SIGTERM); require.NoError(t, cmd.Wait()) }()
		require.Eventually(t, func() bool {
			res, err := http.Get(f.base + "/healthz")
			return err == nil && res.Body.Close() == nil && res.StatusCode == 200
		}, 20*time.Second, 100*time.Millisecond)
		fresh := func() string {
			words, err := wanger.NewMnemonic()
			require.NoError(t, err)
			k, err := wanger.KeyFromMnemonic(words, 0)
			require.NoError(t, err)
			return k.Address()
		}
		address := fresh()
		status, answer := f.call("POST", "/v1/fund", object{"address": address})
		require.Equal(t, 200, status, answer)
		balance, err := c.Balance(t.Context(), address)
		require.NoError(t, err)
		require.Equal(t, int64(1_000_000), balance.Int64())
		status, _ = f.call("POST", "/v1/fund", object{"address": address})
		require.Equal(t, 429, status)
		status, _ = f.call("POST", "/v1/fund", object{"address": "cosmos1"})
		require.Equal(t, 400, status)
		status, _ = f.call("POST", "/v1/fund", object{"address": fresh()})
		require.Equal(t, 200, status)
		status, _ = f.call("POST", "/v1/fund", object{"address": fresh()})
		require.Equal(t, 429, status, "this network address had its share")
	})
}
