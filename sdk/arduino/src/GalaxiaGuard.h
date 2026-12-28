// The time limits of an output that moves something or may not stay on for long, kept by the board itself. Plain C++, so
// that it is tested on a PC too (test/native). Every mistake it can make is towards "off".
// MIT licence, copyright Galaxia FMS contributors.

#ifndef GALAXIA_GUARD_H
#define GALAXIA_GUARD_H

#include <stdint.h>

namespace galaxia {

class OutputLimits {
 public:
  bool moving = false;    // goes off as soon as the connection is lost
  bool holds = false;     // a position, such as a servo's: without the FMS it stays where it is
  uint32_t maxOnMs = 0;   // the longest time on; 0: no limit
  uint32_t minOffMs = 0;  // the shortest rest after having been on

  int64_t ended = 0;     // the last movement that stopped because the FMS did not repeat its command in time
  bool refused = false;  // the FMS goes on asking for that movement; the status tells it

  // A command to be on or off, with the time the command is good for (0: until the next one) and the movement it
  // belongs to (the command's "since"; 0: not said). Returns whether the output is to be on.
  bool ask(bool on, uint32_t ttlMs, uint32_t now, int64_t movement = 0) {
    if (!on) {
      if (on_) offSince_ = now;
      if (on_) rested_ = false;
      on_ = false;
      spent_ = false;
      armed_ = false;
      return false;
    }
    if (holds) ttlMs = 0;
    if (spent_) return false;  // used up its time: the FMS has to switch it off once first
    if (movement != 0 && movement == ended) {
      refused = true;
      return false;  // repeated after a silence: nobody asked anew
    }
    movement_ = movement;
    if (!on_) {
      if (!rested_ && minOffMs > 0 && now - offSince_ < minOffMs) return false;
      on_ = true;
      onSince_ = now;
    }
    // Which comes first: the end of this command, or the longest time on.
    bool limited = maxOnMs > 0;
    uint32_t left = limited ? (now - onSince_ >= maxOnMs ? 0 : maxOnMs - (now - onSince_)) : 0;
    bool byCommand = ttlMs > 0 && (!limited || ttlMs < left);
    armed_ = false;  // the timer must not see half of the change
    offAt_ = now + (byCommand ? ttlMs : left);
    spends_ = !byCommand;
    armed_ = limited || ttlMs > 0;
    return true;
  }

  // Whether the time is up. Safe to call from another task.
  bool expired(uint32_t now) const { return armed_ && (int32_t)(now - offAt_) >= 0; }

  // Once, when the time is up: the output is off from now on.
  bool cut(uint32_t now) {
    if (!expired(now)) return false;
    armed_ = false;
    on_ = false;
    rested_ = false;
    offSince_ = now;
    spent_ = spends_;
    if (!spends_) {
      ended = movement_;
      refused = false;
    }
    return true;
  }

 private:
  volatile bool armed_ = false;
  volatile uint32_t offAt_ = 0;
  bool spends_ = false;
  bool on_ = false;
  bool spent_ = false;
  bool rested_ = true;  // it has not been on yet
  int64_t movement_ = 0;
  uint32_t onSince_ = 0;
  uint32_t offSince_ = 0;
};

}  // namespace galaxia

#endif
