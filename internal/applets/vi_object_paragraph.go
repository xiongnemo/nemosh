package applets

// paragraphObject is ip and ap: a run of lines that are not empty, or of empty ones, count of them, and with a
// the empty lines after it, or before it when there are none.
func (e *viEditor) paragraphObject(around bool, count int) (viObject, bool) {
	blank := func(row int) bool { return len(e.lines[row]) == 0 }
	first, last := e.row, e.row
	for first > 0 && blank(first-1) == blank(e.row) {
		first--
	}
	run := func(row int) int {
		for row+1 < len(e.lines) && blank(row+1) == blank(row) {
			row++
		}
		return row
	}
	last = run(last)
	if !around {
		for range count - 1 {
			if last+1 >= len(e.lines) {
				return viObject{}, false
			}
			last = run(last + 1)
		}
		return viObject{from: viPos{first, 0}, to: viPos{last, 0}, linewise: true}, true
	}
	for turn := range count {
		if turn > 0 {
			if last+1 >= len(e.lines) {
				return viObject{}, false
			}
			last = run(last + 1)
		}
		switch {
		case last+1 < len(e.lines):
			last = run(last + 1)
		case blank(e.row):
			return viObject{}, false
		default:
			for first > 0 && blank(first-1) {
				first--
			}
		}
	}
	return viObject{from: viPos{first, 0}, to: viPos{last, 0}, linewise: true}, true
}
