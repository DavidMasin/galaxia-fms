package main

import (
	"context"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/nt4"
	"io"
	"sort"
	"strings"
	"sync"
	"time"
)

// dump prints the current value of every topic under prefix on a NetworkTables server and who publishes each,
// one topic a line.
func dump(ctx context.Context, out io.Writer, server string, prefix string, wait time.Duration) error {
	client, err := nt4.Dial(ctx, server, "galaxia-sc-check")
	if err != nil {
		return fmt.Errorf("no NetworkTables server answers at %s: %w", server, err)
	}
	defer client.Close()

	// The server lists a topic's publishers in a topic of its own, "$pub$" followed by the topic's name.
	const publishersOf = "$pub$"
	var lock sync.Mutex
	values := map[string]nt4.Value{}
	err = client.Subscribe([]string{prefix, publishersOf + prefix}, true, func(value nt4.Value) {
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
		if !strings.HasPrefix(name, publishersOf) {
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
		if who := publishers(values[publishersOf+name]); who != "" {
			fmt.Fprintf(out, ", published by %s", who)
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

// publishers names the clients in a "$pub$" value: a MessagePack list of {client, pubuid}.
func publishers(value nt4.Value) string {
	raw, ok := value.Value.([]byte)
	if !ok {
		return ""
	}
	list, _ := nt4.DecodeMessagePack(raw).([]any)
	var clients []string
	for _, item := range list {
		if fields, ok := item.(map[string]any); ok {
			clients = append(clients, fmt.Sprint(fields["client"]))
		}
	}
	return strings.Join(clients, ", ")
}
