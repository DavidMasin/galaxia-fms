// The ready-made field devices, as the add guide and the phone app show them.

package web

import (
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"net/http"
)

// deviceKit is a ready-made device for somebody who chooses one. Its id is the kind its board sends in its manifest.
type deviceKit struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Group      string          `json:"group"`
	Summary    string          `json:"summary"`
	Place      string          `json:"place"`  // station, alliance or field; empty for anywhere.
	Boards     []string        `json:"boards"` // The best one first.
	Volts      int             `json:"volts"`  // The supply it needs besides the board's own; 0 for none.
	Amps       int             `json:"amps"`
	Parts      []deviceKitPart `json:"parts"`
	Notes      []string        `json:"notes"` // What to look out for.
	WithoutFms string          `json:"withoutFms"`
}

type deviceKitPart struct {
	Name     string `json:"name"`
	Optional bool   `json:"optional"`
}

func deviceKits() []deviceKit {
	list := []deviceKit{}
	for _, kit := range kits.All() {
		view := deviceKit{
			ID: kit.ID, Title: kit.Title, Group: kit.Group, Summary: kit.Summary, Place: kit.Place,
			Boards: append([]string{}, kit.Boards...), Volts: kit.Volts, Amps: kit.Amps, Parts: []deviceKitPart{},
			Notes: append([]string{}, kit.Build...), WithoutFms: kit.WithoutFMS,
		}
		for _, part := range kit.Parts {
			view.Parts = append(view.Parts, deviceKitPart{Name: part.Name, Optional: part.Optional})
		}
		list = append(list, view)
	}
	return list
}

func (web *Web) deviceKitsHandler(w http.ResponseWriter, r *http.Request) {
	writeJson(w, http.StatusOK, map[string]any{"kits": deviceKits()})
}
