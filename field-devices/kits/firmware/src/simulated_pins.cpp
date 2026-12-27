// Only for tests with a simulated board, whose pins read nothing: the test sets them over USB instead of wires.
//   {"pin":25,"v":0}    connects pin 25 to ground (1: opens it again)
//   {"pins":true}       answers with what every output pin does now
//   {"hang":true}       the program stops running, as a bug would make it
#ifdef GALAXIA_SIMULATED

#include "kit.h"

static volatile int8_t level[40];
static volatile bool output[40];
static voidFuncPtrArg handlers[40];
static void* handlerArgs[40];

extern "C" void pinMode(uint8_t pin, uint8_t mode) {
  static bool ready = false;
  if (!ready) {
    for (volatile int8_t& one : level) one = 1;
    ready = true;
  }
  if (pin < 40) output[pin] = mode == OUTPUT;
}
extern "C" int digitalRead(uint8_t pin) { return pin < 40 ? level[pin] : 0; }
extern "C" void digitalWrite(uint8_t pin, uint8_t value) {
  if (pin < 40) level[pin] = value ? 1 : 0;
}
extern "C" void attachInterruptArg(uint8_t pin, voidFuncPtrArg handler, void* arg, int) {
  if (pin >= 40) return;
  handlers[pin] = handler;
  handlerArgs[pin] = arg;
}

// QEMU does not have the part of the chip that sends an LED strip its data, and waiting for it would never end. The
// linker puts this in its place (platformio.ini).
extern "C" void __wrap_espShow(uint16_t, uint8_t*, uint32_t, bool) {}

bool simulatedRequest(JsonObjectConst request) {
  if (request["hang"] | false) {
    disableLoopWDT();
    for (;;) delay(1000);
  }
  if (request["pins"] | false) {
    JsonDocument answer;
    JsonObject pins = answer["pins"].to<JsonObject>();
    for (int pin = 0; pin < 40; pin++) {
      if (output[pin]) pins[String(pin)] = (int)level[pin];
    }
    answer["ms"] = millis();
    serializeJson(answer, Serial);
    Serial.println();
    return true;
  }
  int pin = request["pin"] | -1;
  if (pin < 0 || pin >= 40) return false;
  int value = request["v"] | 1;
  bool falls = level[pin] == 1 && value == 0;
  level[pin] = value;
  if (falls && handlers[pin] != nullptr) handlers[pin](handlerArgs[pin]);
  return true;
}

// What drives outputs even when the program hangs is a timer of its own; this one tells the test what they do.
void watchSimulatedPins() {
  static esp_timer_handle_t timer;
  esp_timer_create_args_t args = {};
  args.callback = [](void*) {
    static int8_t shown[40];
    for (int pin = 0; pin < 40; pin++) {
      if (!output[pin] || shown[pin] == level[pin] + 1) continue;
      shown[pin] = level[pin] + 1;
      Serial.printf("{\"pin\":%d,\"now\":%d,\"ms\":%lu}\n", pin, (int)level[pin], (unsigned long)millis());
    }
  };
  args.name = "pins";
  esp_timer_create(&args, &timer);
  esp_timer_start_periodic(timer, 5000);
}

#endif
