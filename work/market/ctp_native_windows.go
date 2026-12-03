//go:build ctp && windows

package market

import (
	"fmt"
	"os"
	"sync"
	"time"

	ctp "github.com/kkqy/ctp-go"
)

// Native MdApi via github.com/kkqy/ctp-go (Windows x86/x64 + Linux).
// Install a matching CTP version branch, e.g. go get github.com/kkqy/ctp-go@6.7.9
// and place thostmduserapi_se.dll next to the binary (or on PATH).
const ctpNativeEnabled = true

type kkqyBackend struct {
	api  ctp.CThostFtdcMdApi
	spi  *kkqySpi
	ch   chan ctpTick
	once sync.Once
}

type kkqySpi struct {
	ctp.MarketDataSpi
	b          *kkqyBackend
	cfg        CTPConfig
	mu         sync.Mutex
	pending    []string
	loggedIn   bool
	reqID      int
	connectErr chan error
}

func newCTPBackend() ctpBackend {
	return &kkqyBackend{ch: make(chan ctpTick, 1024)}
}

func (b *kkqyBackend) Connect(cfg CTPConfig) error {
	if cfg.UserID == "" || cfg.Password == "" {
		return fmt.Errorf("ctp: set CTP_USER / CTP_PASSWORD (or CTPConfig.UserID/Password)")
	}
	if err := os.MkdirAll(cfg.FlowPath, 0o755); err != nil {
		return err
	}
	api := ctp.CThostFtdcMdApiCreateFtdcMdApi(cfg.FlowPath, false, false)
	spi := &kkqySpi{b: b, cfg: cfg, connectErr: make(chan error, 1)}
	b.api, b.spi = api, spi
	api.RegisterSpi(ctp.NewDirectorCThostFtdcMdSpi(spi))
	api.RegisterFront(cfg.Front)
	api.Init()

	select {
	case err := <-spi.connectErr:
		return err
	case <-time.After(15 * time.Second):
		return fmt.Errorf("ctp: login timeout to %s", cfg.Front)
	}
}

func (b *kkqyBackend) Subscribe(instruments ...string) error {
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

func (b *kkqyBackend) subscribeLocked(instruments ...string) error {
	if len(instruments) == 0 {
		return nil
	}
	ret := b.api.SubscribeMarketData(instruments)
	if ret != 0 {
		return fmt.Errorf("ctp SubscribeMarketData: %d", ret)
	}
	return nil
}

func (b *kkqyBackend) Ticks() <-chan ctpTick { return b.ch }

func (b *kkqyBackend) Close() error {
	b.once.Do(func() {
		if b.api != nil {
			b.api.Release()
		}
		close(b.ch)
	})
	return nil
}

func (s *kkqySpi) OnFrontConnected() {
	s.reqID++
	login := ctp.NewCThostFtdcReqUserLoginField()
	login.SetBrokerID(s.cfg.BrokerID)
	login.SetUserID(s.cfg.UserID)
	login.SetPassword(s.cfg.Password)
	ret := s.b.api.ReqUserLogin(login, s.reqID)
	ctp.DeleteCThostFtdcReqUserLoginField(login)
	if ret != 0 {
		s.fail(fmt.Errorf("ctp ReqUserLogin: %d", ret))
	}
}

func (s *kkqySpi) OnFrontDisconnected(reason int) {
	s.mu.Lock()
	s.loggedIn = false
	s.mu.Unlock()
}

func (s *kkqySpi) OnRspUserLogin(login ctp.CThostFtdcRspUserLoginField, info ctp.CThostFtdcRspInfoField, _ int, _ bool) {
	if info != nil && info.GetErrorID() != 0 {
		s.fail(fmt.Errorf("ctp login: %d %s", info.GetErrorID(), info.GetErrorMsg()))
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

func (s *kkqySpi) OnRtnDepthMarketData(data ctp.CThostFtdcDepthMarketDataField) {
	if data == nil {
		return
	}
	tick := ctpTick{
		Instrument: data.GetInstrumentID(),
		T:          parseCTPTime(data.GetActionDay(), data.GetUpdateTime(), data.GetUpdateMillisec()),
		Last:       data.GetLastPrice(),
		Open:       data.GetOpenPrice(),
		Volume:     int64(data.GetVolume()),
	}
	select {
	case s.b.ch <- tick:
	default:
	}
}

func (s *kkqySpi) OnRspError(info ctp.CThostFtdcRspInfoField, _ int, _ bool) {
	if info != nil && info.GetErrorID() != 0 {
		s.mu.Lock()
		logged := s.loggedIn
		s.mu.Unlock()
		if !logged {
			s.fail(fmt.Errorf("ctp: %d %s", info.GetErrorID(), info.GetErrorMsg()))
		}
	}
}

func (s *kkqySpi) fail(err error) {
	select {
	case s.connectErr <- err:
	default:
	}
}
