// galaxia-stream makes a live programme of the field cameras with OBS Studio. See docs/live-stream.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/stream"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.Ltime)
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	path, err := stream.ConfigPath()
	if err != nil {
		return err
	}
	byHand := stream.ByHand()
	settings := flag.String("settings", path, "the file with the settings")
	flag.Parse()

	// The port first: a second copy must not take OBS away from the first one.
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", stream.DefaultPort))
	if err != nil {
		if byHand && stream.Answers() {
			return stream.OpenPage() // It runs, started by the camera program; the person wants its page.
		}
		return fmt.Errorf("is it already running? %w", err)
	}
	studio, err := stream.NewStudio(*settings)
	if err != nil {
		log.Printf("%v. Going on with what could be read.", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Handler: studio.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	finished := make(chan struct{})
	go func() {
		studio.Run(ctx)
		close(finished)
	}()
	log.Printf("The live stream's page is at http://localhost:%d on this computer.", stream.DefaultPort)
	if byHand {
		log.Print("Closing this window ends the program. A stream goes on in OBS.")
		if err := stream.OpenPage(); err != nil {
			log.Printf("Could not open the page: %v", err)
		}
	}
	err = server.Serve(listener)
	stop()
	<-finished
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
