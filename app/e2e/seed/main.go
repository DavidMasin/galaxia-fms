// seed writes the simulated field's database before the FMS starts: seed <event.db>. It makes the teams itself, as
// the FMS asks The Blue Alliance about each new team, and a test must not wait for the internet.
package main

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"log"
	"os"
)

var teams = []model.Team{
	{Id: 1577, Nickname: "Steampunk"},
	{Id: 1690, Nickname: "Orbit"},
	{Id: 2630, Nickname: "Thunderbolts"},
	{Id: 3075, Nickname: "Ha-Dream Team"},
	{Id: 3316, Nickname: "D-Bug"},
	{Id: 3339, Nickname: "BumbleB"},
	{Id: 4320, Nickname: "The Joker"},
	{Id: 4590, Nickname: "GreenBlitz"},
	{Id: 5635, Nickname: "Demacia"},
	{Id: 5951, Nickname: "Makers Assemble"},
	{Id: 5987, Nickname: "Galaxia"},
	{Id: 5990, Nickname: "TRIGON"},
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("Usage: seed <event.db>")
	}
	database, err := model.OpenDatabase(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer database.Close()
	settings, err := database.GetEventSettings()
	if err != nil {
		log.Fatal(err)
	}
	settings.Name = "Simulated field"
	settings.TbaDownloadEnabled = false
	if err = database.UpdateEventSettings(settings); err != nil {
		log.Fatal(err)
	}
	for _, team := range teams {
		team.Country = "Israel"
		if err = database.CreateTeam(&team); err != nil {
			log.Fatal(err)
		}
	}
}
