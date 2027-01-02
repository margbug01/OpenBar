package pine

import (
	"math"
	"slices"
)

// Each request runs in a separate machine. Its array and object IDs cannot
// be read in the caller, and the collection may change or be swept before
// the caller reads that bar. Keep a value snapshot per requested bar, then
// materialize it with the caller's own IDs.
type securitySnapshot struct {
	root    float64
	arrays  map[int]securityArray
	objects map[int]inst
	texts   map[int]string
	count   int
}

type securityArray struct {
	values []float64
	refs   bool
}

// Bound the retained collection data. A request returning a growing array
// on every bar otherwise has quadratic memory use.
const maxSecurityValues = 1_000_000

func securityData(r ref, types map[string]*udt) bool {
	return r.arr || types[r.obj] != nil
}

// securityDataType allows arrays and user-defined data objects whose fields
// are themselves data. Drawing handles and other collections are not
// transferable by this path.
func (c *compiler) securityDataType(r ref, seen map[string]bool) bool {
	if r.arr {
		return r.coll == "" && r.elem != objTable && c.securityDataType(r.elemRef(), seen)
	}
	if r.obj == "" || c.enums[r.obj] != nil {
		return true
	}
	u := c.types[r.obj]
	if u == nil {
		return false
	}
	if seen[r.obj] {
		return true
	}
	seen[r.obj] = true
	for _, f := range u.fields {
		if !c.securityDataType(f.ref, seen) {
			return false
		}
	}
	return true
}

func (s *securitySnapshot) add(m *Machine, n int) {
	s.count += n
	if s.count > maxSecurityValues {
		m.runErr("request.security 集合超过 %d 个值的内存限制", maxSecurityValues)
	}
}

// capture keeps just the objects reachable from the returned value, by ID
// within this snapshot; revisiting an ID preserves shared references.
func (s *securitySnapshot) capture(m *Machine, r ref, v float64, types map[string]*udt) float64 {
	if math.IsNaN(v) {
		return v
	}
	id := int(v)
	if r.arr {
		if _, ok := s.arrays[id]; ok {
			return v
		}
		a, ok := m.arrs.byID[id]
		if !ok {
			return nan
		}
		s.add(m, len(a)+1)
		a = slices.Clone(a)
		s.arrays[id] = securityArray{a, m.arrs.refs[id]}
		for i, e := range a {
			if r.elem == "string" {
				if !math.IsNaN(e) {
					s.texts[int(e)] = m.text(e)
				}
			} else {
				a[i] = s.capture(m, r.elemRef(), e, types)
			}
		}
	} else if types[r.obj] != nil {
		if _, ok := s.objects[id]; ok {
			return v
		}
		o, ok := m.obj.udts.get(v)
		if !ok {
			return nan
		}
		s.add(m, len(o.nums)+len(o.strs)+1)
		o = cloneInst(o)
		s.objects[id] = o
		for _, f := range o.t.fields {
			if !f.str {
				o.nums[f.at] = s.capture(m, f.ref, o.nums[f.at], types)
			}
		}
	}
	return v
}

func (m *Machine) saveSecuritySnapshot(slot int, r ref, v float64, types map[string]*udt) {
	if m.secSnapshots == nil {
		m.secSnapshots = map[int][]*securitySnapshot{}
	}
	row := m.secSnapshots[slot]
	if len(row) < m.n {
		row = append(row, make([]*securitySnapshot, m.n-len(row))...)
		m.secSnapshots[slot] = row
	}
	if old := row[m.i]; old != nil {
		m.secSnapshotSize -= old.count
	}
	if math.IsNaN(v) {
		row[m.i] = nil
		return
	}
	s := &securitySnapshot{arrays: map[int]securityArray{}, objects: map[int]inst{}, texts: map[int]string{}}
	s.root = s.capture(m, r, v, types)
	if m.secSnapshotSize+s.count > maxSecurityValues {
		m.runErr("request.security 集合超过 %d 个值的内存限制", maxSecurityValues)
	}
	m.secSnapshotSize += s.count
	row[m.i] = s
}

// materialize copies the snapshot to the caller's heap. Allocate a fresh
// data graph on each evaluation so mutating one result cannot change a
// future bar or the requested context's own objects.
func (s *securitySnapshot) materialize(m *Machine, r ref, types map[string]*udt) float64 {
	if s == nil {
		return nan
	}
	arrays, objects := map[int]float64{}, map[int]float64{}
	var restore func(ref, float64) float64
	restore = func(r ref, v float64) float64 {
		if math.IsNaN(v) {
			return v
		}
		id := int(v)
		if r.arr {
			if out, ok := arrays[id]; ok {
				return out
			}
			a, ok := s.arrays[id]
			if !ok {
				return nan
			}
			values := make([]float64, len(a.values))
			out := m.newArray(values, a.refs)
			arrays[id] = out
			for i, e := range a.values {
				if r.elem == "string" && !math.IsNaN(e) {
					values[i] = m.intern(s.texts[int(e)])
				} else {
					values[i] = restore(r.elemRef(), e)
				}
			}
			return out
		}
		if types[r.obj] != nil {
			if out, ok := objects[id]; ok {
				return out
			}
			o, ok := s.objects[id]
			if !ok {
				return nan
			}
			o = cloneInst(o)
			out := m.addInst(o)
			objects[id] = out
			for _, f := range o.t.fields {
				if !f.str {
					o.nums[f.at] = restore(f.ref, o.nums[f.at])
				}
			}
			return out
		}
		return v
	}
	return restore(r, s.root)
}
