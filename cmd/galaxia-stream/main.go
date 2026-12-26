// galaxia-stream makes a live programme of the field cameras with OBS Studio. See docs/live-stream.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/stream"
	"io"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	kept := isPipe(os.Stdin)
	if kept {
		// The camera program started this one, and asks it to end by closing its input.
		go func() {
			_, _ = io.Copy(io.Discard, os.Stdin)
			stop()
		}()
	}
	// The port first: a second copy must not take OBS away from the first one.
	address := fmt.Sprintf("127.0.0.1:%d", stream.DefaultPort)
	listener, err := net.Listen("tcp", address)
	if err != nil && stream.Answers() {
		if byHand {
			return stream.OpenPage() // The person wants the page of the one that runs.
		}
		if kept {
			log.Print("Somebody started this program by hand. Waiting until that one ends.")
			listener, err = waitForPort(ctx, address)
		}
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("could not open the page's port: %w", err)
	}
	studio, err := stream.NewStudio(*settings)
	if err != nil {
		log.Printf("%v. Going on with what could be read.", err)
	}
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

func isPipe(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeNamedPipe != 0
}

func waitForPort(ctx context.Context, address string) (net.Listener, error) {
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
		if listener, err := net.Listen("tcp", address); err == nil {
			return listener, nil
		}
	}
}
