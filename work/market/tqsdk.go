package market

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/auth"
	tqcore "github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/core"
	tqmd "github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/market"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/model"
)

// TqSdk reads domestic futures bars and quotes over Shinnytech's DIFF
// protocol via github.com/pseudocodes/tqsdk-go (a Go port of TqSdk's market
// side). It needs a free 快期 account: set User/Pass, or TQ_AUTH_USER and
// TQ_AUTH_PASS in the environment.
//
// OpenBar ids: SHFE:au (主力连续 → KQ.m@SHFE.au), SHFE:au2506 (具体合约).
type TqSdk struct {
	User, Pass string
	URL        string        // optional md front; "" for the SDK default
	Every      time.Duration // Stream/Watch poll floor when idle; 0 → 1s

	mu     sync.Mutex
	client *tqmd.Market
}

var _ Feed = (*TqSdk)(nil)

func (t *TqSdk) user() string {
	if t.User != "" {
		return t.User
	}
	return os.Getenv("TQ_AUTH_USER")
}

func (t *TqSdk) pass() string {
	if t.Pass != "" {
		return t.Pass
	}
	return os.Getenv("TQ_AUTH_PASS")
}

func (t *TqSdk) every() time.Duration {
	if t.Every > 0 {
		return t.Every
	}
	return time.Second
}

func (t *TqSdk) dial(ctx context.Context) (*tqmd.Market, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.client != nil {
		select {
		case <-t.client.Done():
			t.client = nil
		default:
			return t.client, nil
		}
	}
	user, pass := t.user(), t.pass()
	if user == "" || pass == "" {
		return nil, fmt.Errorf("tqsdk: set TQ_AUTH_USER/TQ_AUTH_PASS (快期账号) or TqSdk.User/Pass")
	}
	cfg := tqmd.Config{
		Auth: auth.NewClient(user, pass),
		URL:  t.URL,
	}
	md, err := tqmd.Dial(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("tqsdk dial: %w", err)
	}
	t.client = md
	return md, nil
}

// Close drops the shared market connection.
func (t *TqSdk) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.client == nil {
		return nil
	}
	err := t.client.Close()
	t.client = nil
	return err
}

func tqPeriod(interval string) (time.Duration, error) {
	iv, ok := ParseInterval(interval)
	if !ok {
		return 0, fmt.Errorf("tqsdk: bad interval %q", interval)
	}
	switch iv.Unit {
	case 'm':
		return time.Duration(iv.N) * time.Minute, nil
	case 'h':
		return time.Duration(iv.N) * time.Hour, nil
	case 'd':
		return time.Duration(iv.N) * 24 * time.Hour, nil
	case 'w':
		return time.Duration(iv.N) * 7 * 24 * time.Hour, nil
	case 'M':
		// DIFF max period is 28 days; monthly bars are 30-day multiples.
		if iv.N > 1 {
			return 0, fmt.Errorf("tqsdk: only 1M months supported, not %s", interval)
		}
		return 30 * 24 * time.Hour, nil
	}
	return 0, fmt.Errorf("tqsdk: unsupported interval %q", interval)
}

func klineToBar(k model.Kline) Bar {
	return Bar{
		T: k.Datetime / int64(time.Millisecond), // ns → ms
		O: k.Open, H: k.High, L: k.Low, C: k.Close,
		V: float64(k.Volume),
	}
}

func frameBars(frame tqcore.KlineFrame, end int64, limit int) []Bar {
	var out []Bar
	for _, slot := range frame.Rows {
		if !slot.Present {
			continue
		}
		b := klineToBar(slot.Value)
		if b.T == 0 || (end > 0 && b.T > end) {
			continue
		}
		out = append(out, b)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// Klines returns historical domestic futures bars from TqSdk.
func (t *TqSdk) Klines(ctx context.Context, symbol, interval string, end int64, limit int) ([]Bar, error) {
	tq, ok := TqSymbol(symbol)
	if !ok {
		return nil, fmt.Errorf("tqsdk: no market %q", symbol)
	}
	period, err := tqPeriod(interval)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > 10000 {
		limit = 10000
	}
	md, err := t.dial(ctx)
	if err != nil {
		return nil, err
	}
	req := tqmd.KlineRequest{Symbol: tq, Period: period, Width: limit}
	if end > 0 {
		req.Position = tqcore.WindowPosition{
			Mode:          tqcore.ByTime,
			DatetimeNS:    end * int64(time.Millisecond),
			FocusPosition: limit - 1,
		}
	}
	frame, err := md.QueryKlinesPage(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("tqsdk %s: %w", symbol, err)
	}
	return frameBars(frame, end, limit), nil
}

// Stream follows new bars until ctx ends.
func (t *TqSdk) Stream(ctx context.Context, symbol, interval string, fn func(bar Bar, closed bool, at int64)) error {
	tq, ok := TqSymbol(symbol)
	if !ok {
		return fmt.Errorf("tqsdk: no market %q", symbol)
	}
	period, err := tqPeriod(interval)
	if err != nil {
		return err
	}
	md, err := t.dial(ctx)
	if err != nil {
		return err
	}
	sub, err := md.SubscribeKlines(ctx, tqmd.KlineRequest{
		Symbol: tq, Period: period, Width: 8,
	})
	if err != nil {
		return fmt.Errorf("tqsdk stream %s: %w", symbol, err)
	}
	defer sub.Close()

	var lastT int64
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-sub.C():
			if !ok {
				if err := sub.Err(); err != nil {
					return err
				}
				return fmt.Errorf("tqsdk stream closed")
			}
			if ev.State != tqcore.Ready {
				continue
			}
			now := time.Now().UnixMilli()
			rows := ev.Rows
			if ev.Frame != nil {
				rows = ev.Frame.Rows
			}
			for _, slot := range rows {
				if !slot.Present {
					continue
				}
				b := klineToBar(slot.Value)
				if b.T == 0 {
					continue
				}
				closed := lastT > 0 && b.T > lastT
				lastT = b.T
				fn(b, closed, now)
			}
		}
	}
}

// Symbols looks up tick size and name for domestic futures.
func (t *TqSdk) Symbols(ctx context.Context, names ...string) ([]Symbol, error) {
	out := make([]Symbol, 0, len(names))
	var inquire []string
	byTq := map[string]Instrument{}
	for _, n := range names {
		in, ok := cnFutureOf(n)
		if !ok {
			return nil, fmt.Errorf("tqsdk: no market %q", n)
		}
		s := Symbol{Name: in.ID, Base: in.Code, Tick: in.Tick, Desc: in.Name}
		out = append(out, s)
		if in.Tick == 0 || in.Name == "" {
			inquire = append(inquire, in.Ticker)
			byTq[in.Ticker] = in
		}
	}
	if len(inquire) == 0 {
		return out, nil
	}
	md, err := t.dial(ctx)
	if err != nil {
		return out, nil // catalog is enough when offline
	}
	infos, err := md.QuerySymbolInfo(ctx, inquire)
	if err != nil {
		return out, nil
	}
	for _, info := range infos {
		in := byTq[info.Symbol]
		for i := range out {
			if out[i].Name != in.ID {
				continue
			}
			if info.PriceTick > 0 {
				out[i].Tick = info.PriceTick
			}
			if info.Name != "" && out[i].Desc == "" {
				out[i].Desc = info.Name
			}
		}
	}
	return out, nil
}

// Watch pushes last/open quotes for the watchlist.
func (t *TqSdk) Watch(ctx context.Context, symbols []string, fn func(Ticker)) error {
	var tqIDs []string
	byTq := map[string]string{}
	for _, s := range symbols {
		tq, ok := TqSymbol(s)
		if !ok {
			return fmt.Errorf("tqsdk: no market %q", s)
		}
		tqIDs = append(tqIDs, tq)
		byTq[tq] = s
	}
	md, err := t.dial(ctx)
	if err != nil {
		return err
	}
	sub, err := md.SubscribeQuotes(ctx, tqIDs...)
	if err != nil {
		return fmt.Errorf("tqsdk watch: %w", err)
	}
	defer sub.Close()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-sub.C():
			if !ok {
				if err := sub.Err(); err != nil {
					return err
				}
				return fmt.Errorf("tqsdk watch closed")
			}
			if ev.State != tqcore.Ready || !ev.Valid.Has(model.QuoteLastPrice) {
				continue
			}
			id := byTq[ev.Quote.Symbol]
			if id == "" {
				continue
			}
			tk := Ticker{Symbol: id, Last: ev.Quote.LastPrice, Open: ev.Quote.Open}
			if tk.Open == 0 {
				tk.Open = ev.Quote.PreClose
			}
			fn(tk)
		}
	}
}

// IsTqAuthConfigured is whether credentials are available for TqSdk.
func IsTqAuthConfigured(user, pass string) bool {
	if user == "" {
		user = os.Getenv("TQ_AUTH_USER")
	}
	if pass == "" {
		pass = os.Getenv("TQ_AUTH_PASS")
	}
	return strings.TrimSpace(user) != "" && pass != ""
}
