package tests

// Covers planning.LayOut and planning.CurrentBlock from
// docs/functions/planning-spec.md (Overview › Layout) with a fixed clock.

import (
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"personal/action/planning"
	"personal/domain"
)

const (
	quickType    int64 = 1
	workType     int64 = 2
	personalType int64 = 3
	shortType    int64 = 4
	weekendType  int64 = 5
)

// layoutTypes are the types of the spec's examples plus two for overlaps
// and a Tue, Fri–Sun window.
func layoutTypes() []domain.PlanBlockType {
	three, one := 3, 1
	weekdays := []int{1, 2, 3, 4, 5}
	return []domain.PlanBlockType{
		{ID: quickType, Name: "quick", Schedule: domain.PlanBlockSchedule{DurationMinutes: 15, Weekdays: weekdays, WindowStart: "08:00", WindowEnd: "09:00", MaxPerDay: &three}},
		{ID: workType, Name: "work", Schedule: domain.PlanBlockSchedule{DurationMinutes: 60, Weekdays: weekdays, WindowStart: "14:00", WindowEnd: "18:00"}},
		{ID: personalType, Name: "personal", Schedule: domain.PlanBlockSchedule{DurationMinutes: 45, Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, WindowStart: "18:00", WindowEnd: "21:00", MaxPerDay: &one}},
		{ID: shortType, Name: "short", Schedule: domain.PlanBlockSchedule{DurationMinutes: 30, Weekdays: weekdays, WindowStart: "14:00", WindowEnd: "16:00"}},
		{ID: weekendType, Name: "weekend", Schedule: domain.PlanBlockSchedule{DurationMinutes: 45, Weekdays: []int{2, 5, 6, 7}, WindowStart: "18:00", WindowEnd: "21:00", MaxPerDay: &one}},
	}
}

func (s *IntegrationTestSuite) nicosia() *time.Location {
	loc, err := time.LoadLocation("Asia/Nicosia")
	require.NoError(s.T(), err)
	return loc
}

// at is a Nicosia wall-clock time in December 2026; 7 is Monday.
func (s *IntegrationTestSuite) at(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, s.nicosia())
}

// layoutBlock is a pending block; id is also its queue position.
func layoutBlock(id int64, typeID int64, priority domain.PlanBlockPriority) domain.PlanBlock {
	b := domain.PlanBlock{ID: id, Position: int(id), Title: "block", Priority: priority}
	if typeID != 0 {
		b.TypeID = &typeID
	}
	return b
}

func doneAt(b domain.PlanBlock, t time.Time) domain.PlanBlock {
	pointID := int64(1000) + b.ID
	b.ProgressPointID = &pointID
	b.DoneAt = &t
	return b
}

// layOut lays the blocks out in a plan ending at endsAt and returns them.
func (s *IntegrationTestSuite) layOut(now, endsAt time.Time, blocks ...domain.PlanBlock) []domain.PlanBlock {
	plan := &domain.Plan{EndsAt: endsAt, Blocks: blocks}
	planning.LayOut(plan, layoutTypes(), now, s.nicosia())
	return plan.Blocks
}

// starts is the Nicosia start of each block's slot, «-» for none.
func (s *IntegrationTestSuite) starts(blocks []domain.PlanBlock) []string {
	out := make([]string, len(blocks))
	for i, b := range blocks {
		if b.StartsAt == nil {
			out[i] = "-"
			continue
		}
		out[i] = b.StartsAt.In(s.nicosia()).Format("02 15:04")
	}
	return out
}

func (s *IntegrationTestSuite) TestLayOut_BackToBackFromWindowStart() {
	blocks := s.layOut(s.at(7, 7, 50), s.at(14, 0, 0),
		layoutBlock(1, quickType, "vital"), layoutBlock(2, quickType, "vital"), layoutBlock(3, quickType, "vital"))
	assert.Equal(s.T(), []string{"07 08:00", "07 08:15", "07 08:30"}, s.starts(blocks))
	assert.Equal(s.T(), 15*time.Minute, blocks[0].EndsAt.Sub(*blocks[0].StartsAt))

	work := s.layOut(s.at(7, 7, 0), s.at(14, 0, 0),
		layoutBlock(1, workType, "vital"), layoutBlock(2, workType, "vital"), layoutBlock(3, workType, "vital"),
		layoutBlock(4, workType, "vital"), layoutBlock(5, workType, "vital"))
	assert.Equal(s.T(), []string{"07 14:00", "07 15:00", "07 16:00", "07 17:00", "08 14:00"}, s.starts(work),
		"the last slot ends by the window end")
}

func (s *IntegrationTestSuite) TestLayOut_SlotUnderWayAndNextDay() {
	s.Run("a slot under way is used, an ended one is not", func() {
		blocks := s.layOut(s.at(7, 8, 20), s.at(14, 0, 0),
			layoutBlock(1, quickType, "vital"), layoutBlock(2, quickType, "vital"))
		assert.Equal(s.T(), []string{"07 08:15", "07 08:30"}, s.starts(blocks))
	})

	s.Run("past the window end the block moves to the next day of the window", func() {
		blocks := s.layOut(s.at(7, 9, 5), s.at(14, 0, 0), layoutBlock(1, quickType, "vital"))
		assert.Equal(s.T(), []string{"08 08:00"}, s.starts(blocks))
	})

	s.Run("Tue, Fri–Sun: not done on Tuesday moves to Friday", func() {
		blocks := s.layOut(s.at(8, 21, 30), s.at(20, 0, 0), layoutBlock(1, weekendType, "vital"))
		assert.Equal(s.T(), []string{"11 18:00"}, s.starts(blocks))
	})
}

func (s *IntegrationTestSuite) TestLayOut_QueueOrderPerType() {
	blocks := s.layOut(s.at(7, 7, 0), s.at(14, 0, 0),
		layoutBlock(1, workType, "optional"), layoutBlock(2, quickType, "vital"), layoutBlock(3, workType, "vital"), layoutBlock(4, quickType, "optional"))
	assert.Equal(s.T(), []string{"07 14:00", "07 08:00", "07 15:00", "07 08:15"}, s.starts(blocks))
}

func (s *IntegrationTestSuite) TestLayOut_MaxPerDay() {
	s.Run("extra blocks go to the next day", func() {
		blocks := s.layOut(s.at(7, 7, 0), s.at(14, 0, 0),
			layoutBlock(1, quickType, "vital"), layoutBlock(2, quickType, "vital"), layoutBlock(3, quickType, "vital"), layoutBlock(4, quickType, "vital"))
		assert.Equal(s.T(), []string{"07 08:00", "07 08:15", "07 08:30", "08 08:00"}, s.starts(blocks))
	})

	s.Run("blocks done today count toward the limit", func() {
		blocks := s.layOut(s.at(7, 7, 30), s.at(14, 0, 0),
			doneAt(layoutBlock(1, personalType, "vital"), s.at(7, 7, 0)), layoutBlock(2, personalType, "vital"))
		assert.Equal(s.T(), []string{"07 07:00", "08 18:00"}, s.starts(blocks))
	})
}

func (s *IntegrationTestSuite) TestLayOut_OverlappingWindows() {
	s.Run("the higher priority gets the slot, the other moves to its next free slot", func() {
		blocks := s.layOut(s.at(7, 13, 0), s.at(14, 0, 0),
			layoutBlock(1, workType, "optional"), layoutBlock(2, shortType, "vital"))
		assert.Equal(s.T(), []string{"07 15:00", "07 14:00"}, s.starts(blocks))
	})

	s.Run("on a tie the block earlier in the plan", func() {
		blocks := s.layOut(s.at(7, 13, 0), s.at(14, 0, 0),
			layoutBlock(1, workType, "important"), layoutBlock(2, shortType, "important"))
		assert.Equal(s.T(), []string{"07 14:00", "07 15:00"}, s.starts(blocks))
	})
}

func (s *IntegrationTestSuite) TestLayOut_PastEnd() {
	endsAt := s.at(7, 8, 20)
	blocks := s.layOut(s.at(7, 7, 0), endsAt,
		layoutBlock(1, quickType, "vital"), layoutBlock(2, quickType, "vital"), layoutBlock(3, quickType, "vital"), layoutBlock(4, quickType, "vital"))
	assert.Equal(s.T(), []string{"07 08:00", "07 08:15", "07 08:30", "08 08:00"}, s.starts(blocks),
		"blocks go on past ends_at as if the period went on")
	plan := &domain.Plan{EndsAt: endsAt}
	var past []bool
	for _, b := range blocks {
		past = append(past, planning.PastEnd(plan, b))
	}
	assert.Equal(s.T(), []bool{false, true, true, true}, past, "08:15–08:30 ends after 08:20")
}

func (s *IntegrationTestSuite) TestLayOut_DoneBlocks() {
	blocks := s.layOut(s.at(7, 8, 10), s.at(14, 0, 0),
		doneAt(layoutBlock(1, quickType, "vital"), s.at(7, 8, 2)),
		doneAt(layoutBlock(2, 0, "vital"), s.at(7, 8, 3)),
		layoutBlock(3, quickType, "vital"))
	assert.Equal(s.T(), []string{"07 08:02", "07 08:03", "07 08:00"}, s.starts(blocks),
		"a done block sits at its done time for its type's duration, and done blocks don't take slots")
	assert.Equal(s.T(), 15*time.Minute, blocks[0].EndsAt.Sub(*blocks[0].StartsAt))
	assert.Equal(s.T(), time.Hour, blocks[1].EndsAt.Sub(*blocks[1].StartsAt), "default")
}

func (s *IntegrationTestSuite) TestLayOut_ExpiredPlan() {
	blocks := s.layOut(s.at(7, 8, 10), s.at(7, 8, 5),
		doneAt(layoutBlock(1, quickType, "vital"), s.at(7, 8, 0)), layoutBlock(2, quickType, "vital"))
	assert.Equal(s.T(), []string{"07 08:00", "-"}, s.starts(blocks))
}

func (s *IntegrationTestSuite) TestLayOut_DST() {
	loc := s.nicosia()
	daily := []domain.PlanBlockType{{ID: 9, Schedule: domain.PlanBlockSchedule{DurationMinutes: 60, Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, WindowStart: "08:00", WindowEnd: "09:00"}}}
	typeID := int64(9)
	plan := &domain.Plan{
		EndsAt: time.Date(2026, 10, 30, 0, 0, 0, 0, loc),
		Blocks: []domain.PlanBlock{{ID: 1, Position: 1, TypeID: &typeID}, {ID: 2, Position: 2, TypeID: &typeID}, {ID: 3, Position: 3, TypeID: &typeID}},
	}
	// Summer time ends on Sunday 25.10.2026: 08:00 is 05:00Z before, 06:00Z after.
	planning.LayOut(plan, daily, time.Date(2026, 10, 24, 9, 30, 0, 0, loc), loc)
	got := make([]string, 3)
	for i, b := range plan.Blocks {
		got[i] = b.StartsAt.UTC().Format("02 15:04")
	}
	assert.Equal(s.T(), []string{"25 06:00", "26 06:00", "27 06:00"}, got)

	planning.LayOut(plan, daily, time.Date(2026, 10, 24, 7, 0, 0, 0, loc), loc)
	assert.Equal(s.T(), "24 05:00", plan.Blocks[0].StartsAt.UTC().Format("02 15:04"))
}

func (s *IntegrationTestSuite) TestLayOut_CurrentBlock() {
	current := func(now, endsAt time.Time, blocks ...domain.PlanBlock) *domain.PlanBlock {
		plan := &domain.Plan{EndsAt: endsAt, Blocks: blocks}
		planning.LayOut(plan, layoutTypes(), now, s.nicosia())
		return planning.CurrentBlock(plan, now)
	}

	s.Run("the earliest slot", func() {
		got := current(s.at(7, 7, 0), s.at(14, 0, 0), layoutBlock(1, workType, "vital"), layoutBlock(2, quickType, "optional"))
		require.NotNil(s.T(), got)
		assert.Equal(s.T(), int64(2), got.ID)
	})

	s.Run("none laid out: the first pending in queue order", func() {
		got := current(s.at(7, 7, 0), s.at(14, 0, 0), doneAt(layoutBlock(1, 0, "vital"), s.at(7, 6, 0)), layoutBlock(2, 0, "vital"), layoutBlock(3, 0, "vital"))
		require.NotNil(s.T(), got)
		assert.Equal(s.T(), int64(2), got.ID)
	})

	s.Run("all done or an expired plan: none", func() {
		assert.Nil(s.T(), current(s.at(7, 7, 0), s.at(14, 0, 0), doneAt(layoutBlock(1, quickType, "vital"), s.at(7, 6, 0))))
		assert.Nil(s.T(), current(s.at(7, 7, 0), s.at(7, 6, 0), layoutBlock(1, quickType, "vital")))
	})

	s.Run("the dentist example", func() {
		dentist := layoutBlock(1, quickType, "vital")
		review := layoutBlock(2, workType, "vital")

		got := current(s.at(7, 8, 10), s.at(14, 0, 0), dentist, review)
		require.NotNil(s.T(), got)
		assert.Equal(s.T(), int64(1), got.ID, "current in the morning")

		plan := &domain.Plan{EndsAt: s.at(14, 0, 0), Blocks: []domain.PlanBlock{dentist, review}}
		planning.LayOut(plan, layoutTypes(), s.at(7, 9, 5), s.nicosia())
		assert.Equal(s.T(), []string{"08 08:00", "07 14:00"}, s.starts(plan.Blocks), "not done by 09:00, it moves to tomorrow morning")
		assert.Equal(s.T(), int64(2), planning.CurrentBlock(plan, s.at(7, 9, 5)).ID, "the work block becomes current")
	})
}

func (s *IntegrationTestSuite) TestLayOut_ActiveTypes() {
	// active lays the blocks into a plan and returns the active type names
	// and whether they are the next window.
	active := func(now time.Time, blocks ...domain.PlanBlock) ([]string, bool) {
		plan := &domain.Plan{EndsAt: s.at(21, 0, 0), Blocks: blocks}
		types, next := planning.ActiveTypes(plan, layoutTypes(), now, s.nicosia())
		var names []string
		for _, t := range types {
			names = append(names, t.Name)
		}
		return names, next
	}
	pending := func(typeIDs ...int64) []domain.PlanBlock {
		var blocks []domain.PlanBlock
		for i, typeID := range typeIDs {
			blocks = append(blocks, layoutBlock(int64(i+1), typeID, "vital"))
		}
		return blocks
	}
	check := func(names []string, next bool, now time.Time, blocks ...domain.PlanBlock) {
		s.T().Helper()
		gotNames, gotNext := active(now, blocks...)
		assert.Equal(s.T(), names, gotNames)
		assert.Equal(s.T(), next, gotNext)
	}

	s.Run("an open window with pending blocks, default (00:00) first", func() {
		check([]string{"default", "quick"}, false, s.at(7, 8, 30), pending(quickType, workType)...)
		check([]string{"default", "quick"}, false, s.at(7, 8, 0), pending(quickType)...)
	})

	s.Run("both of two overlapping windows", func() {
		check([]string{"default", "work", "short"}, false, s.at(7, 15, 0), pending(workType, shortType)...)
	})

	s.Run("an open window without pending blocks doesn't count: the next window is active", func() {
		check([]string{"default", "personal"}, true, s.at(7, 8, 30), pending(personalType)...)
	})

	s.Run("between windows the next one is active", func() {
		check([]string{"default", "personal"}, true, s.at(7, 12, 0), pending(quickType, personalType)...)
		check([]string{"default", "quick"}, true, s.at(7, 9, 0), pending(quickType)...)
	})

	s.Run("pending default blocks don't count as an open window", func() {
		check([]string{"default", "personal"}, true, s.at(7, 12, 0), pending(0, personalType)...)
	})

	s.Run("windows opening at the same time are both next", func() {
		check([]string{"default", "personal", "weekend"}, true, s.at(8, 12, 0), pending(personalType, weekendType)...)
	})

	s.Run("the next window on a later day, skipping days off and days at the limit", func() {
		check([]string{"default", "quick"}, true, s.at(7, 9, 30), pending(quickType)...)
		check([]string{"default", "quick"}, true, s.at(12, 8, 30), pending(quickType)...)

		blocks := append(pending(personalType), doneAt(layoutBlock(9, personalType, "vital"), s.at(7, 18, 10)))
		check([]string{"default", "personal"}, true, s.at(7, 19, 0), blocks...)
		plan := &domain.Plan{EndsAt: s.at(21, 0, 0), Blocks: blocks}
		start, ok := planning.NextWindowStart(plan, layoutTypes()[2], s.at(7, 19, 0), s.nicosia())
		require.True(s.T(), ok)
		assert.Equal(s.T(), s.at(8, 18, 0), start, "today is at its limit")
	})

	s.Run("no pending typed blocks: only default, unless at its limit or closed", func() {
		check([]string{"default"}, false, s.at(7, 12, 0), pending(0)...)
		check(nil, false, s.at(7, 12, 0),
			doneAt(layoutBlock(1, 0, "vital"), s.at(7, 10, 0)), doneAt(layoutBlock(2, 0, "vital"), s.at(7, 11, 0)))
		check(nil, false, s.at(7, 23, 59))
	})
}

func (s *IntegrationTestSuite) TestLayOut_DefaultType() {
	s.Run("untyped blocks take 60 min slots from 00:00, at most 2 a day, named default", func() {
		blocks := s.layOut(s.at(7, 9, 30), s.at(14, 0, 0),
			layoutBlock(1, 0, "vital"), layoutBlock(2, 0, "vital"), layoutBlock(3, 0, "vital"))
		assert.Equal(s.T(), []string{"07 09:00", "07 10:00", "08 00:00"}, s.starts(blocks), "a slot under way counts")
		require.NotNil(s.T(), blocks[0].TypeName)
		assert.Equal(s.T(), "default", *blocks[0].TypeName)
		assert.Equal(s.T(), time.Hour, blocks[0].EndsAt.Sub(*blocks[0].StartsAt))
	})

	s.Run("competes with other types by priority", func() {
		blocks := s.layOut(s.at(7, 8, 5), s.at(14, 0, 0),
			layoutBlock(1, quickType, "optional"), layoutBlock(2, 0, "vital"))
		assert.Equal(s.T(), []string{"08 08:00", "07 08:00"}, s.starts(blocks),
			"the vital default block takes 08:00–09:00, the whole quick window, so quick moves to tomorrow")
	})
}

// boundedBlock is layoutBlock with time bounds; nil leaves a bound out.
func boundedBlock(id int64, typeID int64, priority domain.PlanBlockPriority, notBefore, notAfter *time.Time) domain.PlanBlock {
	b := layoutBlock(id, typeID, priority)
	b.NotBefore, b.NotAfter = notBefore, notAfter
	return b
}

func (s *IntegrationTestSuite) TestLayOut_Bounds() {
	ptr := func(t time.Time) *time.Time { return &t }

	s.Run("not_before: the planning block made on Sunday goes to next Saturday, blocks behind it take the earlier slots", func() {
		blocks := s.layOut(s.at(13, 10, 0), s.at(20, 0, 0),
			boundedBlock(1, weekendType, "vital", ptr(s.at(19, 0, 0)), nil), layoutBlock(2, weekendType, "vital"))
		assert.Equal(s.T(), []string{"19 18:00", "13 18:00"}, s.starts(blocks))
	})

	s.Run("a meeting bounded 15:30–16:30 on the default type gets exactly that hour, off the 00:00 grid", func() {
		blocks := s.layOut(s.at(7, 7, 0), s.at(14, 0, 0),
			boundedBlock(1, 0, "optional", ptr(s.at(7, 15, 30)), ptr(s.at(7, 16, 30))))
		assert.Equal(s.T(), []string{"07 15:30"}, s.starts(blocks))
		assert.Equal(s.T(), s.at(7, 16, 30), *blocks[0].EndsAt)
		assert.False(s.T(), blocks[0].Missed)
	})

	s.Run("bounded blocks go first: a vital unbounded block moves away from a bounded optional one", func() {
		blocks := s.layOut(s.at(7, 7, 0), s.at(14, 0, 0),
			layoutBlock(1, shortType, "vital"), boundedBlock(2, workType, "optional", ptr(s.at(7, 14, 0)), ptr(s.at(7, 15, 0))))
		assert.Equal(s.T(), []string{"07 15:00", "07 14:00"}, s.starts(blocks))
	})

	s.Run("two bounded blocks: the earlier not_after first", func() {
		blocks := s.layOut(s.at(7, 7, 0), s.at(14, 0, 0),
			boundedBlock(1, workType, "vital", ptr(s.at(7, 14, 0)), ptr(s.at(7, 16, 0))),
			boundedBlock(2, workType, "optional", ptr(s.at(7, 14, 0)), ptr(s.at(7, 15, 0))))
		assert.Equal(s.T(), []string{"07 15:00", "07 14:00"}, s.starts(blocks))
	})

	s.Run("two meetings bounded to the same hour both get it, overlapping", func() {
		blocks := s.layOut(s.at(7, 7, 0), s.at(14, 0, 0),
			boundedBlock(1, 0, "vital", ptr(s.at(7, 15, 0)), ptr(s.at(7, 16, 0))),
			boundedBlock(2, 0, "vital", ptr(s.at(7, 15, 0)), ptr(s.at(7, 16, 0))))
		assert.Equal(s.T(), []string{"07 15:00", "07 15:00"}, s.starts(blocks))
		assert.False(s.T(), blocks[1].Missed)
	})

	s.Run("not_after passed: missed at the last slot inside the bounds, in the past", func() {
		blocks := s.layOut(s.at(7, 16, 0), s.at(14, 0, 0),
			boundedBlock(1, 0, "optional", ptr(s.at(7, 15, 0)), ptr(s.at(7, 16, 0))))
		assert.Equal(s.T(), []string{"07 15:00"}, s.starts(blocks))
		assert.True(s.T(), blocks[0].Missed)

		tueThu := s.layOut(s.at(11, 10, 0), s.at(14, 0, 0),
			boundedBlock(1, quickType, "vital", ptr(s.at(8, 0, 0)), ptr(s.at(11, 0, 0))))
		assert.Equal(s.T(), []string{"10 08:45"}, s.starts(tueThu), "Thursday's last quick slot")
		assert.True(s.T(), tueThu[0].Missed)
	})

	s.Run("a missed block doesn't count toward the daily limit", func() {
		blocks := s.layOut(s.at(7, 12, 0), s.at(14, 0, 0),
			boundedBlock(1, 0, "vital", ptr(s.at(7, 10, 0)), ptr(s.at(7, 11, 0))), layoutBlock(2, 0, "vital"), layoutBlock(3, 0, "vital"))
		assert.Equal(s.T(), []string{"07 10:00", "07 12:00", "07 13:00"}, s.starts(blocks))
		assert.True(s.T(), blocks[0].Missed)
	})

	s.Run("FitsBounds", func() {
		quick := layoutTypes()[0]
		now := s.at(7, 7, 0)
		assert.True(s.T(), planning.FitsBounds(quick, ptr(s.at(7, 8, 0)), ptr(s.at(7, 8, 30)), now, s.nicosia()))
		assert.True(s.T(), planning.FitsBounds(quick, ptr(s.at(9, 0, 0)), nil, now, s.nicosia()))
		assert.False(s.T(), planning.FitsBounds(quick, ptr(s.at(7, 15, 0)), ptr(s.at(7, 16, 0)), now, s.nicosia()), "outside the window")
		assert.False(s.T(), planning.FitsBounds(quick, ptr(s.at(7, 8, 0)), ptr(s.at(7, 8, 10)), now, s.nicosia()), "shorter than the duration")
	})

	s.Run("a missed block is never current", func() {
		plan := &domain.Plan{EndsAt: s.at(14, 0, 0), Blocks: []domain.PlanBlock{
			boundedBlock(1, 0, "vital", ptr(s.at(7, 15, 0)), ptr(s.at(7, 16, 0))), layoutBlock(2, quickType, "optional"),
		}}
		planning.LayOut(plan, layoutTypes(), s.at(7, 16, 0), s.nicosia())
		current := planning.CurrentBlock(plan, s.at(7, 16, 0))
		require.NotNil(s.T(), current)
		assert.Equal(s.T(), int64(2), current.ID)
	})

	s.Run("a type whose only pending blocks are bounded isn't active", func() {
		plan := &domain.Plan{EndsAt: s.at(21, 0, 0), Blocks: []domain.PlanBlock{
			boundedBlock(1, workType, "vital", ptr(s.at(7, 14, 0)), ptr(s.at(7, 18, 0))),
		}}
		types, next := planning.ActiveTypes(plan, layoutTypes(), s.at(7, 14, 30), s.nicosia())
		var names []string
		for _, t := range types {
			names = append(names, t.Name)
		}
		assert.Equal(s.T(), []string{"default"}, names)
		assert.False(s.T(), next)
	})
}
