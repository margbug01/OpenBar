package market

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// CTPConfig is how OpenBar connects to a CTP market-data front (SimNow,
// a broker, or OpenCTP). Passwords stay in the environment when possible:
// CTP_USER / CTP_PASSWORD, with optional CTP_BROKER / CTP_FRONT.
type CTPConfig struct {
	Front    string // e.g. tcp://180.168.146.187:10211 (SimNow 7x24 md)
	BrokerID string // SimNow: 9999
	UserID   string
	Password string
	AppID    string // 穿透式认证 AppID（生产柜台需要）
	AuthCode string // 穿透式认证 AuthCode
	FlowPath string // CTP flow 目录；"" → os.TempDir()/openbar-ctp
	LibPath  string // optional path to thostmduserapi_se(.dll/.so) for dynamic loaders
}

// DefaultCTPConfig reads SimNow-oriented defaults from the environment.
func DefaultCTPConfig() CTPConfig {
	return CTPConfig{
		Front:    envOr("CTP_FRONT", "tcp://180.168.146.187:10211"),
		BrokerID: envOr("CTP_BROKER", "9999"),
		UserID:   os.Getenv("CTP_USER"),
		Password: os.Getenv("CTP_PASSWORD"),
		AppID:    os.Getenv("CTP_APP_ID"),
		AuthCode: os.Getenv("CTP_AUTH_CODE"),
		LibPath:  os.Getenv("CTP_MD_LIB"),
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// CTP is a domestic-futures Feed over the Shanghai Futures CTP MdApi.
// Historical K-lines are not part of CTP; set History (usually *TqSdk) for
// Klines, or leave it nil and only use Stream/Watch on concrete contracts.
//
// Default builds ship a stub that explains how to enable the native binding
// (`go build -tags ctp` with CGO and a CTP MdApi library). The recommended
// Go wrappers:
//
//   - github.com/pseudocodes/go2ctp — Linux / macOS, CTP v6.7.x, ctp + ctp_dyn
//   - github.com/kkqy/ctp-go        — Windows (x86/x64) + Linux, versioned branches
type CTP struct {
	Config  CTPConfig
	History Feed // optional; used by Klines when set

	mu      sync.Mutex
	backend ctpBackend
}

var _ Feed = (*CTP)(nil)

// ctpTick is one depth-market snapshot from MdApi.
type ctpTick struct {
	Instrument string
	T          time.Time
	Last       float64
	Open       float64
	Volume     int64
}

// ctpBackend is the optional native MdApi. The stub never connects.
type ctpBackend interface {
	Connect(cfg CTPConfig) error
	Subscribe(instruments ...string) error
	Ticks() <-chan ctpTick
	Close() error
}

func (c *CTP) cfg() CTPConfig {
	cfg := c.Config
	if cfg.Front == "" && cfg.BrokerID == "" && cfg.UserID == "" {
		cfg = DefaultCTPConfig()
	}
	if cfg.FlowPath == "" {
		cfg.FlowPath = strings.TrimRight(os.TempDir(), `/\`) + string(os.PathSeparator) + "openbar-ctp"
	}
	return cfg
}

func (c *CTP) ensure(ctx context.Context) (ctpBackend, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.backend != nil {
		return c.backend, nil
	}
	b := newCTPBackend()
	if err := b.Connect(c.cfg()); err != nil {
		return nil, err
	}
	c.backend = b
	go func() {
		<-ctx.Done()
		c.mu.Lock()
		if c.backend == b {
			_ = b.Close()
			c.backend = nil
		}
		c.mu.Unlock()
	}()
	return b, nil
}

// Close releases the native MdApi if it was started.
func (c *CTP) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.backend == nil {
		return nil
	}
	err := c.backend.Close()
	c.backend = nil
	return err
}

// Klines prefers History (TqSdk). CTP itself has no bar history.
func (c *CTP) Klines(ctx context.Context, symbol, interval string, end int64, limit int) ([]Bar, error) {
	if !IsCnFuture(symbol) {
		return nil, fmt.Errorf("ctp: no market %q", symbol)
	}
	if c.History != nil {
		return c.History.Klines(ctx, symbol, interval, end, limit)
	}
	return nil, fmt.Errorf("ctp: no historical K-lines (set CTP.History to a TqSdk feed, or use TqSdk directly)")
}

// Stream aggregates live CTP ticks into bars of interval until ctx ends.
// Only concrete contract months work (SHFE:au2506); 主力连续 has no CTP id.
func (c *CTP) Stream(ctx context.Context, symbol, interval string, fn func(bar Bar, closed bool, at int64)) error {
	inst, ok := CTPInstrument(symbol)
	if !ok {
		return fmt.Errorf("ctp: %q needs a contract month (e.g. SHFE:au2506); 主力连续 is TqSdk-only", symbol)
	}
	iv, ok := ParseInterval(interval)
	if !ok {
		return fmt.Errorf("ctp: bad interval %q", interval)
	}
	size := iv.Ms()
	b, err := c.ensure(ctx)
	if err != nil {
		return err
	}
	if err := b.Subscribe(inst); err != nil {
		return fmt.Errorf("ctp subscribe %s: %w", inst, err)
	}

	var cur *Bar
	var lastVol int64
	loc := shanghai
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case tick, ok := <-b.Ticks():
			if !ok {
				return fmt.Errorf("ctp stream closed")
			}
			if !strings.EqualFold(tick.Instrument, inst) {
				continue
			}
			ts := tick.T.In(loc)
			openMs := ts.UnixMilli() / size * size
			// Align to exchange clock for intraday; daily+ use calendar midnight.
			if size >= 86_400_000 {
				mid := time.Date(ts.Year(), ts.Month(), ts.Day(), 0, 0, 0, 0, loc)
				openMs = mid.UnixMilli()
			}
			px := tick.Last
			if px == 0 {
				continue
			}
			volDelta := float64(0)
			if tick.Volume > lastVol && lastVol > 0 {
				volDelta = float64(tick.Volume - lastVol)
			}
			lastVol = tick.Volume
			now := time.Now().UnixMilli()
			if cur == nil || cur.T != openMs {
				if cur != nil {
					fn(*cur, true, now)
				}
				cur = &Bar{T: openMs, O: px, H: px, L: px, C: px, V: volDelta}
				fn(*cur, false, now)
				continue
			}
			if px > cur.H {
				cur.H = px
			}
			if px < cur.L {
				cur.L = px
			}
			cur.C = px
			cur.V += volDelta
			fn(*cur, false, now)
		}
	}
}

// Symbols returns catalog metadata; CTP has no symbol lookup in the MdApi.
func (c *CTP) Symbols(ctx context.Context, names ...string) ([]Symbol, error) {
	if c.History != nil {
		return c.History.Symbols(ctx, names...)
	}
	var out []Symbol
	for _, n := range names {
		in, ok := cnFutureOf(n)
		if !ok {
			return nil, fmt.Errorf("ctp: no market %q", n)
		}
		out = append(out, Symbol{Name: in.ID, Base: in.Code, Tick: in.Tick, Desc: in.Name})
	}
	return out, nil
}

// Watch streams last prices from CTP ticks for concrete contracts.
func (c *CTP) Watch(ctx context.Context, symbols []string, fn func(Ticker)) error {
	var insts []string
	byInst := map[string]string{}
	for _, s := range symbols {
		inst, ok := CTPInstrument(s)
		if !ok {
			// Fall back to History (TqSdk) for 主力连续.
			if c.History != nil {
				return c.History.Watch(ctx, symbols, fn)
			}
			return fmt.Errorf("ctp: %q needs a contract month for CTP watch", s)
		}
		insts = append(insts, inst)
		byInst[strings.ToUpper(inst)] = s
	}
	b, err := c.ensure(ctx)
	if err != nil {
		return err
	}
	if err := b.Subscribe(insts...); err != nil {
		return err
	}
	opens := map[string]float64{}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case tick, ok := <-b.Ticks():
			if !ok {
				return fmt.Errorf("ctp watch closed")
			}
			id := byInst[strings.ToUpper(tick.Instrument)]
			if id == "" {
				continue
			}
			if tick.Open != 0 {
				opens[id] = tick.Open
			}
			fn(Ticker{Symbol: id, Last: tick.Last, Open: opens[id]})
		}
	}
}

// CTPEnabled reports whether this build includes the native MdApi binding.
func CTPEnabled() bool { return ctpNativeEnabled }

// CTPInstrument is the bare CTP InstrumentID for a month-coded OpenBar id.
func CTPInstrument(id string) (string, bool) {
	ex, code, ok := strings.Cut(id, ":")
	if !ok || !IsCnFuture(id) {
		return "", false
	}
	product, month, ok := splitCnContract(ex, code)
	if !ok || month == "" {
		return "", false
	}
	return tqContractCode(ex, product, month), true
}

func parseCTPTime(day, clock string, ms int) time.Time {
	day = strings.TrimSpace(day)
	clock = strings.TrimSpace(clock)
	if len(day) >= 8 && len(clock) >= 8 {
		t, err := time.ParseInLocation("20060102 15:04:05", day+" "+clock, shanghai)
		if err == nil {
			return t.Add(time.Duration(ms) * time.Millisecond)
		}
	}
	return time.Now().In(shanghai)
}

func appendUnique(dst []string, in ...string) []string {
	seen := map[string]bool{}
	for _, s := range dst {
		seen[s] = true
	}
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		dst = append(dst, s)
	}
	return dst
}
