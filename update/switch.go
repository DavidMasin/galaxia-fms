package update

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// planFile holds the change of version that galaxia-setup is to make.
const planFile = "switch.json"

// Plan is a change of version: what the program with the Update button leaves for galaxia-setup before it closes.
type Plan struct {
	To string `json:"to"`
	// Programs are the ones that ran, in the order they are started again.
	Programs []Running `json:"programs"`
	// Restore is the copy of the data to put back, by its folder's name: the one from before the update that is
	// undone. Without it the data stays as it is.
	Restore string `json:"restore,omitempty"`
}

// Running is a program that ran and is to run again.
type Running struct {
	Name string   `json:"name"` // field, fms or ds
	Args []string `json:"args,omitempty"`
	// Url is where it answers on this computer, which is how it is known to be closed, and to run.
	Url string `json:"url"`
}

var (
	closeWait  = 30 * time.Second
	startWait  = 90 * time.Second // The first start of a new program can wait long for a virus scanner.
	steadyTime = 4 * time.Second
)

// keptBackups is how many copies of the data from before an update are kept.
const keptBackups = 5

// copyTime is how the name of a copy begins.
const copyTime = "2006-01-02 15-04-05"

// WritePlan leaves a plan for galaxia-setup.
func (installation *Installation) WritePlan(plan Plan) error {
	data, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(installation.root, planFile), data)
}

// ReadPlan takes the plan away and returns it, so that it is carried out once.
func (installation *Installation) ReadPlan() (Plan, error) {
	path := filepath.Join(installation.root, planFile)
	var plan Plan
	data, err := os.ReadFile(path)
	if err != nil {
		return plan, err
	}
	if err = json.Unmarshal(data, &plan); err != nil {
		return plan, err
	}
	return plan, os.Remove(path)
}

// Switch changes the version in use. The programs have been told to close. In order:
//
//  1. Wait until they are closed. If one stays, start what closed and leave everything as it was.
//  2. Copy the settings and the database to a folder of their own, and put an older copy back if that was asked for.
//  3. Put the new version in installed.json. This is the one moment at which the version changes.
//  4. Start the programs that ran, and watch that they answer and stay.
//  5. If one does not, close them, put the version and the data from before back and start that.
//
// Ended at any moment, by a power cut say, it leaves one whole version in use, which starts as always: the one from
// before until step 3, and the new one after it.
// It returns how it went, which is also kept in installed.json for the program to show.
func (installation *Installation) Switch(plan Plan) *Result {
	from := installation.Current
	result := &Result{From: from, To: plan.To, At: time.Now()}
	finish := func(ok bool, format string, values ...any) *Result {
		result.Ok, result.Message = ok, fmt.Sprintf(format, values...)
		installation.Last = result
		if err := installation.Save(); err != nil {
			log.Printf("%s could not be written: %v", stateFile, err)
		}
		log.Print(result.Message)
		return result
	}
	reopen := func() {
		for _, program := range plan.Programs {
			if answers(program.Url) {
				continue
			}
			if _, err := installation.Start(program.Name, program.Args...); err != nil {
				log.Printf("%s does not start: %v", program.Name, err)
			}
		}
	}
	if err := installation.Verify(plan.To); err != nil {
		reopen()
		return finish(false, "Nothing was changed: %v.", err)
	}
	for _, program := range plan.Programs {
		if !waitFor(closeWait, func() bool { return !answers(program.Url) }) {
			reopen()
			return finish(false, "Nothing was changed: %s did not close.", title(program.Name))
		}
	}
	atStep("closed")
	kept, err := installation.backUp(plan.To, plan.Restore)
	if err != nil {
		reopen()
		return finish(false, "Nothing was changed: the copy of your data could not be made (%v).", err)
	}
	atStep("copied")
	// putBack undoes what happened to the data since. It is seconds old: nobody has worked with it.
	putBack := func() {
		if err := installation.restore(kept); err != nil {
			log.Printf("The data from before could not be put back (%v); it is in %s", err,
				filepath.Join(installation.backupsFolder(), kept))
		}
	}
	if plan.Restore != "" {
		if err := installation.restore(plan.Restore); err != nil {
			putBack()
			reopen()
			return finish(false, "Nothing was changed: the data from before the update could not be put back (%v).", err)
		}
		atStep("restored")
	}

	before := installation.Previous
	installation.Previous, installation.Current = from, plan.To
	installation.Last = nil
	if err := installation.Save(); err != nil {
		installation.Previous, installation.Current = before, from
		putBack()
		reopen()
		return finish(false, "Nothing was changed: %v.", err)
	}
	atStep("saved")
	if err := installation.startAndWatch(plan.Programs); err != nil {
		log.Printf("Version %s: %v; going back to %s", plan.To, err, from)
		installation.Previous, installation.Current = before, from
		if saveErr := installation.Save(); saveErr != nil {
			return finish(false, "Version %s does not work here (%v), and %s could not be put back (%v).",
				plan.To, err, from, saveErr)
		}
		putBack()
		if again := installation.startAndWatch(plan.Programs); again != nil {
			return finish(false, "Version %s does not work here (%v). Version %s is back but does not start "+
				"either (%v). A copy of your data from before is in %s.", plan.To, err, from, again,
				installation.backupsFolder())
		}
		return finish(false, "Version %s does not work here, so version %s is back: %v.", plan.To, from, err)
	}
	result = finish(true, "Version %s is in use.", plan.To)
	installation.prune()
	return result
}

// startAndWatch starts programs and returns once all of them answer and have stayed for a moment. Otherwise it ends
// the ones it started.
func (installation *Installation) startAndWatch(running []Running) error {
	installation.watching = true
	defer func() { installation.watching = false }()
	var started []*Process
	fail := func(err error) error {
		for _, process := range started {
			process.kill()
		}
		return err
	}
	for _, program := range running {
		process, err := installation.Start(program.Name, program.Args...)
		if err != nil {
			return fail(fmt.Errorf("%s does not start: %w", title(program.Name), err))
		}
		started = append(started, process)
		answered := waitFor(startWait, func() bool { return !process.running() || answers(program.Url) })
		if !process.running() {
			return fail(fmt.Errorf("%s closed as it started", title(program.Name)))
		}
		if !answered {
			return fail(fmt.Errorf("%s does not answer", title(program.Name)))
		}
	}
	if len(running) > 0 {
		time.Sleep(steadyTime)
	}
	for i, process := range started {
		if !process.running() || !answers(running[i].Url) {
			return fail(fmt.Errorf("%s closed soon after it started", title(running[i].Name)))
		}
	}
	return nil
}

func title(name string) string {
	switch name {
	case "fms":
		return "Galaxia FMS"
	case "ds":
		return "Galaxia Driver Station"
	}
	return "Galaxia Field"
}

func waitFor(most time.Duration, done func() bool) bool {
	for deadline := time.Now().Add(most); ; {
		if done() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// local is for questions to programs on this computer, which never go through a proxy. The pages of these programs
// redirect to a login, which is an answer too.
var local = &http.Client{
	Timeout: 3 * time.Second, Transport: &http.Transport{DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func answers(address string) bool {
	response, err := local.Get(address)
	if err != nil {
		var failure *url.Error
		// A program that is too busy to answer is there all the same.
		return errors.As(err, &failure) && failure.Timeout()
	}
	response.Body.Close()
	return true
}

func (installation *Installation) backupsFolder() string {
	return filepath.Join(installation.Data, "before updates")
}

// atStep is called at each step of a switch, for a test that ends it there.
var atStep = func(string) {}

// backUp copies the databases and settings, which lie at the top of the data folder, and returns the copy's name. The
// oldest copies go, but not the one that is about to be put back.
func (installation *Installation) backUp(to, wanted string) (string, error) {
	entries, err := os.ReadDir(installation.Data)
	if err != nil {
		return "", err
	}
	name := time.Now().Format(copyTime) + " to " + to
	folder := filepath.Join(installation.backupsFolder(), name)
	if err = os.MkdirAll(folder, 0o700); err != nil {
		return "", err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && IsData(entry.Name()) {
			if err = copyFile(filepath.Join(installation.Data, entry.Name()), filepath.Join(folder, entry.Name())); err != nil {
				_ = os.RemoveAll(folder) // Half a copy is not to be put back later.
				return "", err
			}
		}
	}
	// The names begin with the time.
	if old, err := os.ReadDir(installation.backupsFolder()); err == nil {
		for i := 0; i < len(old)-keptBackups; i++ {
			if old[i].Name() == wanted {
				continue
			}
			_ = os.RemoveAll(filepath.Join(installation.backupsFolder(), old[i].Name()))
		}
	}
	return name, nil
}

// restore puts a copy of the data back. All of it is written beside the data first, so that a full disk or a copy that
// does not read changes nothing.
func (installation *Installation) restore(name string) error {
	folder := filepath.Join(installation.backupsFolder(), name)
	if name == "" || name != filepath.Base(name) {
		return errors.New("there is no such copy")
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	const beside = ".putback"
	var names []string
	defer func() {
		for _, name := range names {
			_ = os.Remove(filepath.Join(installation.Data, name+beside))
		}
	}()
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !IsData(entry.Name()) {
			continue
		}
		target := filepath.Join(installation.Data, entry.Name()+beside)
		_ = os.Remove(target)
		names = append(names, entry.Name())
		if err = copyFile(filepath.Join(folder, entry.Name()), target); err != nil {
			return err
		}
	}
	for _, name := range names {
		if err = rename(filepath.Join(installation.Data, name+beside), filepath.Join(installation.Data, name)); err != nil {
			return err
		}
	}
	return nil
}

// beforeUpdate is the copy of the data from before the change to the version in use, and when it was made, or "".
func (installation *Installation) beforeUpdate() (string, time.Time) {
	entries, _ := os.ReadDir(installation.backupsFolder())
	for _, entry := range slices.Backward(entries) {
		at, to, ok := strings.Cut(entry.Name(), " to ")
		if made, err := time.ParseInLocation(copyTime, at, time.Local); ok && err == nil && to == installation.Current {
			return entry.Name(), made
		}
	}
	return "", time.Time{}
}

// IsData says whether a file at the top of a folder with Galaxia in it is data or settings by its name.
func IsData(name string) bool {
	if strings.Contains(strings.ToLower(name), ".state.") {
		return true // The field app's own records, such as galaxia-field.state.network.
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".db", ".yaml", ".yml", ".state", ".pem", ".json":
		return name != releaseFile
	}
	return false
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err == nil {
		err = out.Sync() // The programs are changed right after this, and the power can go right after that.
	}
	return errors.Join(err, out.Close())
}

// CloseFms asks Galaxia FMS on this computer to close. It refuses while a match is counted down, played or not
// committed, and from its yes on it starts none.
func CloseFms(ctx context.Context, address, token string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(address, "/")+"/setup/field/close",
		nil)
	if err != nil {
		return err
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := local.Do(request)
	if err != nil {
		return fmt.Errorf("Galaxia FMS does not answer: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return nil
	}
	var problem struct {
		Error string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&problem)
	if problem.Error == "" {
		problem.Error = fmt.Sprintf("Galaxia FMS does not let the field app close it (%s): close its window, and "+
			"update again", response.Status)
	}
	return errors.New(problem.Error)
}

// Answers says whether the program runs.
func (running Running) Answers() bool {
	return answers(running.Url)
}
