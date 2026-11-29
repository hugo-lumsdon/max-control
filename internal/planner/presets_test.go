package planner

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"maxcontrol/internal/cube"
)

func TestPresetCopiesAndRollbackOwnTheirState(t *testing.T) {
	dir := t.TempDir()
	client := cube.New("unused", dir, true)
	p, err := New(dir, client)
	if err != nil {
		t.Fatal(err)
	}
	original := p.Snapshot()
	preset := original.Presets[0]
	preset.ID = ""
	preset.Name = "Custom"
	saved, err := p.SavePreset(preset)
	if err != nil {
		t.Fatal(err)
	}
	preset.Schedule[0][0].Temperature = 29
	saved.Schedule[0][0].Temperature = 28
	if p.Snapshot().Presets[6].Schedule[0][0].Temperature != 16 {
		t.Fatal("caller aliased saved preset")
	}
	saved = p.Snapshot().Presets[6]
	saved.Name = "Updated"
	saved.Schedule[0][0].Temperature = 18
	if _, err = p.SavePreset(saved); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot().Presets[6].Name != "Updated" {
		t.Fatal("update failed")
	}
	before := p.Snapshot()
	if err = p.RestoreConfiguration([]Group{}, []Preset{}, func() error { return errors.New("settings failed") }); err == nil {
		t.Fatal("expected commit failure")
	}
	if !reflect.DeepEqual(before, p.Snapshot()) {
		t.Fatal("failed settings commit left restored presets")
	}
	reopened, err := New(dir, client)
	if err != nil || !reflect.DeepEqual(before, reopened.Snapshot()) {
		t.Fatal("rollback did not persist", err)
	}
	if err = p.DeletePreset(saved.ID); err != nil {
		t.Fatal(err)
	}
	if err = p.DeletePreset(saved.ID); err == nil {
		t.Fatal("deleted unknown preset")
	}
}

func TestPresetMigrationAndExplicitEmpty(t *testing.T) {
	dir := t.TempDir()
	client := cube.New("unused", dir, true)
	path := filepath.Join(dir, "planner.json")
	if err := os.WriteFile(path, []byte(`{"groups":[],"exceptions":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := New(dir, client)
	if err != nil || len(p.Snapshot().Presets) != 6 {
		t.Fatal("older installation missing examples", err)
	}
	for _, preset := range p.Snapshot().Presets {
		if err = p.DeletePreset(preset.ID); err != nil {
			t.Fatal(err)
		}
	}
	reopened, err := New(dir, client)
	if err != nil || len(reopened.Snapshot().Presets) != 0 {
		t.Fatal("deleted examples came back", err)
	}
}

func TestPresetWriteFailuresAndInvalidImportsAreNonMutating(t *testing.T) {
	dir := t.TempDir()
	client := cube.New("unused", dir, true)
	p, _ := New(dir, client)
	original := p.Snapshot()
	preset := original.Presets[0]
	preset.ID = ""
	preset.Name = "Custom"
	if err := os.Mkdir(filepath.Join(dir, "planner.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := p.SavePreset(preset); err == nil {
		t.Fatal("accepted failed persistence")
	}
	if err := p.DeletePreset(original.Presets[0].ID); err == nil {
		t.Fatal("ignored delete persistence failure")
	}
	if !reflect.DeepEqual(original, p.Snapshot()) {
		t.Fatal("I/O failure mutated planner")
	}
	invalid := original.Presets[0]
	invalid.Schedule = nil
	called := false
	if err := p.RestoreConfiguration(nil, []Preset{invalid}, func() error { called = true; return nil }); err == nil || called {
		t.Fatal("invalid import reached settings commit")
	}
	if !reflect.DeepEqual(original, p.Snapshot()) {
		t.Fatal("invalid import mutated planner")
	}
}

func TestDayPresetsOwnPeriodsAndValidateShape(t *testing.T) {
	dir := t.TempDir()
	p, _ := New(dir, cube.New("", dir, true))
	preset := Preset{Kind: "day", Name: "Custom day", Periods: []cube.Period{{Until: 1440, Temperature: 20}}}
	saved, err := p.SavePreset(preset)
	if err != nil {
		t.Fatal(err)
	}
	preset.Periods[0].Temperature = 25
	saved.Periods[0].Temperature = 26
	snapshot := p.Snapshot()
	if snapshot.Presets[len(snapshot.Presets)-1].Periods[0].Temperature != 20 {
		t.Fatal("day template aliases caller")
	}
	for _, invalid := range []Preset{{Kind: "day", Name: "Invalid", Schedule: [][]cube.Period{{{Until: 1440, Temperature: 20}}}}, {Kind: "day", Name: "Invalid", Periods: []cube.Period{{Until: 100, Temperature: 20}}}, {Kind: "other", Name: "Invalid"}} {
		if _, err = p.SavePreset(invalid); err == nil {
			t.Fatal("accepted invalid preset", invalid)
		}
	}
}

func TestLegacyWeeklyLibraryAddsDayTemplatesOnlyOnce(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "planner.json")
	old := `{"groups":[],"exceptions":[],"presets":[{"id":"custom","name":"My old week","schedule":[[{"until":1440,"temperature":18}],[{"until":1440,"temperature":18}],[{"until":1440,"temperature":18}],[{"until":1440,"temperature":18}],[{"until":1440,"temperature":18}],[{"until":1440,"temperature":18}],[{"until":1440,"temperature":18}]]}]}`
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := New(dir, cube.New("", dir, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Snapshot().Presets) != 4 || p.Snapshot().Presets[0].Name != "My old week" {
		t.Fatal("lost legacy programme")
	}
	reopened, err := New(dir, cube.New("", dir, true))
	if err != nil || len(reopened.Snapshot().Presets) != 4 {
		t.Fatal("day examples duplicated", err)
	}
}
