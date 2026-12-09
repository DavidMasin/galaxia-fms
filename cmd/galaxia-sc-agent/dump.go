package main

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"io"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// dump prints the current value of every topic under prefix on a NetworkTables server, who publishes it and who
// reads it, one topic a line.
func dump(ctx context.Context, out io.Writer, server string, prefix string, wait time.Duration) error {
	const self = "galaxia-sc-check"
	client, err := nt4.Dial(ctx, server, self)
	if err != nil {
		return fmt.Errorf("no NetworkTables server answers at %s: %w", server, err)
	}
	defer client.Close()

	// The server lists a topic's publishers in a topic of its own, "$pub$" followed by the topic's name.
	// "$sub$" lists its readers the same way, which is how the kit sees whether anything takes the voltage.
	const publishersOf = "$pub$"
	const subscribersOf = "$sub$"
	var lock sync.Mutex
	values := map[string]nt4.Value{}
	err = client.Subscribe([]string{prefix, publishersOf + prefix, subscribersOf + prefix}, true, func(value nt4.Value) {
		lock.Lock()
		defer lock.Unlock()
		values[value.Topic] = value
	})
	if err != nil {
		return err
	}
	select {
	case <-time.After(wait):
	case <-client.Done():
		return client.Err()
	case <-ctx.Done():
		return ctx.Err()
	}

	lock.Lock()
	defer lock.Unlock()
	var names []string
	for name := range values {
		if !strings.HasPrefix(name, publishersOf) && !strings.HasPrefix(name, subscribersOf) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		fmt.Fprintf(out, "no topics under %s on %s\n", prefix, server)
	}
	for _, name := range names {
		value := values[name]
		fmt.Fprintf(out, "%s = %s (%s", name, show(value.Value), value.Type)
		if who := clients(values[publishersOf+name], ""); who != "" {
			fmt.Fprintf(out, ", published by %s", who)
		}
		// This program reads every topic it prints, so it is not a reader worth naming.
		if who := clients(values[subscribersOf+name], self); who != "" {
			fmt.Fprintf(out, ", read by %s", who)
		}
		fmt.Fprintln(out, ")")
	}
	return nil
}

func show(value any) string {
	if raw, ok := value.([]byte); ok {
		return fmt.Sprintf("%d bytes", len(raw))
	}
	text := fmt.Sprint(value)
	if len(text) > 80 {
		text = text[:80] + "..."
	}
	return text
}

// clients names the clients in a "$pub$" or "$sub$" value, a MessagePack list of maps with a "client" entry,
// leaving out the one called except. The server itself has an empty name there.
func clients(value nt4.Value, except string) string {
	raw, ok := value.Value.([]byte)
	if !ok {
		return ""
	}
	list, _ := nt4.DecodeMessagePack(raw).([]any)
	var names []string
	for _, item := range list {
		fields, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name := fmt.Sprint(fields["client"])
		if except != "" && strings.HasPrefix(name, except+"@") {
			continue
		}
		if name == "" {
			name = "the server's own program"
		}
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}
