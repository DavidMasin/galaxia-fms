// What a person or galaxia-device-setup asks of a pretended board: the firmware's own requests, and three more for what
// hands do to a real one.

package pretend

import (
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/field-devices/kits"
	"math"
	"strconv"
	"strings"
)

// Ask answers one request, as the firmware does over USB:
//
//	hello, set, values, test, networks, restart, forget: see firmware/src/setup.cpp
//	{"galaxia":"press","ch":"estop","v":0}           an input: 1 or 0, a number, "+1" for a counter, a tag's text
//	{"galaxia":"fault","what":"power","on":true}     power or network cut, or the program frozen (hang)
//	{"galaxia":"look"}                               what a person would see of the board's outputs
func (b *Board) Ask(request map[string]any) map[string]any {
	// Through JSON, so that every number is a float64 whoever asks.
	data, _ := json.Marshal(request)
	var asked command
	_ = json.Unmarshal(data, &asked)
	what, _ := asked["galaxia"].(string)
	answer := map[string]any{"galaxia": what}

	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	var err error
	switch what {
	case "press":
		err = b.press(asked, now)
	case "fault":
		err = b.fault(asked, now)
	case "look":
		b.look(answer, now)
	default:
		if !b.running || b.hanging {
			err = problem("the board does not answer")
			break
		}
		err = b.answer(what, asked, answer, now)
	}
	answer["ok"] = err == nil
	if err != nil {
		answer["error"] = err.Error()
	}
	return answer
}

func (b *Board) answer(what string, asked command, answer map[string]any, now int64) error {
	switch what {
	case "hello":
		b.hello(answer, now)
	case "set":
		return b.set(asked["config"], now)
	case "values":
		values := make(map[string]any)
		for _, in := range b.inputs {
			values[in.part.ID] = in.value
			if in.part.Type == "button" && in.value == nil {
				values[in.part.ID] = -1
			}
		}
		for _, o := range b.outputs {
			values[o.part.ID] = o.value()
		}
		answer["values"], answer["state"] = values, b.state()
	case "test":
		return b.test(asked, now)
	case "networks":
		if b.client != nil {
			return problem("the board is connected")
		}
		answer["networks"] = []any{}
	case "restart", "forget":
		if b.matchRunning() {
			return problem("a match is running")
		}
		b.fresh = b.fresh || what == "forget"
		b.restartAt = now + restartMs
	default:
		return problem("this firmware does not know that request")
	}
	return nil
}

func (b *Board) hello(answer map[string]any, now int64) {
	answer["pretend"], answer["fw"], answer["board_id"] = true, Firmware, b.boardID
	answer["state"], answer["up"] = b.state(), (now-b.bootedAt)/1000
	if b.fresh {
		return
	}
	answer["ip"] = "127.0.0.1"
	if b.config.Net == kits.NetWifi {
		answer["rssi"] = -50
	}
	config := b.config
	config.Pass = "" // The board never tells its Wi-Fi password.
	answer["config"] = config
}

func (b *Board) set(wanted any, now int64) error {
	if b.matchRunning() {
		return problem("a match is running")
	}
	data, _ := json.Marshal(wanted)
	var config kits.Config
	if err := json.Unmarshal(data, &config); err != nil {
		return problem("the settings cannot be read: %w", err)
	}
	if err := config.Check(); err != nil {
		return err
	}
	fields, _ := wanted.(map[string]any)
	if _, given := fields["pass"]; !given && !b.fresh && b.config.SSID == config.SSID {
		config.Pass = b.config.Pass
	}
	// The old settings run until the restart, but nobody sees more of them than that the board is still there.
	b.goodbye()
	b.setConfig(config)
	b.halt("software", now+restartMs+bootMs)
	return nil
}

func (b *Board) test(asked command, now int64) error {
	// During a match only the match decides what the field's outputs do.
	if b.matchRunning() {
		return problem("a match is running")
	}
	id, _ := asked["ch"].(string)
	o := b.output(id)
	if o == nil {
		return problem("there is no output called %s", id)
	}
	length := testMs
	if o.part.Type == "relay" || o.part.Type == "servo" {
		length = testMovingMs
	}
	for _, key := range []string{"galaxia", "ch", "at"} {
		delete(asked, key)
	}
	asked["ttl"] = float64(length)
	o.apply(asked, now)
	b.tests[id] = now + length
	return nil
}

func (b *Board) press(asked command, now int64) error {
	id, _ := asked["ch"].(string)
	in := b.input(id)
	if in == nil {
		return problem("there is no input called %s", id)
	}
	switch in.part.Type {
	case "tag":
		text, _ := asked["v"].(string)
		if meaning := in.part.Tags[text]; meaning != "" {
			text = meaning
		}
		if b.running && !b.hanging {
			b.report(in, text, now)
		}
	case "counter":
		if !b.running {
			return nil // A board without power counts nothing.
		}
		total := number(in.value)
		if text, ok := asked["v"].(string); ok {
			more, err := strconv.ParseFloat(strings.TrimPrefix(text, "+"), 64)
			if err != nil {
				return problem("%q is not a number", text)
			}
			total += more
		} else {
			total = number(asked["v"])
		}
		if total < 0 || total != math.Trunc(total) {
			return problem("a counter's total is a whole number of 0 or more")
		}
		// A counter counts on its own, also while the program hangs or the FMS is gone.
		in.value = total
		if !b.hanging {
			b.sendInput(in)
		}
	default:
		value, err := parseNumber(asked["v"])
		if err != nil {
			return err
		}
		if in.part.Type == "stop" || in.part.Type == "button" {
			value = number(value != 0)
		}
		b.physical[id] = value
	}
	return nil
}

func parseNumber(value any) (float64, error) {
	if text, ok := value.(string); ok {
		parsed, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return 0, problem("%q is not a number", text)
		}
		return parsed, nil
	}
	return number(value), nil
}

func (b *Board) fault(asked command, now int64) error {
	on := number(asked["on"]) != 0
	switch asked["what"] {
	case "power":
		if on == !b.power {
			return nil
		}
		b.power = !on
		if on {
			b.halt("power", 0)
		} else {
			b.bootAt = now + bootMs
		}
	case "network":
		b.unplugged = on
		if !on {
			// TCP sends what was lost once more, as long as neither side has given the connection up.
			for _, message := range b.waiting {
				b.sendRaw(message)
			}
			b.waiting = nil
		}
	case "hang":
		if on && b.running && !b.hanging {
			b.hanging, b.hungAt = true, now
		} else if !on {
			b.hanging = false
		}
	default:
		return problem("a fault is power, network or hang")
	}
	return nil
}

// look says what a person standing at the board would see.
func (b *Board) look(answer map[string]any, now int64) {
	outputs := make(map[string]any)
	for _, o := range b.outputs {
		seen := make(map[string]any)
		switch o.part.Type {
		case "lamp", "relay":
			seen["on"] = o.pin > 0
		case "servo":
			seen["on"], seen["level"] = o.placed, o.pin
		case "strip":
			seen["on"] = b.running && (o.offline || o.look != nil)
			if b.running && o.offline {
				seen["offline"] = true
			} else if b.running && o.look != nil {
				seen["look"] = o.look
			}
		case "matrix", "digits":
			text, color := "", ""
			if b.running {
				text, color = b.shown(o, now)
			}
			seen["on"], seen["text"], seen["color"] = text != "", text, color
		}
		outputs[o.part.ID] = seen
	}
	inputs := make(map[string]any)
	for _, in := range b.inputs {
		if physical, ok := b.physical[in.part.ID]; ok {
			inputs[in.part.ID] = physical
		} else {
			inputs[in.part.ID] = in.value
		}
	}
	answer["outputs"], answer["inputs"], answer["state"] = outputs, inputs, b.state()
	answer["power"], answer["network"], answer["hang"] = b.power, !b.unplugged, b.hanging
	answer["running"], answer["identify"] = b.running, b.running && now < b.identify
}

func (b *Board) shown(o *output, now int64) (text, color string) {
	fms := !b.gone && b.field.valid
	toStart := math.NaN()
	if b.field.T0 > 0 && b.clock.valid() {
		toStart = float64(b.field.T0-b.fieldTime(now)) / 1000
	}
	text, color = face(fms, b.field.State, b.field.left(now), toStart)
	switch {
	case o.message != "":
		text = o.message
		if fms {
			color = "#ffffff"
		}
	case o.part.Show == "text":
		text = ""
	}
	return text, color
}
