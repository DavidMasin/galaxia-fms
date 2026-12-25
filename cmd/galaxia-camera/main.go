// galaxia-camera sends still pictures of the field from a USB camera to one computer, which keeps the newest ones in
// a folder. See field-devices/camera/README.md.
//
//	galaxia-camera receive -folder C:\Users\Field\Documents\field-cameras
//	galaxia-camera send -to 10.0.100.20 -name field-pc
//	galaxia-camera list
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/camera"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	log.SetFlags(log.Ltime)
	if len(os.Args) < 2 {
		usage()
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	switch os.Args[1] {
	case "receive":
		err = receive(ctx, os.Args[2:])
	case "send":
		err = send(ctx, os.Args[2:])
	case "list":
		var ffmpeg string
		if ffmpeg, err = findFFmpeg(); err == nil {
			for _, device := range camera.Devices(ffmpeg) {
				fmt.Printf("%s\n    %s\n", device.Name, device.ID)
			}
		}
	default:
		usage()
	}
	if err != nil {
		log.Fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: galaxia-camera receive|send|list [options]   (-h after a command shows its options)")
	os.Exit(2)
}

func receive(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("receive", flag.ExitOnError)
	folder := flags.String("folder", "field-cameras", "where the pictures go")
	port := flags.Int("port", camera.DefaultPort, "port to listen on")
	_ = flags.Parse(arguments)

	// The port first: a second copy must not empty the folder that the first one is filling.
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(*port))
	if err != nil {
		return fmt.Errorf("is it already running? %w", err)
	}
	receiver, err := camera.NewReceiver(*folder)
	if err != nil {
		return err
	}
	server := &http.Server{Handler: receiver, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second}
	go receiver.Run(ctx.Done())
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	log.Printf("Waiting for cameras. See them on this computer at http://localhost:%d", *port)
	log.Printf("Pictures are in %s. Ctrl+C stops and deletes them.", *folder)
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	receiver.Clear()
	return nil
}

func send(ctx context.Context, arguments []string) error {
	flags := flag.NewFlagSet("send", flag.ExitOnError)
	to := flags.String("to", "", "address of the computer that receives, such as 10.0.100.20")
	name := flags.String("name", "", "what to call this camera: small letters, digits and dashes")
	device := flags.String("camera", "", "which camera, by a part of its name (see list); asks when there are several")
	rate := flags.Float64("rate", 10, "pictures a second, 0.1 to 30")
	_ = flags.Parse(arguments)
	if *to == "" || !camera.ValidName(*name) {
		return errors.New("-to and -name are needed; a name is 1-30 small letters, digits and dashes")
	}
	if *rate < 0.1 || *rate > 30 {
		return errors.New("-rate is 0.1 to 30")
	}
	address := *to
	if _, _, err := net.SplitHostPort(address); err != nil {
		address = net.JoinHostPort(address, strconv.Itoa(camera.DefaultPort))
	}
	ffmpeg, err := findFFmpeg()
	if err != nil {
		return err
	}
	chosen, err := chooseCamera(ctx, ffmpeg, *device)
	if err != nil {
		return err
	}
	log.Printf("Using the camera %q", chosen.Name)
	sender := camera.Sender{Name: *name, Server: address, FFmpeg: ffmpeg, Device: chosen.ID, Rate: *rate}
	sender.Run(ctx)
	return nil
}

func chooseCamera(ctx context.Context, ffmpeg, wanted string) (camera.Device, error) {
	said := false
	for {
		found := []camera.Device{}
		for _, device := range camera.Devices(ffmpeg) {
			if strings.Contains(strings.ToLower(device.Name+" "+device.ID), strings.ToLower(wanted)) {
				found = append(found, device)
			}
		}
		if len(found) == 1 {
			return found[0], nil
		}
		if len(found) > 1 {
			return ask(found)
		}
		if !said {
			log.Print("No camera found. Plug it in; this keeps looking.")
			said = true
		}
		select {
		case <-ctx.Done():
			return camera.Device{}, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

func ask(devices []camera.Device) (camera.Device, error) {
	fmt.Println("Which camera looks at the field?")
	for i, device := range devices {
		fmt.Printf("  %d  %s\n", i+1, device.Name)
	}
	input := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("Number: ")
		if !input.Scan() {
			return camera.Device{}, errors.New("there are several cameras: choose one with -camera")
		}
		number, err := strconv.Atoi(strings.TrimSpace(input.Text()))
		if err == nil && number >= 1 && number <= len(devices) {
			return devices[number-1], nil
		}
	}
}

// findFFmpeg looks beside this program first, where the ready-made folder has it.
func findFFmpeg() (string, error) {
	name := "ffmpeg"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if self, err := os.Executable(); err == nil {
		beside := filepath.Join(filepath.Dir(self), name)
		if _, err := os.Stat(beside); err == nil {
			return beside, nil
		}
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return "", errors.New("ffmpeg is missing: put it beside this program, or install it")
	}
	return path, nil
}
