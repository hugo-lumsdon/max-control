package httpapi

import (
	"encoding/json"
	"fmt"
	"maxcontrol/internal/cube"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"maxcontrol/internal/planner"
)

func TestPresetsExamplesCRUDAndRestartWithoutHardwareWrites(t *testing.T) {
	h, c, dir := apiFixture(t)
	initial := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
	if len(initial.Presets) != 6 {
		t.Fatal("missing shipped examples")
	}
	example := initial.Presets[0]
	if example.Name != "Weekend daytime" || example.Schedule[0][1].Temperature != 21 || len(example.Schedule[2]) != 1 {
		t.Fatal("incorrect weekend example")
	}
	example.ID = ""
	example.Name = "Working from home"
	saved := decodeResponse[planner.Preset](t, call(t, h, "POST", "/api/presets", example, 200))
	saved.Schedule[2][0].Temperature = 20
	saved.Name = "My weekdays"
	updated := decodeResponse[planner.Preset](t, call(t, h, "POST", "/api/presets", saved, 200))
	reopened, err := planner.New(dir, c)
	if err != nil || !reflect.DeepEqual(reopened.Snapshot().Presets[6], updated) {
		t.Fatal("preset not persisted", err)
	}
	if len(c.Snapshot().Operations) != 0 {
		t.Fatal("saving preset queued a hardware command")
	}
	call(t, h, "DELETE", "/api/presets/"+saved.ID, nil, 200)
	call(t, h, "DELETE", "/api/presets/"+saved.ID, nil, 400)
	current := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
	if !reflect.DeepEqual(current.Presets, initial.Presets) {
		t.Fatal("delete affected other presets")
	}
}

func TestInvalidPresetsAndPersistenceFailurePreserveSavedDrafts(t *testing.T) {
	h, _, dir := apiFixture(t)
	initial := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
	for _, edit := range []func(*planner.Preset){
		func(p *planner.Preset) { p.Name = "" },
		func(p *planner.Preset) { p.Schedule = p.Schedule[:6] },
		func(p *planner.Preset) { p.Schedule[0] = nil },
		func(p *planner.Preset) { p.ID = "missing" },
		func(p *planner.Preset) { p.Name = initial.Presets[0].Name },
	} {
		preset := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200)).Presets[0]
		preset.ID = ""
		preset.Name = "Custom"
		edit(&preset)
		call(t, h, "POST", "/api/presets", preset, 400)
	}
	if err := os.Mkdir(filepath.Join(dir, "planner.json"), 0700); err != nil {
		t.Fatal(err)
	}
	preset := initial.Presets[0]
	preset.ID = ""
	preset.Name = "Cannot save"
	call(t, h, "POST", "/api/presets", preset, 400)
	current := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
	if !reflect.DeepEqual(initial, current) {
		t.Fatal("failed save changed planner")
	}
}

func TestConfigurationPresetsRestoreAndExplicitEmptySurviveRestart(t *testing.T) {
	h, c, dir := apiFixture(t)
	config := decodeResponse[configuration](t, call(t, h, "GET", "/api/backup", nil, 200))
	original := config.Presets
	config.Presets = []planner.Preset{}
	call(t, h, "POST", "/api/backup", config, 200)
	reopened, err := planner.New(dir, c)
	if err != nil || len(reopened.Snapshot().Presets) != 0 {
		t.Fatal("explicit empty presets were re-seeded", err)
	}
	config.Presets = original
	config.Presets[0].Schedule[0] = nil
	call(t, h, "POST", "/api/backup", config, 400)
	current := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
	if len(current.Presets) != 0 {
		t.Fatal("invalid preset import mutated configuration")
	}
}

// A full label library must be importable after exporting it. The bound still
// rejects unbounded request bodies, but accounts for the maximum valid metadata.
func TestMaximumNamedPresetLibraryRoundTripsConfiguration(t *testing.T) {
	h, _, _ := apiFixture(t)
	config := decodeResponse[configuration](t, call(t, h, "GET", "/api/backup", nil, 200))
	config.Presets = make([]planner.Preset, 100)
	for i := range config.Presets {
		preset := planner.Preset{ID: fmt.Sprintf("week-%d", i), Name: fmt.Sprintf("Week %d", i), Kind: "week", Schedule: make([][]cube.Period, 7), PointNames: make([][]string, 7)}
		for day := 0; day < 7; day++ {
			for point := 0; point < 13; point++ {
				until := (point + 1) * 60
				if point == 12 {
					until = 1440
				}
				preset.Schedule[day] = append(preset.Schedule[day], cube.Period{Until: until, Temperature: 20})
				preset.PointNames[day] = append(preset.PointNames[day], fmt.Sprintf("%02d", point)+strings.Repeat("&", 78))
			}
		}
		config.Presets[i] = preset
	}
	encoded, _ := json.Marshal(config)
	if len(encoded) <= 1024*1024 {
		t.Fatal("fixture does not cover the previous import limit")
	}
	call(t, h, "POST", "/api/backup", config, 200)
	exported := decodeResponse[configuration](t, call(t, h, "GET", "/api/backup", nil, 200))
	call(t, h, "POST", "/api/backup", exported, 200)
	if !reflect.DeepEqual(exported.Presets, config.Presets) {
		t.Fatal("labels changed in export")
	}
}
