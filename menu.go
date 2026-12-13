package pterm

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/pterm/pterm/internal/chart"
	"github.com/pterm/pterm/internal/fuzzy"
	"github.com/pterm/pterm/internal/input"
	"github.com/pterm/pterm/internal/layout"
	"github.com/pterm/pterm/internal/prompt"
	"github.com/pterm/pterm/internal/screen"
)

// defaultMaxRows is how many options a select shows at a time unless
// WithMaxRows says otherwise.
const defaultMaxRows = 7

// defaultPlaceholder stands in the empty filter field.
const defaultPlaceholder = "type to filter"

// optionGap is the space between the label, the hint and the detail of an
// option row: the column gap of the style guide.
const optionGap = 3

// choices is what Select and MultiSelect share: the question, the options
// and how each option shows.
type choices[T comparable] struct {
	question string
	options  []T

	label, hint, detail, filterText func(option T) string
	disabled                        func(option T) bool

	placeholder string
	maxRows     int
}

// source returns the options of c as a menu shows them on canvas cv.
func (c choices[T]) source(cv Canvas) *source {
	src := &source{c: cv, n: len(c.options)}
	src.entries = make([]optionText, src.n)

	src.load = func(i int, e *optionText) {
		o := c.options[i]

		var raw string
		if c.label != nil {
			raw = c.label(o)
		} else {
			raw = fmt.Sprint(o)
		}

		e.label = visibleLine(cv, raw)
		e.plain = layout.Strip(e.label)

		if c.hint != nil {
			e.hint = visibleLine(cv, c.hint(o))
		}

		if c.detail != nil {
			e.detail = visibleLine(cv, c.detail(o))
		}

		e.filter, e.own = e.plain, false
		if c.filterText != nil {
			e.filter, e.own = c.filterText(o), true
		}
	}

	src.off = make([]bool, src.n)

	for i, o := range c.options {
		if c.disabled != nil && c.disabled(o) {
			src.off[i] = true
		} else {
			src.enabled++
		}
	}

	return src
}

// rows returns the number of options shown at a time.
func (c choices[T]) rows() int {
	if c.maxRows <= 0 {
		return defaultMaxRows
	}

	return c.maxRows
}

// index returns the index of the first option that equals answer and is
// not disabled, or -1.
func (c choices[T]) index(src *source, answer T) int {
	if !safe(answer) {
		return -1
	}

	for i, o := range c.options {
		if o == answer {
			if src.off[i] {
				return -1
			}

			return i
		}
	}

	return -1
}

// safe reports whether v can be compared with == and used as a map key
// without a panic. A value of an interface type, or one that holds one,
// panics when its dynamic value is a slice, a map or a function. Comparing
// a safe value with any other value of its type never panics: either the
// dynamic types differ, or they are the same comparable type.
func safe[T comparable](v T) bool {
	if !holdsInterface(reflect.TypeFor[T]()) {
		return true
	}

	return reflect.ValueOf(&v).Elem().Comparable()
}

// holdsInterface reports whether a value of type t may hold an interface
// value, in itself, in a field or in an array element.
func holdsInterface(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Interface:
		return true
	case reflect.Array:
		return holdsInterface(t.Elem())
	case reflect.Struct:
		for f := range t.Fields() {
			if holdsInterface(f.Type) {
				return true
			}
		}
	}

	return false
}

// visibleLine returns text from the caller as a select shows it on one
// line: control characters and escape sequences other than styles written
// out, as ^[ for ESC, and the styles reduced to what the output shows.
func visibleLine(c Canvas, s string) string {
	if strings.IndexByte(s, esc) < 0 {
		return c.lk().cleanLine(input.Visible(s))
	}

	var b strings.Builder

	spans(s, func(part string, escape bool) {
		if escape && c.lk().ruler.SanitizeLine(part, 0) == part {
			b.WriteString(part)

			return
		}

		b.WriteString(input.Visible(part))
	})

	return c.lk().cleanLine(b.String())
}

// An optionText is one option as a menu shows it. All its texts are clean.
type optionText struct {
	ready bool

	label, hint, detail string

	// plain is the label without escape sequences.
	plain string

	// filter is the text the filter matches, own says that it comes from
	// WithOptionFilterText and so tells nothing about the label.
	filter string
	own    bool
}

// A source holds the options of an open menu. It computes what an option
// shows on first use, so a list of many options opens without calling the
// label function for every one of them.
type source struct {
	c       Canvas
	n       int
	entries []optionText
	load    func(i int, e *optionText)

	// off marks the disabled options, enabled counts the others.
	off     []bool
	enabled int
}

// entry returns option i as the menu shows it.
func (s *source) entry(i int) *optionText {
	e := &s.entries[i]
	if !e.ready {
		s.load(i, e)
		e.ready = true
	}

	return e
}

// menu is an open Select or MultiSelect: the options, the filter, the
// cursor and, for a MultiSelect, the ticks.
type menu struct {
	s        session
	c        Canvas
	src      *source
	question string

	multi     bool
	filtering bool
	maxRows   int

	placeholder string

	// query is the filter field, matches the options it lets through, in
	// the order they show. Without a query every option matches, in order.
	query   *input.Editor
	matches []int

	// list is the cursor and the scroll position in matches.
	list prompt.List

	// page is how many options the last frame showed.
	page int

	// ticked marks the ticked options of a MultiSelect, nticked counts
	// them.
	ticked  []bool
	nticked int

	// validate checks the ticks of a MultiSelect on submit; message is the
	// message of a failed check until the next key.
	validate func() error
	message  string

	// filtered is the query the matches are for, anchor the option under
	// the cursor before the query began.
	filtered string
	anchor   int

	// answer is the option a Select answered with.
	answer int
}

// newMenu returns the open menu for the options of src with the cursor on
// option at, or on the first option that is not disabled for -1.
func newMenu(s session, src *source, question string, at int) *menu {
	m := &menu{s: s, c: s.t.canvas(), src: src, question: question, answer: -1}
	m.query = input.NewEditor(m.c.Cells, false)
	m.matches = make([]int, src.n)

	for i := range m.matches {
		m.matches[i] = i
	}

	m.focus(at)

	return m
}

// focus puts the cursor on option i, or on the first enabled match where
// i is not among the matches or disabled.
func (m *menu) focus(i int) {
	m.list = prompt.List{}

	if i >= 0 && !m.src.off[i] {
		for pos, o := range m.matches {
			if o == i {
				m.list.Cursor = pos

				return
			}
		}
	}

	for pos, o := range m.matches {
		if !m.src.off[o] {
			m.list.Cursor = pos

			return
		}
	}
}

// current returns the option under the cursor, or -1 when there is no
// option the cursor can rest on.
func (m *menu) current() int {
	pos := m.list.Cursor
	if pos < 0 || pos >= len(m.matches) || m.src.off[m.matches[pos]] {
		return -1
	}

	return m.matches[pos]
}

// refilter matches the options against the query. A new query puts the
// cursor on the best match. The empty query keeps it on its option, or
// puts it back where it was before the filter when the query matched
// nothing.
func (m *menu) refilter() {
	was := m.current()
	if m.filtered == "" {
		m.anchor = was
	}

	q := m.query.Text()
	m.filtered = q

	if q == "" {
		if was < 0 {
			was = m.anchor
		}

		m.matches = m.matches[:0]
		for i := range m.src.n {
			m.matches = append(m.matches, i)
		}

		m.focus(was)

		return
	}

	m.matches = fuzzy.Filter(q, m.src.n, func(i int) string { return m.src.entry(i).filter })
	m.focus(-1)
}

// bound reports whether k triggers action. While the menu filters, a
// character goes to the filter unless the key map binds it to the action
// itself: the default a and n of a MultiSelect are text then.
func (m *menu) bound(action Action, k input.Key) bool {
	keys := m.s.keys
	if !keys.is(action, k) {
		return false
	}

	if m.filtering && utf8.RuneCountInString(k.Name) == 1 {
		_, own := keys.bindings[action]

		return own
	}

	return true
}

// Key handles a key of the open menu.
func (m *menu) Key(k input.Key) prompt.Step {
	step := m.key(k)
	m.load()

	return step
}

// load computes the options that the next view can show: those within
// maxRows of the cursor, which every window of the list holds. The label,
// hint and detail functions of the caller run here and not in View, which
// may run on a goroutine of the screen, where a panic of theirs ends the
// program and a call that blocks keeps the prompt from ending.
func (m *menu) load() {
	at := min(max(m.list.Cursor, 0), len(m.matches))
	for _, i := range m.matches[max(at-m.maxRows, 0):min(at+m.maxRows+1, len(m.matches))] {
		m.src.entry(i)
	}
}

// key is Key before the options of the next view are loaded.
func (m *menu) key(k input.Key) prompt.Step {
	m.message = ""

	switch {
	case m.bound(ActionCancel, k):
		if m.filtering && !m.query.Empty() {
			m.query.SetText("")
			m.refilter()

			return prompt.Stay
		}

		return prompt.Cancel

	case m.bound(ActionSubmit, k):
		return m.submit()
	case m.bound(ActionUp, k):
		m.move(-1)
	case m.bound(ActionDown, k):
		m.move(1)
	case m.bound(ActionPageUp, k):
		m.move(-max(m.page, 1))
	case m.bound(ActionPageDown, k):
		m.move(max(m.page, 1))
	case m.multi && m.bound(ActionToggle, k):
		if i := m.current(); i >= 0 {
			m.tick(i, !m.ticked[i])
		}

	case m.multi && m.bound(ActionSelectAll, k):
		// One key for both ticks all, or unticks all where all are.
		m.tickMatches(!m.bound(ActionSelectNone, k) || !m.allTicked())
	case m.multi && m.bound(ActionSelectNone, k):
		m.tickMatches(false)
	case m.filtering:
		before := m.query.Text()
		if m.query.Edit(k) && m.query.Text() != before {
			m.refilter()
		}
	}

	return prompt.Stay
}

// move moves the cursor by delta options, over the disabled ones.
func (m *menu) move(delta int) {
	if m.current() < 0 {
		return
	}

	m.list.Move(delta, len(m.matches), func(pos int) bool { return m.src.off[m.matches[pos]] })
}

// tick ticks or unticks option i.
func (m *menu) tick(i int, on bool) {
	if m.ticked[i] == on {
		return
	}

	m.ticked[i] = on
	if on {
		m.nticked++
	} else {
		m.nticked--
	}
}

// tickMatches ticks or unticks every enabled option that the filter lets
// through: every option while there is no query.
func (m *menu) tickMatches(on bool) {
	for _, i := range m.matches {
		if !m.src.off[i] {
			m.tick(i, on)
		}
	}
}

// allTicked reports whether every enabled option that the filter lets
// through is ticked.
func (m *menu) allTicked() bool {
	for _, i := range m.matches {
		if !m.src.off[i] && !m.ticked[i] {
			return false
		}
	}

	return true
}

// submit ends the menu with its answer, if it has one.
func (m *menu) submit() prompt.Step {
	if !m.multi {
		m.answer = m.current()
		if m.answer < 0 {
			return prompt.Stay
		}

		return prompt.Submit
	}

	if m.validate != nil {
		if err := m.validate(); err != nil {
			m.message = messageOf(m.c, err)

			return prompt.Stay
		}
	}

	// The answered line shows the labels of the ticked options, also of
	// those never in sight.
	for i, on := range m.ticked {
		if on {
			m.src.entry(i)
		}
	}

	return prompt.Submit
}

// View lays out the open menu for the room it has.
func (m *menu) View(size screen.Size) screen.Content {
	c := m.c
	cols := viewCols(m.s.t, size)

	headLine, cursorCol := m.head(cols)
	_, _, avail := head(m.s.t.markCanvas(c), cols, m.question)

	// A short terminal shows the head first, then the row of the cursor
	// and then the message: one row is the head alone, and the message
	// needs three.
	lines := []string{headLine}
	if m.message != "" && (size.Rows <= 0 || size.Rows >= 3) {
		lines = append(lines, invalidLine(c, m.message, avail))
	}

	room, hinted := m.fit(size.Rows, len(lines))

	switch {
	case size.Rows == 1:
	case len(m.matches) == 0:
		lines = append(lines, c.Sprint(ToneMuted, `No match for "`+input.Visible(m.query.Text())+`"`))
	default:
		lines = append(lines, m.rows(avail, room)...)
	}

	if hints := m.keyHints(avail); hinted && hints != "" {
		lines = append(lines, "", hints)
	}

	var cursor *screen.Cell
	if m.filtering {
		cursor = cursorAt(0, cursorCol, avail)
	}

	return screen.Content{
		Mark:   questionMark(c),
		Text:   fitLines(c, strings.Join(lines, "\n"), avail),
		Cursor: cursor,
	}
}

// head lays out the line of the question with the filter field and the
// count behind it, and returns the column of the cursor in it.
func (m *menu) head(cols int) (line string, cursorCol int) {
	c := m.c
	line, room, _ := head(m.s.t.markCanvas(c), cols, m.question)

	count := m.count()

	field := ""
	cursorCol = c.Cells(line)

	if m.filtering {
		// The count goes before the query is cut, and the query keeps
		// at least room for the cursor.
		roomQuery := room
		if room > 0 {
			if need := c.Cells(hintGap + count); room-need >= minField {
				roomQuery = room - need
			} else {
				count = ""
			}
		}

		if m.query.Empty() {
			placeholder := m.placeholder
			if roomQuery > 0 {
				placeholder = c.Truncate(placeholder, roomQuery)
			}

			field = c.Sprint(ToneFaint, placeholder)
		} else {
			shown, _, col := m.query.Lines(roomQuery)
			field = c.SprintStyle(Style{fg: ToneAccent, bold: true}, shown[0])
			cursorCol += col
		}
	} else if room > 0 && c.Cells(count) > room {
		count = ""
	}

	if count != "" {
		if field != "" {
			field += hintGap
		}

		field += c.Sprint(ToneFaint, count)
	}

	return line + field, cursorCol
}

// count returns the hint behind the field: how many options match the
// query, and for a MultiSelect how many are ticked, "2 of 5 · 1 selected"
// while it filters.
func (m *menu) count() string {
	total := m.src.n

	matched := ""
	if m.filtering && !m.query.Empty() {
		matched = chart.Thousands(int64(len(m.matches))) + " of " + chart.Thousands(int64(total))
	}

	if !m.multi {
		return matched
	}

	if matched == "" {
		return chart.Thousands(int64(m.nticked)) + " of " + chart.Thousands(int64(total)) + " selected"
	}

	return joinItems(m.c.WithWidth(0), []string{matched, chart.Thousands(int64(m.nticked)) + " selected"})
}

// fit returns the lines the list of options may take and whether the key
// hints fit under it, on a terminal of height rows of which the head and
// the message take used. A height of 0 is unknown and limits nothing, and
// neither does a lines of 0. On a short terminal the key hints go first.
func (m *menu) fit(height, used int) (lines int, hints bool) {
	if height <= 0 {
		return 0, true
	}

	n := max(len(m.matches), 1)

	want := min(m.maxRows, n)
	if n > want {
		want += 2
	}

	lines = height - used
	if lines-2 >= want {
		return lines - 2, true
	}

	return max(lines, 1), false
}

// window returns the options the list shows in lines lines (0 for no
// limit), and whether a scroll marker stands above and below them. The
// markers take lines too, so a list that scrolls shows fewer options.
func (m *menu) window(lines int) (from, to int, above, below bool) {
	n := len(m.matches)
	rows := min(m.maxRows, n)

	for {
		probe := m.list
		from, to = probe.Window(n, rows)
		above, below = from > 0, to < n

		need := rows + boolInt(above) + boolInt(below)
		if lines <= 0 || need <= lines || rows == 1 {
			break
		}

		rows--
	}

	from, to = m.list.Window(n, rows)

	// A list with room for one marker keeps the one below, or the one
	// above where nothing is below. With no room it shows its options
	// alone.
	if lines > 0 && to-from+boolInt(above)+boolInt(below) > lines {
		above = above && !below
	}

	if lines > 0 && to-from+boolInt(above)+boolInt(below) > lines {
		above, below = false, false
	}

	return from, to, above, below
}

// boolInt returns 1 for true and 0 for false.
func boolInt(b bool) int {
	if b {
		return 1
	}

	return 0
}

// rows lays out the options that fit into lines lines, with the scroll
// markers, for a width of avail.
func (m *menu) rows(avail, lines int) []string {
	c := m.c

	from, to, above, below := m.window(lines)
	m.page = to - from

	pointer := c.Glyph(GlyphPointer)
	gutter := c.Cells(pointer) + 1

	box := 0
	if m.multi {
		box = max(c.Cells(c.Glyph(GlyphCheckboxOn)), c.Cells(c.Glyph(GlyphCheckboxOff))) + 1
	}

	labels := make([]int, 0, to-from)

	var hw, dw int

	for _, i := range m.matches[from:to] {
		e := m.src.entry(i)
		labels = append(labels, c.Cells(e.label))
		hw, dw = max(hw, c.Cells(e.hint)), max(dw, c.Cells(e.detail))
	}

	budget := 0
	if avail > 0 {
		budget = max(avail-gutter-box, 1)
	}

	widths, dropped := optionColumns(labels, hw, dw, budget)

	indent := strings.Repeat(" ", gutter+box)

	var out []string

	if above {
		out = append(out, indent+c.Sprint(ToneFaint, c.Glyph(GlyphEllipsis)+" "+chart.Thousands(int64(from))+" more"))
	}

	query := m.query.Text()

	for pos := from; pos < to; pos++ {
		i := m.matches[pos]
		e := m.src.entry(i)
		focused := pos == m.list.Cursor && !m.src.off[i]

		row := strings.Repeat(" ", gutter)
		if focused {
			row = c.SprintStyle(Style{fg: TonePrimary, bold: true}, pointer) + " "
		}

		if m.multi {
			row += m.checkbox(i, box-1) + " "
		}

		// A disabled row is faint as a whole, so the styles of its texts
		// go.
		hint, detail := e.hint, e.detail
		if m.src.off[i] {
			hint, detail = layout.Strip(hint), c.Sprint(ToneFaint, layout.Strip(detail))
		}

		cells := []string{m.labelOf(e, i, focused, query)}
		if !dropped[1] {
			cells = append(cells, c.Sprint(ToneFaint, hint))
		}

		if !dropped[2] {
			cells = append(cells, detail)
		}

		row += m.columns(cells, widths, dropped)
		out = append(out, row)
	}

	if below {
		out = append(out, indent+c.Sprint(ToneFaint, c.Glyph(GlyphEllipsis)+" "+chart.Thousands(int64(len(m.matches)-to))+" more"))
	}

	return out
}

// optionColumns returns the widths of the label, hint and detail columns
// of rows whose labels are labels cells wide and whose hints and details
// take at most hw and dw cells, and which columns are left out, for a
// budget of cells (0 for no limit). A column without text is left out.
//
// Where the three do not fit, the hint goes before the detail, which is
// mostly a size or a count. A label much wider than the others does not
// take hint and detail from every row: the label column stops at the
// width that leaves them room beside the median label, and longer labels
// are cut.
func optionColumns(labels []int, hw, dw, budget int) (widths []int, dropped []bool) {
	label := layout.Column{Width: slices.Max(labels), Fit: true}

	if budget > 0 {
		sorted := slices.Sorted(slices.Values(labels))
		median := sorted[(len(sorted)-1)/2]

		room := budget

		for _, w := range []int{dw, hw} {
			if w == 0 {
				continue
			}

			if room-optionGap-w < median {
				break
			}

			room -= optionGap + w
		}

		label.Max = room
	}

	// FitColumns leaves out the rightmost optional column first, so the
	// hint goes last in its list.
	fit, left, _ := layout.FitColumns([]layout.Column{
		label,
		{Width: dw, Optional: true},
		{Width: hw, Fit: true, Optional: true},
	}, optionGap, budget)

	widths = []int{fit[0], fit[2], fit[1]}
	dropped = []bool{left[0], left[2] || hw == 0, left[1] || dw == 0}

	return widths, dropped
}

// columns joins the cells of a row, each cut and padded to its width, the
// detail aligned right. A row ends without padding.
func (m *menu) columns(cells []string, widths []int, dropped []bool) string {
	c := m.c
	ruler := c.lk().ruler
	gap := strings.Repeat(" ", optionGap)

	var parts []string

	col := 0

	for k, w := range widths {
		if dropped[k] {
			continue
		}

		cell := cells[col]
		col++

		if w > 0 {
			cell = c.Truncate(cell, w)
		}

		align := layout.Start
		if k == 2 {
			align = layout.End
		}

		if w > 0 {
			cell = ruler.Pad(cell, w, align)
		}

		parts = append(parts, cell)
	}

	return c.lk().laid(layout.TrimRight(strings.Join(parts, gap)))
}

// checkbox returns the checkbox of option i, padded to width.
func (m *menu) checkbox(i, width int) string {
	c := m.c

	var box string

	switch {
	case m.ticked[i] && !m.src.off[i]:
		box = c.Sprint(ToneAccent, c.Glyph(GlyphCheckboxOn))
	default:
		box = c.Sprint(ToneFaint, c.Glyph(GlyphCheckboxOff))
	}

	return box + strings.Repeat(" ", max(width-c.Cells(box), 0))
}

// labelOf returns the label of option i in its style, with the characters
// the query matched underlined.
func (m *menu) labelOf(e *optionText, i int, focused bool, query string) string {
	c := m.c

	var style Style

	switch {
	case m.src.off[i]:
		style = Style{fg: ToneFaint}
	case focused:
		style = Style{fg: TonePrimary, bold: true}
	case m.multi && !m.ticked[i]:
		style = Style{fg: ToneMuted}
	}

	if m.src.off[i] {
		return c.SprintStyle(style, e.plain)
	}

	if query == "" || e.own {
		return c.SprintStyle(style, e.label)
	}

	_, positions, ok := fuzzy.NewMatcher(query).Match(e.plain)
	if !ok {
		return c.SprintStyle(style, e.label)
	}

	return c.SprintStyle(style, underline(c, e.label, positions))
}

// underline returns label with the characters at the byte offsets
// positions of its text, the label without escape sequences, underlined.
func underline(c Canvas, label string, positions []int) string {
	var b strings.Builder

	plain := 0
	on := Style{underline: true}

	spans(label, func(part string, escape bool) {
		if escape {
			b.WriteString(part)

			return
		}

		for len(part) > 0 {
			_, size := utf8.DecodeRuneInString(part)

			ch := part[:size]
			if len(positions) > 0 && positions[0] == plain {
				ch = c.SprintStyle(on, ch)
				positions = positions[1:]
			}

			b.WriteString(ch)

			part, plain = part[size:], plain+size
		}
	})

	return b.String()
}

// keyHints returns the key hints under the options, cut to width.
func (m *menu) keyHints(width int) string {
	c := m.c
	keys := m.s.keys

	first := func(a Action) string {
		bound := keys.keys(a)
		if len(bound) == 0 {
			return ""
		}

		return bound[0]
	}

	type hint struct{ key, action string }

	var hints []hint

	if up, down := first(ActionUp), first(ActionDown); up != "" || down != "" {
		hints = append(hints, hint{strings.TrimSpace(up + " " + down), "move"})
	}

	// A character key does nothing while the filter takes the letters.
	usable := func(a Action) string {
		key := first(a)
		if key == "" || !m.bound(a, input.Key{Name: key}) {
			return ""
		}

		return key
	}

	submit := "select"

	if m.multi {
		hints = append(hints, hint{usable(ActionToggle), "toggle"})

		if all, none := usable(ActionSelectAll), usable(ActionSelectNone); all == none {
			hints = append(hints, hint{all, "all/none"})
		} else {
			hints = append(hints, hint{all, "all"}, hint{none, "none"})
		}

		submit = "confirm"
	}

	cancel := "cancel"
	if m.filtering && !m.query.Empty() {
		cancel = "clear"
	}

	hints = append(hints, hint{first(ActionSubmit), submit}, hint{first(ActionCancel), cancel})

	var items []string

	for _, h := range hints {
		if h.key == "" {
			continue
		}

		items = append(items, keyNames(c, h.key)+" "+c.Sprint(ToneFaint, h.action))
	}

	// Hints that do not fit go from the end; the first ones say how to
	// move and pick.
	for len(items) > 0 {
		line := joinItems(c.WithWidth(0), items)
		if width <= 0 || c.Cells(line) <= width {
			return line
		}

		items = items[:len(items)-1]
	}

	return ""
}
