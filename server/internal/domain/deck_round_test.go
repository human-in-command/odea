package domain

import (
	"testing"
	"time"
)

func TestDeckRoundRemarks(t *testing.T) {
	t.Parallel()
	base := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return base.Add(time.Duration(m) * time.Minute) }
	gesture := at(10)
	later := at(20)
	cases := []struct {
		name    string
		remarks []BlockRemark
		last    *time.Time
		want    []int64
	}{
		{name: "no remark", remarks: nil, last: &gesture, want: []int64{}},
		{name: "no gesture: every remark", remarks: []BlockRemark{{ID: 1, At: at(1)}, {ID: 2, At: at(30)}}, last: nil, want: []int64{1, 2}},
		{name: "remarks before the gesture stay out", remarks: []BlockRemark{{ID: 1, At: at(5)}, {ID: 2, At: at(15)}}, last: &gesture, want: []int64{2}},
		{name: "a remark at the gesture instant stays out", remarks: []BlockRemark{{ID: 1, At: gesture}}, last: &gesture, want: []int64{}},
		{name: "consecutive gestures: the last one sets the round", remarks: []BlockRemark{{ID: 1, At: at(5)}, {ID: 2, At: at(15)}, {ID: 3, At: at(25)}}, last: &later, want: []int64{3}},
		{name: "order is kept", remarks: []BlockRemark{{ID: 4, At: at(12)}, {ID: 5, At: at(11)}}, last: &gesture, want: []int64{4, 5}},
	}
	for _, tc := range cases {
		got := DeckRoundRemarks(tc.remarks, tc.last)
		if len(got) != len(tc.want) {
			t.Fatalf("%s: got %d remarks, want %d", tc.name, len(got), len(tc.want))
		}
		for i, rm := range got {
			if rm.ID != tc.want[i] {
				t.Fatalf("%s: remark %d is %d, want %d", tc.name, i, rm.ID, tc.want[i])
			}
		}
	}
}
