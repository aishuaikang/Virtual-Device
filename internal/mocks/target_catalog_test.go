package mocks

import (
	"slices"
	"strings"
	"testing"

	"virtual-device-ui/internal/config"

	"github.com/brianvoe/gofakeit/v7"
)

func TestProductCatalogIsStableAndDistinct(t *testing.T) {
	want := append(GetAllDJIModels(), GetAllAutelModels()...)
	slices.Sort(want)
	want = slices.Compact(want)
	got := GetAllModels()
	if !slices.Equal(got, want) || len(got) == 0 || slices.Contains(got, "") {
		t.Fatalf("unexpected product catalog: %q", got)
	}
	got[0] = "mutated"
	if !slices.Equal(GetAllModels(), want) {
		t.Fatal("caller changed product catalog")
	}
}

func TestRandomSignalsUseCatalog(t *testing.T) {
	g := &signalGenerator{deviceGenerator: &deviceGenerator{faker: gofakeit.New(1)}}
	signals := config.DetectionSignalTypes()
	seen := map[string]bool{}
	for range 2000 {
		name := g.generateDetectionModel(0)
		if name == "" || !slices.Contains(signals, name) {
			t.Fatalf("unexpected generated signal %q", name)
		}
		seen[name] = true
	}
	if len(seen) != len(signals) {
		t.Fatalf("unreachable signals: generated %d of %d", len(seen), len(signals))
	}
}

func TestDetectionUsesConfiguredSignal(t *testing.T) {
	for _, test := range []struct{ signal, product, want string }{
		{"DJI_OC123 20M", "Mini 3 Pro", "DJI_OC123 20M"},
		{"Custom Signal + 1", "Air 3", ""},
		{"", "Datalink_type3", "Datalink"},
		{"", "PAL Analog", "PAL Analog"},
		{"", "Air 2S", ""},
		{"", "Custom Product", ""},
	} {
		t.Run(test.product, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.PredefinedDrones = []config.PredefinedDrone{{Model: test.product, SignalType: test.signal}}
			g := NewDetectionDataGenerator(cfg, 1)
			label := g.DroneSnapshots(1)[0].Model
			if test.want == "" {
				if !slices.Contains(config.DetectionSignalTypes(), label) {
					t.Fatalf("product leaked into signal label: %q", label)
				}
			} else if label != test.want {
				t.Fatalf("initial signal=%q, want %q", label, test.want)
			}
			packet := g.GenerateDetectionData(1, nil)
			if !strings.Contains(packet.String(), "model="+label+",") || g.DroneSnapshots(1)[0].Model != label {
				t.Fatalf("displayed signal %q differs from the simulated report %s", label, packet)
			}
		})
	}
}

func TestAnalysisKeepsProductNameAndControlPermissions(t *testing.T) {
	for _, test := range []struct {
		model, protocol string
	}{
		{"Mini 3 Pro", "DID"},
		{"Air 2S", "DID"},
		{"Mini 3 Pro", "RID"},
		{"Custom Product", "RID"},
	} {
		t.Run(test.model+" "+test.protocol, func(t *testing.T) {
			cfg := config.DefaultConfig()
			cfg.Analysis.EmptyPacketProbability = 0
			cfg.PredefinedDrones = []config.PredefinedDrone{{Model: test.model, SignalType: "LORA", Type: test.protocol}}
			g := NewMockDataGenerator(cfg, 1)
			for range 5 {
				row := g.DroneSnapshots(1)[0]
				canonical := config.CanonicalModel(test.model)
				if !slices.Contains(GetAllModels(), row.Model) || (canonical != "" && row.Model != canonical) || row.Protocol != test.protocol || row.Position == nil {
					t.Fatalf("unexpected product or permissions: %+v", row)
				}
				if found, err := g.SetDroneFlight(row.ID, 90, nil, true); !found || err != nil {
					t.Fatalf("changed control permissions: found=%v err=%v", found, err)
				}
				packet := g.GenerateAnalysisData(1)
				if !strings.Contains(packet.String(), row.Model) || g.DroneSnapshots(1)[0].Model != row.Model {
					t.Fatalf("product %q does not match packet %q", row.Model, packet)
				}
			}
		})
	}
}

func TestAnalysisUsesCatalogAndSelectedProtocolAcrossRefresh(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Analysis.EmptyPacketProbability = 0
	cfg.PredefinedDrones = []config.PredefinedDrone{
		{Serial: "duplicate", Model: "Air 2S", Type: "DID"},
		{Serial: "duplicate", Model: "EVO II", Type: "RID"},
		{Serial: "duplicate", Model: "Mini 3 Pro", Type: "DID"},
		{Model: "Datalink", Type: "AUTO"},
		{Model: "Custom Product", Type: "RID"},
		{},
	}
	const count = 30
	g := newMockDataGenerator(cfg, count)
	catalog := GetAllModels()
	initial := g.DroneSnapshots(1)
	for i, want := range []string{"DID", "RID", "DID"} {
		if initial[i].Protocol != want || initial[i].Model != config.CanonicalModel(cfg.PredefinedDrones[i].Model) {
			t.Fatalf("unexpected model or protocol for preset %d: %+v", i, initial[i])
		}
	}
	for round := range 5 {
		before := g.DroneSnapshots(1)
		for i, row := range before {
			if !slices.Contains(catalog, row.Model) || row.BandwidthMHz != 0 || row.Position == nil ||
				(row.Protocol != "DID" && row.Protocol != "RID") {
				t.Fatalf("non-catalog target at round %d: %+v", round, row)
			}
			if i < len(cfg.PredefinedDrones) && (row.ID != initial[i].ID || row.Model != initial[i].Model) {
				t.Fatalf("preset changed after refresh: %+v -> %+v", initial[i], row)
			}
		}
		for range count {
			// Capture the next target before the final report shuffles the order.
			i := g.droneOrder[g.droneIndex]
			packet := g.GenerateAnalysisData(1)
			sample := analysisDroneSample(packet)
			if sample.model != before[i].Model || sample.protocol != before[i].Protocol {
				t.Fatalf("target %+v generated another target's report: %+v", before[i], sample)
			}
			field := "model=" + sample.model + ","
			if !strings.Contains(packet.String(), field) {
				t.Fatalf("missing %q in report %s", field, packet)
			}
		}
		for i, row := range g.DroneSnapshots(1) {
			if row.Model != before[i].Model || row.Protocol != before[i].Protocol || row.SampleAt == "" {
				t.Fatalf("report changed model or protocol: %+v -> %+v", before[i], row)
			}
		}
		g.RefreshRandomDrones()
	}
}
