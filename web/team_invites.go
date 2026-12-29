// Invites for a whole team at once: a list of names, an invite for each, and one sheet with their QR codes to print.

package web

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/model"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// A sheet is for people one knows by name, not for a whole event.
const maxTeamInvites = 60

type teamInvites struct {
	Role  model.Role `json:"role"`
	Team  int        `json:"team"`
	Names []string   `json:"names"`
	Hours int        `json:"hours"`
	Ends  string     `json:"ends"` // When their accounts stop; see fieldctl.EndTime.
}

// namedInvite is one person's, whose code is shown this once.
type namedInvite struct {
	Invite apiInvite `json:"invite"`
	Code   string    `json:"code"`
	Link   string    `json:"link"`
}

func (web *Web) addTeamInviteRoutes(mux *routeMux) {
	mux.HandleFunc("POST /api/v1/invites/team", web.apiTeamInvitesHandler)
	mux.HandleFunc("POST /setup/invites/team", web.teamInvitesPostHandler)
}

// createTeamInvites makes an invite for each name: all of them, or none.
func (web *Web) createTeamInvites(r *http.Request, request teamInvites) ([]namedInvite, error) {
	names, seen := []string{}, map[string]bool{}
	for _, name := range request.Names {
		if name = strings.TrimSpace(name); name == "" {
			continue
		}
		if key := strings.ToLower(name); seen[key] {
			return nil, fmt.Errorf("%s is on the list twice: write what tells the two apart", name)
		} else {
			seen[key] = true
		}
		names = append(names, name)
	}
	switch {
	case len(names) == 0:
		return nil, errors.New("write at least one name")
	case len(names) > maxTeamInvites:
		return nil, fmt.Errorf("that are %d names; one sheet has at most %d", len(names), maxTeamInvites)
	case request.Role.Can(model.PermAccounts) || request.Role.Can(model.PermLetIn):
		return nil, errors.New("invite an admin or a mentor alone: a sheet is seen by everybody it goes round to")
	}
	endsAt, err := fieldctl.EndTime(request.Ends, time.Now())
	if err != nil {
		return nil, err
	}
	invites, made := []namedInvite{}, []int{}
	for _, name := range names {
		invite := model.Invite{Role: request.Role, Team: request.Team, Name: name, MaxUses: 1, EndsAt: endsAt}
		code, err := web.createInvite(r, &invite, request.Hours)
		if err != nil {
			for _, id := range made {
				err = errors.Join(err, web.arena.Database.DeleteInvite(id))
			}
			return nil, err
		}
		made = append(made, invite.Id)
		invites = append(invites, namedInvite{Invite: describeInvite(&invite), Code: code, Link: web.joinLink(r, "code", code)})
	}
	return invites, nil
}

func (web *Web) apiTeamInvitesHandler(w http.ResponseWriter, r *http.Request) {
	var request teamInvites
	if !web.userMayManageAccounts(w, r) || !readApiJson(w, r, &request) {
		return
	}
	invites, err := web.createTeamInvites(r, request)
	if err != nil {
		writeAccountError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJson(w, http.StatusCreated, map[string]any{"invites": invites})
}

// teamInvitesPostHandler answers the Accounts page with the sheet itself: the codes are shown this once.
func (web *Web) teamInvitesPostHandler(w http.ResponseWriter, r *http.Request) {
	if !web.userMayManageAccounts(w, r) {
		return
	}
	request := teamInvites{
		Role: model.Role(r.PostFormValue("role")), Names: strings.Split(r.PostFormValue("names"), "\n"), Ends: r.PostFormValue("ends"),
	}
	request.Hours, _ = strconv.Atoi(r.PostFormValue("hours"))
	invites, err := web.createTeamInvites(r, request)
	if err != nil {
		web.usersError(w, r, err)
		return
	}
	template, err := web.parseFiles("templates/invite_sheet.html", "templates/base.html")
	if err != nil {
		handleWebErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	data := struct {
		*model.EventSettings
		Field      *model.FieldInfo
		Invites    []namedInvite
		First      apiInvite
		Address    string
		FieldCheck string
	}{web.arena.EventSettings, web.fieldInfo(), invites, invites[0].Invite, fieldHost(r), web.certificateWords()}
	if err = template.ExecuteTemplate(w, "base", data); err != nil {
		handleWebErr(w, err)
	}
}
