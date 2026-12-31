// Package api is the HTTP interface of the gateway.
package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/query"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	"github.com/arazshirafkan/Wanger-blockchain/chain/encoding"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/index"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/store"
	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/track"
	wanger "github.com/arazshirafkan/Wanger-blockchain/sdk/go"
)

// Options of the interface.
type Options struct {
	Store   *store.Store
	Index   *index.Indexer
	Track   *track.Tracker
	Client  *wanger.Client
	Log     *slog.Logger
	NodeURL string // REST interface of the node, for /node/
	// Rate is the number of requests per second for a client without a key.
	Rate float64
	// Proxies may say in X-Forwarded-For who the client is.
	Proxies []netip.Prefix
	// Origins of web pages that may use the interface.
	Origins []string
}

type server struct {
	Options
	limits limiter
	usage  usageCounter

	requests *prometheus.CounterVec
	duration prometheus.Histogram
	limited  prometheus.Counter
}

const (
	maxBody  = 256 << 10
	pageSize = 20
	maxPage  = 100
)

// apiError is what a client gets instead of an answer.
type apiError struct {
	status  int
	Code    string `json:"code"`
	Message string `json:"message"`
	Hash    string `json:"hash,omitempty"`
}

func (e *apiError) Error() string { return e.Code + ": " + e.Message }

func fail(status int, code, message string) *apiError {
	return &apiError{status: status, Code: code, Message: message}
}

var errNotFound = fail(http.StatusNotFound, "not_found", "there is no such thing on this chain")

type handler func(r *http.Request) (any, error)

// newRequestCounter begins with a zero for refused keys. Prometheus does not see the first value of a new counter as an increase, so
// without the zero the first wave of guessed keys after a start would raise no alert.
func newRequestCounter() *prometheus.CounterVec {
	c := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "wanger_gateway_requests_total", Help: "Answers by route and status."}, []string{"route", "status"})
	c.WithLabelValues("refused", "401")
	return c
}

// New returns the public handler and the one for metrics, which must stay internal. run writes the usage until its context ends.
func New(o Options) (public, metrics http.Handler, run func(context.Context), err error) {
	s := &server{
		Options: o, limits: limiter{clients: map[string]*allowance{}}, usage: usageCounter{counts: map[int64]*[2]int64{}},
		requests: newRequestCounter(),
		duration: prometheus.NewHistogram(prometheus.HistogramOpts{Name: "wanger_gateway_request_seconds", Help: "Time to answer.", Buckets: prometheus.ExponentialBuckets(0.002, 2.5, 9)}),
		limited:  prometheus.NewCounter(prometheus.CounterOpts{Name: "wanger_gateway_rate_limited_total", Help: "Requests refused because of the rate limit."}),
	}
	gauge := func(name, help string, value func() float64) prometheus.Collector {
		return prometheus.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help}, value)
	}
	registry := prometheus.NewRegistry()
	for _, c := range []prometheus.Collector{
		s.requests, s.duration, s.limited,
		gauge("wanger_gateway_index_height", "Newest block of the index.", func() float64 { return float64(o.Index.Height.Load()) }),
		gauge("wanger_gateway_node_height", "Newest block of the node.", func() float64 { return float64(o.Index.Head.Load()) }),
		gauge("wanger_gateway_index_broken", "1 if the indexer gave up.", func() float64 {
			if o.Index.Err() != nil {
				return 1
			}
			return 0
		}),
		gauge("wanger_gateway_open_transactions", "Submitted transactions without an end.", func() float64 {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			n, err := o.Store.OpenSubmissions(ctx)
			if err != nil {
				return math.NaN()
			}
			return float64(n)
		}),
	} {
		if err := registry.Register(c); err != nil {
			return nil, nil, nil, err
		}
	}

	mux := http.NewServeMux()
	for route, h := range map[string]handler{
		"GET /v1/network":                         s.network,
		"GET /v1/fees":                            s.fees,
		"GET /v1/blocks":                          s.blocks,
		"GET /v1/blocks/{height}":                 s.block,
		"GET /v1/transactions":                    s.transactions,
		"GET /v1/transactions/{hash}":             s.transaction,
		"POST /v1/transactions":                   s.submit,
		"GET /v1/accounts/{address}":              s.account,
		"GET /v1/accounts/{address}/transactions": s.transactions,
		"GET /v1/validators":                      s.validators,
		"GET /v1/validators/{address}":            s.validator,
		"GET /v1/proposals":                       s.proposals,
		"GET /v1/proposals/{id}":                  s.proposal,
		"GET /v1/search":                          s.search,
		"GET /v1/usage":                           s.myUsage,
	} {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) { s.answer(w, r, h) })
	}
	proxy, err := s.nodeProxy()
	if err != nil {
		return nil, nil, nil, err
	}
	mux.Handle("/node/", proxy)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.answer(w, r, func(*http.Request) (any, error) {
			return nil, fail(http.StatusNotFound, "no_route", "this address does not exist, see docs/developers/API_REFERENCE.md")
		})
	})

	outer := http.NewServeMux()
	outer.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	outer.HandleFunc("GET /readyz", s.ready)
	outer.Handle("/", s.guard(mux))

	internal := http.NewServeMux()
	internal.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	run = func(ctx context.Context) {
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
			case <-time.After(10 * time.Second):
			}
			s.usage.flush(context.WithoutCancel(ctx), o.Store, o.Log)
		}
	}
	return outer, internal, run, nil
}

type clientKey struct{}

// client of a request: a key or an address.
type client struct {
	name string
	key  int64
}

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

// guard identifies the client, applies the limits and counts.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		begin, route := time.Now(), "refused"
		var id [8]byte
		_, _ = rand.Read(id[:]) // never fails
		h := w.Header()
		h.Set("X-Request-Id", hex.EncodeToString(id[:]))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		rec := &recorder{w, http.StatusOK}
		who := client{name: ClientAddress(r, s.Proxies)}
		defer func() {
			s.requests.WithLabelValues(route, strconv.Itoa(rec.status)).Inc()
			s.duration.Observe(time.Since(begin).Seconds())
			if who.key != 0 {
				s.usage.add(who.key, rec.status >= 400)
			}
			if rec.status >= 500 {
				s.Log.Error("request failed", "route", route, "status", rec.status, "request", h.Get("X-Request-Id"))
			}
		}()

		if origin := r.Header.Get("Origin"); origin != "" {
			h.Add("Vary", "Origin")
			for _, o := range s.Origins {
				if o == origin {
					h.Set("Access-Control-Allow-Origin", origin)
					h.Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
					h.Set("Access-Control-Expose-Headers", "x-cosmos-block-height, grpc-metadata-x-cosmos-block-height")
				}
			}
			if r.Method == http.MethodOptions {
				rec.WriteHeader(http.StatusNoContent)
				return
			}
		}
		perSecond := s.Rate
		// The address counts first, so guessing keys is limited, too.
		if auth := r.Header.Get("Authorization"); auth != "" {
			if !s.limits.allow("auth:"+who.name, 50*s.Rate) {
				s.tooMany(rec, r)
				return
			}
			token, _ := strings.CutPrefix(auth, "Bearer ")
			key, err := s.Store.Key(r.Context(), token)
			if errors.Is(err, store.ErrNotFound) {
				s.writeError(rec, fail(http.StatusUnauthorized, "invalid_key", "the API key is unknown or revoked"))
				return
			} else if err != nil {
				s.writeError(rec, err)
				return
			}
			who, perSecond = client{name: "key:" + key.Name, key: key.ID}, key.Rate
		}
		if !s.limits.allow(who.name, perSecond) {
			s.tooMany(rec, r)
			return
		}
		r.Body = http.MaxBytesReader(rec, r.Body, maxBody)
		r2 := r.WithContext(context.WithValue(r.Context(), clientKey{}, who))
		next.ServeHTTP(rec, r2)
		route = r2.Pattern
	})
}

func (s *server) tooMany(w http.ResponseWriter, _ *http.Request) {
	s.limited.Inc()
	w.Header().Set("Retry-After", "1")
	s.writeError(w, fail(http.StatusTooManyRequests, "rate_limited", "too many requests, slow down"))
}

func (s *server) answer(w http.ResponseWriter, r *http.Request, h handler) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	result, err := h(r.WithContext(ctx))
	if err != nil {
		s.writeError(w, err)
		return
	}
	code := http.StatusOK
	if x, ok := result.(accepted); ok {
		code, result = http.StatusAccepted, x.txState
	}
	s.write(w, code, result)
}

func (s *server) write(w http.ResponseWriter, code int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		s.Log.Error("cannot encode an answer", "error", err)
		code, data = http.StatusInternalServerError, []byte(`{"error":{"code":"internal","message":"internal error"}}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(append(data, '\n')) // the client is gone if this fails
}

// statusOf the transaction errors of the SDK.
var statusOf = map[wanger.Code]int{
	wanger.MempoolFull: http.StatusServiceUnavailable, wanger.Unavailable: http.StatusBadGateway, wanger.SequenceMismatch: http.StatusConflict,
}

func (s *server) writeError(w http.ResponseWriter, err error) {
	var e *apiError
	var tx *wanger.Error
	switch {
	case errors.As(err, &e):
	case errors.Is(err, store.ErrNotFound), status.Code(err) == codes.NotFound:
		e = errNotFound
	case errors.As(err, &tx):
		code := statusOf[tx.Code]
		if code == 0 {
			code = http.StatusUnprocessableEntity
		}
		e = &apiError{code, string(tx.Code), tx.Message, tx.Hash}
	case errors.Is(err, store.ErrIdempotency):
		e = fail(http.StatusConflict, "idempotency_conflict", err.Error())
	case errors.Is(err, store.ErrFull):
		e = fail(http.StatusServiceUnavailable, "overloaded", err.Error())
	case status.Code(err) == codes.InvalidArgument:
		e = fail(http.StatusBadRequest, "invalid_request", status.Convert(err).Message())
	case status.Code(err) == codes.Unavailable, status.Code(err) == codes.DeadlineExceeded, errors.Is(err, context.DeadlineExceeded):
		e = fail(http.StatusBadGateway, "unavailable", "the node does not answer")
	default:
		s.Log.Error("internal error", "error", err, "request", w.Header().Get("X-Request-Id"))
		e = fail(http.StatusInternalServerError, "internal", "internal error")
	}
	s.write(w, e.status, map[string]any{"error": e, "request_id": w.Header().Get("X-Request-Id")})
}

// ready tells a load balancer whether the answers are current.
func (s *server) ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	height, when, err := s.Client.Height(ctx)
	if err == nil {
		err = errors.Join(s.Index.Err(), s.Store.Ping(ctx))
	}
	if behind := height - s.Index.Height.Load(); err == nil && behind > 10 {
		err = fmt.Errorf("the index is %d blocks behind", behind)
	}
	if age := time.Since(when); err == nil && age > time.Minute {
		err = fmt.Errorf("the last block is %s old", age.Round(time.Second))
	}
	if err != nil {
		s.write(w, http.StatusServiceUnavailable, map[string]any{"ready": false, "reason": err.Error()})
		return
	}
	s.write(w, http.StatusOK, map[string]any{"ready": true, "height": strconv.FormatInt(height, 10)})
}

func (s *server) network(r *http.Request) (any, error) {
	ctx := r.Context()
	last, err := s.Store.LastBlock(ctx)
	if err != nil {
		return nil, err
	}
	txs, err := s.Store.CountTxs(ctx)
	if err != nil {
		return nil, err
	}
	first, err := s.Store.FirstHeight(ctx)
	if err != nil {
		return nil, err
	}
	pool, err := stakingtypes.NewQueryClient(s.Client.Conn()).Pool(ctx, &stakingtypes.QueryPoolRequest{})
	if err != nil {
		return nil, err
	}
	supply, err := banktypes.NewQueryClient(s.Client.Conn()).SupplyOf(ctx, &banktypes.QuerySupplyOfRequest{Denom: app.BaseDenom})
	if err != nil {
		return nil, err
	}
	answer := map[string]any{
		// test_network is always true: the software refuses to run any other kind.
		"chain_id": s.Client.ChainID(), "test_network": true, "denom": app.BaseDenom, "display_denom": app.DisplayDenom, "decimals": app.DisplayExponent,
		"height": strconv.FormatInt(last.Height, 10), "time": last.Time, "first_height": strconv.FormatInt(first, 10),
		"node_height": strconv.FormatInt(s.Index.Head.Load(), 10), "tx_count": strconv.FormatInt(txs, 10),
		"supply": supply.Amount.Amount, "bonded": pool.Pool.BondedTokens,
	}
	if old, err := s.Store.Block(ctx, max(first, last.Height-100)); err == nil && old.Height < last.Height {
		from, err1 := time.Parse(time.RFC3339Nano, old.Time)
		to, err2 := time.Parse(time.RFC3339Nano, last.Time)
		if errors.Join(err1, err2) == nil {
			answer["block_seconds"] = math.Round(to.Sub(from).Seconds()/float64(last.Height-old.Height)*100) / 100
		}
	}
	return answer, nil
}

func (s *server) fees(r *http.Request) (any, error) {
	price, err := s.Client.MinGasPrice(r.Context())
	if err != nil {
		return nil, err
	}
	answer := map[string]any{"denom": app.BaseDenom, "min_gas_price": price}
	if text := r.URL.Query().Get("gas_limit"); text != "" {
		gas, err := strconv.ParseUint(text, 10, 32)
		if err != nil {
			return nil, fail(http.StatusBadRequest, "invalid_request", "gas_limit is not a number")
		}
		answer["fee"] = price.MulInt64(int64(gas)).Ceil().TruncateInt()
	}
	return answer, nil
}

func limit(r *http.Request) (int, error) {
	text := r.URL.Query().Get("limit")
	if text == "" {
		return pageSize, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 || n > maxPage {
		return 0, fail(http.StatusBadRequest, "invalid_request", fmt.Sprintf("limit must be 1 to %d", maxPage))
	}
	return n, nil
}

// position reads "height" or "height.index".
func position(text string) (store.Position, error) {
	if text == "" {
		return store.Position{Height: math.MaxInt64}, nil
	}
	height, index, _ := strings.Cut(text, ".")
	p := store.Position{}
	var err1, err2 error
	p.Height, err1 = strconv.ParseInt(height, 10, 64)
	if index != "" {
		p.Index, err2 = strconv.ParseInt(index, 10, 64)
	}
	if errors.Join(err1, err2) != nil {
		return p, fail(http.StatusBadRequest, "invalid_request", "before must be the value of next from the last page")
	}
	return p, nil
}

func (s *server) blocks(r *http.Request) (any, error) {
	n, err := limit(r)
	if err != nil {
		return nil, err
	}
	before, err := position(r.URL.Query().Get("before"))
	if err != nil {
		return nil, err
	}
	list, err := s.Store.Blocks(r.Context(), before.Height, n)
	if err != nil {
		return nil, err
	}
	page := map[string]any{"blocks": list}
	if len(list) == n {
		page["next"] = strconv.FormatInt(list[n-1].Height, 10)
	}
	return page, nil
}

func (s *server) block(r *http.Request) (any, error) {
	height, err := strconv.ParseInt(r.PathValue("height"), 10, 64)
	if err != nil {
		return nil, fail(http.StatusBadRequest, "invalid_request", "the height is not a number")
	}
	n, err := limit(r)
	if err != nil {
		return nil, err
	}
	after := int64(-1)
	if text := r.URL.Query().Get("after"); text != "" {
		if after, err = strconv.ParseInt(text, 10, 64); err != nil {
			return nil, fail(http.StatusBadRequest, "invalid_request", "after is not a number")
		}
	}
	b, err := s.Store.Block(r.Context(), height)
	if err != nil {
		return nil, err
	}
	txs, err := s.Store.BlockTxs(r.Context(), height, after, n)
	if err != nil {
		return nil, err
	}
	page := map[string]any{"block": b, "transactions": summaries(txs)}
	if len(txs) == n && txs[n-1].Index+1 < b.Txs {
		page["next"] = txs[n-1].Index
	}
	return page, nil
}

// txState is a transaction and how far it came.
type txState struct {
	Hash  string `json:"hash"`
	State string `json:"state"`
	// Final says that the state will not change any more.
	Final         bool      `json:"final"`
	Code          string    `json:"code,omitempty"`
	Message       string    `json:"message,omitempty"`
	TimeoutHeight string    `json:"timeout_height,omitempty"`
	Transaction   *store.Tx `json:"transaction,omitempty"`
}

type accepted struct{ txState }

func stateOf(t store.Tx) txState {
	x := txState{Hash: t.Hash, State: "committed", Final: true, Transaction: &t}
	if t.Code != 0 {
		x.State, x.Code, x.Message = "failed", string(wanger.Failed), t.Log
	}
	return x
}

func summaries(txs []store.Tx) []txState {
	list := make([]txState, len(txs))
	for i, t := range txs {
		list[i] = stateOf(t)
	}
	return list
}

func (s *server) transactions(r *http.Request) (any, error) {
	account := r.PathValue("address")
	if account != "" {
		if _, err := sdk.AccAddressFromBech32(account); err != nil {
			return nil, fail(http.StatusBadRequest, "invalid_request", "this is no account address")
		}
	}
	n, err := limit(r)
	if err != nil {
		return nil, err
	}
	before, err := position(r.URL.Query().Get("before"))
	if err != nil {
		return nil, err
	}
	txs, err := s.Store.Txs(r.Context(), account, before, n)
	if err != nil {
		return nil, err
	}
	page := map[string]any{"transactions": summaries(txs)}
	if len(txs) == n {
		page["next"] = fmt.Sprintf("%d.%d", txs[n-1].Height, txs[n-1].Index)
	}
	return page, nil
}

var hashPattern = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)

func (s *server) transaction(r *http.Request) (any, error) {
	hash := strings.ToUpper(r.PathValue("hash"))
	if !hashPattern.MatchString(hash) {
		return nil, fail(http.StatusBadRequest, "invalid_request", "a transaction hash has 64 hexadecimal digits")
	}
	t, err := s.Store.Tx(r.Context(), hash)
	if err == nil {
		return stateOf(t), nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	sub, err := s.Store.Submission(r.Context(), hash)
	if err != nil {
		return nil, err
	}
	return stateOfSubmission(sub), nil
}

func stateOfSubmission(sub store.Submission) txState {
	return txState{
		Hash: sub.Hash, State: sub.State, Final: sub.State != "submitted", Code: sub.Code, Message: sub.Message,
		TimeoutHeight: strconv.FormatInt(sub.TimeoutHeight, 10),
	}
}

// submit takes a signed transaction. The answer 202 means that the gateway looks after it, not that it is in a block.
func (s *server) submit(r *http.Request) (any, error) {
	var body struct {
		TxBytes string `json:"tx_bytes"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil {
		return nil, fail(http.StatusBadRequest, "invalid_request", `the body must be {"tx_bytes":"<base64>"}`)
	}
	raw, err := base64.StdEncoding.DecodeString(body.TxBytes)
	if err != nil || len(raw) == 0 {
		return nil, fail(http.StatusBadRequest, "invalid_request", "tx_bytes is not base64")
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		return nil, fail(http.StatusBadRequest, "invalid_request", "the Idempotency-Key is too long")
	}
	who, _ := r.Context().Value(clientKey{}).(client)
	sub, err := s.Track.Submit(r.Context(), raw, who.name, key)
	if err != nil {
		return nil, err
	}
	return accepted{stateOfSubmission(sub)}, nil
}

func (s *server) account(r *http.Request) (any, error) {
	ctx, address := r.Context(), r.PathValue("address")
	if _, err := sdk.AccAddressFromBech32(address); err != nil {
		return nil, fail(http.StatusBadRequest, "invalid_request", "this is no account address")
	}
	conn := s.Client.Conn()
	balances, err := banktypes.NewQueryClient(conn).AllBalances(ctx, &banktypes.QueryAllBalancesRequest{Address: address, Pagination: &query.PageRequest{Limit: maxPage}})
	if err != nil {
		return nil, err
	}
	staking := stakingtypes.NewQueryClient(conn)
	delegations, err := staking.DelegatorDelegations(ctx, &stakingtypes.QueryDelegatorDelegationsRequest{DelegatorAddr: address, Pagination: &query.PageRequest{Limit: maxPage}})
	if err != nil {
		return nil, err
	}
	unbonding, err := staking.DelegatorUnbondingDelegations(ctx, &stakingtypes.QueryDelegatorUnbondingDelegationsRequest{DelegatorAddr: address, Pagination: &query.PageRequest{Limit: maxPage}})
	if err != nil {
		return nil, err
	}
	rewards, err := distrtypes.NewQueryClient(conn).DelegationTotalRewards(ctx, &distrtypes.QueryDelegationTotalRewardsRequest{DelegatorAddress: address})
	if err != nil {
		return nil, err
	}
	reward := map[string]string{}
	for _, x := range rewards.Rewards {
		reward[x.ValidatorAddress] = x.Reward.AmountOf(app.BaseDenom).TruncateInt().String()
	}
	type delegation struct {
		Validator string `json:"validator"`
		Amount    string `json:"amount"`
		Reward    string `json:"reward"`
	}
	type entry struct {
		Validator string    `json:"validator"`
		Amount    string    `json:"amount"`
		Time      time.Time `json:"completion_time"`
	}
	answer := struct {
		Address     string       `json:"address"`
		Exists      bool         `json:"exists"`
		Number      string       `json:"account_number"`
		Sequence    string       `json:"sequence"`
		Balances    sdk.Coins    `json:"balances"`
		Delegations []delegation `json:"delegations"`
		Unbonding   []entry      `json:"unbonding"`
	}{Address: address, Number: "0", Sequence: "0", Balances: balances.Balances, Delegations: []delegation{}, Unbonding: []entry{}}
	number, sequence, err := s.Client.Account(ctx, address)
	switch {
	case err == nil:
		answer.Exists, answer.Number, answer.Sequence = true, strconv.FormatUint(number, 10), strconv.FormatUint(sequence, 10)
	case wanger.CodeOf(err) != wanger.InsufficientFunds: // that code: no account yet
		return nil, err
	}
	for _, d := range delegations.DelegationResponses {
		v := d.Delegation.ValidatorAddress
		answer.Delegations = append(answer.Delegations, delegation{v, d.Balance.Amount.String(), reward[v]})
	}
	for _, u := range unbonding.UnbondingResponses {
		for _, e := range u.Entries {
			answer.Unbonding = append(answer.Unbonding, entry{u.ValidatorAddress, e.Balance.String(), e.CompletionTime})
		}
	}
	return answer, nil
}

type validator struct {
	Address       string `json:"address"`
	Consensus     string `json:"consensus_address"`
	Moniker       string `json:"moniker"`
	Website       string `json:"website,omitempty"`
	Details       string `json:"details,omitempty"`
	Status        string `json:"status"`
	Jailed        bool   `json:"jailed"`
	Tokens        string `json:"tokens"`
	Commission    string `json:"commission"`
	MaxCommission string `json:"max_commission"`
}

func convertValidator(v stakingtypes.Validator) (validator, error) {
	if err := v.UnpackInterfaces(encoding.Default().InterfaceRegistry); err != nil {
		return validator{}, err
	}
	cons, err := v.GetConsAddr()
	if err != nil {
		return validator{}, err
	}
	return validator{
		Address: v.OperatorAddress, Consensus: sdk.ConsAddress(cons).String(), Moniker: v.Description.Moniker, Website: v.Description.Website,
		Details: v.Description.Details, Status: strings.ToLower(strings.TrimPrefix(v.Status.String(), "BOND_STATUS_")), Jailed: v.Jailed,
		Tokens: v.Tokens.String(), Commission: v.Commission.Rate.String(), MaxCommission: v.Commission.MaxRate.String(),
	}, nil
}

func (s *server) validators(r *http.Request) (any, error) {
	list := []validator{}
	var next []byte
	for range 10 { // at most 2000; the limit of the chain is far lower
		res, err := stakingtypes.NewQueryClient(s.Client.Conn()).Validators(r.Context(), &stakingtypes.QueryValidatorsRequest{Pagination: &query.PageRequest{Key: next, Limit: 200}})
		if err != nil {
			return nil, err
		}
		for _, v := range res.Validators {
			x, err := convertValidator(v)
			if err != nil {
				return nil, err
			}
			list = append(list, x)
		}
		if next = res.Pagination.NextKey; len(next) == 0 {
			break
		}
	}
	return map[string]any{"validators": list}, nil
}

func (s *server) validator(r *http.Request) (any, error) {
	res, err := stakingtypes.NewQueryClient(s.Client.Conn()).Validator(r.Context(), &stakingtypes.QueryValidatorRequest{ValidatorAddr: r.PathValue("address")})
	if err != nil {
		return nil, err
	}
	return convertValidator(res.Validator)
}

type proposal struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Summary  string            `json:"summary"`
	Status   string            `json:"status"`
	Failed   string            `json:"failed_reason,omitempty"`
	Proposer string            `json:"proposer"`
	Messages []json.RawMessage `json:"messages"`
	Deposit  sdk.Coins         `json:"deposit"`
	Submit   *time.Time        `json:"submit_time"`
	Start    *time.Time        `json:"voting_start_time"`
	End      *time.Time        `json:"voting_end_time"`
	Tally    map[string]string `json:"tally,omitempty"`
}

func convertProposal(p *govv1.Proposal) (proposal, error) {
	x := proposal{
		ID: strconv.FormatUint(p.Id, 10), Title: p.Title, Summary: p.Summary, Failed: p.FailedReason, Proposer: p.Proposer, Deposit: p.TotalDeposit,
		Status: strings.ToLower(strings.TrimPrefix(p.Status.String(), "PROPOSAL_STATUS_")), Submit: p.SubmitTime, Start: p.VotingStartTime, End: p.VotingEndTime,
		Messages: []json.RawMessage{},
	}
	if t := p.FinalTallyResult; t != nil {
		x.Tally = tally(t)
	}
	for _, m := range p.Messages {
		var msg sdk.Msg
		if err := encoding.Default().InterfaceRegistry.UnpackAny(m, &msg); err != nil {
			return x, err
		}
		content, err := encoding.Default().Codec.MarshalInterfaceJSON(msg)
		if err != nil {
			return x, err
		}
		x.Messages = append(x.Messages, content)
	}
	return x, nil
}

func tally(t *govv1.TallyResult) map[string]string {
	return map[string]string{"yes": t.YesCount, "no": t.NoCount, "abstain": t.AbstainCount, "no_with_veto": t.NoWithVetoCount}
}

func (s *server) proposals(r *http.Request) (any, error) {
	n, err := limit(r)
	if err != nil {
		return nil, err
	}
	offset, _ := strconv.ParseUint(r.URL.Query().Get("offset"), 10, 32) // wrong: the first page
	res, err := govv1.NewQueryClient(s.Client.Conn()).Proposals(r.Context(), &govv1.QueryProposalsRequest{Pagination: &query.PageRequest{Offset: offset, Limit: uint64(n), Reverse: true}})
	if err != nil {
		return nil, err
	}
	list := []proposal{}
	for _, p := range res.Proposals {
		x, err := convertProposal(p)
		if err != nil {
			return nil, err
		}
		list = append(list, x)
	}
	page := map[string]any{"proposals": list}
	if len(list) == n {
		page["next"] = offset + uint64(n)
	}
	return page, nil
}

func (s *server) proposal(r *http.Request) (any, error) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	if err != nil {
		return nil, fail(http.StatusBadRequest, "invalid_request", "the id is not a number")
	}
	gov := govv1.NewQueryClient(s.Client.Conn())
	res, err := gov.Proposal(r.Context(), &govv1.QueryProposalRequest{ProposalId: id})
	if err != nil {
		return nil, err
	}
	x, err := convertProposal(res.Proposal)
	if err != nil {
		return nil, err
	}
	if res.Proposal.Status == govv1.StatusVotingPeriod { // the count so far
		t, err := gov.TallyResult(r.Context(), &govv1.QueryTallyResultRequest{ProposalId: id})
		if err != nil {
			return nil, err
		}
		x.Tally = tally(t.Tally)
	}
	return x, nil
}

// search says what a text could be; the client then opens it.
func (s *server) search(r *http.Request) (any, error) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	found := func(kind, id string) (any, error) { return map[string]string{"kind": kind, "id": id}, nil }
	if height, err := strconv.ParseInt(q, 10, 64); err == nil {
		if _, err := s.Store.Block(r.Context(), height); err != nil {
			return nil, err
		}
		return found("block", q)
	}
	if hashPattern.MatchString(q) {
		q = strings.ToUpper(q)
		if b, err := s.Store.BlockByHash(r.Context(), q); err == nil {
			return found("block", strconv.FormatInt(b.Height, 10))
		}
		if _, err := s.Store.Tx(r.Context(), q); err == nil {
			return found("transaction", q)
		}
		if _, err := s.Store.Submission(r.Context(), q); err != nil {
			return nil, err
		}
		return found("transaction", q)
	}
	if _, err := sdk.ValAddressFromBech32(q); err == nil {
		return found("validator", q)
	}
	if _, err := sdk.AccAddressFromBech32(q); err == nil {
		return found("account", q)
	}
	return nil, errNotFound
}

func (s *server) myUsage(r *http.Request) (any, error) {
	who, _ := r.Context().Value(clientKey{}).(client)
	if who.key == 0 {
		return nil, fail(http.StatusUnauthorized, "key_required", "this needs an API key")
	}
	days, err := s.Store.Usage(r.Context(), who.key)
	if err != nil {
		return nil, err
	}
	return map[string]any{"client": strings.TrimPrefix(who.name, "key:"), "days": days}, nil
}

// Only these addresses of the node can be reached. Lists of transactions are missing on purpose: they are expensive for a
// node, and the index answers them.
var nodeRoutes = regexp.MustCompile(`^/(cosmos/(auth|bank|staking|distribution|gov|slashing|feegrant)/|wanger/|ibc/|` +
	`cosmos/base/tendermint/v1beta1/(node_info|blocks/(latest|[0-9]+))$|cosmos/tx/v1beta1/txs/[0-9A-Fa-f]{64}$)`)

// nodeProxy passes a part of the REST interface of the node through, so that the SDKs work with a gateway as with a node.
func (s *server) nodeProxy() (http.Handler, error) {
	target, err := url.Parse(s.NodeURL)
	if err != nil {
		return nil, err
	}
	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Path, r.Out.URL.RawPath = strings.TrimPrefix(r.In.URL.Path, "/node"), ""
			r.SetURL(target)
			r.Out.Header = http.Header{"Content-Type": r.In.Header["Content-Type"]} // nothing else concerns the node
		},
		ModifyResponse: func(r *http.Response) error {
			for name := range r.Header {
				if strings.HasPrefix(name, "Access-Control-") {
					r.Header.Del(name)
				}
			}
			return nil
		},
		Transport: &http.Transport{MaxConnsPerHost: 64, ResponseHeaderTimeout: 10 * time.Second, IdleConnTimeout: time.Minute},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				s.writeError(w, fail(http.StatusRequestEntityTooLarge, "too_large", "the request is too large"))
				return
			}
			s.writeError(w, fail(http.StatusBadGateway, "unavailable", "the node does not answer"))
		},
		ErrorLog: slog.NewLogLogger(s.Log.Handler(), slog.LevelWarn),
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/node")
		post := r.Method == http.MethodPost && (path == "/cosmos/tx/v1beta1/txs" || path == "/cosmos/tx/v1beta1/simulate")
		if !post && (r.Method != http.MethodGet || !nodeRoutes.MatchString(path) || strings.Contains(path, "..")) {
			s.writeError(w, fail(http.StatusForbidden, "not_allowed", "the gateway does not pass this on"))
			return
		}
		proxy.ServeHTTP(w, r)
	}), nil
}

// Healthy asks a program of this module on this computer whether it serves. For health checks in images without a shell.
func Healthy(address, path string) error {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 4 * time.Second}
	res, err := client.Get("http://127.0.0.1:" + port + path)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return nil
}

// Dial connects to a node and waits for it for a while: a new chain has no state before its first block.
func Dial(ctx context.Context, cfg wanger.Config, log *slog.Logger) (*wanger.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	for {
		client, err := wanger.Dial(ctx, cfg)
		if err == nil || wanger.CodeOf(err) != wanger.Unavailable {
			return client, err
		}
		log.Warn("waiting for the node", "error", err)
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(2 * time.Second):
		}
	}
}
