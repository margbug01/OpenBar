package pine

import "testing"

func TestMatrixBasic(t *testing.T) {
	const src = `//@version=6
indicator("Matrix")
m = matrix.new<float>(2, 2, 0.0)
m.set(0, 0, 1)
m.set(0, 1, 2)
m.set(1, 0, 3)
m.set(1, 1, 4)
plot(m.rows())
plot(m.columns())
plot(m.size())
plot(m.get(0, 0))
plot(m.get(1, 1))
plot(m.get(0, 1))
plot(m.is_square() ? 1 : 0)
plot(m.trace())
plot(m.sum())
plot(m.det())
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 2)
	checkPlot(t, m, 1, 2)
	checkPlot(t, m, 2, 4)
	checkPlot(t, m, 3, 1)
	checkPlot(t, m, 4, 4)
	checkPlot(t, m, 5, 2)
	checkPlot(t, m, 6, 1)
	checkPlot(t, m, 7, 5)
	checkPlot(t, m, 8, 10)
	checkPlot(t, m, 9, -2)
}

func TestMatrixOps(t *testing.T) {
	const src = `//@version=6
indicator("Ops")
a = matrix.new<float>(2, 2, 1.0)
b = matrix.new<float>(2, 2, 2.0)
c = a.add(b)
plot(c.get(0, 0))
d = a.mult(b)
plot(d.get(0, 0))
t = a.transpose()
plot(t.rows() + t.columns())
plot(a.equals(matrix.new<float>(2, 2, 1.0)) ? 1 : 0)
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 3)
	checkPlot(t, m, 1, 4)
	checkPlot(t, m, 2, 4)
	checkPlot(t, m, 3, 1)
}

func TestMatrixVar(t *testing.T) {
	const src = `//@version=6
indicator("Var")
var m = matrix.new<float>(1, 1, 0.0)
m.set(0, 0, m.get(0, 0) + 1)
plot(m.get(0, 0))
`
	_, m := run(t, src, closes(1, 2, 3))
	checkPlot(t, m, 0, 1, 2, 3)
}

func TestMapBasic(t *testing.T) {
	const src = `//@version=6
indicator("Map")
m = map.new<string, float>()
m.put("a", 1)
m.put("b", 2)
plot(m.size())
plot(m.get("a"))
plot(m.get("b"))
plot(m.contains("a") ? 1 : 0)
plot(m.contains("c") ? 1 : 0)
plot(m.remove("a"))
plot(m.size())
plot(m.get("a"))
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 2)
	checkPlot(t, m, 1, 1)
	checkPlot(t, m, 2, 2)
	checkPlot(t, m, 3, 1)
	checkPlot(t, m, 4, 0)
	checkPlot(t, m, 5, 1)
	checkPlot(t, m, 6, 1)
	// m.get("a") after removal is na; checkPlot with NaN matches NaN
	checkPlot(t, m, 7, nan)
}

func TestMapVar(t *testing.T) {
	const src = `//@version=6
indicator("Var")
var m = map.new<string, float>()
n = m.get("n")
m.put("n", na(n) ? 1 : n + 1)
plot(m.get("n"))
`
	_, m := run(t, src, closes(1, 2, 3))
	checkPlot(t, m, 0, 1, 2, 3)
}

func TestMapStringValue(t *testing.T) {
	const src = `//@version=6
indicator("Text")
m = map.new<string, string>()
m.put("k", "hello")
ks = m.keys()
vs = m.values()
plot(array.join(ks, ",") == "k" ? 1 : 0)
plot(array.join(vs, ",") == "hello" ? 1 : 0)
plot(m.get("k") == "hello" ? 1 : 0)
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 1)
	checkPlot(t, m, 1, 1)
	checkPlot(t, m, 2, 1)
}

func TestMapPutAll(t *testing.T) {
	const src = `//@version=6
indicator("Map merge")
a = map.new<string, float>()
a.put("a", 1)
b = map.new<string, float>()
b.put("b", 2)
b.put("a", 3)
a.put_all(b)
ks = a.keys()
vs = a.values()
plot(array.size(ks) == 2 ? 1 : 0)
plot(array.join(ks, ",") == "a,b" ? 1 : 0)
plot(array.join(vs, ",") == "3,2" ? 1 : 0)
plot(array.get(vs, 0) == 3 ? 1 : 0)
plot(array.get(vs, 1) == 2 ? 1 : 0)
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 1)
	checkPlot(t, m, 1, 1)
	checkPlot(t, m, 2, 1)
	checkPlot(t, m, 3, 1)
	checkPlot(t, m, 4, 1)
}

func TestMatrixTyped(t *testing.T) {
	const src = `//@version=6
indicator("Typed")
var matrix<float> m = matrix.new<float>(1, 1, 5)
plot(m.get(0, 0))
`
	_, m := run(t, src, closes(1, 2))
	checkPlot(t, m, 0, 5, 5)
}

// The matrix members added for v6: shapes that change in place, rows and
// columns that come and go, and the aggregates over a whole matrix.
func TestMatrixShapesAndRows(t *testing.T) {
	const src = `//@version=6
indicator("Shapes")
a = matrix.from_rows(array.from(1.0, 2.0), array.from(3.0, 4.0))
b = matrix.from_rows(array.from(5.0, 6.0))
a.concat(b)
plot(a.rows())
plot(a.get(2, 1))
a.add_row(1, array.from(9.0, 9.0))
plot(a.rows())
plot(a.get(1, 0))
removed = a.remove_col(0)
plot(array.size(removed))
plot(a.columns())
plot(a.get(1, 0))
plot(array.get(removed, 3))
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 3)
	checkPlot(t, m, 1, 6)
	checkPlot(t, m, 2, 4)
	checkPlot(t, m, 3, 9)
	checkPlot(t, m, 4, 4)
	checkPlot(t, m, 5, 1)
	checkPlot(t, m, 6, 9)
	checkPlot(t, m, 7, 5)
}

func TestMatrixSortReshapeReverse(t *testing.T) {
	const src = `//@version=6
indicator("Order")
m = matrix.from_rows(array.from(3.0, 10.0), array.from(1.0, 30.0), array.from(2.0, 20.0))
m.sort()
plot(m.get(0, 0))
plot(m.get(0, 1))
m.swap_rows(0, 2)
plot(m.get(0, 1))
m.reshape(2, 3)
plot(m.rows() * m.columns())
m.reverse()
plot(m.get(0, 0))
plot(m.get(1, 2))
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 1)
	checkPlot(t, m, 1, 30)
	checkPlot(t, m, 2, 10)
	checkPlot(t, m, 3, 6)
	// Rows after the sort are (1,30), (2,20), (3,10); swapping the first and
	// last and reshaping to 2x3 gives (3,10,2), (20,1,30); reversed gives
	// (30,1,20), (2,10,3).
	checkPlot(t, m, 4, 30)
	checkPlot(t, m, 5, 3)
}

func TestMatrixPredicatesAndKron(t *testing.T) {
	const src = `//@version=6
indicator("Tests")
tri = matrix.from_rows(array.from(1.0, 2.0), array.from(0.0, 3.0))
plot(tri.is_triangular() ? 1 : 0)
diag = matrix.from_rows(array.from(1.0, 0.0), array.from(0.0, 2.0))
plot(diag.is_diagonal() ? 1 : 0)
anti = matrix.from_rows(array.from(0.0, 1.0), array.from(1.0, 0.0))
plot(anti.is_antidiagonal() ? 1 : 0)
stoch = matrix.from_rows(array.from(0.5, 0.5), array.from(0.5, 0.5))
plot(stoch.is_stochastic() ? 1 : 0)
wide = matrix.from_rows(array.from(1.0, 2.0))
plot(wide.is_triangular() ? 1 : 0)
k = matrix.from_rows(array.from(1.0, 2.0)).kron(matrix.from_rows(array.from(3.0, 4.0)))
plot(k.columns())
plot(k.get(0, 3))
`
	_, m := run(t, src, closes(1))
	for j, want := range []float64{1, 1, 1, 1, 0, 4, 8} {
		checkPlot(t, m, j, want)
	}
}

func TestMatrixSumDiffAndMode(t *testing.T) {
	const src = `//@version=6
indicator("Arithmetic")
a = matrix.from_rows(array.from(1.0, 2.0))
b = matrix.from_rows(array.from(10.0, 20.0))
c = a.sum(b)
plot(c.get(0, 1))
plot(a.sum())
d = a.diff(b)
plot(d.get(0, 0))
m = matrix.from_rows(array.from(1.0, 2.0), array.from(2.0, 3.0))
plot(m.mode())
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 22)
	checkPlot(t, m, 1, 3)
	checkPlot(t, m, 2, -9)
	checkPlot(t, m, 3, 2)
}

func TestMatrixEigen(t *testing.T) {
	const src = `//@version=6
indicator("Eigen")
m = matrix.from_rows(array.from(2.0, 1.0), array.from(1.0, 2.0))
ev = m.eigenvalues()
plot(array.get(ev, 0))
plot(array.get(ev, 1))
vec = m.eigenvectors()
plot(math.sqrt(math.pow(vec.get(0, 0), 2) + math.pow(vec.get(1, 0), 2)))
`
	_, m := run(t, src, closes(1))
	checkPlot(t, m, 0, 1)
	checkPlot(t, m, 1, 3)
	checkPlot(t, m, 2, 1)
}
