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

// dayKey is the calendar day of t in loc.
func dayKey(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02")
}

// LayOut fills StartsAt / EndsAt of the plan's blocks at now: pending typed
// blocks of an open plan from the types' windows, done typed blocks from
// DoneAt; untyped blocks are of the default type and get its name. Pending
// blocks don't stop at the plan's end: each gets its nearest slot as if the
// period went on (see PastEnd). Pending blocks of an expired plan get none.
// Pure: no DB, no clock.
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
	for i := range plan.Blocks {
		b := &plan.Blocks[i]
		b.StartsAt, b.EndsAt = nil, nil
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
		if _, seen := queues[key]; !seen {
			typeOrder = append(typeOrder, key)
		}
		queues[key] = append(queues[key], b)
	}

	if !plan.EndsAt.After(now) {
		return
	}

	var taken []slot
	// from[type] is where the search for the type's next free slot starts:
	// taken slots only grow, so a later search never finds an earlier slot.
	from := map[int64]time.Time{}

	// nextFree is the type's first free slot at or after from[type]; false
	// when none starts within the search horizon.
	horizon := now.Add(layoutHorizon)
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
					free := true
					for _, t := range taken {
						if s.overlaps(t) {
							free = false
							break
						}
					}
					if free {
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

		start, end := winner.slot.start, winner.slot.end
		winner.block.StartsAt, winner.block.EndsAt = &start, &end
		taken = append(taken, winner.slot)
		addCount(winner.typeID, dayKey(start, loc))
		queues[winner.typeID] = queues[winner.typeID][1:]
	}
}

// CurrentBlock is the pending block with the earliest slot, else the first
// pending block in queue order; nil when none is pending or the plan has
// expired at now.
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

// ActiveTypes are the types whose window is open at now: today is one of its
// weekdays, now is within the window (start ≤ now < end) and the type hasn't
// reached its daily limit with the plan's blocks done today. The default type
// (ID 0) is one of the candidates. Sorted by window start, then id; empty
// when no window is open. Pure: no DB, no clock.
func ActiveTypes(plan *domain.Plan, types []domain.PlanBlockType, now time.Time, loc *time.Location) []domain.PlanBlockType {
	local := now.In(loc)
	today := dayKey(now, loc)
	doneToday := map[int64]int{}
	for _, b := range plan.Blocks {
		if b.Done() && b.DoneAt != nil && dayKey(*b.DoneAt, loc) == today {
			doneToday[typeKey(b)]++
		}
	}

	var active []domain.PlanBlockType
	starts := map[int64]int{}
	for _, t := range withDefault(types) {
		w, ok := parseWindow(t)
		if !ok || !w.weekdays[isoWeekday(local)] {
			continue
		}
		start := time.Date(local.Year(), local.Month(), local.Day(), w.start/60, w.start%60, 0, 0, loc)
		end := time.Date(local.Year(), local.Month(), local.Day(), w.end/60, w.end%60, 0, 0, loc)
		if now.Before(start) || !now.Before(end) {
			continue
		}
		if w.maxPerDay > 0 && doneToday[t.ID] >= w.maxPerDay {
			continue
		}
		starts[t.ID] = w.start
		active = append(active, t)
	}
	sort.SliceStable(active, func(i, j int) bool {
		if starts[active[i].ID] != starts[active[j].ID] {
			return starts[active[i].ID] < starts[active[j].ID]
		}
		return active[i].ID < active[j].ID
	})
	return active
}
