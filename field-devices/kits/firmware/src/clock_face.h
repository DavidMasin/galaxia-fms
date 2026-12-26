// What a match timer shows, and which LEDs of a big digit are lit for it. Plain C++, so that it is tested on a PC too.
#pragma once

#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

namespace clockface {

struct Moment {
  bool fms = false;         // the FMS is there and has said what the field is doing
  const char* state = "";   // idle, countdown, running, post, timeout
  float left = NAN;         // seconds left in the phase
  float toStart = NAN;      // seconds until the match starts, while it is counted down to
};

inline void format(const Moment& now, char* out, size_t size) {
  float seconds = NAN;
  if (now.fms && strcmp(now.state, "countdown") == 0) {
    seconds = now.toStart;
  } else if (now.fms && (strcmp(now.state, "running") == 0 || strcmp(now.state, "timeout") == 0)) {
    seconds = now.left;
  } else if (now.fms && strcmp(now.state, "post") == 0) {
    seconds = 0;
  }
  if (isnan(seconds)) {
    // Without the FMS nothing on a timer may look like a time.
    snprintf(out, size, "%s", now.fms ? "-:--" : "----");
    return;
  }
  int whole = (int)ceilf(seconds);
  if (whole < 0) whole = 0;
  if (whole > 5999) whole = 5999;
  snprintf(out, size, "%d:%02d", whole / 60, whole % 60);
}

// White, yellow for the last ten seconds, dim amber while there is no FMS.
inline uint32_t color(const Moment& now, bool message) {
  if (!now.fms) return 0x603000;
  bool ending = !message && strcmp(now.state, "running") == 0 && !isnan(now.left) && now.left <= 10;
  return ending ? 0xffc000 : 0xffffff;
}

// Segments as bits: a (top) = 1, b = 2, c = 4, d (bottom) = 8, e = 16, f = 32, g (middle) = 64.
inline uint8_t segmentsOf(char c) {
  static const uint8_t numbers[] = {0x3f, 0x06, 0x5b, 0x4f, 0x66, 0x6d, 0x7d, 0x07, 0x7f, 0x6f};
  if (c >= '0' && c <= '9') return numbers[c - '0'];
  if (c == '-') return 0x40;
  return 0;
}

// Four digits, filled from the right; returns whether the colon is lit.
inline bool digits(const char* text, uint8_t out[4]) {
  memset(out, 0, 4);
  bool colon = false;
  int at = 3;
  for (int i = (int)strlen(text) - 1; i >= 0; i--) {
    if (text[i] == ':') {
      colon = true;
    } else if (at >= 0) {
      out[at--] = segmentsOf(text[i]);
    }
  }
  return colon;
}

// The strip runs through a digit without a jump, in at the middle left and out at the middle right:
// g (middle), b (top right, upwards), a (top), f (top left, downwards), e (bottom left), d (bottom), c (bottom right).
// The digits follow each other from left to right, with the colon's two LEDs between the second and the third.
inline int pixels(int perSegment) { return 4 * 7 * perSegment + 2; }

inline bool lit(int led, int perSegment, const uint8_t segments[4], bool colon) {
  static const uint8_t order[] = {64, 2, 1, 32, 16, 8, 4};
  int half = 14 * perSegment;
  if (led == half || led == half + 1) return colon;
  if (led > half) led -= 2;
  int digit = led / (7 * perSegment);
  return digit < 4 && (segments[digit] & order[(led / perSegment) % 7]) != 0;
}

}  // namespace clockface
