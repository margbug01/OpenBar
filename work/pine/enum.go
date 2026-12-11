package pine

// enumType is an enum the script declares: the names of its members and
// their values, the member's place from 0 when it is given none. Pine v6 also
// lets a member carry a string; those keep their numeric place internally so
// comparisons and inputs work as before, with the string used when the value
// is read as text.
type enumType struct {
	name    string
	members []string
	values  []float64
	texts   []string
	textual bool
}

// lookup is the value of the member named member.
func (e *enumType) lookup(member string) (float64, bool) {
	for i, m := range e.members {
		if m == member {
			return e.values[i], true
		}
	}
	return 0, false
}

// label is how value v reads as text: the string a string enum gave it, or
// the member's name for a numeric one.
func (e *enumType) label(v float64) (string, bool) {
	for i, x := range e.values {
		if x == v {
			if e.textual && i < len(e.texts) && e.texts[i] != "" {
				return e.texts[i], true
			}
			return e.members[i], true
		}
	}
	return "", false
}

// declareEnum lays out the members of the enum st declares, before any code
// compiles: Mode.up is a member from anywhere in the script.
func (c *compiler) declareEnum(st *enumS) error {
	e := c.enums[st.name]
	next := 0.0
	for _, m := range st.members {
		if _, ok := e.lookup(m.name); ok {
			return errAt(m.t, "枚举成员 %s 重复了", m.name)
		}
		v, text := next, ""
		if m.def != nil {
			x, err := c.expr(m.def, c.global)
			if err != nil {
				return err
			}
			switch {
			case x.konst && x.k == kFloat:
				v = x.kv
			case x.konst && x.k == kStr:
				text, e.textual = x.ks, true
			default:
				return errAt(m.t, "枚举的值要写成固定的数或文字")
			}
		}
		next = v + 1
		e.members = append(e.members, m.name)
		e.values = append(e.values, v)
		e.texts = append(e.texts, text)
	}
	return nil
}
