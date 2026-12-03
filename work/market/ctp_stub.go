//go:build !ctp

package market

import "fmt"

// Default builds keep OpenBar free of CGO and CTP native libraries.
// Enable the binding with: go build -tags ctp
//
// Wrappers (pick one for your OS):
//   - github.com/pseudocodes/go2ctp  (Linux / macOS)
//   - github.com/kkqy/ctp-go         (Windows / Linux; choose a CTP version branch)
const ctpNativeEnabled = false

type stubCTP struct{}

func newCTPBackend() ctpBackend { return stubCTP{} }

func (stubCTP) Connect(CTPConfig) error {
	return fmt.Errorf("ctp: native MdApi not in this build; rebuild with -tags ctp (CGO + thostmduserapi_se), see market/ctp.go")
}

func (stubCTP) Subscribe(...string) error {
	return fmt.Errorf("ctp: native MdApi not enabled")
}

func (stubCTP) Ticks() <-chan ctpTick { return nil }

func (stubCTP) Close() error { return nil }
