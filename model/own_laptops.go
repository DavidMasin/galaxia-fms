// How long a programmer's own laptop is remembered at the robot once somebody let it in.

package model

import (
	"fmt"
	"slices"
)

// OwnLaptops is an admin's choice for the whole field.
type OwnLaptops string

const (
	OwnLaptopsAsk    OwnLaptops = "" // Until the evening is over, so the next one asks again.
	OwnLaptopsWeek   OwnLaptops = "week"
	OwnLaptopsMonth  OwnLaptops = "month"
	OwnLaptopsSeason OwnLaptops = "season"
	OwnLaptopsAlways OwnLaptops = "always"
)

// OwnLaptopsChoice is one of them with its words.
type OwnLaptopsChoice struct {
	Id   OwnLaptops `json:"id"`
	Name string     `json:"name"`
	days int
}

// OwnLaptopsChoices lists them, the shortest first.
var OwnLaptopsChoices = []OwnLaptopsChoice{
	{OwnLaptopsAsk, "Ask again every evening", 0},
	{OwnLaptopsWeek, "For a week", 7},
	{OwnLaptopsMonth, "For a month", 30},
	{OwnLaptopsSeason, "For a season of four months", 120},
	{OwnLaptopsAlways, "Until somebody takes it off", 0},
}

func (setting OwnLaptops) choice() OwnLaptopsChoice {
	i := slices.IndexFunc(OwnLaptopsChoices, func(choice OwnLaptopsChoice) bool { return choice.Id == setting })
	return OwnLaptopsChoices[max(i, 0)] // What nobody knows asks again.
}

// Name is the choice in words.
func (setting OwnLaptops) Name() string { return setting.choice().Name }

// Days is how many days past the end of this evening it is remembered.
func (setting OwnLaptops) Days() int { return setting.choice().days }

// Check refuses what is no choice.
func (setting OwnLaptops) Check() error {
	if setting.choice().Id != setting {
		return fmt.Errorf(`%q is no choice: use "", "week", "month", "season" or "always"`, string(setting))
	}
	return nil
}
