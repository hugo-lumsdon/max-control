package planner

import (
	"crypto/rand"
	"fmt"
	"strings"

	"maxcontrol/internal/cube"
)

// Preset is a reusable weekly draft, independent of any room or hardware command.
type Preset struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Schedule [][]cube.Period `json:"schedule"`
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
	return []Preset{
		{ID: "example-weekend", Name: "Weekend daytime", Schedule: weekend},
		{ID: "example-morning-evening", Name: "Morning and evening", Schedule: makeWeek(morning)},
		{ID: "example-daytime", Name: "Daytime", Schedule: makeWeek(day)},
	}
}

func validatePreset(preset Preset) error {
	if len(strings.TrimSpace(preset.Name)) < 1 || len(preset.Name) > 80 {
		return fmt.Errorf("use a preset name of 1–80 characters")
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
		if existing.ID != preset.ID && strings.EqualFold(existing.Name, preset.Name) {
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
	preset.Schedule = cloneSchedule(preset.Schedule)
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
	preset.Schedule = cloneSchedule(preset.Schedule)
	return preset, nil
}

func cloneSchedule(week [][]cube.Period) [][]cube.Period {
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
