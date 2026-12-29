package runs

import "github.com/DavidMasin/galaxia-fms/doglog"

// What DogLog's Cloud knows, and what can be asked of it, as package doglog has it.
type (
	Kind       = doglog.Kind
	Details    = doglog.Details
	RunRef     = doglog.RunRef
	FileRef    = doglog.FileRef
	Change     = doglog.Change
	Add        = doglog.Add
	Update     = doglog.Update
	SetDetails = doglog.SetDetails
	Assign     = doglog.Assign
	Remove     = doglog.Remove
	CloudRun   = doglog.Run
	CloudFile  = doglog.File
	Listing    = doglog.Listing
)

const (
	Log   = doglog.Log
	Video = doglog.Video
)

// StartAt writes a moment for Details.Start.
var StartAt = doglog.StartAt
