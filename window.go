package main

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/update"
	bbolterrors "go.etcd.io/bbolt/errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const windowTitle = "Galaxia FMS"

// prepareWindow is for a start on Windows that shows Galaxia FMS in a window of its own, and says whether this start
// should carry on. A second start brings the first one's window up instead. The console window that Windows opens
// for a double-click is closed and the log goes to galaxia-fms.log beside the database; started from a Command
// Prompt, the log stays there. Away from Windows, or without WebView2, nothing changes and the pages are opened in a
// browser as always.
func prepareWindow(port int, dbPath string) bool {
	if !desktop.NativeAvailable() {
		return true
	}
	if listener, err := net.Listen("tcp", fmt.Sprintf(":%d", port)); err != nil {
		if installation, _ := update.Find(); installation != nil {
			if stranger := installation.Stranger("fms"); stranger != nil {
				// Its window would pass for this one's, with the teams and matches of another folder.
				desktop.Say(windowTitle, "A Galaxia FMS that was copied by hand runs from\n"+stranger.Folder+
					"\n\nIt has the matches of that folder, not the installed ones. When no match is running, close "+
					"its window and start Galaxia FMS again.")
				return false
			}
		}
		if desktop.ShowExisting(windowTitle) {
			return false
		}
	} else {
		listener.Close()
	}
	if desktop.LeaveConsole() {
		path := filepath.Join(filepath.Dir(dbPath), "galaxia-fms.log")
		if file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			log.SetOutput(io.MultiWriter(file))
		}
	}
	return true
}

// openWindow opens the window once the web interface answers; closing the window closes Galaxia FMS.
func openWindow(port int, arena *field.Arena) {
	if !desktop.NativeAvailable() {
		return
	}
	url := fmt.Sprintf("http://localhost:%d/", port)
	client := &http.Client{Timeout: time.Second}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		if response, err := client.Get(url); err == nil {
			response.Body.Close()
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	window, err := desktop.Open(desktop.Options{Title: windowTitle, URL: url, Width: 1440, Height: 900,
		CloseQuestion: func() string { return closeQuestion(arena.MatchState) }})
	if err != nil || !window.Native() {
		return
	}
	<-window.Done()
	log.Printf("The window was closed; closing")
	arena.Devices.SwitchOffToClose()
	os.Exit(0)
}

func closeQuestion(state field.MatchState) string {
	question := "Close Galaxia FMS?\n\nEvery tablet, display and driver station connected to it loses it until you " +
		"start it again."
	if state == field.Countdown || state == field.InMatch {
		question = "A match is running. Closing Galaxia FMS now stops it.\n\n" + question
	}
	return question
}

// sayCannotStart tells, for a start by double-click whose log nobody sees, why the event did not open and what to do.
func sayCannotStart(dbPath string, err error) {
	desktop.Say(windowTitle, cannotStart(dbPath, err))
}

func cannotStart(dbPath string, err error) string {
	if path, absErr := filepath.Abs(dbPath); absErr == nil {
		dbPath = path
	}
	text := "Galaxia FMS cannot start:\n" + err.Error() + "\n\nThe event is in " + dbPath + "\n\n"
	if errors.Is(err, bbolterrors.ErrTimeout) {
		return text + "Another program uses it. Is Galaxia FMS running already?"
	}
	var copies string
	for _, name := range []string{filepath.Join("db", "backups"), "before updates"} {
		folder := filepath.Join(filepath.Dir(dbPath), name)
		if entries, readErr := os.ReadDir(folder); readErr == nil && len(entries) > 0 {
			copies += "\n" + folder
		}
	}
	if copies == "" {
		return text + "If that file is damaged: press OK, then rename it, do not delete it. Galaxia FMS then starts with an empty event."
	}
	return text + "If that file is damaged: press OK, then rename it, do not delete it, and put the newest earlier one in its place with " +
		"the name " + filepath.Base(dbPath) + ". Earlier ones are in:" + copies
}
