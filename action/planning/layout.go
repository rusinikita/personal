package planning

// Layout of plan blocks in time (see Overview › Layout in
// docs/functions/planning-spec.md). Nothing about time is stored: slots are
// computed on every read from the block types and the current time.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"personal/domain"
)

// ParseClock parses a window time «HH:MM» into minutes since midnight.
func ParseClock(raw string) (int, error) {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) != 2 || len(parts[0]) == 0 || len(parts[1]) != 2 {
		return 0, fmt.Errorf("invalid time %q: use HH:MM", raw)
	}
	h, errH := strconv.Atoi(parts[0])
	m, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, fmt.Errorf("invalid time %q: use HH:MM between 00:00 and 23:59", raw)
	}
	return h*60 + m, nil
}

// DefaultTypeName names the built-in type of blocks without a type.
const DefaultTypeName = "default"

// DefaultType is the built-in type of blocks without a type (ID 0): 60
// minutes, any time of any day, at most 2 a day. Not stored.
func DefaultType() domain.PlanBlockType {
	limit := 2
	return domain.PlanBlockType{ID: 0, Name: DefaultTypeName, Schedule: domain.PlanBlockSchedule{
		DurationMinutes: 60, Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, WindowStart: "00:00", WindowEnd: "23:59", MaxPerDay: &limit,
	}}
}

// typeKey is the block's type id, 0 for the default type.
func typeKey(b domain.PlanBlock) int64 {
	if b.TypeID == nil {
		return 0
	}
	return *b.TypeID
}

// withDefault is the user's types plus the default type.
func withDefault(types []domain.PlanBlockType) []domain.PlanBlockType {
	return append(append([]domain.PlanBlockType{}, types...), DefaultType())
}

// layoutHorizon bounds the search for a slot: a safety stop, since every
// valid type has a slot within a week.
const layoutHorizon = 366 * 24 * time.Hour

// PastEnd reports whether a laid-out block's slot ends after the plan's end.
func PastEnd(plan *domain.Plan, b domain.PlanBlock) bool {
	return b.EndsAt != nil && b.EndsAt.After(plan.EndsAt)
}

// isoWeekday is 1 = Monday .. 7 = Sunday.
func isoWeekday(t time.Time) int {
	if wd := int(t.Weekday()); wd != 0 {
		return wd
	}
	return 7
}

func priorityRank(p domain.PlanBlockPriority) int {
	for i, q := range domain.PlanBlockPriorities {
		if q == p {
			return i
		}
	}
	return len(domain.PlanBlockPriorities)
}

type slot struct {
	start, end time.Time
}

func (s slot) overlaps(o slot) bool {
	return s.start.Before(o.end) && o.start.Before(s.end)
}

// typeWindow is a block type with its schedule parsed for the layout.
type typeWindow struct {
	duration   time.Duration
	weekdays   map[int]bool
	start, end int // minutes since midnight
	maxPerDay  int // 0 = no limit
}

func parseWindow(t domain.PlanBlockType) (typeWindow, bool) {
	start, err := ParseClock(t.Schedule.WindowStart)
	if err != nil {
		return typeWindow{}, false
	}
	end, err := ParseClock(t.Schedule.WindowEnd)
	if err != nil || end <= start || t.Schedule.DurationMinutes <= 0 {
		return typeWindow{}, false
	}
	w := typeWindow{
		duration: time.Duration(t.Schedule.DurationMinutes) * time.Minute,
		weekdays: map[int]bool{},
		start:    start,
		end:      end,
	}
	for _, d := range t.Schedule.Weekdays {
		w.weekdays[d] = true
	}
	if t.Schedule.MaxPerDay != nil {
		w.maxPerDay = *t.Schedule.MaxPerDay
	}
	return w, true
}

// midnight is the start of t's calendar day in loc.
func midnight(t time.Time, loc *time.Location) time.Time {
	local := t.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

// nextDay is the midnight after day's.
func nextDay(day time.Time, loc *time.Location) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc)
}

// boundedSlots are the type's slots on day (a midnight in loc) that fit
// inside the bounds: back to back from the later of the window start and
// notBefore, ending by the earlier of the window end and notAfter. Nil when
// day isn't one of the window's weekdays.
func boundedSlots(w typeWindow, day time.Time, notBefore, notAfter *time.Time, loc *time.Location) []slot {
	if !w.weekdays[isoWeekday(day)] {
		return nil
	}
	// Wall-clock times through time.Date, so a DST change doesn't shift the window.
	start := time.Date(day.Year(), day.Month(), day.Day(), w.start/60, w.start%60, 0, 0, loc)
	end := time.Date(day.Year(), day.Month(), day.Day(), w.end/60, w.end%60, 0, 0, loc)
	if notBefore != nil && notBefore.After(start) {
		start = *notBefore
	}
	if notAfter != nil && notAfter.Before(end) {
		end = *notAfter
	}
	var slots []slot
	for s := start; !s.Add(w.duration).After(end); s = s.Add(w.duration) {
		slots = append(slots, slot{start: s, end: s.Add(w.duration)})
	}
	return slots
}

// FitsBounds reports whether at least one slot of the type that ends after
// now fits inside the bounds, on the type's window alone (other blocks and
// the daily limit ignored); the validation of a block's bounds.
func FitsBounds(blockType domain.PlanBlockType, notBefore, notAfter *time.Time, now time.Time, loc *time.Location) bool {
	w, ok := parseWindow(blockType)
	if !ok {
		return false
	}
	from := now
	if notBefore != nil && notBefore.After(from) {
		from = *notBefore
	}
	last := now.Add(layoutHorizon)
	if notAfter != nil && notAfter.Before(last) {
		last = *notAfter
	}
	for day := midnight(from, loc); !day.After(last); day = nextDay(day, loc) {
		for _, s := range boundedSlots(w, day, notBefore, notAfter, loc) {
			if s.end.After(now) {
				return true
			}
		}
	}
	return false
}

// boundedOrder sorts bounded blocks for the layout: the earliest not_after
// first, blocks with only not_before after them by not_before, then by
// position.
func boundedOrder(blocks []*domain.PlanBlock) {
	sort.SliceStable(blocks, func(i, j int) bool {
		a, b := blocks[i], blocks[j]
		switch {
		case a.NotAfter != nil && b.NotAfter == nil:
			return true
		case a.NotAfter == nil && b.NotAfter != nil:
			return false
		case a.NotAfter != nil && !a.NotAfter.Equal(*b.NotAfter):
			return a.NotAfter.Before(*b.NotAfter)
		}
		if a.NotBefore != nil && b.NotBefore != nil && !a.NotBefore.Equal(*b.NotBefore) {
			return a.NotBefore.Before(*b.NotBefore)
		}
		return a.Position < b.Position
	})
}

// dayKey is the calendar day of t in loc.
func dayKey(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}

// LayOut fills StartsAt / EndsAt of the plan's blocks at now: pending typed
// blocks of an open plan from the types' windows, done typed blocks from
// DoneAt; untyped blocks are of the default type and get its name. Bounded
// blocks go first, each in its earliest free slot inside its bounds (taken
// or not: two bounded blocks may overlap); one with no slot left after now is
// Missed at its last slot inside the bounds, in the past. Then the other
// pending blocks around them. Pending blocks don't stop at the plan's end:
// each gets its nearest slot as if the period went on (see PastEnd). Pending
// blocks of an expired plan get none. Pure: no DB, no clock.
func LayOut(plan *domain.Plan, types []domain.PlanBlockType, now time.Time, loc *time.Location) {
	windows := map[int64]typeWindow{}
	for _, t := range withDefault(types) {
		if w, ok := parseWindow(t); ok {
			windows[t.ID] = w
		}
	}

	// count[type][day] is how many blocks of the type a day already has:
	// done ones from their done time, then the placed pending ones.
	count := map[int64]map[string]int{}
	addCount := func(typeID int64, day string) {
		if count[typeID] == nil {
			count[typeID] = map[string]int{}
		}
		count[typeID][day]++
	}

	queues := map[int64][]*domain.PlanBlock{}
	var typeOrder []int64
	var bounded []*domain.PlanBlock
	for i := range plan.Blocks {
		b := &plan.Blocks[i]
		b.StartsAt, b.EndsAt, b.Missed = nil, nil, false
		if b.TypeID == nil {
			name := DefaultTypeName
			b.TypeName = &name
		}
		key := typeKey(*b)
		w, ok := windows[key]
		if !ok {
			continue
		}
		if b.Done() {
			if b.DoneAt != nil {
				start := *b.DoneAt
				end := start.Add(w.duration)
				b.StartsAt, b.EndsAt = &start, &end
				addCount(key, dayKey(start, loc))
			}
			continue
		}
		if b.Bounded() {
			bounded = append(bounded, b)
			continue
		}
		if _, seen := queues[key]; !seen {
			typeOrder = append(typeOrder, key)
		}
		queues[key] = append(queues[key], b)
	}

	if !plan.EndsAt.After(now) {
		return
	}

	var taken []slot
	isFree := func(s slot) bool {
		for _, t := range taken {
			if s.overlaps(t) {
				return false
			}
		}
		return true
	}
	place := func(b *domain.PlanBlock, typeID int64, s slot) {
		start, end := s.start, s.end
		b.StartsAt, b.EndsAt = &start, &end
		taken = append(taken, s)
		addCount(typeID, dayKey(start, loc))
	}
	horizon := now.Add(layoutHorizon)

	// placeBounded puts a bounded block in its earliest free slot inside the
	// bounds that ends after now (the daily limit kept), else the earliest
	// such slot even if taken; false when the bounds have none left.
	placeBounded := func(b *domain.PlanBlock, typeID int64, notBefore, notAfter *time.Time) bool {
		w := windows[typeID]
		from := now
		if notBefore != nil && notBefore.After(from) {
			from = *notBefore
		}
		last := horizon
		if notAfter != nil && notAfter.Before(last) {
			last = *notAfter
		}
		var fallback *slot
		for day := midnight(from, loc); !day.After(last); day = nextDay(day, loc) {
			underLimit := w.maxPerDay == 0 || count[typeID][dayKey(day, loc)] < w.maxPerDay
			for _, s := range boundedSlots(w, day, notBefore, notAfter, loc) {
				if !s.end.After(now) {
					continue
				}
				if fallback == nil {
					fallback = &s
				}
				if underLimit && isFree(s) {
					place(b, typeID, s)
					return true
				}
			}
		}
		if fallback != nil {
			place(b, typeID, *fallback)
			return true
		}
		return false
	}

	// missedSlot is the last slot inside the bounds, all of them in the past
	// by now; false when the bounds hold no slot of the type at all.
	missedSlot := func(typeID int64, notBefore, notAfter *time.Time) (slot, bool) {
		if notAfter == nil {
			return slot{}, false
		}
		w := windows[typeID]
		first := notAfter.Add(-layoutHorizon)
		if notBefore != nil && notBefore.After(first) {
			first = *notBefore
		}
		for day := midnight(*notAfter, loc); !day.Before(midnight(first, loc)); day = time.Date(day.Year(), day.Month(), day.Day()-1, 0, 0, 0, 0, loc) {
			if slots := boundedSlots(w, day, notBefore, notAfter, loc); len(slots) > 0 {
				return slots[len(slots)-1], true
			}
		}
		return slot{}, false
	}

	boundedOrder(bounded)
	for _, b := range bounded {
		typeID := typeKey(*b)
		if placeBounded(b, typeID, b.NotBefore, b.NotAfter) {
			continue
		}
		if s, ok := missedSlot(typeID, b.NotBefore, b.NotAfter); ok {
			start, end := s.start, s.end
			b.StartsAt, b.EndsAt, b.Missed = &start, &end, true
			continue
		}
		// The bounds hold no slot of the type (the type was edited after
		// them): the first slot of the type after the bounds.
		after := b.NotAfter
		if b.NotBefore != nil && (after == nil || b.NotBefore.After(*after)) {
			after = b.NotBefore
		}
		placeBounded(b, typeID, after, nil)
	}

	// from[type] is where the search for the type's next free slot starts:
	// taken slots only grow, so a later search never finds an earlier slot.
	from := map[int64]time.Time{}

	// nextFree is the type's first free slot at or after from[type]; false
	// when none starts within the search horizon.
	nextFree := func(typeID int64) (slot, bool) {
		w := windows[typeID]
		startDay := from[typeID]
		if startDay.IsZero() {
			startDay = now
		}
		local := startDay.In(loc)
		day := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
		for !day.After(horizon) {
			key := dayKey(day, loc)
			if w.weekdays[isoWeekday(day)] && (w.maxPerDay == 0 || count[typeID][key] < w.maxPerDay) {
				// Wall-clock times through time.Date, so a DST change
				// doesn't shift the window.
				windowStart := time.Date(day.Year(), day.Month(), day.Day(), w.start/60, w.start%60, 0, 0, loc)
				windowEnd := time.Date(day.Year(), day.Month(), day.Day(), w.end/60, w.end%60, 0, 0, loc)
				for start := windowStart; !start.Add(w.duration).After(windowEnd); start = start.Add(w.duration) {
					s := slot{start: start, end: start.Add(w.duration)}
					if !s.end.After(now) || s.start.Before(from[typeID]) {
						continue
					}
					if isFree(s) {
						return s, true
					}
				}
			}
			day = time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, loc)
		}
		return slot{}, false
	}

	type candidate struct {
		typeID int64
		block  *domain.PlanBlock
		slot   slot
	}
	better := func(a, b candidate) bool {
		if ra, rb := priorityRank(a.block.Priority), priorityRank(b.block.Priority); ra != rb {
			return ra < rb
		}
		return a.block.Position < b.block.Position
	}

	for {
		var candidates []candidate
		for _, typeID := range typeOrder {
			queue := queues[typeID]
			if len(queue) == 0 {
				continue
			}
			s, ok := nextFree(typeID)
			if !ok {
				// No slot of this type within the horizon.
				queues[typeID] = nil
				continue
			}
			from[typeID] = s.start
			candidates = append(candidates, candidate{typeID: typeID, block: queue[0], slot: s})
		}
		if len(candidates) == 0 {
			return
		}

		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].slot.start.Before(candidates[j].slot.start)
		})
		// The earliest candidate is placed unless a candidate of another type
		// overlapping it has a higher priority (on a tie, is earlier in the plan).
		winner := candidates[0]
		for _, c := range candidates[1:] {
			if c.slot.overlaps(candidates[0].slot) && better(c, winner) {
				winner = c
			}
		}

		place(winner.block, winner.typeID, winner.slot)
		queues[winner.typeID] = queues[winner.typeID][1:]
	}
}

// CurrentBlock is the pending block with the earliest slot, missed ones left
// out, else the first pending block in queue order; nil when none is pending
// or the plan has expired at now.
func CurrentBlock(plan *domain.Plan, now time.Time) *domain.PlanBlock {
	if !plan.EndsAt.After(now) {
		return nil
	}
	var current, firstPending *domain.PlanBlock
	for i := range plan.Blocks {
		b := &plan.Blocks[i]
		if b.Done() {
			continue
		}
		if b.Missed {
			continue
		}
		if firstPending == nil {
			firstPending = b
		}
		if b.StartsAt != nil && (current == nil || b.StartsAt.Before(*current.StartsAt)) {
			current = b
		}
	}
	if current != nil {
		return current
	}
	return firstPending
}

// doneByDay counts the plan's done blocks per type per Nicosia day.
func doneByDay(plan *domain.Plan, loc *time.Location) map[int64]map[string]int {
	done := map[int64]map[string]int{}
	for _, b := range plan.Blocks {
		if !b.Done() || b.DoneAt == nil {
			continue
		}
		key := typeKey(b)
		if done[key] == nil {
			done[key] = map[string]int{}
		}
		done[key][dayKey(*b.DoneAt, loc)]++
	}
	return done
}

// windowOn is the type's window on the day of day (in loc), false when the
// type has no window that weekday or has reached its limit that day.
func windowOn(w typeWindow, typeID int64, day time.Time, done map[int64]map[string]int, loc *time.Location) (slot, bool) {
	local := day.In(loc)
	if !w.weekdays[isoWeekday(local)] {
		return slot{}, false
	}
	if w.maxPerDay > 0 && done[typeID][dayKey(local, loc)] >= w.maxPerDay {
		return slot{}, false
	}
	return slot{
		start: time.Date(local.Year(), local.Month(), local.Day(), w.start/60, w.start%60, 0, 0, loc),
		end:   time.Date(local.Year(), local.Month(), local.Day(), w.end/60, w.end%60, 0, 0, loc),
	}, true
}

// NextWindowStart is when the type's window next opens after now, on a day it
// isn't at its limit with the plan's done blocks; false when not within a week.
func NextWindowStart(plan *domain.Plan, t domain.PlanBlockType, now time.Time, loc *time.Location) (time.Time, bool) {
	w, ok := parseWindow(t)
	if !ok {
		return time.Time{}, false
	}
	done := doneByDay(plan, loc)
	local := now.In(loc)
	for i := 0; i <= 7; i++ {
		day := time.Date(local.Year(), local.Month(), local.Day()+i, 12, 0, 0, 0, loc)
		if win, ok := windowOn(w, t.ID, day, done, loc); ok && win.start.After(now) {
			return win.start, true
		}
	}
	return time.Time{}, false
}

// ActiveTypes are the active types at now (see Overview in the planning
// spec): the user's types with pending blocks in the plan whose window is
// open (today is one of its weekdays, start ≤ now < end, not at its daily
// limit with the plan's blocks done today; bounded blocks don't count); when there are none, the ones
// with pending blocks whose window opens next, with next = true. The default
// type (ID 0) is added while its window is open and it isn't at its limit,
// but doesn't count as an open window. Sorted by window start, then id.
// Pure: no DB, no clock.
func ActiveTypes(plan *domain.Plan, types []domain.PlanBlockType, now time.Time, loc *time.Location) (active []domain.PlanBlockType, next bool) {
	done := doneByDay(plan, loc)
	pending := map[int64]bool{}
	for _, b := range plan.Blocks {
		if !b.Done() && !b.Bounded() {
			pending[typeKey(b)] = true
		}
	}
	isOpen := func(t domain.PlanBlockType) bool {
		w, ok := parseWindow(t)
		if !ok {
			return false
		}
		win, ok := windowOn(w, t.ID, now, done, loc)
		return ok && !now.Before(win.start) && now.Before(win.end)
	}

	for _, t := range types {
		if pending[t.ID] && isOpen(t) {
			active = append(active, t)
		}
	}
	if len(active) == 0 {
		var earliest time.Time
		for _, t := range types {
			if !pending[t.ID] {
				continue
			}
			start, ok := NextWindowStart(plan, t, now, loc)
			switch {
			case !ok:
			case earliest.IsZero() || start.Before(earliest):
				earliest, active = start, []domain.PlanBlockType{t}
			case start.Equal(earliest):
				active = append(active, t)
			}
		}
		next = len(active) > 0
	}
	if def := DefaultType(); isOpen(def) {
		active = append(active, def)
	}

	starts := map[int64]int{}
	for _, t := range active {
		if w, ok := parseWindow(t); ok {
			starts[t.ID] = w.start
		}
	}
	sort.SliceStable(active, func(i, j int) bool {
		if starts[active[i].ID] != starts[active[j].ID] {
			return starts[active[i].ID] < starts[active[j].ID]
		}
		return active[i].ID < active[j].ID
	})
	return active, next
}
