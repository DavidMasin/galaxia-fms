// An Abort pressed on Match Play that Galaxia has not carried out yet. The connection may be gone at the moment of the
// press, with the browser still thinking that it is there, so the press is kept and sent again until the match is seen
// to have ended. Only a stop is ever repeated like this.

const AbortPress = {
  // How long a press is repeated. An older one could end a match that it was not meant for.
  maxAgeMs: 30000,

  // send() sends the command; now() is the time in milliseconds.
  create: function (send, now) {
    let pressedAt = null;

    const isWaiting = function () {
      if (pressedAt !== null && now() - pressedAt > AbortPress.maxAgeMs) {
        pressedAt = null;
      }
      return pressedAt !== null;
    };

    return {
      press: function () {
        pressedAt = now();
        send();
      },

      isWaiting: isWaiting,

      // Handles what the field's status says: whether there is something to abort, and whether this is the first
      // status of a new connection, on which the press may not have arrived.
      status: function (isRunning, isNewConnection) {
        if (!isRunning) {
          pressedAt = null;
        } else if (isNewConnection && isWaiting()) {
          send();
        }
      },
    };
  },
};
