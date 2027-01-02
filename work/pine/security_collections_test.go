package pine

import (
	"strings"
	"testing"

	"candle/market"
)

func TestSecurityArraySnapshot(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
values() =>
    var a = array.new<float>()
    a.push(close)
    a
result = request.security("", "120", values())
plot(na(result) ? na : result.size())
plot(na(result) ? na : result.last())`, closes(1, 2, 3, 4, 5, 6))
	checkPlot(t, m, 0, na, 1, 1, 2, 2, 3)
	checkPlot(t, m, 1, na, 2, 2, 4, 4, 6)
}

func TestSecurityOuterArrayUpdate(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
var a = array.new<float>()
a.push(close)
readSize() => a.size()
plot(request.security("", "120", readSize()))`, closes(1, 2, 3, 4))
	checkPlot(t, m, 0, na, 1, 1, 2)
}

func TestSecurityUDTSnapshotAliases(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
type level
    float price
    string tag
    array<float> samples
values() =>
    var a = array.new<level>()
    var x = level.new(0, "level", array.new<float>())
    x.price := close
    x.samples.push(close)
    if a.size() == 0
        a.push(x)
        a.push(x)
    a
result = request.security("", "120", values())
plot(na(result) ? na : result.get(0).price)
plot(na(result) ? na : result.get(1).samples.size())
plot(na(result) ? na : (result.get(0).tag == "level" ? 1 : 0))
if not na(result)
    result.get(0).samples.push(999)
plot(na(result) ? na : result.get(1).samples.size())`, closes(1, 2, 3, 4, 5, 6))
	checkPlot(t, m, 0, na, 2, 2, 4, 4, 6)
	checkPlot(t, m, 1, na, 1, 1, 2, 2, 3)
	checkPlot(t, m, 2, na, 1, 1, 1, 1, 1)
	checkPlot(t, m, 3, na, 2, 2, 3, 3, 4)
}

func TestSecurityArrayExternalAndTuple(t *testing.T) {
	m := runEnv(t, `//@version=6
indicator("x")
values() => [array.from(close), array.from(str.tostring(close))]
[a,b] = request.security("ETHUSDT", "60", values())
plot(na(a) ? na : a.last())
plot(na(b) ? na : str.tonumber(b.last()))`, ramp(4, hourMs, 10), extEnv(map[string][]market.Bar{"ETHUSDT 60": ramp(4, hourMs, 20)}, nil))
	checkPlot(t, m, 0, 20, 21, 22, 23)
	checkPlot(t, m, 1, 20, 21, 22, 23)
}

func TestSecurityArrayGaps(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
result = request.security("", "120", array.from(close), gaps=barmerge.gaps_on)
plot(na(result) ? na : result.last())`, closes(1, 2, 3, 4, 5, 6))
	checkPlot(t, m, 0, na, 2, na, 4, na, 6)
}

func TestSecurityArrayIncremental(t *testing.T) {
	s, err := Compile(`//@version=6
indicator("x")
values() =>
    var a = array.new<float>()
    a.push(close)
    a
result = request.security("", "120", values())
plot(na(result) ? na : result.size())
plot(na(result) ? na : result.last())
if not na(result)
    result.push(999)`)
	if err != nil {
		t.Fatal(err)
	}
	chart := ramp(40, hourMs, 10)
	env := extEnv(nil, nil)
	m := s.Run(nil, chart[:3], nil, 0, env)
	for n := 4; n <= len(chart); n++ {
		chart[n-1].C += 0.5
		m = s.Run(m, chart[:n], nil, n-2, env)
		compareMachines(t, m, s.Run(nil, chart[:n], nil, 0, env))
		chart[n-1].C += 1
		m = s.Run(m, chart[:n], nil, n-1, env)
		compareMachines(t, m, s.Run(nil, chart[:n], nil, 0, env))
	}
}

func TestSecurityUnsupportedDrawing(t *testing.T) {
	_, err := Compile(`//@version=6
indicator("x")
x = request.security("", "120", line.new(0, close, 1, close))
plot(0)`)
	if err == nil || !strings.Contains(err.Error(), "request.security") || !(strings.Contains(err.Error(), "不支持的集合") || strings.Contains(err.Error(), "unsupported collections")) {
		t.Fatalf("unexpected drawing result: %v", err)
	}
}

func TestSecuritySharedArrayUpdateOrder(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
var a = array.new<float>()
var b = array.new<float>()
if close > 0
    a.push(close)
    b.push(close)
if b.size() > 0
    b.set(0,close*10)
values() => [a.size(),b.size(),b.first()]
[x,y,z] = request.security("", "120", values())
plot(x)
plot(y)
plot(z)`, closes(1, 2, 3, 4))
	checkPlot(t, m, 0, na, 1, 1, 2)
	checkPlot(t, m, 1, na, 1, 1, 2)
	checkPlot(t, m, 2, na, 20, 20, 40)
}

func TestSecurityParameterAfterGlobalDependency(t *testing.T) {
	_, m := run(t, `//@version=6
indicator("x")
higher(src) => request.security("", "120", src)
value = close + 1
plot(higher(value))`, closes(1, 2, 3, 4))
	checkPlot(t, m, 0, na, 3, 3, 5)
}

func TestSecurityCollectionMemoryLimit(t *testing.T) {
	s, err := Compile(`//@version=6
indicator("x")
result = request.security("", "120", array.new<float>(2000, close))
plot(na(result) ? na : result.size())`)
	if err != nil {
		t.Fatal(err)
	}
	m := s.Run(nil, ramp(1200, hourMs, 1), nil, 0, extEnv(nil, nil))
	if m.Err == nil || !(strings.Contains(m.Err.Error(), "内存限制") || strings.Contains(m.Err.Error(), "memory limit")) {
		t.Fatalf("unexpected memory-limit result: %v", m.Err)
	}
}

func TestSecurityMutationInSameBlockRejected(t *testing.T) {
	_, err := Compile(`//@version=6
indicator("x")
var a = array.new<float>()
if close > 0
    a.push(close)
    x = request.security("", "120", a.size())
plot(0)`)
	if err == nil || !strings.Contains(err.Error(), "request.security") {
		t.Fatalf("expected unsupported same-block request, got %v", err)
	}
}
