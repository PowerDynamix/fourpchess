package ui

import (
	"slices"
	"testing"

	"fourpchess/internal/storage"
)

func TestReplaySearch(t *testing.T) {
	entries := []storage.ReplayEntry{
		{Path: "replays/newest.pgn4", Name: "newest.pgn4", Seats: [4]string{"Ana", "Bob", "Cara", "Élodie"}},
		{Path: "replays/opening.json", Name: "opening.json", Seats: [4]string{"Élodie"}},
		{Path: "replays/oldest.pgn4", Name: "oldest.pgn4", Seats: [4]string{"Dan"}},
	}
	state := analysisState{replayList: entries}
	tests := []struct {
		query string
		want  []storage.ReplayEntry
	}{
		{query: "  ÉLOD ", want: entries[:2]},
		{query: "PENING.J", want: entries[1:2]},
		{query: "nobody"},
		{query: "", want: entries},
		{query: "   ", want: entries},
	}
	for _, tt := range tests {
		state.replayQuery = tt.query
		state.replayListOffset = 2
		state.updateReplayMatches()
		if !slices.Equal(state.replayMatches, tt.want) {
			t.Errorf("query %q: got %v, want %v", tt.query, state.replayMatches, tt.want)
		}
		if state.replayListOffset != 0 {
			t.Errorf("query %q: scroll offset = %d, want 0", tt.query, state.replayListOffset)
		}
	}
}
