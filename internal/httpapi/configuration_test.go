package httpapi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"maxcontrol/internal/cube"
	"maxcontrol/internal/planner"
)

func TestConfigurationRoundTripOnlyRestoresSettingsAndGroups(t *testing.T) {
	h, client, dir := apiFixture(t)
	call(t, h, "POST", "/api/groups", map[string]any{"name": "Downstairs", "rooms": []int{1, 2}}, 200)
	exported := call(t, h, "GET", "/api/backup", nil, 200)
	config := decodeResponse[configuration](t, exported)
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(exported.Body.Bytes(), &fields)
	if len(fields) != 4 || fields["version"] == nil || fields["settings"] == nil || fields["groups"] == nil {
		t.Fatal("export includes non-configuration data", fields)
	}
	if config.Settings.CubeSerial != client.Snapshot().Serial {
		t.Fatal("unbound export")
	}
	call(t, h, "DELETE", "/api/groups/"+config.Groups[0].ID, nil, 200)
	config.Settings.TimezoneOverride = "UTC"
	before := client.Snapshot().Operations
	call(t, h, "POST", "/api/backup", config, 200)
	if !reflect.DeepEqual(before, client.Snapshot().Operations) {
		t.Fatal("restore enqueued a command")
	}
	reopened := cube.New("", dir, true)
	plan, err := planner.New(dir, reopened)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plan.Snapshot().Groups, config.Groups) || reopened.Configuration().TimezoneOverride != "UTC" {
		t.Fatal("configuration did not survive restart")
	}
}

func TestConfigurationRejectsInvalidImportsWithoutChangingGroups(t *testing.T) {
	for _, change := range []struct {
		name string
		edit func(*configuration)
	}{
		{"version", func(c *configuration) { c.Version = 2 }},
		{"foreign cube", func(c *configuration) { c.Settings.CubeSerial = "JEQ9999999" }},
		{"timezone", func(c *configuration) { c.Settings.TimezoneOverride = "Unknown/Zone" }},
		{"connection", func(c *configuration) { c.Settings.ConnectionMode = "invalid" }},
		{"room", func(c *configuration) { c.Groups[0].Rooms = []int{999} }},
		{"duplicate group", func(c *configuration) { c.Groups = append(c.Groups, c.Groups[0]) }},
	} {
		t.Run(change.name, func(t *testing.T) {
			h, client, _ := apiFixture(t)
			old := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
			settings := client.Configuration()
			config := configuration{Version: 1, Settings: settings, Groups: []planner.Group{{ID: "restore-test", Name: "Restored", Rooms: []int{1}}}}
			change.edit(&config)
			call(t, h, "POST", "/api/backup", config, 400)
			got := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
			if !reflect.DeepEqual(old, got) || !reflect.DeepEqual(settings, client.Configuration()) {
				t.Fatal("invalid import changed configuration")
			}
		})
	}
}

func TestConfigurationSettingsFailureRollsBackGroups(t *testing.T) {
	h, client, dir := apiFixture(t)
	old := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
	// A directory at the settings filename forces atomic replacement to fail.
	if err := os.Mkdir(filepath.Join(dir, "settings.json"), 0700); err != nil {
		t.Fatal(err)
	}
	config := configuration{Version: 1, Settings: client.Configuration(), Groups: []planner.Group{{ID: "new", Name: "New", Rooms: []int{1}}}}
	call(t, h, "POST", "/api/backup", config, 400)
	got := decodeResponse[planner.Data](t, call(t, h, "GET", "/api/planner", nil, 200))
	if !reflect.DeepEqual(old, got) {
		t.Fatal("failed settings write left imported groups")
	}
	reopened, err := planner.New(dir, client)
	if err != nil || !reflect.DeepEqual(old, reopened.Snapshot()) {
		t.Fatal("rollback was not persisted", err)
	}
}
