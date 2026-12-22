# OpenBar MT5 bridge

Shows every market of your MetaTrader 5 terminal in OpenBar: all symbols your broker has, MT5's own
candles and timeframes, and live bars and prices. It only **reads** data. It cannot place or change orders.

## Set up (Windows)

1. Open MT5 and log in to your account (a demo account works). Keep it open.
2. Install Python 3.12 (64-bit), then:

   ```
   pip install MetaTrader5 aiohttp tzdata
   ```

3. Start the bridge:

   ```
   python mt5_bridge.py
   ```

   It prints `OpenBar MT5 bridge on http://127.0.0.1:8765`. Leave this window open.
4. Start OpenBar. Press `Ctrl+K`, type a symbol, and pick the ones named `MT5:...`.
   If OpenBar started first, it finds the bridge within about 15 seconds.

## Options

| Option | What it does |
| --- | --- |
| `--port 8766` | Use another port. Tell OpenBar with the `OPENBAR_MT5_URL` environment variable, e.g. `http://127.0.0.1:8766`. |
| `--terminal "C:\...\terminal64.exe"` | Use a specific or portable MT5 install. Run one bridge per terminal, each on its own port. |
| `--server-tz auto` | Default. Reads the broker's server time from a fresh tick. Use `ny` for a broker on UTC+2/+3, or a number of hours like `0` or `3`. |

## Things to know

- **Server time.** MT5 writes times in the broker's server time. The bridge turns them into UTC. In `auto`
  mode it measures the offset while markets are open and remembers it. When markets are closed (weekend) it
  uses the last value it saved. If candles look shifted by 1-3 hours, set `--server-tz` yourself.
- **Market Watch.** Opening a symbol that is not in your Market Watch adds it there. MT5 limits how many
  symbols Market Watch can hold, so remove ones you no longer use.
- **Volume** is MT5's tick volume (forex has no real volume). **Prices** are the bid.
- **Private.** The bridge listens on this computer only and refuses requests that come from a web page.
- **Test without MT5:** `python test_bridge.py` runs the bridge against a fake terminal.
