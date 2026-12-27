package main

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/update"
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
