package lang

// Texts of the MetaTrader 5 market data.
func init() {
	for zh, enText := range map[string]string{
		"连不上 MT5 桥接程序（%s）：请先运行 tools/mt5_bridge/mt5_bridge.py，并保持 MT5 终端已登录": "Cannot reach the MT5 bridge (%s): run tools/mt5_bridge/mt5_bridge.py first and keep the MT5 terminal logged in",
	} {
		en[zh] = enText
	}
}
