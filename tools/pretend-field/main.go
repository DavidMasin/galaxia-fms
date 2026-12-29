// pretend-field is a practice field that is not there, for writing robot code at home. It runs beside the WPILib
// simulator, publishes the topics that Galaxia publishes to a real robot (docs/programming.md), and shows a page with the
// sensors to click and the lamps that the code switches.
//
//	go run ./tools/pretend-field
//
// It only ever connects to a program on this same computer. A real robot must not take clicks for sensors.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/desktop"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

func main() {
	folder, _ := os.UserConfigDir()
	robot := flag.String("robot", "localhost:5810", "the simulated robot program, on this computer")
	page := flag.String("page", "8790", "the port of the page")
	file := flag.String("file", filepath.Join(folder, "Galaxia", "pretend-field.json"),
		"keeps the sensors and stopwatches; put it into the robot project to share them with the team")
	noWindow := flag.Bool("no-window", false, "do not open the page")
	flag.Parse()
	if err := run(*robot, *page, *file, *noWindow); err != nil {
		log.Fatal(err)
	}
}

func run(robot, port, file string, noWindow bool) error {
	address, err := thisComputer(robot)
	if err != nil {
		return err
	}
	field, err := NewField(file)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return fmt.Errorf("the page cannot be served, perhaps because a pretend field runs already: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Handler: field.Page(), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	go field.Run(ctx, address)
	url := "http://" + listener.Addr().String()
	log.Printf("The pretend field is at %s. Start the robot simulation. Ctrl+C stops the field.", url)
	if !noWindow {
		if _, err = desktop.Open(desktop.Options{Title: "Pretend field", URL: url, Width: 1000, Height: 800}); err != nil {
			log.Printf("Open the page yourself: %v", err)
		}
	}
	if err = server.Serve(listener); errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// thisComputer makes sure that an address is one of this computer's own, and returns it with its port.
func thisComputer(robot string) (string, error) {
	host, port, err := net.SplitHostPort(robot)
	if err != nil {
		host, port = robot, "5810"
	}
	// By number, so that no name can lead elsewhere.
	numbers := map[string]string{"localhost": "127.0.0.1", "127.0.0.1": "127.0.0.1", "::1": "::1"}
	if !slices.Contains([]string{"localhost", "127.0.0.1", "::1"}, host) {
		return "", fmt.Errorf("the pretend field is only for a robot program on this computer, not for %s: "+
			"a robot must not take clicks for the sensors of a field", host)
	}
	return net.JoinHostPort(numbers[host], port), nil
}
