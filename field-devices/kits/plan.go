// A plan: the kit a person chose, with their changes, worked out into settings, a drawing and a shopping list.

package kits

import (
	"fmt"
	"math"
	"slices"
)

// PartKind describes a kind of part to somebody who puts their own device together.
type PartKind struct {
	Type       string  `json:"type"`
	Title      string  `json:"title"`
	About      string  `json:"about"`
	MaxN       int     `json:"maxN,omitempty"`
	DevKitOnly bool    `json:"devkitOnly,omitempty"`
	Fresh      KitPart `json:"fresh"` // A new part of the kind, without its id and pins.
}

// PartKinds returns every kind of part, inputs first.
func PartKinds() []PartKind {
	order := []string{
		"button", "counter", "stop", "distance", "scale", "tag", "lamp", "strip", "matrix", "digits", "relay", "servo",
		"battery",
	}
	kinds := make([]PartKind, 0, len(order))
	for _, name := range order {
		kind := partTypes[name]
		fresh := KitPart{Part: kind.fresh, Via: kind.via}
		fresh.Type = name
		kinds = append(kinds, PartKind{
			Type: name, Title: kind.title, About: kind.about, MaxN: kind.maxN, DevKitOnly: kind.devkitOnly, Fresh: fresh,
		})
	}
	return kinds
}

// Plan is everything needed to build a device.
type Plan struct {
	Parts   []KitPart `json:"parts"` // With their pins.
	Config  Config    `json:"config"`
	Wiring  string    `json:"wiring"` // An SVG picture.
	Buy     []Item    `json:"buy"`
	Total   float64   `json:"total"`
	Problem string    `json:"problem,omitempty"` // What has to change before a board takes it.
}

// MakePlan works out a kit with these parts on a board. Parts without a pin get one. The settings that say where the
// device stands and how it reaches the FMS come from wanted.
func (kit *Kit) MakePlan(wanted Config, parts []KitPart) Plan {
	config := wanted
	config.Kind = kit.ID
	config.Parts = nil
	plan := Plan{Parts: slices.Clone(parts)}
	var placed []Part
	for _, part := range parts {
		if part.Pin != 0 {
			placed = append(placed, part.Part)
		}
	}
	for i := range plan.Parts {
		part := &plan.Parts[i]
		kind, ok := partTypes[part.Type]
		if !ok {
			plan.Problem = fmt.Sprintf("there is no part of the type %q", part.Type)
			return plan
		}
		if part.Pin == 0 {
			pins, err := FreePins(config.Board, placed, part.Type)
			if err != nil {
				plan.Problem = part.Name + ": " + err.Error()
				return plan
			}
			part.Pin = pins[0]
			if kind.pins > 1 {
				part.Pin2 = pins[1]
			}
			placed = append(placed, part.Part)
		}
		config.Parts = append(config.Parts, part.Part)
	}
	plan.Config = config
	if err := config.Check(); err != nil {
		plan.Problem = err.Error()
	}
	plan.Wiring = Wiring(kit, config.Board, plan.Parts)
	plan.Buy = ShoppingList(kit, config.Board, plan.Parts)
	for _, item := range plan.Buy {
		plan.Total += item.Price * float64(item.Count)
	}
	plan.Total = math.Round(plan.Total)
	return plan
}
