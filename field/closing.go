package field

import "errors"

// PrepareToClose is asked before the program is closed for an update. It refuses while anything would be lost: a
// match that is counted down, played or not committed yet, or a timeout. Once it has agreed no match can start, so
// none can begin between the answer and the end of the program.
func (arena *Arena) PrepareToClose() error {
	switch arena.MatchState {
	case PreMatch:
		arena.closing = true
		return nil
	case PostMatch:
		return errors.New("the last match is not committed yet: commit or discard its score first")
	case TimeoutActive, PostTimeout:
		return errors.New("a timeout is under way: wait for it to end")
	}
	return errors.New("a match is running: wait for it to end")
}
