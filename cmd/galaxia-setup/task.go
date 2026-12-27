package main

import (
	"bytes"
	"encoding/xml"
	"unicode/utf16"
)

// taskName is where the start of the field computer's programs is in Windows' Task Scheduler.
const taskName = `Galaxia\Start the field programs`

// signInTask is the task that starts a program for a user who signs in. Galaxia Field needs an administrator's
// rights to set the network address; from a task it gets them without a question at each start. That is safe only for
// a program in a folder that needs the same rights to write to, such as Program Files.
//
// Windows' defaults for a task are for housekeeping: they end it after three days, do not start it on a laptop's
// battery, and run it and everything it starts at a lower priority, which a match must not have.
func signInTask(user, program, arguments, folder string) []byte {
	escape := func(text string) string {
		var out bytes.Buffer
		_ = xml.EscapeText(&out, []byte(text))
		return out.String()
	}
	text := `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Starts Galaxia Field when somebody signs in. Made by Galaxia's setup program.</Description></RegistrationInfo>
  <Triggers><LogonTrigger><Enabled>true</Enabled><UserId>` + escape(user) + `</UserId></LogonTrigger></Triggers>
  <Principals><Principal id="Author"><UserId>` + escape(user) + `</UserId><LogonType>InteractiveToken</LogonType><RunLevel>HighestAvailable</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>5</Priority>
    <Enabled>true</Enabled>
  </Settings>
  <Actions Context="Author"><Exec><Command>` + escape(program) + `</Command><Arguments>` + escape(arguments) +
		`</Arguments><WorkingDirectory>` + escape(folder) + `</WorkingDirectory></Exec></Actions>
</Task>
`
	// schtasks reads UTF-16 with its mark in front.
	out := []byte{0xFF, 0xFE}
	for _, unit := range utf16.Encode([]rune(text)) {
		out = append(out, byte(unit), byte(unit>>8))
	}
	return out
}
