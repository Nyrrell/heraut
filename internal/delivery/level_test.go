package delivery

import "testing"

func TestLevelFor(t *testing.T) {
	want := map[string]map[string]Level{
		"mute":   {"silent": None, "normal": None, "urgent": None},
		"silent": {"silent": Silent, "normal": Silent, "urgent": Urgent},
		"normal": {"silent": Silent, "normal": Normal, "urgent": Urgent},
	}
	for mode, row := range want {
		for priority, level := range row {
			if got := LevelFor(priority, mode); got != level {
				t.Errorf("LevelFor(%s, %s) = %q, want %q", priority, mode, got, level)
			}
		}
	}
}
