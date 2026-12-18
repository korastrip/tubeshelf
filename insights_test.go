package main

import (
	"testing"
	"time"
)

func TestSummarize(t *testing.T) {
	loc := time.Local
	now := time.Date(2026, 12, 17, 20, 0, 0, 0, loc)
	day := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 0, 0, 0, loc) }
	ws := []watch{
		{At: day(15, 21), Length: 10 * time.Minute, ItemID: "a", Item: "Maths", Channel: "3b1b", Tags: []string{"maths"}},
		{At: day(16, 21), Length: 20 * time.Minute, ItemID: "a", Item: "Maths", Channel: "3b1b", Tags: []string{"maths"}},
		{At: day(16, 9), Length: 5 * time.Minute, ItemID: "b", Item: "Go", Channel: "Gopher"},
		{At: day(17, 19), Length: 30 * time.Minute, ItemID: "a", Item: "Maths", Channel: "3b1b", Tags: []string{"Maths"}},
		{At: time.Date(2026, 1, 3, 10, 0, 0, 0, loc), Length: time.Hour, ItemID: "b", Item: "Go", Channel: "Gopher"},
		{Length: time.Hour, ItemID: "b", Item: "Go", Channel: "Gopher"}, // checked before dates were kept
	}

	week := summarize(ws, nil, periodStart(periodWeek, now), now, false)
	if week.Count != 4 || week.Watched != 65*time.Minute || week.Days != 3 || week.Undated != 0 {
		t.Fatalf("week: %d checks, %v, %d days, %d undated", week.Count, week.Watched, week.Days, week.Undated)
	}
	if len(week.Buckets) != 7 || week.Buckets[6].Count != 1 || week.Buckets[5].Count != 2 || week.Buckets[0].Label != "ven." {
		t.Fatalf("week buckets: %+v", week.Buckets)
	}
	if week.Channels[0].Name != "3b1b" || week.Channels[0].Watched != time.Hour {
		t.Fatalf("top channel: %+v", week.Channels)
	}
	if len(week.Tags) != 1 || week.Tags[0].Count != 3 {
		t.Fatalf("tags, whatever their case: %+v", week.Tags)
	}
	if week.favoriteHour() != 21 || week.favoriteWeekday() != 2 { // 21 h twice; two on Wednesday the 16th
		t.Fatalf("favorite hour %d, weekday %d", week.favoriteHour(), week.favoriteWeekday())
	}
	if !sameDay(week.BusiestDay, day(16, 0)) || week.BusiestCount != 2 {
		t.Fatalf("busiest day %v (%d)", week.BusiestDay, week.BusiestCount)
	}
	if week.Streak != 3 || week.BestStreak != 3 {
		t.Fatalf("streak %d, best %d", week.Streak, week.BestStreak)
	}

	all := summarize(ws, nil, time.Time{}, now, true)
	if all.Count != 6 || all.Undated != 1 {
		t.Fatalf("all: %d checks, %d undated", all.Count, all.Undated)
	}
	if len(all.Buckets) != 12 || all.Buckets[0].Count != 1 || all.Buckets[11].Count != 4 {
		t.Fatalf("all buckets: %+v", all.Buckets)
	}

	// The day after tomorrow, the streak is over; the record stays.
	later := summarize(ws, nil, time.Time{}, now.AddDate(0, 0, 2), true)
	if later.Streak != 0 || later.BestStreak != 3 {
		t.Fatalf("later streak %d, best %d", later.Streak, later.BestStreak)
	}
}

func TestWrappedSlides(t *testing.T) {
	if n := len(wrappedSlides(insight{}, 2026)); n != 2 {
		t.Fatalf("an empty year has the intro and a word, not %d slides", n)
	}
	in := insight{Count: 3, Watched: time.Hour, Days: 2, BusiestCount: 2, Hours: [24]int{21: 3}, Weekdays: [7]int{1: 3},
		Channels: []rank{{Name: "3b1b", Count: 3}}, Items: []rank{{Name: "Maths", Count: 3}}}
	// Intro, minutes, youtubeur, item, hour, busiest day, summary.
	if n := len(wrappedSlides(in, 2026)); n != 7 {
		t.Fatalf("%d slides", n)
	}
}

func TestBigNumber(t *testing.T) {
	for n, want := range map[int]string{0: "0", 9999: "9999", 12345: "12\u202f345", 1234567: "1\u202f234\u202f567"} {
		if got := bigNumber(n); got != want {
			t.Errorf("bigNumber(%d) = %q, want %q", n, got, want)
		}
	}
}
