package planner

import (
	"crypto/rand"
	"fmt"
	"strings"

	"maxcontrol/internal/cube"
)

// Preset is a day template or a named full week; neither sends hardware commands.
// Missing Kind is a legacy weekly preset and remains readable without conversion.
type Preset struct {
	// PointNames are application metadata in period order, never Cube payloads.
	PointNames [][]string      `json:"pointNames,omitempty"`
	Kind       string          `json:"kind,omitempty"`
	Periods    []cube.Period   `json:"periods,omitempty"`
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Schedule   [][]cube.Period `json:"schedule,omitempty"`
}

// defaultPresets seed new/older installations; explicit saved empty lists stay empty.
// These examples are never applied automatically. Wire order is Saturday first.
func defaultPresets() []Preset {
	day := []cube.Period{{Until: 420, Temperature: 16}, {Until: 1320, Temperature: 21}, {Until: 1440, Temperature: 16}}
	morning := []cube.Period{{Until: 360, Temperature: 16}, {Until: 540, Temperature: 21}, {Until: 1020, Temperature: 16}, {Until: 1320, Temperature: 21}, {Until: 1440, Temperature: 16}}
	makeWeek := func(periods []cube.Period) [][]cube.Period {
		week := make([][]cube.Period, 7)
		for i := range week {
			week[i] = append([]cube.Period{}, periods...)
		}
		return week
	}
	weekend := makeWeek([]cube.Period{{Until: 1440, Temperature: 16}})
	weekend[0] = append([]cube.Period{}, day...)
	weekend[1] = append([]cube.Period{}, day...)
	return append([]Preset{
		{ID: "example-weekend", Name: "Weekend daytime", Schedule: weekend},
		{ID: "example-morning-evening", Name: "Morning and evening", Schedule: makeWeek(morning)},
		{ID: "example-daytime", Name: "Daytime", Schedule: makeWeek(day)},
	}, defaultDayPresets()...)
}

func defaultDayPresets() []Preset {
	return []Preset{
		{ID: "day-morning-evening", Kind: "day", Name: "Morning & evening", Periods: []cube.Period{{Until: 360, Temperature: 16}, {Until: 540, Temperature: 21}, {Until: 1020, Temperature: 16}, {Until: 1320, Temperature: 21}, {Until: 1440, Temperature: 16}}},
		{ID: "day-daytime", Kind: "day", Name: "Daytime", Periods: []cube.Period{{Until: 420, Temperature: 16}, {Until: 1320, Temperature: 21}, {Until: 1440, Temperature: 16}}},
		{ID: "day-away", Kind: "day", Name: "Away", Periods: []cube.Period{{Until: 1440, Temperature: 16}}},
	}
}
func presetKind(preset Preset) string {
	if preset.Kind == "" {
		return "week"
	}
	return preset.Kind
}

func validatePreset(preset Preset) error {
	if len(preset.PointNames) > 0 {
		week := preset.Schedule
		if preset.Kind == "day" {
			week = [][]cube.Period{preset.Periods}
		}
		if len(preset.PointNames) != len(week) {
			return fmt.Errorf("point names must match the schedule days")
		}
		for day, names := range preset.PointNames {
			if len(names) != 0 && len(names) != len(week[day]) {
				return fmt.Errorf("point names must match the day periods")
			}
			seen := map[string]bool{}
			for _, name := range names {
				key := strings.ToLower(strings.TrimSpace(name))
				if len(name) > 80 {
					return fmt.Errorf("point names must be at most 80 characters")
				}
				if key != "" && seen[key] {
					return fmt.Errorf("point names must be unique within each day")
				}
				seen[key] = true
			}
		}
	}

	if len(strings.TrimSpace(preset.Name)) < 1 || len(preset.Name) > 80 {
		return fmt.Errorf("use a preset name of 1–80 characters")
	}
	if preset.Kind == "day" {
		if len(preset.Schedule) != 0 {
			return fmt.Errorf("a day preset cannot contain a week")
		}
		return cube.ValidateDay(preset.Periods)
	}
	if presetKind(preset) != "week" || len(preset.Periods) != 0 {
		return fmt.Errorf("choose a day preset or a weekly schedule")
	}
	if len(preset.Schedule) != 7 {
		return fmt.Errorf("a preset needs seven days")
	}
	for _, day := range preset.Schedule {
		if err := cube.ValidateDay(day); err != nil {
			return err
		}
	}
	return nil
}

// SavePreset persists a copy so later caller edits cannot alter saved programmes.
func (p *Planner) SavePreset(preset Preset) (Preset, error) {
	preset.Name = strings.TrimSpace(preset.Name)
	if err := validatePreset(preset); err != nil {
		return preset, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, existing := range p.data.Presets {
		if existing.ID != preset.ID && presetKind(existing) == presetKind(preset) && strings.EqualFold(existing.Name, preset.Name) {
			return preset, fmt.Errorf("a preset with this name already exists; choose another name or update it")
		}
	}
	old := p.data.Presets
	next := append([]Preset{}, old...)
	if preset.ID == "" {
		if len(next) >= 100 {
			return preset, fmt.Errorf("at most 100 presets can be saved")
		}
		preset.ID = rand.Text()
		next = append(next, preset)
	} else {
		found := false
		for i := range next {
			if next[i].ID == preset.ID {
				next[i] = preset
				found = true
				break
			}
		}
		if !found {
			return preset, fmt.Errorf("unknown preset")
		}
	}
	preset.PointNames = clonePointNames(preset.PointNames)
	preset.Schedule = cloneSchedule(preset.Schedule)
	preset.Periods = append([]cube.Period(nil), preset.Periods...)
	for i := range next {
		if next[i].ID == preset.ID {
			next[i] = preset
		}
	}
	p.data.Presets = next
	if err := p.persist(); err != nil {
		p.data.Presets = old
		return preset, err
	}
	// Do not return aliases into the planner's protected state either.
	preset.PointNames = clonePointNames(preset.PointNames)
	preset.Schedule = cloneSchedule(preset.Schedule)
	preset.Periods = append([]cube.Period(nil), preset.Periods...)
	return preset, nil
}

func cloneSchedule(week [][]cube.Period) [][]cube.Period {
	if week == nil {
		return nil
	}
	result := make([][]cube.Period, len(week))
	for i, day := range week {
		result[i] = append([]cube.Period{}, day...)
	}
	return result
}

// DeletePreset removes a saved draft; it does not change any room programme.
func (p *Planner) DeletePreset(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	old := p.data.Presets
	next := []Preset{}
	found := false
	for _, preset := range old {
		if preset.ID == id {
			found = true
		} else {
			next = append(next, preset)
		}
	}
	if !found {
		return fmt.Errorf("unknown preset")
	}
	p.data.Presets = next
	if err := p.persist(); err != nil {
		p.data.Presets = old
		return err
	}
	return nil
}

// Copy nested labels so callers cannot mutate a persisted template through aliases.
func clonePointNames(names [][]string) [][]string {
	if names == nil {
		return nil
	}
	result := make([][]string, len(names))
	for day := range names {
		result[day] = append([]string(nil), names[day]...)
	}
	return result
}
