package dbsync

import "testing"

func TestEloDeltas(t *testing.T) {
	cases := []struct {
		name    string
		players []eloPlayer
		want    map[string]float64
	}{
		{
			name:    "even match",
			players: []eloPlayer{{"a", 1000, true}, {"b", 1000, false}},
			want:    map[string]float64{"a": 16, "b": -16},
		},
		{
			name:    "favourite wins: small change",
			players: []eloPlayer{{"strong", 1400, true}, {"weak", 1000, false}},
			want:    map[string]float64{"strong": 2.9, "weak": -2.9},
		},
		{
			name:    "upset: big change",
			players: []eloPlayer{{"weak", 1000, true}, {"strong", 1400, false}},
			want:    map[string]float64{"weak": 29.1, "strong": -29.1},
		},
		{
			name: "teams use average rating",
			players: []eloPlayer{
				{"w1", 1000, true}, {"w2", 1200, true},
				{"l1", 1100, false}, {"l2", 1100, false},
			},
			want: map[string]float64{"w1": 16, "w2": 16, "l1": -16, "l2": -16},
		},
		{
			name:    "no loser: nothing changes",
			players: []eloPlayer{{"solo", 1000, true}},
			want:    map[string]float64{"solo": 0},
		},
		{
			name:    "no winner: nothing changes",
			players: []eloPlayer{{"a", 1000, false}, {"b", 1200, false}},
			want:    map[string]float64{"a": 0, "b": 0},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := eloDeltas(tc.players)
			for id, want := range tc.want {
				if got[id] != want {
					t.Fatalf("%s: got %.1f, want %.1f (all: %v)", id, got[id], want, got)
				}
			}
		})
	}
}
