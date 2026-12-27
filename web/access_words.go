// What an account can do, said in words, for the page Who can reach what.

package web

import (
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"slices"
	"strings"
	"time"
)

// personCan says what an account can do. The names of the permissions are already what somebody can do.
func personCan(user *model.User, signInRequired bool, now time.Time) string {
	switch {
	case user.Pending:
		return "Asked for an account, and can do nothing with it until you answer."
	case user.Disabled:
		return "Cannot sign in: the account is turned off."
	case user.Ended(now):
		return "Cannot sign in: the account ended on " + user.EndsAt.Local().Format("January 2, 15:04") + "."
	}
	able, may := []string{}, user.Permissions()
	for _, info := range model.Permissions {
		if !info.Id.Asked() || !slices.Contains(may, info.Id) {
			continue
		}
		words := strings.ToLower(info.Name[:1]) + info.Name[1:]
		switch {
		case info.Id == model.PermView:
			words = "watch"
		case info.Id == model.PermRobot && user.Role == model.RoleTeam:
			words = "reach their own robot"
		}
		able = append(able, words)
	}
	said := "Can do everything"
	if user.Role != model.RoleAdmin {
		if said = "Can do nothing"; len(able) > 0 {
			said = "Can " + fieldctl.JoinWords(able)
		}
	}
	if !user.EndsAt.IsZero() {
		said += ", until " + user.EndsAt.Local().Format("January 2, 15:04")
	}
	said += "."
	if !signInRequired {
		said += " So can everybody else at the moment: Galaxia's pages ask nobody to sign in."
	}
	return said
}
