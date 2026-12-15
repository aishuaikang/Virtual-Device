package engine

import "testing"

func TestDefenseModuleStatusNames(t *testing.T) {
	for _, running := range []bool{false, true} {
		e := New()
		if running {
			e.runs["analysis"] = &session{snapshot: connectionCount(func() int { return 0 })}
		}
		counts := make(map[string]int)
		for _, module := range e.GetStatus().Modules {
			counts[module.Name]++
		}
		for _, name := range []string{"directional_defense", "omnidirectional_defense", "directional_narrowband_defense"} {
			if counts[name] != 1 {
				t.Errorf("running=%v: expected one status for %s, got %d", running, name, counts[name])
			}
		}
	}
}
