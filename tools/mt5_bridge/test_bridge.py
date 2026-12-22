"""Offline test of mt5_bridge.py against a fake MetaTrader5 module (runs on any OS):

    pip install aiohttp numpy tzdata
    python test_bridge.py
"""
import asyncio
import sys
import time
import types
import unittest
from datetime import datetime, timezone

import numpy as np

# --- a fake terminal ----------------------------------------------------

SECONDS = {"M1": 60, "M5": 300, "H1": 3600, "D1": 86400}
DTYPE = [("time", "<i8"), ("open", "<f8"), ("high", "<f8"), ("low", "<f8"), ("close", "<f8"),
         ("tick_volume", "<u8"), ("spread", "<i4"), ("real_volume", "<u8")]


class Fake(types.ModuleType):
    def __init__(self):
        super().__init__("MetaTrader5")
        for i, n in enumerate(["M1", "M2", "M3", "M4", "M5", "M6", "M10", "M12", "M15", "M20", "M30",
                               "H1", "H2", "H3", "H4", "H6", "H8", "H12", "D1", "W1", "MN1"]):
            setattr(self, "TIMEFRAME_" + n, n)  # the timeframe is its own name here
        self.server_now = 0  # the terminal's clock, server time as epoch seconds
        self.bid = 1.1
        self.watch = {"EURUSD": True, "XAUUSD": False}
        self.rate_calls = []

    def initialize(self, *a, **k):
        return True

    def shutdown(self):
        pass

    def last_error(self):
        return (1, "fake")

    def terminal_info(self):
        return types.SimpleNamespace(company="Fake Broker")

    def account_info(self):
        return types.SimpleNamespace(server="Fake-Server")

    def _info(self, name):
        return types.SimpleNamespace(name=name, description=name + " desc", path="Forex\\" + name, digits=5,
                                     point=0.00001, trade_tick_size=0.00001, currency_profit="USD",
                                     visible=self.watch[name])

    def symbols_get(self):
        return tuple(self._info(n) for n in self.watch)

    def symbol_info(self, name):
        return self._info(name) if name in self.watch else None

    def symbol_select(self, name, on):
        self.watch[name] = on
        return True

    def symbol_info_tick(self, name):
        if name not in self.watch:
            return None
        return types.SimpleNamespace(time=int(self.server_now), time_msc=int(self.server_now * 1000), bid=self.bid, ask=self.bid + 0.0001, last=0.0)

    def _rates(self, tf, end, count):
        p = SECONDS[tf]
        last_open = end // p * p
        rows = []
        for i in range(count - 1, -1, -1):
            t = last_open - i * p
            base = 1.0 + (t // p % 1000) * 0.0001
            c = self.bid if t == self.server_now // p * p else base + 0.00005
            rows.append((t, base, max(base, c) + 0.0001, min(base, c) - 0.0001, c, 10 + i, 1, 0))
        return np.array(rows, dtype=DTYPE)

    def copy_rates_from_pos(self, name, tf, pos, count):
        self.rate_calls.append(("pos", name, tf, count))
        return self._rates(tf, int(self.server_now), count)

    def copy_rates_from(self, name, tf, when, count):
        self.rate_calls.append(("from", name, tf, count, int(when.timestamp())))
        return self._rates(tf, int(when.timestamp()), count)


FAKE = Fake()
sys.modules["MetaTrader5"] = FAKE

import mt5_bridge  # noqa: E402  (needs the fake first)
from aiohttp.test_utils import TestClient, TestServer  # noqa: E402


def epoch(*ymdhm):
    return int(datetime(*ymdhm, tzinfo=timezone.utc).timestamp())


class BridgeTest(unittest.IsolatedAsyncioTestCase):
    async def asyncSetUp(self):
        mt5_bridge.CLOCK = mt5_bridge.Clock("ny")
        FAKE.server_now = epoch(2026, 7, 1, 15, 3)  # 12:03 UTC; the broker is on UTC+3 in US summer
        FAKE.bid = 1.2345
        FAKE.watch = {"EURUSD": True, "XAUUSD": False}
        self.client = TestClient(TestServer(mt5_bridge.make_app()))
        await self.client.start_server()

    async def asyncTearDown(self):
        await self.client.close()

    async def test_candles_are_in_utc_summer_and_winter(self):
        r = await self.client.get("/candles", params={"symbol": "EURUSD", "tf": "M5", "count": 3})
        bars = (await r.json())["candles"]
        self.assertEqual(len(bars), 3)
        self.assertEqual(bars[-1]["t"], epoch(2026, 7, 1, 12, 0) * 1000)  # server 15:00 is 12:00 UTC
        self.assertEqual(bars[-1]["t"] - bars[-2]["t"], 300_000)
        FAKE.server_now = epoch(2026, 12, 1, 14, 3)  # UTC+2 in winter
        r = await self.client.get("/candles", params={"symbol": "EURUSD", "tf": "M5", "count": 1})
        self.assertEqual((await r.json())["candles"][-1]["t"], epoch(2026, 12, 1, 12, 0) * 1000)

    async def test_candles_before_a_time(self):
        to = epoch(2026, 7, 1, 10, 0) * 1000
        r = await self.client.get("/candles", params={"symbol": "EURUSD", "tf": "H1", "count": 2, "to": to})
        bars = (await r.json())["candles"]
        self.assertEqual(bars[-1]["t"], to)  # at or before `to`
        self.assertEqual(FAKE.rate_calls[-1][4], epoch(2026, 7, 1, 13, 0))  # asked in server time

    async def test_symbols_and_unknown_symbol(self):
        r = await self.client.get("/symbols")
        got = (await r.json())["symbols"]
        self.assertEqual({s["name"] for s in got}, {"EURUSD", "XAUUSD"})  # hidden ones too
        self.assertEqual(got[0]["tick_size"], 0.00001)
        r = await self.client.get("/candles", params={"symbol": "NOPE", "tf": "M5"})
        self.assertEqual(r.status, 404)
        self.assertIn("unknown symbol", (await r.json())["error"])
        r = await self.client.get("/candles", params={"symbol": "EURUSD", "tf": "M7"})
        self.assertEqual(r.status, 400)

    async def test_candles_add_a_symbol_to_market_watch(self):
        r = await self.client.get("/candles", params={"symbol": "XAUUSD", "tf": "M5", "count": 1})
        self.assertEqual(r.status, 200)
        self.assertTrue(FAKE.watch["XAUUSD"])

    async def test_browser_requests_are_refused(self):
        r = await self.client.get("/symbols", headers={"Origin": "https://evil.example"})
        self.assertEqual(r.status, 403)

    async def test_bars_stream_forming_then_closed(self):
        ws = await self.client.ws_connect("/ws/bars", params={"symbol": "EURUSD", "tf": "M5"})
        first = await asyncio.wait_for(ws.receive_json(), 3)
        self.assertFalse(first["closed"])
        self.assertEqual(first["t"], epoch(2026, 7, 1, 12, 0) * 1000)
        FAKE.bid = 1.3
        moved = await asyncio.wait_for(ws.receive_json(), 3)
        self.assertEqual((moved["t"], moved["c"], moved["closed"]), (first["t"], 1.3, False))
        FAKE.server_now = epoch(2026, 7, 1, 15, 5)  # the next bar opens
        closed = await asyncio.wait_for(ws.receive_json(), 3)
        self.assertTrue(closed["closed"])
        self.assertEqual(closed["t"], first["t"])
        fresh = await asyncio.wait_for(ws.receive_json(), 3)
        self.assertFalse(fresh["closed"])
        self.assertEqual(fresh["t"], epoch(2026, 7, 1, 12, 5) * 1000)
        await ws.close()

    async def test_quotes_stream_sends_changes_only(self):
        ws = await self.client.ws_connect("/ws/quotes", params={"symbols": "EURUSD,XAUUSD"})
        got = {}
        for _ in range(2):
            m = await asyncio.wait_for(ws.receive_json(), 3)
            got[m["s"]] = m
        self.assertEqual(got["EURUSD"]["p"], 1.2345)
        self.assertEqual(got["EURUSD"]["t"], epoch(2026, 7, 1, 12, 3) * 1000)
        self.assertGreater(got["EURUSD"]["o"], 0)
        with self.assertRaises(asyncio.TimeoutError):  # nothing moved: nothing sent
            await asyncio.wait_for(ws.receive_json(), 0.5)
        FAKE.bid = 1.2350
        m = await asyncio.wait_for(ws.receive_json(), 3)
        self.assertEqual(m["p"], 1.2350)
        await ws.close()

    async def test_clock_reads_the_server_offset_off_a_fresh_tick(self):
        now = time.time()
        FAKE.server_now = now - 40  # a broker on UTC: its tick time is the UTC time, a moment old
        off = mt5_bridge.measure_offset()
        self.assertEqual(off, 0)
        self.assertEqual(mt5_bridge.pick_clock(off).mode, "fixed")
        ny = mt5_bridge.Clock.ny_offset(now)  # a New York close broker: UTC+2 or +3
        FAKE.server_now = now + ny - 40
        self.assertEqual(mt5_bridge.measure_offset(), ny)
        self.assertEqual(mt5_bridge.pick_clock(ny).mode, "ny")

    async def test_clock_says_nothing_while_markets_are_shut(self):
        FAKE.server_now = time.time() - 2 * 86400  # the last tick is from Friday
        self.assertIsNone(mt5_bridge.measure_offset())


if __name__ == "__main__":
    unittest.main()
