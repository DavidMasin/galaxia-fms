package doglog

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Try says what helps against an Error.
type Try string

const (
	Later     Try = "later"      // the internet or DogLog: the same again after a while
	KeyNeeded Try = "key needed" // Studio has to write a new key, or the storage did not give it
	Never     Try = "never"      // the change is wrong and will be refused again
)

// Error is a sentence that can be shown as it is. It never holds the key.
type Error struct {
	Try     Try
	Status  int    // DogLog's HTTP status, 0 when it did not answer
	Done    int    // the first Done changes of the list are in Cloud for certain
	Index   int    // the refused change in the list, -1 when DogLog did not say which
	Field   string // the refused field, "" when DogLog did not say which
	Message string
	Cause   error

	raw    string // DogLog's own words
	unsure bool   // the changes may have taken effect all the same
	after  int    // seconds that DogLog asks to wait
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Cause }

func (e *Error) refuse(index int, change Change, why string) *Error {
	e.Index = index
	e.Message = fmt.Sprintf("DogLog cannot take change %d (%s): %s", index+1, change, why)
	return e
}

// DogLog's page does not say how a refusal names the place. Seen: "changes.3.offset: ..." and "Fields ...:
// changes.3.foo, ..." for what the OpenAPI file rules out, and "Invalid camera." without a number for the rest. With
// anything else the message is shown and Index and Field stay empty.
var (
	place   = regexp.MustCompile(`\bchanges\.(\d+)((?:\.\w+)*)`)
	invalid = regexp.MustCompile(`^Invalid ([A-Za-z]+(?: [a-z]+)?)[.:]`)
)

func findPlace(message string) (index int, name string) {
	if found := place.FindStringSubmatch(message); found != nil {
		index, err := strconv.Atoi(found[1])
		if err != nil {
			index = -1
		}
		return index, found[2][strings.LastIndex(found[2], ".")+1:]
	}
	if found := invalid.FindStringSubmatch(message); found != nil {
		switch found[1] {
		case "run key":
			return -1, "key"
		case "YouTube link":
			return -1, "youtube"
		}
		return -1, found[1]
	}
	return -1, ""
}

// answerError turns DogLog's refusal into a sentence. hide is the key, in case an answer repeats it.
func answerError(status int, body []byte, hide string) *Error {
	var answer struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(body, &answer)
	message := strings.Join(strings.Fields(answer.Message), " ")
	if hide != "" {
		message = strings.ReplaceAll(message, hide, "(the key)")
	}
	if runes := []rune(message); len(runes) > 400 {
		message = string(runes[:400]) + "..."
	}
	e := &Error{Status: status, Index: -1}
	switch {
	case status == http.StatusUnauthorized:
		e.Try = KeyNeeded
		e.Message = "DogLog does not take the key from the storage. An admin of the team has to open DogLog Studio, " +
			"which writes a new one"
	case status == http.StatusTooManyRequests:
		e.Try, e.unsure, e.Message = Later, true, "DogLog asks to wait, it got too many requests"
	case status >= 500:
		e.Try, e.unsure = Later, true
		e.Message = fmt.Sprintf("DogLog has a fault of its own (%d)", status)
	case status >= 400:
		e.Try = Never
		e.Index, e.Field = findPlace(message)
		if message == "" {
			message = "it did not say why"
		}
		e.raw = message
		e.Message = fmt.Sprintf("DogLog refused the request (%d): %s", status, message)
	default:
		e.Try, e.unsure = Later, true
		e.Message = fmt.Sprintf("something else than DogLog answered (%d), such as a sign-in page of the Wi-Fi", status)
	}
	return e
}
