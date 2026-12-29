// galaxia-join brings the computer it runs on to the field's robot, for whoever writes the robot's code (package join).
// Started by hand it puts itself on the computer, after which it runs in the background from the start of the computer
// on, and opens its page. Started again it shows that page, which can also take it off.
//
// On Windows it is a service, on Linux one of systemd's, on a Mac a launch daemon.
//
//	galaxia-join add [-field 10.0.100.5:8770] [-station KEY]   puts it on; -station is for the driver station app
//	galaxia-join remove
//	galaxia-join run [-folder ...] [-field ...]                what the installed one does
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/join"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	flags := flag.NewFlagSet("galaxia-join "+command, flag.ExitOnError)
	field := flags.String("field", "", "The field app's address, when it is not the usual one")
	station := flags.String("station", "", "The key of the driver station app on this computer")
	folder := flags.String("folder", dataFolder(), "Where the program keeps its key")
	if len(os.Args) > 2 {
		_ = flags.Parse(os.Args[2:])
	}
	if *field != "" {
		if _, _, err := net.SplitHostPort(*field); err != nil {
			*field = net.JoinHostPort(*field, "8770")
		}
	}
	var err error
	switch command {
	case "":
		err = interactive()
	case "add":
		err = add(*field, *station)
	case "change":
		err = change()
	case "remove":
		err = remove()
	case "run":
		err = serve(*folder, *field)
	default:
		err = fmt.Errorf("%q is not add, remove or run", command)
	}
	if err != nil {
		tell(err)
		os.Exit(1)
	}
}

// runUntilStopped is the program itself, with its page.
func runUntilStopped(ctx context.Context, folder, field string) error {
	computer, err := join.New(folder, field, join.NewAddresses())
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	server := &http.Server{Addr: join.PageAddress, Handler: computer.Page(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		for ctx.Err() == nil {
			if err := server.ListenAndServe(); errors.Is(err, http.ErrServerClosed) {
				return
			} else {
				// Another program has the port. The rest works without the page.
				log.Printf("The page: %v", err)
			}
			time.Sleep(5 * time.Second)
		}
	}()
	computer.Run(ctx)
	stop()
	// The page that asked for the end gets its answer first.
	closing, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err = server.Shutdown(closing); err != nil {
		err = server.Close()
	}
	if computer.Left() {
		return errors.Join(err, takeSelfOff(folder))
	}
	return err
}

func runInForeground(folder, field string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runUntilStopped(ctx, folder, field)
}

// pageAnswers says whether the program runs on this computer.
func pageAnswers() bool {
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{Proxy: nil}}
	response, err := client.Get("http://" + join.PageAddress + "/api/status")
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}

func waitForPage(limit time.Duration) bool {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		if pageAnswers() {
			return true
		}
	}
	return false
}
