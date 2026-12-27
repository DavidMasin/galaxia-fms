// galaxia-device-setup makes an ESP32 board one of the ready-made field devices. See field-devices/kits/README.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits/setup"
	"log"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"
)

func main() {
	log.SetFlags(log.Ltime)
	port := flag.Int("port", setup.DefaultPort, "the port of the page")
	noWindow := flag.Bool("no-window", false, "do not open the page in a browser")
	flag.Parse()
	if err := run(*port, !*noWindow); err != nil {
		log.Fatal(err)
	}
}

func run(port int, show bool) error {
	page := fmt.Sprintf("http://localhost:%d", port)
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		client := http.Client{Timeout: 2 * time.Second}
		if answer, askErr := client.Get(page + "/api/load"); askErr == nil {
			_ = answer.Body.Close()
			if answer.StatusCode == http.StatusOK && show {
				return openPage(page) // It runs already, and the person wants its page.
			}
		}
		return fmt.Errorf("could not open the page's port: %w", err)
	}
	page = fmt.Sprintf("http://localhost:%d", listener.Addr().(*net.TCPAddr).Port)
	boards := setup.New()
	defer boards.Close()
	log.Printf("Setting up field devices at %s. Closing this window ends it.", page)
	if show {
		if err := openPage(page); err != nil {
			log.Printf("Could not open the page (%v). Open %s yourself.", err, page)
		}
	}
	server := &http.Server{Handler: boards.Handler(), ReadHeaderTimeout: 10 * time.Second}
	if err = server.Serve(listener); errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func openPage(page string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", page).Start()
	case "darwin":
		return exec.Command("open", page).Start()
	default:
		return exec.Command("xdg-open", page).Start()
	}
}
