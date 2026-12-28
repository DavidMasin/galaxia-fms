// galaxia-guard keeps other computers of the field out of the computer it runs on, as the field computer's list says
// (package guard). Started by hand it puts itself on the computer, after which it runs in the background from the
// start of the computer on; started again, it tells how things stand and can take itself off.
//
//	galaxia-guard install [-field 10.0.100.5:8770]
//	galaxia-guard confirm ABCD-EFGH       the field shows the same code
//	galaxia-guard status
//	galaxia-guard remove
//	galaxia-guard run [-folder ...]      what the installed one does
package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/guard"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	flags := flag.NewFlagSet("galaxia-guard "+command, flag.ExitOnError)
	field := flags.String("field", "", "The field app's address, when it is not "+guard.DefaultField)
	folder := flags.String("folder", dataFolder(), "Where the guard keeps its key and the last list")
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
	case "install":
		if err = install(*field); err == nil {
			fmt.Println(describe(waitForField()))
		}
	case "confirm":
		if err = guard.Confirm(dataFolder(), strings.Join(flags.Args(), " ")); err == nil {
			fmt.Println("Confirmed. This computer follows that field from now on.")
		}
	case "remove":
		if err = uninstall(); err == nil {
			fmt.Println("The guard is gone, and this computer is as open as before it.")
		}
	case "status":
		var status guard.Status
		if status, err = guard.ReadStatus(*folder); err == nil {
			fmt.Println(describe(status))
		}
	case "run":
		err = serve(*folder, *field)
	default:
		err = fmt.Errorf("%q is not install, confirm, status, remove or run", command)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "galaxia-guard:", err)
		os.Exit(1)
	}
}

// runUntilStopped is the guard itself.
func runUntilStopped(ctx context.Context, folder, field string) error {
	keeper, err := guard.New(folder, field, guard.NewFirewall())
	if err != nil {
		return err
	}
	keeper.ViewersFile = guard.ViewersPath()
	keeper.Run(ctx)
	return nil
}

func runInForeground(folder, field string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runUntilStopped(ctx, folder, field)
}

// waitForField gives the guard time for its first question.
func waitForField() guard.Status {
	started := time.Now()
	for {
		status, err := guard.ReadStatus(dataFolder())
		fresh := err == nil && status.At.After(started)
		if fresh && status.State != "" || time.Since(started) > 12*time.Second {
			if !fresh {
				return guard.Status{Problem: "the guard has not started"}
			}
			return status
		}
		time.Sleep(300 * time.Millisecond)
	}
}

// describe says how things stand, in words.
func describe(status guard.Status) string {
	switch {
	case status.State != "" && !status.Confirmed:
		return "The guard runs. On the field computer, find this computer under Network, press Let it in, and compare the " +
			"code there with this one:\n\n" + status.Code + "\n\nUntil both sides agreed, no new list is followed."
	case status.State == guard.Asking || status.State == guard.Out:
		return "The guard runs and waits to be let in. On the field computer, find this computer under who can reach " +
			"what, and let it in if it shows the same code:\n\n" + status.Code
	case status.Rule != guard.Everybody && !status.Enforced:
		return "This computer has a rule, but it does NOT hold: " + status.Problem
	case status.State != guard.In && status.Rule != guard.Everybody:
		return "The last list holds, but the field does not answer: " + status.Problem
	case status.State != guard.In:
		return "The guard runs, but the field does not answer: " + status.Problem
	case status.Rule == guard.Nobody:
		return "No other computer of the field can open this one."
	case status.Rule == guard.Chosen:
		return "Only the computers chosen at the field can open this one."
	}
	return "The guard runs. No rule is set for this computer, so it is open as before."
}

func clearFirewall() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return guard.NewFirewall().Clear(ctx)
}
