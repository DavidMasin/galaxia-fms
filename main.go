// Copyright 2014 Team 254. All Rights Reserved.
// Author: pat@patfairbank.com (Patrick Fairbank)

package main

import (
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/devicecli"
	"github.com/DavidMasin/galaxia-fms/field"
	"github.com/DavidMasin/galaxia-fms/gamecli"
	"github.com/DavidMasin/galaxia-fms/network"
	"github.com/DavidMasin/galaxia-fms/update"
	"github.com/DavidMasin/galaxia-fms/web"
	"log"
	"os"
	"runtime/debug"
)

const defaultEventDbPath = "./event.db"
const defaultHttpPort = 8080

// Main entry point for the application.
func main() {
	// "galaxia-fms game ..." works on game definition files and never starts the field.
	if len(os.Args) > 1 && os.Args[1] == "game" {
		os.Exit(gamecli.Run(os.Args[2:], os.Stdout, os.Stderr))
	}
	// "galaxia-fms device ..." pretends to be a field device of a running FMS, from a terminal.
	if len(os.Args) > 1 && os.Args[1] == "device" {
		os.Exit(devicecli.Run(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}

	if update.HandOver("fms") {
		return
	}

	flag.BoolVar(&network.DevMode, "dev", false, "Bind driver station listeners to all IP addresses for development")
	flag.StringVar(
		&network.ServerIpAddress, "server-ip", network.DefaultServerIpAddress,
		"IP address the driver station listeners bind to (ignored with -dev)",
	)
	simulateAccessPoint := flag.Bool(
		"simulate-access-point", false, "Use a pretend field access point inside the FMS, for the simulated field",
	)
	httpPort := flag.Int("port", defaultHttpPort, "Port the web interface is served on")
	eventDbPath := flag.String("db", defaultEventDbPath, "Path of the event database file")
	dataDir := flag.String("data", "", "Folder for the database, games, logs and backups, apart from the program's "+
		"own files (default: the working folder, or the data folder of an installed Galaxia)")
	noWindow := flag.Bool("no-window", false, "Do not open the app window on Windows")
	forgetAccounts := flag.Bool(
		"forget-accounts", false, "Delete every account and the admin password, for when nobody can log in, and go on",
	)
	flag.Parse()
	if err := useDataFolder(*dataDir, eventDbPath); err != nil {
		log.Fatalln("Error during startup: ", err)
	}
	if !*noWindow && !prepareWindow(*httpPort, *eventDbPath) {
		return
	}
	runAheadOfOthers()
	if *simulateAccessPoint {
		network.SimulatedAccessPoint = network.NewSimulatedAccessPoint()
	}

	arena, err := openArena(*eventDbPath)
	if err != nil {
		if !*noWindow && !update.Watched() {
			sayCannotStart(*eventDbPath, err)
		}
		log.Fatalln("Error during startup: ", err)
	}

	if *forgetAccounts {
		if err = arena.Database.ForgetAccounts(); err != nil {
			log.Fatalln("Error during startup: ", err)
		}
		arena.EventSettings.AdminPassword = ""
		log.Println("Every account is gone. Make the first one again on Setup, Accounts, on this computer.")
	}

	// Start the web server in a separate goroutine.
	web := web.NewWeb(arena)
	if err = web.RegisterFieldActionHandlers(); err != nil {
		log.Fatalln("Error during startup: ", err)
	}
	go web.ServeWebInterface(*httpPort)
	if !*noWindow {
		go openWindow(*httpPort, arena)
	}

	// Run the arena state machine in the main thread.
	arena.Run()
}

// openArena opens the event. The database library panics on some damaged files.
func openArena(dbPath string) (arena *field.Arena, err error) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() {
		if problem := recover(); problem != nil {
			err = fmt.Errorf("%v", problem)
		}
	}()
	return field.NewArena(dbPath)
}
