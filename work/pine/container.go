package pine

// matrix and map values. Both are ids held in a float buffer, like arrays:
// the compiler follows them by their ref, and the machine keeps them in
// arrays.mats / arrays.maps so the newest bar can rerun from a saved copy.

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

// matrixV is a matrix of numbers, kept row-major.
type matrixV struct {
	rows, cols int
	data       []float64
}

func (v *matrixV) at(r, c int) float64     { return v.data[r*v.cols+c] }
func (v *matrixV) set(r, c int, x float64) { v.data[r*v.cols+c] = x }

// clone gives an independent copy.
func (v *matrixV) clone() *matrixV {
	c := *v
	c.data = append([]float64(nil), v.data...)
	return &c
}

// mapV is a map. Keys are kept as typed strings so "1" and 1 do not
// collide; values are numbers or text, both in the same order as keys.
type mapV struct {
	keyKind string // string, int, float, bool
	valKind string // float, int, string, bool
	keys    []string
	vals    []float64
	svals   []string
}

func (v *mapV) clone() *mapV {
	c := *v
	c.keys = append([]string(nil), v.keys...)
	c.vals = append([]float64(nil), v.vals...)
	c.svals = append([]string(nil), v.svals...)
	return &c
}

func mapKey(kind string, x cx, m *Machine) string {
	switch kind {
	case "string":
		if x.k == kStr {
			return "s:" + x.s(m)
		}
		return "s:" + numText(x.f(m))
	case "bool":
		return "b:" + strconv.FormatBool(x.f(m) != 0 && !math.IsNaN(x.f(m)))
	default:
		return "n:" + strconv.FormatFloat(x.f(m), 'g', -1, 64)
	}
}

func (v *mapV) index(key string) int {
	for i, k := range v.keys {
		if k == key {
			return i
		}
	}
	return -1
}

// Machine accessors.

func (m *Machine) newMatrix(rows, cols int, init float64) float64 {
	if rows < 0 || cols < 0 || rows > maxArray || cols > maxArray {
		m.runErr("矩阵的大小不对")
	}
	v := &matrixV{rows: rows, cols: cols, data: make([]float64, rows*cols)}
	for i := range v.data {
		v.data[i] = init
	}
	m.arrs.next++
	if m.arrs.mats == nil {
		m.arrs.mats = map[int]*matrixV{}
	}
	m.arrs.mats[m.arrs.next] = v
	return float64(m.arrs.next)
}

func (m *Machine) mat(id float64) *matrixV {
	if math.IsNaN(id) {
		m.runErr("矩阵是 na")
	}
	m.arrs.changing(int(id), arrMat)
	v, ok := m.arrs.mats[int(id)]
	if !ok {
		m.runErr("矩阵是 na")
	}
	return v
}

// holdMatrix keeps v as a new matrix and gives its id.
func (m *Machine) holdMatrix(v *matrixV) float64 {
	m.arrs.next++
	if m.arrs.mats == nil {
		m.arrs.mats = map[int]*matrixV{}
	}
	m.arrs.mats[m.arrs.next] = v
	return float64(m.arrs.next)
}

func (m *Machine) newMap(keyKind, valKind string) float64 {
	m.arrs.next++
	if m.arrs.maps == nil {
		m.arrs.maps = map[int]*mapV{}
	}
	m.arrs.maps[m.arrs.next] = &mapV{keyKind: keyKind, valKind: valKind}
	return float64(m.arrs.next)
}

func (m *Machine) mp(id float64) *mapV {
	if math.IsNaN(id) {
		m.runErr("map 是 na")
	}
	m.arrs.changing(int(id), arrMap)
	v, ok := m.arrs.maps[int(id)]
	if !ok {
		m.runErr("map 是 na")
	}
	return v
}

// containerCall compiles matrix.name(…), map.name(…), or a method on one.
// fn is the full name for a constructor ("matrix.new_float"), the bare
// method name ("get") when recv is given.
func (c *compiler) containerCall(fn string, recv *cx, x *callX, sc *scope) (cx, error) {
	c.s.arrays = true
	if recv == nil {
		switch fn {
		case "matrix.new_float", "matrix.new_int":
			a, err := c.args(x, []string{"rows", "columns", "initial_value"}, sc)
			if err != nil {
				return cx{}, err
			}
			out := numX(func(m *Machine) float64 {
				init := nan
				if given(a[2]) {
					init = a[2].f(m)
				}
				return m.newMatrix(int(math.Round(a[0].f(m))), int(math.Round(a[1].f(m))), init)
			})
			out.ref = ref{mat: true}
			return out, nil
		case "matrix.from_rows", "matrix.from_columns":
			a, err := c.args(x, []string{"array…"}, sc)
			if err != nil {
				return cx{}, err
			}
			out := numX(func(m *Machine) float64 {
				rows := len(a)
				cols := 0
				if rows > 0 {
					cols = len(m.array(a[0].f(m)))
				}
				v := &matrixV{rows: rows, cols: cols, data: make([]float64, rows*cols)}
				for i, e := range a {
					r := m.array(e.f(m))
					for j := 0; j < min(len(r), cols); j++ {
						if strings.HasSuffix(fn, "rows") {
							v.set(i, j, r[j])
						} else {
							v.set(j, i, r[j])
						}
					}
				}
				m.arrs.next++
				if m.arrs.mats == nil {
					m.arrs.mats = map[int]*matrixV{}
				}
				m.arrs.mats[m.arrs.next] = v
				return float64(m.arrs.next)
			})
			out.ref = ref{mat: true}
			return out, nil
		}
		if strings.HasPrefix(fn, "map.new_") {
			kinds := strings.TrimPrefix(fn, "map.new_")
			parts := strings.Split(kinds, "_")
			keyKind, valKind := "float", "float"
			if len(parts) > 0 && parts[0] != "" {
				keyKind = parts[0]
			}
			if len(parts) > 1 {
				valKind = parts[1]
			}
			out := numX(func(m *Machine) float64 { return m.newMap(keyKind, valKind) })
			out.ref = ref{mp: true, elem: keyKind + "," + valKind}
			return out, nil
		}
		return cx{}, errAt(x.t, "OpenBar 不认识函数 %s", fn)
	}
	if recv.mat {
		return c.matrixMethod(fn, recv, x, sc)
	}
	return c.mapMethod(fn, recv, x, sc)
}

// contArgs compiles arguments by name, with missing ones as kMissing.
func (c *compiler) contArgs(x *callX, params []string, sc *scope) ([]cx, error) {
	return c.args(x, params, sc)
}

// matrixMethod compiles a method on a matrix value.
func (c *compiler) matrixMethod(fn string, recv *cx, x *callX, sc *scope) (cx, error) {
	id := recv.f
	get := func(m *Machine) *matrixV { return m.mat(id(m)) }
	num := func(f func(*matrixV) float64) cx {
		return numX(func(m *Machine) float64 { return f(get(m)) })
	}
	switch fn {
	case "rows", "columns", "size":
		switch fn {
		case "rows":
			return num(func(v *matrixV) float64 { return float64(v.rows) }), nil
		case "columns":
			return num(func(v *matrixV) float64 { return float64(v.cols) }), nil
		default:
			return num(func(v *matrixV) float64 { return float64(v.rows * v.cols) }), nil
		}
	case "get":
		a, err := c.contArgs(x, []string{"row", "column"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			v := get(m)
			r, k := int(math.Round(a[0].f(m))), int(math.Round(a[1].f(m)))
			if r < 0 || r >= v.rows || k < 0 || k >= v.cols {
				return nan
			}
			return v.at(r, k)
		}), nil
	case "set":
		a, err := c.contArgs(x, []string{"row", "column", "value"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			v := get(m)
			r, k := int(math.Round(a[0].f(m))), int(math.Round(a[1].f(m)))
			if r < 0 || r >= v.rows || k < 0 || k >= v.cols {
				return nan
			}
			v.set(r, k, a[2].f(m))
			return nan
		}), nil
	case "fill":
		a, err := c.contArgs(x, []string{"value"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			v := get(m)
			for i := range v.data {
				v.data[i] = a[0].f(m)
			}
			return nan
		}), nil
	case "copy":
		out := numX(func(m *Machine) float64 {
			v := get(m).clone()
			m.arrs.next++
			if m.arrs.mats == nil {
				m.arrs.mats = map[int]*matrixV{}
			}
			m.arrs.mats[m.arrs.next] = v
			return float64(m.arrs.next)
		})
		out.ref = ref{mat: true}
		return out, nil
	case "equals":
		a, err := c.contArgs(x, []string{"other"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			v, w := get(m), m.mat(a[0].f(m))
			if v.rows != w.rows || v.cols != w.cols {
				return 0
			}
			for i := range v.data {
				if v.data[i] != w.data[i] && !(math.IsNaN(v.data[i]) && math.IsNaN(w.data[i])) {
					return 0
				}
			}
			return 1
		}), nil
	case "tostring":
		out := cx{k: kStr, s: func(m *Machine) string {
			v := get(m)
			var b strings.Builder
			b.WriteString("[")
			for r := 0; r < v.rows; r++ {
				if r > 0 {
					b.WriteString(", ")
				}
				b.WriteString("[")
				for k := 0; k < v.cols; k++ {
					if k > 0 {
						b.WriteString(", ")
					}
					b.WriteString(numText(v.at(r, k)))
				}
				b.WriteString("]")
			}
			b.WriteString("]")
			return b.String()
		}}
		return out, nil
	case "transpose":
		out := numX(func(m *Machine) float64 {
			v := get(m)
			w := &matrixV{rows: v.cols, cols: v.rows, data: make([]float64, len(v.data))}
			for r := 0; r < v.rows; r++ {
				for k := 0; k < v.cols; k++ {
					w.set(k, r, v.at(r, k))
				}
			}
			m.arrs.next++
			if m.arrs.mats == nil {
				m.arrs.mats = map[int]*matrixV{}
			}
			m.arrs.mats[m.arrs.next] = w
			return float64(m.arrs.next)
		})
		out.ref = ref{mat: true}
		return out, nil
	case "row", "col":
		a, err := c.contArgs(x, []string{"index"}, sc)
		if err != nil {
			return cx{}, err
		}
		out := numX(func(m *Machine) float64 {
			v := get(m)
			i := int(math.Round(a[0].f(m)))
			var r []float64
			if fn == "row" {
				if i < 0 || i >= v.rows {
					r = []float64{}
				} else {
					r = append(r, v.data[i*v.cols:(i+1)*v.cols]...)
				}
			} else {
				if i < 0 || i >= v.cols {
					r = []float64{}
				} else {
					for k := 0; k < v.rows; k++ {
						r = append(r, v.at(k, i))
					}
				}
			}
			return m.newArray(r, false)
		})
		out.ref = ref{arr: true, elem: "float"}
		return out, nil
	case "add", "sub", "mult":
		a, err := c.contArgs(x, []string{"other"}, sc)
		if err != nil {
			return cx{}, err
		}
		out := numX(func(m *Machine) float64 {
			v, w := get(m), m.mat(a[0].f(m))
			var res *matrixV
			if fn == "mult" && v.cols == w.rows {
				res = &matrixV{rows: v.rows, cols: w.cols, data: make([]float64, v.rows*w.cols)}
				for r := 0; r < v.rows; r++ {
					for k := 0; k < w.cols; k++ {
						s := 0.0
						for t := 0; t < v.cols; t++ {
							s += v.at(r, t) * w.at(t, k)
						}
						res.set(r, k, s)
					}
				}
			} else {
				if v.rows != w.rows || v.cols != w.cols {
					return nan
				}
				res = v.clone()
				for i := range res.data {
					switch fn {
					case "add":
						res.data[i] += w.data[i]
					case "sub":
						res.data[i] -= w.data[i]
					case "mult":
						res.data[i] *= w.data[i]
					}
				}
			}
			m.arrs.next++
			if m.arrs.mats == nil {
				m.arrs.mats = map[int]*matrixV{}
			}
			m.arrs.mats[m.arrs.next] = res
			return float64(m.arrs.next)
		})
		out.ref = ref{mat: true}
		return out, nil
	case "mult_vec":
		a, err := c.contArgs(x, []string{"vector"}, sc)
		if err != nil {
			return cx{}, err
		}
		out := numX(func(m *Machine) float64 {
			v := get(m)
			w := m.array(a[0].f(m))
			if len(w) != v.cols {
				return nan
			}
			r := make([]float64, v.rows)
			for i := 0; i < v.rows; i++ {
				for j := 0; j < v.cols; j++ {
					r[i] += v.at(i, j) * w[j]
				}
			}
			return m.newArray(r, false)
		})
		out.ref = ref{arr: true, elem: "float"}
		return out, nil
	case "det", "rank", "trace", "avg", "max", "min", "prod":
		return num(func(v *matrixV) float64 { return matrixAgg(fn, v) }), nil
	case "sum", "diff":
		a, err := c.contArgs(x, []string{"other"}, sc)
		if err != nil {
			return cx{}, err
		}
		out := numX(func(m *Machine) float64 {
			v := get(m)
			if !given(a[0]) { // sum of every element
				if fn == "diff" {
					return nan
				}
				return matrixAgg("sum", v)
			}
			if a[0].mat {
				w := m.mat(a[0].f(m))
				if w.rows != v.rows || w.cols != v.cols {
					return nan
				}
				out := v.clone()
				for i := range out.data {
					if fn == "sum" {
						out.data[i] += w.data[i]
					} else {
						out.data[i] -= w.data[i]
					}
				}
				return m.holdMatrix(out)
			}
			x := a[0].f(m)
			out := v.clone()
			for i := range out.data {
				if fn == "sum" {
					out.data[i] += x
				} else {
					out.data[i] -= x
				}
			}
			return m.holdMatrix(out)
		})
		if given(a[0]) {
			out.ref = ref{mat: true}
		}
		return out, nil
	case "mode":
		return num(func(v *matrixV) float64 {
			return arrOps["mode"].run(nil, 0, v.data, nil)
		}), nil
	case "elements_count":
		return num(func(v *matrixV) float64 { return float64(len(v.data)) }), nil
	case "concat":
		a, err := c.contArgs(x, []string{"other"}, sc)
		if err != nil {
			return cx{}, err
		}
		id := recv.f
		out := numX(func(m *Machine) float64 {
			v, w := get(m), m.mat(a[0].f(m))
			if v.rows == 0 && v.cols == 0 {
				v.cols = w.cols
			}
			if w.cols != v.cols {
				m.runErr("matrix.concat 的两个矩阵列数不一样")
			}
			v.data = append(v.data, w.data...)
			v.rows += w.rows
			return id(m)
		})
		out.ref = ref{mat: true}
		return out, nil
	case "kron":
		a, err := c.contArgs(x, []string{"other"}, sc)
		if err != nil {
			return cx{}, err
		}
		out := numX(func(m *Machine) float64 {
			v, w := get(m), m.mat(a[0].f(m))
			r := &matrixV{rows: v.rows * w.rows, cols: v.cols * w.cols,
				data: make([]float64, v.rows*w.rows*v.cols*w.cols)}
			for i := 0; i < v.rows; i++ {
				for j := 0; j < v.cols; j++ {
					for k := 0; k < w.rows; k++ {
						for l := 0; l < w.cols; l++ {
							r.set(i*w.rows+k, j*w.cols+l, v.at(i, j)*w.at(k, l))
						}
					}
				}
			}
			return m.holdMatrix(r)
		})
		out.ref = ref{mat: true}
		return out, nil
	case "add_row", "add_col":
		a, err := c.contArgs(x, []string{"row", "array_id"}, sc)
		if err != nil {
			return cx{}, err
		}
		col := fn == "add_col"
		return voidX(func(m *Machine) {
			v := get(m)
			values := m.array(a[1].f(m))
			if col {
				at := clampIdx(a[0].f(m), 0, v.cols)
				if v.cols == 0 && v.rows == 0 {
					v.rows = len(values)
				}
				w := &matrixV{rows: v.rows, cols: v.cols + 1, data: make([]float64, v.rows*(v.cols+1))}
				for r := 0; r < v.rows; r++ {
					for c := 0; c <= v.cols; c++ {
						switch {
						case c < at:
							w.set(r, c, v.at(r, c))
						case c == at:
							w.set(r, c, at0(values, r))
						default:
							w.set(r, c, v.at(r, c-1))
						}
					}
				}
				*v = *w
				return
			}
			at := clampIdx(a[0].f(m), 0, v.rows)
			if v.cols == 0 && v.rows == 0 {
				v.cols = len(values)
			}
			w := &matrixV{rows: v.rows + 1, cols: v.cols, data: make([]float64, (v.rows+1)*v.cols)}
			for r := 0; r <= v.rows; r++ {
				for c := 0; c < v.cols; c++ {
					switch {
					case r < at:
						w.set(r, c, v.at(r, c))
					case r == at:
						w.set(r, c, at0(values, c))
					default:
						w.set(r, c, v.at(r-1, c))
					}
				}
			}
			*v = *w
		}), nil
	case "remove_row", "remove_col":
		row := fn == "remove_row"
		param := "column"
		if row {
			param = "row"
		}
		a, err := c.contArgs(x, []string{param}, sc)
		if err != nil {
			return cx{}, err
		}
		out := numX(func(m *Machine) float64 {
			v := get(m)
			if row {
				at := clampIdx(a[0].f(m), 0, max(v.rows-1, 0))
				var removed []float64
				if v.rows > 0 {
					removed = append(removed, v.data[at*v.cols:(at+1)*v.cols]...)
					v.data = append(v.data[:at*v.cols], v.data[(at+1)*v.cols:]...)
					v.rows--
				}
				return m.newArray(removed, false)
			}
			at := clampIdx(a[0].f(m), 0, max(v.cols-1, 0))
			removed := make([]float64, 0, v.rows)
			if v.cols > 0 {
				for r := 0; r < v.rows; r++ {
					removed = append(removed, v.at(r, at))
				}
				w := &matrixV{rows: v.rows, cols: v.cols - 1, data: make([]float64, v.rows*(v.cols-1))}
				for r := 0; r < v.rows; r++ {
					for c := 0; c < v.cols-1; c++ {
						if c < at {
							w.set(r, c, v.at(r, c))
						} else {
							w.set(r, c, v.at(r, c+1))
						}
					}
				}
				*v = *w
			}
			return m.newArray(removed, false)
		})
		out.ref = ref{arr: true, elem: "float"}
		return out, nil
	case "reverse":
		return voidX(func(m *Machine) {
			v := get(m)
			for i, j := 0, len(v.data)-1; i < j; i, j = i+1, j-1 {
				v.data[i], v.data[j] = v.data[j], v.data[i]
			}
		}), nil
	case "sort":
		a, err := c.contArgs(x, []string{"column", "order"}, sc)
		if err != nil {
			return cx{}, err
		}
		return voidX(func(m *Machine) {
			v := get(m)
			if v.rows == 0 || v.cols == 0 {
				return
			}
			col := 0
			if given(a[0]) {
				col = clampIdx(a[0].f(m), 0, v.cols-1)
			}
			desc := given(a[1]) && a[1].f(m) < 0
			rows := make([][]float64, v.rows)
			for r := range rows {
				rows[r] = append([]float64(nil), v.data[r*v.cols:(r+1)*v.cols]...)
			}
			sort.SliceStable(rows, func(i, j int) bool {
				x, y := rows[i][col], rows[j][col]
				if math.IsNaN(x) || math.IsNaN(y) {
					return !math.IsNaN(x) && math.IsNaN(y) // numbers first
				}
				if desc {
					return x > y
				}
				return x < y
			})
			for r, row := range rows {
				copy(v.data[r*v.cols:(r+1)*v.cols], row)
			}
		}), nil
	case "reshape":
		a, err := c.contArgs(x, []string{"rows", "columns"}, sc)
		if err != nil {
			return cx{}, err
		}
		return voidX(func(m *Machine) {
			v := get(m)
			rows, cols := int(math.Round(a[0].f(m))), int(math.Round(a[1].f(m)))
			if rows < 0 || cols < 0 || rows*cols != len(v.data) {
				m.runErr("matrix.reshape 的大小和元素个数对不上")
			}
			v.rows, v.cols = rows, cols
		}), nil
	case "swap_rows", "swap_columns":
		rows := fn == "swap_rows"
		params := []string{"column1", "column2"}
		if rows {
			params = []string{"row1", "row2"}
		}
		a, err := c.contArgs(x, params, sc)
		if err != nil {
			return cx{}, err
		}
		return voidX(func(m *Machine) {
			v := get(m)
			i, j := int(math.Round(a[0].f(m))), int(math.Round(a[1].f(m)))
			if rows {
				if i < 0 || i >= v.rows || j < 0 || j >= v.rows {
					return
				}
				for c := 0; c < v.cols; c++ {
					v.data[i*v.cols+c], v.data[j*v.cols+c] = v.data[j*v.cols+c], v.data[i*v.cols+c]
				}
				return
			}
			if i < 0 || i >= v.cols || j < 0 || j >= v.cols {
				return
			}
			for r := 0; r < v.rows; r++ {
				v.data[r*v.cols+i], v.data[r*v.cols+j] = v.data[r*v.cols+j], v.data[r*v.cols+i]
			}
		}), nil
	case "eigenvalues", "eigenvectors":
		vec := fn == "eigenvectors"
		out := numX(func(m *Machine) float64 {
			v := get(m)
			if matrixHasNaN(v) {
				if vec {
					w := &matrixV{rows: v.rows, cols: v.cols, data: make([]float64, len(v.data))}
					for i := range w.data {
						w.data[i] = nan
					}
					return m.holdMatrix(w)
				}
				vals := make([]float64, v.rows)
				for i := range vals {
					vals[i] = nan
				}
				return m.newArray(vals, false)
			}
			vals, vectors, ok := symmetricEigen(v)
			if !ok {
				m.runErr("matrix.%s 只算对称矩阵", fn)
			}
			if vec {
				return m.holdMatrix(vectors)
			}
			return m.newArray(vals, false)
		})
		if vec {
			out.ref = ref{mat: true}
		} else {
			out.ref = ref{arr: true, elem: "float"}
		}
		return out, nil
	case "stddev", "variance":
		a, err := c.contArgs(x, []string{"biased"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			v := get(m)
			biased := true
			if given(a[0]) {
				biased = a[0].f(m) != 0
			}
			return matrixSpread(fn, v, biased)
		}), nil
	case "median":
		return num(func(v *matrixV) float64 {
			s := sorted(v.data)
			if len(s) == 0 {
				return nan
			}
			if len(s)%2 == 1 {
				return s[len(s)/2]
			}
			return (s[len(s)/2-1] + s[len(s)/2]) / 2
		}), nil
	case "is_square":
		return num(func(v *matrixV) float64 { return boolF(v.rows == v.cols) }), nil
	case "is_zero", "is_binary", "is_diagonal", "is_antidiagonal", "is_identity", "is_symmetric", "is_antisymmetric", "is_triangular", "is_stochastic", "is_upper_triangular", "is_lower_triangular":
		return num(func(v *matrixV) float64 { return matrixPred(fn, v) }), nil
	case "abs", "ceil", "floor", "round", "sign", "exp", "log", "log10", "sqrt", "pow":
		a, err := c.contArgs(x, []string{"exponent"}, sc)
		if err != nil {
			return cx{}, err
		}
		out := numX(func(m *Machine) float64 {
			v := get(m).clone()
			exponent := 2.0
			if given(a[0]) {
				exponent = a[0].f(m)
			}
			for i, x := range v.data {
				switch fn {
				case "abs":
					v.data[i] = math.Abs(x)
				case "ceil":
					v.data[i] = math.Ceil(x)
				case "floor":
					v.data[i] = math.Floor(x)
				case "round":
					v.data[i] = math.Round(x)
				case "sign":
					v.data[i] = math.Copysign(1, x)
				case "exp":
					v.data[i] = math.Exp(x)
				case "log":
					v.data[i] = math.Log(x)
				case "log10":
					v.data[i] = math.Log10(x)
				case "sqrt":
					v.data[i] = math.Sqrt(x)
				case "pow":
					v.data[i] = math.Pow(x, exponent)
				}
			}
			m.arrs.next++
			if m.arrs.mats == nil {
				m.arrs.mats = map[int]*matrixV{}
			}
			m.arrs.mats[m.arrs.next] = v
			return float64(m.arrs.next)
		})
		out.ref = ref{mat: true}
		return out, nil
	case "inv", "pinv":
		out := numX(func(m *Machine) float64 {
			v := get(m)
			if v.rows != v.cols {
				return nan
			}
			w, ok := matrixInverse(v)
			if !ok {
				if fn == "inv" {
					return nan
				}
				w = matrixPseudoInverse(v)
			}
			m.arrs.next++
			if m.arrs.mats == nil {
				m.arrs.mats = map[int]*matrixV{}
			}
			m.arrs.mats[m.arrs.next] = w
			return float64(m.arrs.next)
		})
		out.ref = ref{mat: true}
		return out, nil
	case "submatrix":
		a, err := c.contArgs(x, []string{"start_row", "end_row", "start_column", "end_column"}, sc)
		if err != nil {
			return cx{}, err
		}
		out := numX(func(m *Machine) float64 {
			v := get(m)
			r0, r1 := clampIdx(a[0].f(m), 0, v.rows), clampIdx(a[1].f(m), 0, v.rows)
			c0, c1 := clampIdx(a[2].f(m), 0, v.cols), clampIdx(a[3].f(m), 0, v.cols)
			if r1 < r0 || c1 < c0 {
				return nan
			}
			w := &matrixV{rows: r1 - r0, cols: c1 - c0, data: make([]float64, (r1-r0)*(c1-c0))}
			for r := r0; r < r1; r++ {
				for k := c0; k < c1; k++ {
					w.set(r-r0, k-c0, v.at(r, k))
				}
			}
			m.arrs.next++
			if m.arrs.mats == nil {
				m.arrs.mats = map[int]*matrixV{}
			}
			m.arrs.mats[m.arrs.next] = w
			return float64(m.arrs.next)
		})
		out.ref = ref{mat: true}
		return out, nil
	}
	return cx{}, errAt(x.t, "OpenBar 不认识矩阵方法 %s", fn)
}

func clampIdx(v float64, lo, hi int) int {
	if math.IsNaN(v) {
		return lo
	}
	return max(lo, min(int(math.Round(v)), hi))
}

// at0 is values[i], or na where the array is too short.
func at0(values []float64, i int) float64 {
	if i < 0 || i >= len(values) {
		return nan
	}
	return values[i]
}

// symmetricEigen is the eigenvalues and eigenvectors of a symmetric matrix
// by Jacobi rotations: the values ascending, and the vectors as the columns
// of the second matrix, in that same order.
func symmetricEigen(v *matrixV) ([]float64, *matrixV, bool) {
	n := v.rows
	if n == 0 || n != v.cols {
		return nil, nil, false
	}
	for r := 0; r < n; r++ {
		for c := r + 1; c < n; c++ {
			if math.Abs(v.at(r, c)-v.at(c, r)) > 1e-9 {
				return nil, nil, false
			}
		}
	}
	a := v.clone()
	vectors := &matrixV{rows: n, cols: n, data: make([]float64, n*n)}
	for i := 0; i < n; i++ {
		vectors.set(i, i, 1)
	}
	for sweep := 0; sweep < 100; sweep++ {
		off := 0.0
		for r := 0; r < n; r++ {
			for c := r + 1; c < n; c++ {
				off += a.at(r, c) * a.at(r, c)
			}
		}
		if off <= 1e-26 {
			break
		}
		for p := 0; p < n-1; p++ {
			for q := p + 1; q < n; q++ {
				apq := a.at(p, q)
				if math.Abs(apq) < 1e-15 {
					continue
				}
				theta := (a.at(q, q) - a.at(p, p)) / (2 * apq)
				t := math.Copysign(1, theta) / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				cs := 1 / math.Sqrt(t*t+1)
				sn := t * cs
				for i := 0; i < n; i++ {
					aip, aiq := a.at(i, p), a.at(i, q)
					a.set(i, p, cs*aip-sn*aiq)
					a.set(i, q, sn*aip+cs*aiq)
				}
				for i := 0; i < n; i++ {
					api, aqi := a.at(p, i), a.at(q, i)
					a.set(p, i, cs*api-sn*aqi)
					a.set(q, i, sn*api+cs*aqi)
				}
				for i := 0; i < n; i++ {
					vip, viq := vectors.at(i, p), vectors.at(i, q)
					vectors.set(i, p, cs*vip-sn*viq)
					vectors.set(i, q, sn*vip+cs*viq)
				}
			}
		}
	}
	for r := 0; r < n; r++ {
		for c := r + 1; c < n; c++ {
			if math.Abs(a.at(r, c)) > 1e-8 {
				return nil, nil, false
			}
		}
	}
	order := make([]int, n)
	vals := make([]float64, n)
	for i := range order {
		order[i], vals[i] = i, a.at(i, i)
	}
	sort.Slice(order, func(i, j int) bool { return vals[order[i]] < vals[order[j]] })
	sorted := make([]float64, n)
	for k, i := range order {
		sorted[k] = vals[i]
	}
	out := &matrixV{rows: n, cols: n, data: make([]float64, n*n)}
	for k, i := range order {
		for r := 0; r < n; r++ {
			out.set(r, k, vectors.at(r, i))
		}
	}
	return sorted, out, true
}

// matrixHasNaN reports whether any cell is na.
func matrixHasNaN(v *matrixV) bool {
	for _, x := range v.data {
		if math.IsNaN(x) {
			return true
		}
	}
	return false
}

func matrixAgg(fn string, v *matrixV) float64 {
	switch fn {
	case "det":
		if v.rows != v.cols {
			return nan
		}
		w, ok := matrixInverse(v)
		if !ok {
			return 0
		}
		// determinant from Gaussian elimination
		a := v.clone()
		d := 1.0
		for i := 0; i < a.rows; i++ {
			p := i
			for r := i + 1; r < a.rows; r++ {
				if math.Abs(a.at(r, i)) > math.Abs(a.at(p, i)) {
					p = r
				}
			}
			if a.at(p, i) == 0 {
				return 0
			}
			if p != i {
				for c := 0; c < a.cols; c++ {
					a.data[i*a.cols+c], a.data[p*a.cols+c] = a.data[p*a.cols+c], a.data[i*a.cols+c]
				}
				d = -d
			}
			d *= a.at(i, i)
			for r := i + 1; r < a.rows; r++ {
				f := a.at(r, i) / a.at(i, i)
				for c := i; c < a.cols; c++ {
					a.set(r, c, a.at(r, c)-f*a.at(i, c))
				}
			}
		}
		_ = w
		return d
	case "rank":
		a := v.clone()
		r := 0
		for c := 0; c < a.cols && r < a.rows; c++ {
			p := r
			for i := r + 1; i < a.rows; i++ {
				if math.Abs(a.at(i, c)) > math.Abs(a.at(p, c)) {
					p = i
				}
			}
			if math.Abs(a.at(p, c)) < 1e-12 {
				continue
			}
			if p != r {
				for k := 0; k < a.cols; k++ {
					a.data[r*a.cols+k], a.data[p*a.cols+k] = a.data[p*a.cols+k], a.data[r*a.cols+k]
				}
			}
			for i := r + 1; i < a.rows; i++ {
				f := a.at(i, c) / a.at(r, c)
				for k := c; k < a.cols; k++ {
					a.set(i, k, a.at(i, k)-f*a.at(r, k))
				}
			}
			r++
		}
		return float64(r)
	case "trace":
		s := 0.0
		for i := 0; i < min(v.rows, v.cols); i++ {
			s += v.at(i, i)
		}
		return s
	case "sum":
		s := 0.0
		for _, x := range v.data {
			s += x
		}
		return s
	case "prod":
		p := 1.0
		for _, x := range v.data {
			p *= x
		}
		return p
	case "avg", "max", "min":
		if len(v.data) == 0 {
			return nan
		}
		x := v.data[0]
		s := 0.0
		for i, y := range v.data {
			if math.IsNaN(y) {
				continue
			}
			if i == 0 || math.IsNaN(x) {
				x = y
			}
			s += y
			switch fn {
			case "max":
				x = math.Max(x, y)
			case "min":
				x = math.Min(x, y)
			}
		}
		if fn == "avg" {
			return s / float64(len(v.data))
		}
		return x
	}
	return nan
}

func matrixSpread(fn string, v *matrixV, biased bool) float64 {
	if len(v.data) == 0 {
		return nan
	}
	s, ss := 0.0, 0.0
	n := 0
	for _, x := range v.data {
		if math.IsNaN(x) {
			continue
		}
		s += x
		ss += x * x
		n++
	}
	if n == 0 {
		return nan
	}
	d := n
	if !biased {
		d--
		if d <= 0 {
			return nan
		}
	}
	va := (ss - s*s/float64(n)) / float64(d)
	if fn == "stddev" {
		return math.Sqrt(max(va, 0))
	}
	return va
}

func matrixPred(fn string, v *matrixV) float64 {
	switch fn {
	case "is_square":
		return boolF(v.rows == v.cols)
	case "is_zero", "is_binary":
		for _, x := range v.data {
			if fn == "is_zero" && x != 0 || fn == "is_binary" && x != 0 && x != 1 {
				return boolF(false)
			}
		}
		return boolF(true)
	case "is_stochastic":
		if v.rows != v.cols {
			return boolF(false)
		}
		for r := 0; r < v.rows; r++ {
			s := 0.0
			for c := 0; c < v.cols; c++ {
				x := v.at(r, c)
				if x < 0 {
					return boolF(false)
				}
				s += x
			}
			if math.Abs(s-1) > 1e-9 {
				return boolF(false)
			}
		}
		return boolF(true)
	case "is_triangular":
		if v.rows != v.cols {
			return boolF(false)
		}
		upper, lower := true, true
		for r := 0; r < v.rows; r++ {
			for c := 0; c < v.cols; c++ {
				if r > c && v.at(r, c) != 0 {
					upper = false
				}
				if r < c && v.at(r, c) != 0 {
					lower = false
				}
			}
		}
		return boolF(upper || lower)
	}
	// The rest are about shape, and a matrix that is not square is none of
	// them: not diagonal, symmetric, anti-symmetric nor triangular.
	square := v.rows == v.cols
	for r := 0; r < v.rows; r++ {
		for c := 0; c < v.cols; c++ {
			x := v.at(r, c)
			ok := true
			switch fn {
			case "is_diagonal":
				ok = square && (r == c || x == 0)
			case "is_antidiagonal":
				ok = r+c+1 == v.cols || x == 0
			case "is_identity":
				ok = square && (r == c && x == 1 || r != c && x == 0)
			case "is_symmetric":
				ok = square && (r == c || x == v.at(c, r))
			case "is_antisymmetric":
				ok = square && (r == c && x == 0 || r != c && x == -v.at(c, r))
			case "is_upper_triangular":
				ok = square && (r <= c || x == 0)
			case "is_lower_triangular":
				ok = square && (r >= c || x == 0)
			}
			if !ok {
				return boolF(false)
			}
		}
	}
	return boolF(true)
}

// matrixInverse is Gauss-Jordan with partial pivoting.
func matrixInverse(v *matrixV) (*matrixV, bool) {
	n := v.rows
	if n == 0 || n != v.cols {
		return nil, false
	}
	a := &matrixV{rows: n, cols: 2 * n, data: make([]float64, 2*n*n)}
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			a.set(r, c, v.at(r, c))
			a.set(r, n+c, boolF(r == c))
		}
	}
	for c := 0; c < n; c++ {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(a.at(r, c)) > math.Abs(a.at(p, c)) {
				p = r
			}
		}
		if math.Abs(a.at(p, c)) < 1e-12 {
			return nil, false
		}
		if p != c {
			for k := 0; k < 2*n; k++ {
				a.data[c*2*n+k], a.data[p*2*n+k] = a.data[p*2*n+k], a.data[c*2*n+k]
			}
		}
		piv := a.at(c, c)
		for k := 0; k < 2*n; k++ {
			a.set(c, k, a.at(c, k)/piv)
		}
		for r := 0; r < n; r++ {
			if r == c {
				continue
			}
			f := a.at(r, c)
			for k := 0; k < 2*n; k++ {
				a.set(r, k, a.at(r, k)-f*a.at(c, k))
			}
		}
	}
	out := &matrixV{rows: n, cols: n, data: make([]float64, n*n)}
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			out.set(r, c, a.at(r, n+c))
		}
	}
	return out, true
}

// matrixPseudoInverse is Aᵀ(AAᵀ)⁻¹, for wide or rank-deficient matrices
// where the ordinary inverse does not exist.
func matrixPseudoInverse(v *matrixV) *matrixV {
	t := &matrixV{rows: v.cols, cols: v.rows, data: make([]float64, len(v.data))}
	for r := 0; r < v.rows; r++ {
		for c := 0; c < v.cols; c++ {
			t.set(c, r, v.at(r, c))
		}
	}
	gram := &matrixV{rows: v.rows, cols: v.rows, data: make([]float64, v.rows*v.rows)}
	for r := 0; r < v.rows; r++ {
		for c := 0; c < v.rows; c++ {
			s := 0.0
			for k := 0; k < v.cols; k++ {
				s += v.at(r, k) * v.at(c, k)
			}
			gram.set(r, c, s)
		}
	}
	inv, ok := matrixInverse(gram)
	if !ok {
		return &matrixV{rows: v.cols, cols: v.rows, data: make([]float64, len(v.data))}
	}
	out := &matrixV{rows: v.cols, cols: v.rows, data: make([]float64, len(v.data))}
	for r := 0; r < v.cols; r++ {
		for c := 0; c < v.rows; c++ {
			s := 0.0
			for k := 0; k < v.rows; k++ {
				s += t.at(r, k) * inv.at(k, c)
			}
			out.set(r, c, s)
		}
	}
	return out
}

// mapMethod compiles a method on a map value.
func (c *compiler) mapMethod(fn string, recv *cx, x *callX, sc *scope) (cx, error) {
	id := recv.f
	v := func(m *Machine) *mapV { return m.mp(id(m)) }
	switch fn {
	case "size":
		return numX(func(m *Machine) float64 { return float64(len(v(m).keys)) }), nil
	case "put":
		a, err := c.contArgs(x, []string{"key", "value"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			mm := v(m)
			k := mapKey(mm.keyKind, a[0], m)
			text := mm.valKind == "string"
			// Evaluate the value before touching the map: m.put(k, m.get(k) + 1)
			// may read the very key being written. With the key inserted first
			// that read finds a key with no value yet.
			num, str := 0.0, ""
			if text {
				str = textOf(a[1], m)
			} else {
				num = a[1].f(m)
			}
			i := mm.index(k)
			if i < 0 {
				mm.keys = append(mm.keys, k)
				mm.vals = append(mm.vals, num)
				mm.svals = append(mm.svals, str)
			} else {
				mm.vals[i] = num
				mm.svals[i] = str
			}
			return nan
		}), nil
	case "get":
		a, err := c.contArgs(x, []string{"key"}, sc)
		if err != nil {
			return cx{}, err
		}
		if recv.elem != "" && strings.HasSuffix(recv.elem, "string") {
			return cx{k: kStr, s: func(m *Machine) string {
				mm := v(m)
				i := mm.index(mapKey(mm.keyKind, a[0], m))
				if i < 0 {
					return ""
				}
				return mm.svals[i]
			}}, nil
		}
		return numX(func(m *Machine) float64 {
			mm := v(m)
			i := mm.index(mapKey(mm.keyKind, a[0], m))
			if i < 0 {
				return nan
			}
			return mm.vals[i]
		}), nil
	case "contains":
		a, err := c.contArgs(x, []string{"key"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			mm := v(m)
			return boolF(mm.index(mapKey(mm.keyKind, a[0], m)) >= 0)
		}), nil
	case "remove":
		a, err := c.contArgs(x, []string{"key"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			mm := v(m)
			i := mm.index(mapKey(mm.keyKind, a[0], m))
			if i < 0 {
				return 0
			}
			mm.keys = append(mm.keys[:i], mm.keys[i+1:]...)
			mm.vals = append(mm.vals[:i], mm.vals[i+1:]...)
			mm.svals = append(mm.svals[:i], mm.svals[i+1:]...)
			return 1
		}), nil
	case "clear":
		return numX(func(m *Machine) float64 {
			mm := v(m)
			mm.keys, mm.vals, mm.svals = nil, nil, nil
			return nan
		}), nil
	case "copy":
		out := numX(func(m *Machine) float64 {
			c := v(m).clone()
			m.arrs.next++
			if m.arrs.maps == nil {
				m.arrs.maps = map[int]*mapV{}
			}
			m.arrs.maps[m.arrs.next] = c
			return float64(m.arrs.next)
		})
		kind := ""
		if recv.elem != "" {
			kind = recv.elem
		}
		out.ref = ref{mp: true, elem: kind}
		return out, nil
	case "equals":
		a, err := c.contArgs(x, []string{"other"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			x, y := v(m), m.mp(a[0].f(m))
			if len(x.keys) != len(y.keys) {
				return 0
			}
			for i, k := range x.keys {
				j := y.index(k)
				if j < 0 || x.vals[i] != y.vals[j] || x.svals[i] != y.svals[j] {
					return 0
				}
			}
			return 1
		}), nil
	case "put_all":
		a, err := c.contArgs(x, []string{"other"}, sc)
		if err != nil {
			return cx{}, err
		}
		return numX(func(m *Machine) float64 {
			dst, src := v(m), m.mp(a[0].f(m))
			for i, key := range src.keys {
				j := dst.index(key)
				if j < 0 {
					dst.keys = append(dst.keys, key)
					dst.vals = append(dst.vals, src.vals[i])
					dst.svals = append(dst.svals, src.svals[i])
				} else {
					dst.vals[j] = src.vals[i]
					dst.svals[j] = src.svals[i]
				}
			}
			return nan
		}), nil
	case "keys", "values":
		parts := strings.Split(recv.elem, ",")
		textResult := fn == "values" && len(parts) > 1 && parts[1] == "string" || fn == "keys" && len(parts) > 0 && parts[0] == "string"
		if textResult {
			out := numX(func(m *Machine) float64 {
				mm := v(m)
				text := make([]string, len(mm.keys))
				if fn == "values" {
					copy(text, mm.svals)
				} else {
					for i, key := range mm.keys {
						text[i] = strings.TrimPrefix(key, "s:")
					}
				}
				return m.newSArray(text)
			})
			out.ref = ref{arr: true, elem: "string"}
			return out, nil
		}
		out := numX(func(m *Machine) float64 {
			mm := v(m)
			r := make([]float64, len(mm.keys))
			if fn == "values" {
				copy(r, mm.vals)
			} else {
				for i, k := range mm.keys {
					if s, ok := strings.CutPrefix(k, "s:"); ok {
						r[i] = nan // text keys are not numbers: see keys_text
						_ = s
					} else if s, ok := strings.CutPrefix(k, "n:"); ok {
						r[i], _ = strconv.ParseFloat(s, 64)
					} else if s, ok := strings.CutPrefix(k, "b:"); ok {
						r[i] = boolF(s == "true")
					}
				}
			}
			return m.newArray(r, false)
		})
		out.ref = ref{arr: true, elem: "float"}
		return out, nil
	}
	return cx{}, errAt(x.t, "OpenBar 不认识 map 方法 %s", fn)
}

// textOf reads a value as text, used by maps of string values.
func textOf(v cx, m *Machine) string {
	if v.k == kStr {
		return v.s(m)
	}
	return numText(v.f(m))
}
