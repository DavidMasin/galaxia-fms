package camera

import (
	"context"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/doglog/sync"
	"io"
)

// dogLogParts are what other packages know about DogLog: what somebody chose, what a run is called, how a film lies on its
// log, what goes up, the storage and the Cloud. This is the only place where they are put together.
type dogLogParts struct {
	settings func() dogsync.Settings
	why      func() string
	plan     func(ctx context.Context, recording doglog.Recording, asked bool) (dogsync.Plan, error)
	describe func(recording doglog.Recording, files []dogsync.Local) (dogsync.Description, error)
	// join writes one log from those of the robot's recordings that open gives. It leaves out those that it does not give.
	join func(recording doglog.Recording, to io.Writer, open func(robot string) (io.ReadCloser, error)) error
	// version is another one when join would write something else, as after somebody has marked a moment.
	version func(id string) string
	room    func(ctx context.Context, id string, bytes int64) error
	link    func(id string) string
	forget  func(id string) // A person deleted the recording: whatever was made of it to be sent goes too.
	// connect tells the rest of this program about DogLog, before anything runs.
	connect func(ctx context.Context, sender *DogLog)
	storage dogsync.Storage
	cloud   dogsync.Cloud
}

// newDogLogParts gives the parts as they are in this version: there is no page yet to connect a storage, so nothing is
// ever connected and nothing is ever sent.
func newDogLogParts(*Recorder) dogLogParts {
	return dogLogParts{
		settings: func() dogsync.Settings { return dogsync.Settings{} },
		why:      func() string { return "" },
		version:  func(string) string { return "" },
		link:     func(string) string { return "" },
		forget:   func(string) {},
		connect:  func(context.Context, *DogLog) {},
	}
}
