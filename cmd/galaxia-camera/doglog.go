package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/camera"
	"github.com/DavidMasin/galaxia-fms/doglog/repair"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
)

const dogLogUsage = `Usage: galaxia-camera doglog check | repair | push [options]

  check    compare the recordings here, the files in the storage and DogLog's list
  repair   the same, then show what can be mended and ask before doing it
  push     send the recordings that were never sent, the newest first (-stop ends that, -days 7 takes only those days)

It asks the camera program that is running on this computer.`

// dogLogProgram is the camera program that runs: it alone has the recordings and sends them.
type dogLogProgram struct {
	address string
	out     io.Writer
}

func dogLog(ctx context.Context, arguments []string, in io.Reader, out io.Writer) error {
	if len(arguments) == 0 {
		return errors.New(dogLogUsage)
	}
	flags := flag.NewFlagSet("doglog "+arguments[0], flag.ExitOnError)
	port := flags.Int("port", camera.DefaultPort, "the port of the camera program on this computer")
	yes, all, stop, days := new(bool), new(bool), new(bool), new(int)
	switch arguments[0] {
	case "check":
	case "repair":
		yes = flags.Bool("yes", false, "mend everything that can be mended, without asking")
		all = flags.Bool("all", false, "also undo what somebody seems to have done in Studio, such as a run that was removed")
	case "push":
		stop = flags.Bool("stop", false, "send no more older recordings")
		days = flags.Int("days", 0, "only recordings of the last days; 0 for all")
	default:
		return errors.New(dogLogUsage)
	}
	_ = flags.Parse(arguments[1:])
	program := dogLogProgram{"http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(*port)), out}
	switch arguments[0] {
	case "check":
		_, err := program.check(ctx)
		return err
	case "repair":
		return program.repair(ctx, *yes, *all, in)
	}
	if *stop {
		if err := program.ask(ctx, "push", map[string]any{"on": false}, nil); err != nil {
			return err
		}
		fmt.Fprintln(out, "No more older recordings are sent. One that is on its way still arrives.")
		return nil
	}
	return program.push(ctx, *days)
}

// ask sends what there is to send, or gets the state without anything.
func (program dogLogProgram) ask(ctx context.Context, what string, send any, answer any) error {
	method, body := http.MethodGet, []byte(nil)
	if send != nil {
		method = http.MethodPost
		body, _ = json.Marshal(send)
	}
	request, err := http.NewRequestWithContext(ctx, method, program.address+repair.Path+what, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := pageClient.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("the camera program does not answer on this computer. Start it, and let it receive the cameras")
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<20))
	if err != nil {
		return err
	}
	if response.StatusCode == http.StatusNotFound {
		return errors.New("the camera program that runs is older and cannot do this. Update it")
	}
	if response.StatusCode != http.StatusOK {
		var refused struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &refused)
		return errors.New(cmp.Or(refused.Error, strings.TrimSpace(string(data)), response.Status))
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(data, answer)
}

func (program dogLogProgram) state(ctx context.Context) (repair.State, error) {
	var state repair.State
	err := program.ask(ctx, "repair.json", nil, &state)
	if err == nil && !state.Connected {
		err = errors.New(cmp.Or(state.Problem, repair.NotConnected))
	}
	return state, err
}

// finished waits until a check or a repair is done.
func (program dogLogProgram) finished(ctx context.Context) (repair.State, error) {
	for {
		state, err := program.state(ctx)
		if err != nil || state.Busy == "" {
			return state, err
		}
		if err := wait(ctx, 300*time.Millisecond); err != nil {
			return state, err
		}
	}
}

func wait(ctx context.Context, long time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(long):
		return nil
	}
}

func (program dogLogProgram) check(ctx context.Context) (repair.Report, error) {
	if err := program.ask(ctx, "check", map[string]any{}, nil); err != nil {
		return repair.Report{}, err
	}
	fmt.Fprintln(program.out, "Comparing the recordings here, the storage and DogLog...")
	state, err := program.finished(ctx)
	if err != nil {
		return repair.Report{}, err
	}
	if state.Problem != "" {
		return repair.Report{}, errors.New(state.Problem)
	}
	if state.Report == nil {
		return repair.Report{}, errors.New("the check gave nothing. Try again")
	}
	printReport(program.out, *state.Report)
	return *state.Report, nil
}

func printReport(out io.Writer, report repair.Report) {
	table := tabwriter.NewWriter(out, 2, 0, 2, ' ', 0)
	fmt.Fprintln(table, "\nWHEN\tRECORDING\tHERE\tSTORAGE\tDOGLOG\tSTATE")
	for _, row := range report.Rows {
		when, here, wanted := "", "no", ""
		if row.Recording != "" {
			when = row.Started.Local().Format("2006-01-02 15:04")
			here, wanted = megabytes(row.Here), fmt.Sprintf(" of %d", row.Wanted)
		}
		state := row.State
		if row.Why != "" {
			state += ": " + row.Why
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%d%s\t%d%s\t%s\n", when, row.Name, here, row.InStorage, wanted, row.InDogLog, wanted,
			state)
	}
	_ = table.Flush()
	fmt.Fprintln(out)
	if report.Problem != "" {
		fmt.Fprintln(out, report.Problem)
	}
	if report.Note != "" {
		fmt.Fprintf(out, "%s In this window: galaxia-camera doglog repair -all\n", report.Note)
	}
	for _, finding := range report.Findings {
		fmt.Fprintf(out, "- %s\n    %s\n", cmp.Or(finding.Path, finding.Recording), finding.Says)
		if finding.Fix != "" {
			how := "To mend it"
			if finding.Optional {
				how = "Only if you want it"
			}
			fmt.Fprintf(out, "    %s: %s\n", how, finding.Fix)
		}
	}
	if len(report.Findings) == 0 && report.Problem == "" {
		fmt.Fprintln(out, "Everything that was sent is in step.")
	}
	if report.Foreign > 0 {
		fmt.Fprintf(out, "%d other files in the storage or in DogLog are not Galaxia's, and are left alone.\n",
			report.Foreign)
	}
	for _, name := range report.ForeignLogs {
		fmt.Fprintf(out, "    %s\n", name)
	}
}

func megabytes(bytes int64) string {
	return fmt.Sprintf("%d MB", (bytes+1<<19)>>20)
}

func (program dogLogProgram) repair(ctx context.Context, yes, all bool, in io.Reader) error {
	report, err := program.check(ctx)
	if err != nil {
		return err
	}
	ids, optional := []string{}, 0
	for _, finding := range report.Findings {
		if finding.Fix != "" && finding.Optional && !all {
			optional++
		} else if finding.Fix != "" {
			ids = append(ids, finding.ID)
		}
	}
	if optional > 0 {
		fmt.Fprintf(program.out, "Left as somebody wanted it: %d. The DogLog page lets you choose one by one, and -all "+
			"takes all of them.\n", optional)
	}
	if len(ids) == 0 {
		fmt.Fprintln(program.out, "There is nothing to mend.")
		return nil
	}
	if !yes {
		fmt.Fprintf(program.out, "Mend these %d things? No file is deleted. y/N: ", len(ids))
		answer, _ := bufio.NewReader(in).ReadString('\n')
		if !slices.Contains([]string{"y", "yes"}, strings.ToLower(strings.TrimSpace(answer))) {
			fmt.Fprintln(program.out, "Nothing was changed.")
			return nil
		}
	}
	if err := program.ask(ctx, "repair", map[string]any{"ids": ids}, nil); err != nil {
		return err
	}
	state, err := program.finished(ctx)
	if err != nil {
		return err
	}
	if state.Problem != "" {
		return errors.New(state.Problem)
	}
	done := state.Repaired
	if done == nil {
		return errors.New("the repair gave no answer. Check again")
	}
	fmt.Fprintf(program.out, "%d mended.\n", done.Done)
	if done.Asked > 0 {
		fmt.Fprintf(program.out, "To be sent again: %d. See how far it is with: galaxia-camera doglog check\n",
			done.Asked)
	}
	if done.Changed > 0 {
		fmt.Fprintf(program.out, "%d were left, as they had changed meanwhile. Check again.\n", done.Changed)
	}
	for _, failed := range done.Failed {
		fmt.Fprintf(program.out, "Not mended: %s\n    %s\n", failed.ID, failed.Why)
	}
	if len(done.Failed) > 0 {
		return errors.New("not everything could be mended")
	}
	return nil
}

func (program dogLogProgram) push(ctx context.Context, days int) error {
	if err := program.ask(ctx, "push", map[string]any{"on": true, "days": days}, nil); err != nil {
		return err
	}
	fmt.Fprintln(program.out, "Sending the older recordings, the newest first. This window can be closed: it goes on by itself.")
	said := ""
	for {
		state, err := program.state(ctx)
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(program.out, "It goes on by itself. To end it: galaxia-camera doglog push -stop")
			return nil
		}
		if err != nil {
			return err
		}
		push := state.Push
		if !push.On {
			fmt.Fprintf(program.out, "%d sent. %s\n", push.Sent, push.Why)
			if push.Problem != "" {
				return errors.New(push.Problem)
			}
			return nil
		}
		line := fmt.Sprintf("%d sent, %d to go", push.Sent, push.Waiting)
		if push.Now != "" {
			line += ", now: " + push.Now
		}
		if push.Why != "" {
			line += ". " + push.Why
		}
		if line != said {
			fmt.Fprintln(program.out, line)
			said = line
		}
		_ = wait(ctx, time.Second)
	}
}
