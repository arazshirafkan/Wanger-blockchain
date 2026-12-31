package main

import (
	"net/http"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/arazshirafkan/Wanger-blockchain/chain/signer"
)

// watch counts what the guard does.
type watch struct {
	*signer.Guard
	registry *prometheus.Registry
	results  *prometheus.CounterVec
	request  prometheus.Gauge
}

func newWatch(g *signer.Guard) *watch {
	w := &watch{
		Guard: g, registry: prometheus.NewRegistry(),
		results: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "wanger_signer_requests_total", Help: "Requests to sign, by kind and result."}, []string{"kind", "result"}),
		request: prometheus.NewGauge(prometheus.GaugeOpts{Name: "wanger_signer_last_request_timestamp_seconds", Help: "When the node last asked for anything. It asks all the time while it is connected."}),
	}
	for _, kind := range []string{"vote", "proposal"} {
		w.results.WithLabelValues(kind, "signed")
		w.results.WithLabelValues(kind, "refused")
	}
	w.registry.MustRegister(w.results, w.request, prometheus.NewGaugeFunc(
		prometheus.GaugeOpts{Name: "wanger_signer_height", Help: "Height of the last signature."}, func() float64 { return float64(g.Height()) }))
	return w
}

func (w *watch) count(kind string, err error) error {
	result := "signed"
	if err != nil {
		result = "refused"
	}
	w.results.WithLabelValues(kind, result).Inc()
	return err
}

func (w *watch) SignVote(chainID string, v *cmtproto.Vote) error {
	return w.count("vote", w.Guard.SignVote(chainID, v))
}

func (w *watch) SignProposal(chainID string, p *cmtproto.Proposal) error {
	return w.count("proposal", w.Guard.SignProposal(chainID, p))
}

func (w *watch) handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(w.registry, promhttp.HandlerOpts{}))
	return mux
}
