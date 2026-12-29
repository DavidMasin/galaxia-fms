package camera

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/settings"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// "Check everything" on the page "DogLog" goes the whole way that a recording goes, with a log of twelve bytes, and says
// at the first thing that does not work what a person has to do.

const (
	doglogClockOff  = 5 * time.Minute // More than this makes the runs' times wrong. doglog/storage allows for it.
	doglogCheckTime = 3 * time.Minute
	doglogCheckPath = "galaxia/setup-check/"
	doglogCheckRun  = "galaxia-setup-check-"
	studioOrigin    = "https://doglog.studio"

	studioWritesKey = "Open Studio (doglog.studio) as an admin of the team and leave it open: it writes the key by itself, and " +
		"tries again every two minutes. "
)

var errStillChecking = errors.New("A check is running. Wait until it is done.")

// An empty WPILOG file: its name, version 1.0 and no more header.
var testLog = []byte("WPILOG\x00\x01\x00\x00\x00\x00")

type doglogStep struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"` // waiting, running, ok, warning or failed.
	Says  string `json:"says,omitempty"`
	Fix   string `json:"fix,omitempty"` // What to do about it.
}

type doglogCheck struct {
	Running bool         `json:"running"`
	At      time.Time    `json:"at,omitzero"`
	OK      bool         `json:"ok"`
	Steps   []doglogStep `json:"steps"`
}

// doglogFault is what a step ends with when it did not go well.
type doglogFault struct {
	says, fix string
	goOn      bool // Not so bad that the rest makes no sense.
}

func (page *doglogPage) checking() bool {
	page.mutex.Lock()
	defer page.mutex.Unlock()
	return page.check.Running
}

func (page *doglogPage) startCheck(folder string) error {
	page.changing.Lock()
	defer page.changing.Unlock()
	chosen, err := settings.Load(folder)
	if err != nil {
		return err
	}
	if chosen.Storage.Kind == "" {
		return errors.New("There is no storage yet. Type in the bucket and its token first.")
	}
	trial := &doglogTrial{page: page, parts: page.with(), storage: chosen.Storage, id: newID()}
	page.mutex.Lock()
	defer page.mutex.Unlock()
	if page.check.Running {
		return errStillChecking
	}
	page.check = doglogCheck{Running: true, Steps: []doglogStep{}}
	steps := trial.steps()
	for _, step := range steps {
		page.check.Steps = append(page.check.Steps, doglogStep{ID: step.id, Title: step.title, State: "waiting"})
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), doglogCheckTime)
		defer cancel()
		good := trial.run(ctx, steps)
		if good {
			_, err := settings.Change(folder, func(chosen *settings.Settings) error {
				if !samePlace(chosen.Storage, trial.storage) {
					return errors.New("the storage was changed meanwhile")
				}
				chosen.CheckedAt = time.Now().UTC()
				return nil
			})
			if err != nil {
				log.Printf("The check of DogLog went well, but that could not be saved: %v", err)
				good = false
				page.show(len(steps)-1, "failed", &doglogFault{says: "It all works, but that could not be saved: " + plainDisk(err),
					fix: "Look at the disk of the recordings, then check again."})
			}
		}
		page.mutex.Lock()
		defer page.mutex.Unlock()
		page.check.Running, page.check.OK, page.check.At = false, good, time.Now().UTC()
	}()
	return nil
}

func (page *doglogPage) show(step int, state string, fault *doglogFault) {
	page.mutex.Lock()
	defer page.mutex.Unlock()
	shown := &page.check.Steps[step]
	shown.State, shown.Says, shown.Fix = state, "", ""
	if fault != nil {
		shown.Says, shown.Fix = fault.says, fault.fix
	}
}

// doglogTrial is one check.
type doglogTrial struct {
	page    *doglogPage
	parts   *DoglogParts
	storage settings.Storage
	id      string

	store    DoglogStore
	cloud    DoglogCloud
	cors     bool // Studio's website may use the bucket.
	uploaded bool
}

type doglogTrialStep struct {
	id, title string
	try       func(context.Context) *doglogFault
}

func (trial *doglogTrial) steps() []doglogTrialStep {
	steps := []doglogTrialStep{
		{"reach", "The storage answers, and the clock is right", trial.reach},
		{"cors", "Studio's website may use the bucket", trial.letStudioIn},
		{"open", "The token opens the bucket", trial.open},
		{"write", "A small file goes there and comes back", trial.write},
		{"key", "Studio has put DogLog's key into the bucket", trial.key},
		{"cloud", "DogLog's Cloud knows the key", trial.ask},
		{"run", "A test run goes to DogLog, and away again", trial.sendRun},
	}
	if trial.storage.Kind != settings.S3 {
		return steps[2:] // A folder has no address and no website.
	}
	return steps
}

func (trial *doglogTrial) run(ctx context.Context, steps []doglogTrialStep) bool {
	defer trial.tidy()
	for i, step := range steps {
		trial.page.show(i, "running", nil)
		fault := step.try(ctx)
		switch {
		case fault == nil:
			trial.page.show(i, "ok", nil)
		case fault.goOn:
			trial.page.show(i, "warning", fault)
		default:
			trial.page.show(i, "failed", fault)
			log.Printf("The check of DogLog ends at %q: %s", step.title, fault.says)
			return false
		}
	}
	return true
}

func (trial *doglogTrial) path() string { return doglogCheckPath + trial.id + "/test.wpilog" }

func (trial *doglogTrial) address() string {
	return trial.storage.Endpoint + "/" + url.PathEscape(trial.storage.Bucket) + "/" + doglogCheckPath + "cors"
}

// mayStudio asks as a browser does before it lets Studio's website send a request to the bucket.
func (trial *doglogTrial) mayStudio(ctx context.Context, method string) (bool, *http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodOptions, trial.address(), nil)
	if err != nil {
		return false, nil, err
	}
	request.Header.Set("Origin", studioOrigin)
	request.Header.Set("Access-Control-Request-Method", method)
	request.Header.Set("Access-Control-Request-Headers", "authorization,x-amz-content-sha256,x-amz-date")
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse // A storage does not send elsewhere, but a network that wants a login does.
	}}
	response, err := client.Do(request)
	if err != nil {
		return false, nil, err
	}
	_ = response.Body.Close()
	origin, methods := response.Header.Get("Access-Control-Allow-Origin"), response.Header.Get("Access-Control-Allow-Methods")
	allowed := response.StatusCode/100 == 2 && (origin == "*" || origin == studioOrigin) &&
		(methods == "*" || strings.Contains(strings.ToUpper(methods), method))
	return allowed, response, nil
}

func (trial *doglogTrial) reach(ctx context.Context) *doglogFault {
	_, response, err := trial.mayStudio(ctx, http.MethodGet)
	var certificate x509.CertificateInvalidError
	if errors.As(err, &certificate) && certificate.Reason == x509.Expired {
		return &doglogFault{says: "The connection is not safe by this computer's clock, which says " +
			time.Now().Format("2 January 2006, 15:04") + ".", fix: "Set the clock: Windows Settings, Time & language, Sync now."}
	}
	if err != nil {
		return &doglogFault{says: "The storage at " + trial.storage.Endpoint + " does not answer.",
			fix: "Look whether this computer has internet, and whether the account ID in step 4 is the one in Cloudflare."}
	}
	if response.StatusCode/100 == 3 {
		return &doglogFault{says: "Something else answered in place of the storage. Some networks do that until somebody signs in.",
			fix: "Open any website on this computer. If it asks for a login, do that first."}
	}
	if theirs, err := http.ParseTime(response.Header.Get("Date")); err == nil {
		if off := time.Since(theirs); off.Abs() > doglogClockOff {
			way := "ahead"
			if off < 0 {
				way = "behind"
			}
			return &doglogFault{goOn: true, says: fmt.Sprintf("This computer's clock is %d minutes %s, so the runs would have the "+
				"wrong time in DogLog.", int(off.Abs().Minutes()), way), fix: "Set the clock: Windows Settings, Time & language, Sync now."}
		}
	}
	return nil
}

func (trial *doglogTrial) letStudioIn(ctx context.Context) *doglogFault {
	for _, method := range []string{http.MethodGet, http.MethodPut} {
		if allowed, _, err := trial.mayStudio(ctx, method); err != nil || !allowed {
			return &doglogFault{goOn: true, says: "The bucket does not let Studio's website in. Studio's desktop app works without it.",
				fix: "Add the CORS policy of step 3 to the bucket. Cloudflare may take half a minute until it counts."}
		}
	}
	trial.cors = true
	return nil
}

// later is what to say when nothing is wrong here.
func later(who string, err error) *doglogFault {
	if errors.Is(err, ErrDoglogLater) || errors.Is(err, context.DeadlineExceeded) {
		log.Printf("%s did not answer: %v", who, err)
		return &doglogFault{says: who + " did not answer in time, or has a fault of its own.",
			fix: "Look whether this computer has internet, and check again in a few minutes."}
	}
	return nil
}

func (trial *doglogTrial) open(ctx context.Context) *doglogFault {
	store, err := trial.parts.Store(trial.storage)
	if err == nil {
		trial.store = store
		_, err = store.List(ctx, strings.TrimSuffix(doglogCheckPath, "/"))
	}
	switch fault := later("The storage", err); {
	case err == nil:
		return nil
	case fault != nil:
		return fault
	case errors.Is(err, ErrDoglogRefused):
		return &doglogFault{says: "The storage does not take this token for the bucket " + trial.storage.Bucket + ".",
			fix: "Compare the bucket's name with Cloudflare. If it is right, make a new token there: Object Read & Write, for this " +
				"bucket only. Then type it in again in step 4."}
	}
	return &doglogFault{says: "The bucket could not be opened: " + err.Error(),
		fix: "Compare the account ID and the bucket's name in step 4 with Cloudflare."}
}

func (trial *doglogTrial) write(ctx context.Context) *doglogFault {
	folder, err := os.MkdirTemp("", "galaxia-doglog-")
	if err != nil {
		return &doglogFault{says: "The small file could not be made on this computer: " + plainDisk(err), fix: "Look at its disk."}
	}
	defer os.RemoveAll(folder)
	file := filepath.Join(folder, "test.wpilog")
	if err := os.WriteFile(file, testLog, 0o600); err != nil {
		return &doglogFault{says: "The small file could not be made on this computer: " + plainDisk(err), fix: "Look at its disk."}
	}
	trial.uploaded = true // Also when only the answer got lost.
	err = trial.store.Put(ctx, trial.path(), file)
	if fault := later("The storage", err); fault != nil {
		return fault
	}
	if errors.Is(err, ErrDoglogRefused) {
		return &doglogFault{says: "The token may look into the bucket, but not write.",
			fix: "Make a new token in Cloudflare with the permission Object Read & Write, and type it in again in step 4."}
	}
	if err != nil {
		return &doglogFault{says: "The small file could not be sent: " + err.Error(), fix: "Check again."}
	}
	data, err := trial.store.Read(ctx, trial.path())
	if fault := later("The storage", err); fault != nil {
		return fault
	}
	if err != nil || !bytes.Equal(data, testLog) {
		return &doglogFault{says: "The small file went there, but did not come back as it was.", fix: "Check again. If it stays " +
			"like this, make a new token with Object Read & Write."}
	}
	return nil
}

func (trial *doglogTrial) key(ctx context.Context) *doglogFault {
	_, err := trial.store.Key(ctx)
	if fault := later("The storage", err); fault != nil {
		return fault
	}
	if errors.Is(err, ErrDoglogNoKey) {
		fix := studioWritesKey + "If it does not, look at Cloud, Storage in Studio: \"Cloud API: Off in read-only mode\" there means " +
			"that \"Use read-only access\" was on (press Replace credentials), and bucket and root folder must be the same as here."
		if trial.storage.Kind == settings.S3 && !trial.cors {
			fix = "First add the CORS policy of step 3: Studio's website cannot write the key without it. " + fix
		}
		return &doglogFault{says: "DogLog's key is not in the bucket yet (.doglog/api-key).", fix: fix}
	}
	if err != nil {
		return &doglogFault{says: "DogLog's key could not be read: " + err.Error(), fix: "Check again."}
	}
	return nil
}

// cloudFault judges an answer of DogLog's Cloud.
func cloudFault(err error) *doglogFault {
	if err == nil {
		return nil
	}
	if fault := later("DogLog's Cloud", err); fault != nil {
		return fault
	}
	if errors.Is(err, ErrDoglogRefused) || errors.Is(err, ErrDoglogNoKey) {
		return &doglogFault{says: "DogLog's Cloud does not take the key in the bucket. The key ends when somebody leaves the team or " +
			"the storage is connected anew.", fix: studioWritesKey + "Then check again."}
	}
	return &doglogFault{says: "DogLog's Cloud answered: " + err.Error(),
		fix: "Check again. If it stays like this, DogLog has changed something and Galaxia needs an update."}
}

func (trial *doglogTrial) ask(ctx context.Context) *doglogFault {
	cloud, err := trial.parts.Cloud(trial.store.Key)
	if err != nil {
		return cloudFault(err)
	}
	files, err := cloud.Files(ctx)
	if err != nil {
		return cloudFault(err)
	}
	trial.cloud = cloud
	// What a check left that was cut off. It is in nobody's way, so a failure is not this check's.
	for _, file := range files {
		if strings.HasPrefix(file.Path, doglogCheckPath) && strings.HasPrefix(file.RunKey, doglogCheckRun) {
			_ = trial.store.Remove(ctx, file.Path)
			_ = cloud.Remove(ctx, file)
		}
	}
	return nil
}

func (trial *doglogTrial) find(ctx context.Context) (DoglogFile, bool, error) {
	files, err := trial.cloud.Files(ctx)
	for _, file := range files {
		if file.Path == trial.path() {
			return file, true, nil
		}
	}
	return DoglogFile{}, false, err
}

func (trial *doglogTrial) sendRun(ctx context.Context) *doglogFault {
	adding := trial.cloud.AddLog(ctx, trial.path(), int64(len(testLog)), doglogCheckRun+trial.id)
	// With an error it may still be there, and then it has to go.
	file, there, err := trial.find(ctx)
	if adding != nil && !there {
		return cloudFault(adding)
	}
	if err != nil {
		return cloudFault(err)
	}
	if !there {
		return &doglogFault{says: "DogLog took the test run, but does not list it.", fix: "Check again."}
	}
	// The file first: Studio could find a file that belongs to no run, and list it again by itself.
	if err := trial.store.Remove(ctx, trial.path()); err == nil {
		trial.uploaded = false
	}
	removing := trial.cloud.Remove(ctx, file)
	if _, there, err = trial.find(ctx); err != nil || there {
		says := "The test run is in DogLog, but could not be taken away again."
		if removing != nil {
			says += " " + removing.Error()
		}
		return &doglogFault{says: says, fix: "Check again: that takes it away too. Or delete the run " + doglogCheckRun + trial.id +
			" in Studio under Logs."}
	}
	return nil
}

// tidy takes the small file away also when the check has ended early or took too long.
func (trial *doglogTrial) tidy() {
	if !trial.uploaded || trial.store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := trial.store.Remove(ctx, trial.path()); err != nil {
		log.Printf("The small file %s of the check is still in DogLog's storage: %v", trial.path(), err)
	}
}
