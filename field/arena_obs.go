// The arena's part in driving OBS: the Director (see the obs package) follows the match on the event bus by itself;
// the arena gives it the settings and tells it what the audience display shows.

package field

import (
	"github.com/DavidMasin/galaxia-fms/model"
	"github.com/DavidMasin/galaxia-fms/obs"
)

// ObsSettings takes what the OBS Director needs from the event settings.
func ObsSettings(settings *model.EventSettings) obs.Settings {
	return obs.Settings{
		Enabled:        settings.ObsEnabled,
		Address:        settings.ObsAddress,
		Password:       settings.ObsPassword,
		RecordMatches:  settings.ObsRecordMatches,
		RecordAfterSec: settings.ObsRecordAfterSec,
		PreMatchScene:  settings.ObsPreMatchScene,
		MatchScene:     settings.ObsMatchScene,
		ResultsScene:   settings.ObsResultsScene,
		EventName:      settings.Name,
	}
}
