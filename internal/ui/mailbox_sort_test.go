package ui

import (
	"testing"
	"time"

	"github.com/e14tech/hammail/internal/mailstore"
)

func TestSortMailboxRowsDateAndSize(t *testing.T) {
	early := time.Date(2026, 1, 2, 15, 4, 0, 0, time.UTC)
	late := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	msgs := []mailstore.Summary{
		{MID: "B", Size: 12 * 1024, Date: late, Subject: "twelve"},
		{MID: "A", Size: 1536, Date: early, Subject: "one-five"},
		{MID: "C", Size: 512, Date: early, Subject: "bytes"},
	}

	bySize := append([]mailstore.Summary(nil), msgs...)
	sortMailboxRows(bySize, mailColSize, false, false)
	if bySize[0].Size != 512 || bySize[1].Size != 1536 || bySize[2].Size != 12*1024 {
		t.Fatalf("size order = %d %d %d", bySize[0].Size, bySize[1].Size, bySize[2].Size)
	}

	byDate := append([]mailstore.Summary(nil), msgs...)
	sortMailboxRows(byDate, mailColDate, false, false)
	if !byDate[0].Date.Equal(early) || !byDate[2].Date.Equal(late) {
		t.Fatalf("date order = %v %v %v", byDate[0].Date, byDate[1].Date, byDate[2].Date)
	}

	byDateDesc := append([]mailstore.Summary(nil), msgs...)
	sortMailboxRows(byDateDesc, mailColDate, true, false)
	if !byDateDesc[0].Date.Equal(late) {
		t.Fatalf("newest first = %v", byDateDesc[0].Date)
	}
}
