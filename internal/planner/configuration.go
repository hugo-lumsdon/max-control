package planner

import (
	"errors"
	"fmt"

	"maxcontrol/internal/cube"
)

// RestoreConfiguration replaces saved selections and presets while preserving scheduled exceptions.
// The callback commits app settings after group validation/persistence. If that
// fails, restore the old groups before releasing the planner lock. Neither step
// sends hardware commands. A rollback I/O failure is returned explicitly.
func (p *Planner) RestoreConfiguration(groups []Group, presets []Preset, commit func() error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(groups) > 1000 {
		return fmt.Errorf("at most 1000 groups can be restored")
	}
	snapshot := p.client.Snapshot()
	ids := map[string]bool{}
	for _, group := range groups {
		if group.ID == "" || len(group.ID) > 128 || ids[group.ID] || len(group.Name) < 1 || len(group.Name) > 80 {
			return fmt.Errorf("invalid or duplicate group")
		}
		ids[group.ID] = true
		if err := validateRooms(group.Rooms, snapshot); err != nil {
			return err
		}
	}
	if len(presets) > 100 {
		return fmt.Errorf("at most 100 presets can be restored")
	}
	presetIDs := map[string]bool{}
	for _, preset := range presets {
		if preset.ID == "" || len(preset.ID) > 128 || presetIDs[preset.ID] {
			return fmt.Errorf("invalid or duplicate preset")
		}
		presetIDs[preset.ID] = true
		if err := validatePreset(preset); err != nil {
			return err
		}
	}
	// Own the restored nested slices just as SavePreset does. The caller may
	// reuse its decoded import after this transaction completes.
	if presets != nil {
		owned := make([]Preset, len(presets))
		for i, preset := range presets {
			preset.Schedule = cloneSchedule(preset.Schedule)
			preset.Periods = append([]cube.Period(nil), preset.Periods...)
			preset.PointNames = clonePointNames(preset.PointNames)
			owned[i] = preset
		}
		presets = owned
	}
	ownedGroups := make([]Group, len(groups))
	for i, group := range groups {
		group.Rooms = append([]int(nil), group.Rooms...)
		ownedGroups[i] = group
	}
	groups = ownedGroups
	oldPresets := p.data.Presets
	if presets != nil {
		p.data.Presets = presets
	}
	old := p.data.Groups
	p.data.Groups = groups
	if p.data.Groups == nil {
		p.data.Groups = []Group{}
	}
	if err := p.persist(); err != nil {
		p.data.Groups = old
		p.data.Presets = oldPresets
		return err
	}
	if err := commit(); err != nil {
		p.data.Groups = old
		p.data.Presets = oldPresets
		if rollback := p.persist(); rollback != nil {
			return errors.Join(err, fmt.Errorf("cannot restore previous groups: %w", rollback))
		}
		return err
	}
	return nil
}
