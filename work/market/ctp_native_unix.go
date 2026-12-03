//go:build ctp && (linux || darwin)

package market

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/pseudocodes/go2ctp/ctp"
	"github.com/pseudocodes/go2ctp/thost"
)

// Native MdApi via github.com/pseudocodes/go2ctp (Linux / macOS).
const ctpNativeEnabled = true

type go2ctpBackend struct {
	api  thost.MdApi
	spi  *go2ctpSpi
	ch   chan ctpTick
	once sync.Once
}

type go2ctpSpi struct {
	ctp.BaseMdSpi
	b          *go2ctpBackend
	cfg        CTPConfig
	mu         sync.Mutex
	pending    []string
	loggedIn   bool
	reqID      int
	connectErr chan error
}

func newCTPBackend() ctpBackend {
	return &go2ctpBackend{ch: make(chan ctpTick, 1024)}
}

func (b *go2ctpBackend) Connect(cfg CTPConfig) error {
	if cfg.UserID == "" || cfg.Password == "" {
		return fmt.Errorf("ctp: set CTP_USER / CTP_PASSWORD (or CTPConfig.UserID/Password)")
	}
	if err := os.MkdirAll(cfg.FlowPath, 0o755); err != nil {
		return err
	}
	api := ctp.CreateMdApi(ctp.MdFlowPath(cfg.FlowPath), ctp.MdUsingUDP(false), ctp.MdMultiCast(false))
	spi := &go2ctpSpi{b: b, cfg: cfg, connectErr: make(chan error, 1)}
	b.api, b.spi = api, spi
	api.RegisterSpi(spi)
	api.RegisterFront(cfg.Front)
	api.Init()

	select {
	case err := <-spi.connectErr:
		return err
	case <-time.After(15 * time.Second):
		return fmt.Errorf("ctp: login timeout to %s", cfg.Front)
	}
}

func (b *go2ctpBackend) Subscribe(instruments ...string) error {
	if b.api == nil || b.spi == nil {
		return fmt.Errorf("ctp: not connected")
	}
	b.spi.mu.Lock()
	defer b.spi.mu.Unlock()
	if !b.spi.loggedIn {
		b.spi.pending = appendUnique(b.spi.pending, instruments...)
		return nil
	}
	return b.subscribeLocked(instruments...)
}

func (b *go2ctpBackend) subscribeLocked(instruments ...string) error {
	if len(instruments) == 0 {
		return nil
	}
	ret := b.api.SubscribeMarketData(instruments...)
	if ret != 0 {
		return fmt.Errorf("ctp SubscribeMarketData: %d", ret)
	}
	return nil
}

func (b *go2ctpBackend) Ticks() <-chan ctpTick { return b.ch }

func (b *go2ctpBackend) Close() error {
	b.once.Do(func() {
		if b.api != nil {
			b.api.Release()
		}
		close(b.ch)
	})
	return nil
}

func (s *go2ctpSpi) OnFrontConnected() {
	s.reqID++
	login := &thost.CThostFtdcReqUserLoginField{}
	copy(login.BrokerID[:], s.cfg.BrokerID)
	copy(login.UserID[:], s.cfg.UserID)
	copy(login.Password[:], s.cfg.Password)
	if ret := s.b.api.ReqUserLogin(login, s.reqID); ret != 0 {
		s.fail(fmt.Errorf("ctp ReqUserLogin: %d", ret))
	}
}

func (s *go2ctpSpi) OnFrontDisconnected(reason int) {
	s.mu.Lock()
	s.loggedIn = false
	s.mu.Unlock()
}

func (s *go2ctpSpi) OnRspUserLogin(login *thost.CThostFtdcRspUserLoginField, info *thost.CThostFtdcRspInfoField, _ int, _ bool) {
	if info != nil && info.ErrorID != 0 {
		s.fail(fmt.Errorf("ctp login: %d %s", info.ErrorID, info.ErrorMsg.GBString()))
		return
	}
	s.mu.Lock()
	s.loggedIn = true
	pending := append([]string{}, s.pending...)
	s.pending = nil
	s.mu.Unlock()
	_ = s.b.subscribeLocked(pending...)
	select {
	case s.connectErr <- nil:
	default:
	}
}

func (s *go2ctpSpi) OnRtnDepthMarketData(data *thost.CThostFtdcDepthMarketDataField) {
	if data == nil {
		return
	}
	tick := ctpTick{
		Instrument: data.InstrumentID.String(),
		T:          parseCTPTime(data.ActionDay.String(), data.UpdateTime.String(), int(data.UpdateMillisec)),
		Last:       float64(data.LastPrice),
		Open:       float64(data.OpenPrice),
		Volume:     int64(data.Volume),
	}
	select {
	case s.b.ch <- tick:
	default:
	}
}

func (s *go2ctpSpi) OnRspError(info *thost.CThostFtdcRspInfoField, _ int, _ bool) {
	if info != nil && info.ErrorID != 0 {
		s.mu.Lock()
		logged := s.loggedIn
		s.mu.Unlock()
		if !logged {
			s.fail(fmt.Errorf("ctp: %d %s", info.ErrorID, info.ErrorMsg.GBString()))
		}
	}
}

func (s *go2ctpSpi) fail(err error) {
	select {
	case s.connectErr <- err:
	default:
	}
}
