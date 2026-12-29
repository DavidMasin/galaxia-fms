// What a device can do, said in words: the same as its line in the overview, for somebody who does not want to read a
// table.

package fieldctl

import (
	"slices"
	"strings"
	"time"
)

// JoinWords writes a list as people do: "a, b and c".
func JoinWords(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// can says what a device can do. The field's own equipment has nothing to say.
func (device *DeviceReach) can() string {
	if device.Fixed != "" {
		return ""
	}
	var able, asks, kept []string
	openedBy := ""
	for _, reach := range device.Reach {
		able, asks, kept = reach.words(able, asks, kept)
		if reach.Thing == ReachComputers && device.OpenedBy != nil {
			switch {
			case reach.Level == LevelOpen:
				openedBy = "Nothing keeps the other computers from trying to open it."
			case len(device.OpenedBy.From) == 0:
				openedBy = "No other computer can open it."
			default:
				openedBy = "Only the computers chosen for it can open it."
			}
		}
	}
	var sentences []string
	add := func(start string, words []string, end string) {
		if len(words) > 0 {
			sentences = append(sentences, start+JoinWords(words)+end)
		}
	}
	add("Whoever uses it can ", able, ".")
	add("For ", asks, " it asks who they are first.")
	add("It is kept out of ", kept, ".")
	if slices.ContainsFunc(device.Reach, func(reach Reach) bool {
		return reach.Thing == ReachRobot && reach.Text == robotNotKnown
	}) {
		sentences = append(sentences, "Whether it can get to the robot is not known now.")
	}
	if until, err := time.Parse(time.RFC3339, device.EndsAt); err == nil {
		sentences = append(sentences, "That is until "+until.Local().Format("January 2, 15:04")+
			", and then it is as everybody again.")
		if device.onRobotList() {
			sentences = append(sentences, "The robot's list does not end by itself: the device stays on it.")
		}
	}
	if openedBy != "" {
		sentences = append(sentences, openedBy)
	}
	return strings.Join(sentences, " ")
}

// words adds what a device reaches to what it can do by itself, what it asks a sign-in for, or what it is kept out of.
func (reach *Reach) words(able, asks, kept []string) ([]string, []string, []string) {
	names := map[string]string{ReachGalaxia: "Galaxia", ReachFieldApp: "the field's mode",
		ReachInternet: "the internet", ReachRobot: "the robot"}
	name := names[reach.Thing]
	switch {
	case reach.Level == LevelAsks && name != "":
		return able, append(asks, name), kept
	case reach.Level == LevelNo && name != "" && reach.Text == "Kept out":
		return able, asks, append(kept, name)
	case reach.Thing == ReachRobot && reach.Text == robotNotKnown:
		return able, asks, kept
	case reach.Level != LevelYes && reach.Level != LevelOpen:
		return able, asks, kept
	}
	word := ""
	switch reach.Thing {
	case ReachGalaxia:
		word = "use Galaxia as " + reach.Choice
		if reach.Choice == "" {
			word = "use Galaxia without signing in"
		}
	case ReachFieldApp:
		word = "change the field's mode"
		if reach.Choice == "" && strings.HasPrefix(reach.Text, "Its driver station app") {
			word += " with the driver station app"
		}
	case ReachRobot:
		word = "reach the robot"
	case ReachShare:
		word = strings.ToLower(reach.Text[:1]) + reach.Text[1:] + " in the shared folder"
	case ReachInternet:
		word = "use the internet"
	}
	if word != "" {
		able = append(able, word)
	}
	return able, asks, kept
}
