// The parts a ready-made device is made of. Each entry of the settings' "parts" is one of these:
//
//   t         what it is, and what its other fields mean
//   stop      a stop button's normally closed contact from `pin` to ground; its normally open one from `pin2`
//   button    a button or switch from `pin` to ground: 1 while pressed. `ms`: debounce
//   counter   counts each time `pin` is pulled to ground, such as a beam-break sensor. `us`: dead time
//   lamp      a light on `pin`. `low`: the board it drives switches on with a low pin
//   relay     anything switched on `pin`. `moving`, `max` (longest ms on), `rest` (shortest ms off), `until` (the id of a
//             button part with `open` that stops it once reached), `never` (the id of a relay part it never runs together with)
//   servo     a hobby servo on `pin`, from `min` to `max` microseconds; it holds its place without the FMS
//   strip     `n` WS2812B LEDs on `pin`. `limit`: brightness cap, 0 to 1
//   matrix    `n` MAX7219 blocks of 8 x 8 LEDs on DIN 23, CLK 18 and CS `pin`. `show`: clock or text
//   digits    four big digits made of one LED strip on `pin`, `n` LEDs in each of their segments. `show` as above
//   scale     a load cell on an HX711: DT on `pin`, SCK on `pin2`
//   tag       an MFRC522 tag reader: SDA on `pin`, RST on `pin2`, SCK 18, MISO 19, MOSI 23
//   distance  a VL53L0X distance sensor: SDA on `pin`, SCL on `pin2`
//   battery   a battery through two resistors to `pin`; `full` and `empty` are the pin's millivolts then
//
// Every part has an `id` (its channel), a `name` and usually a `job`.

#include <Adafruit_NeoPixel.h>
#include <HX711.h>
#include <MD_Parola.h>
#include <MFRC522.h>
#include <SPI.h>
#include <VL53L0X.h>
#include <Wire.h>

#include <vector>

#include "clock_face.h"
#include "kit.h"

namespace {

// Pins that can do the job. The original ESP32 has pins that only read, that are used by its flash, or that decide how it
// starts; the network board has given many away to its network chip.
bool canRead(int pin, const String& board) {
  static const int devkit[] = {4, 13, 14, 16, 17, 18, 19, 21, 22, 23, 25, 26, 27, 32, 33, 34, 35, 36, 39};
  static const int eth[] = {4, 5, 14, 15, 17, 32, 33, 35, 36, 39};
  if (board == "eth") {
    for (int good : eth) {
      if (good == pin) return true;
    }
    return false;
  }
  for (int good : devkit) {
    if (good == pin) return true;
  }
  return false;
}

bool canDrive(int pin, const String& board) { return (canRead(pin, board) && pin < 34) || (board != "eth" && pin == 5); }

// Pins 34 to 39 have no pull-up of their own, so a stop or button there would float.
bool canButton(int pin, const String& board) { return canRead(pin, board) && pin < 34; }

struct Relay {
  String id;
  int until = -1;  // pin of the switch that stops it; open (pressed, or a broken wire) means stop
  int never = -1;  // pin of the output it never runs together with
  bool neverLow = false;
};

struct Face {  // a matrix or big digits
  bool clock = false;
  String message;  // from the FMS; shown instead of the clock while there is one
  String shown = "\x01";
  MD_Parola* matrix = nullptr;
  Adafruit_NeoPixel* strip = nullptr;
  int perSegment = 0;
  uint8_t limit = 255;
  uint32_t shownColor = 1;
};

std::vector<Face*> faces;
std::vector<int> selfTest;                   // pins of lamps to light once
std::vector<Adafruit_NeoPixel*> stripTests;  // strips to run through once
std::vector<bool> selfTestLow;

HX711* scale = nullptr;
Analog weight;
double smoothed = 0;
bool weighed = false;

MFRC522* reader = nullptr;
Text tag;

VL53L0X* ranger = nullptr;
bool rangerFound = false;
int rangerSda = -1, rangerScl = -1;
Analog distance;
uint32_t nextRange = 0;

int batteryPin = -1;
int batteryFull = 0, batteryEmpty = 0;
uint32_t nextBattery = 0;

int servoPin = -1;
int servoMin = 1000, servoMax = 2000;

const uint32_t kServoHz = 50;
const uint8_t kServoBits = 14;

void moveServo(float level) {
  if (servoPin < 0) return;
  // The first command starts the pulses. Before it the servo is without power to its motor and stays where it is.
  static bool attached = false;
  if (!attached) attached = ledcAttach(servoPin, kServoHz, kServoBits);
  double us = servoMin + (servoMax - servoMin) * level;
  ledcWrite(servoPin, (uint32_t)(us * kServoHz * (1 << kServoBits) / 1000000.0 + 0.5));
}

galaxia::StripCommand offlineLook() {
  // Two amber LEDs that blink slowly: "I have power, but nobody tells me what to show".
  galaxia::StripCommand look;
  look.segmented = true;
  look.segmentCount = 1;
  look.brightness = 0.4;
  look.segments[0].start = 0;
  look.segments[0].count = 2;
  look.segments[0].look.pattern = galaxia::kBlink;
  look.segments[0].look.a = {255, 110, 0};
  look.segments[0].look.ms = 2000;
  return look;
}

bool known(const char* type) {
  static const char* types[] = {"stop",  "button", "counter", "lamp", "relay",    "servo",  "strip",
                                "matrix", "digits", "scale",   "tag",  "distance", "battery"};
  for (const char* one : types) {
    if (strcmp(type, one) == 0) return true;
  }
  return false;
}

int pinOf(JsonArrayConst parts, const char* id) {
  for (JsonObjectConst part : parts) {
    if (strcmp(part["id"] | "", id) == 0) return part["pin"] | -1;
  }
  return -1;
}

}  // namespace

String checkParts(JsonArrayConst parts, const String& board, const String& net) {
  (void)net;
  if (parts.size() == 0) return "there are no parts on this board";
  if (parts.size() > 16) return "a board has at most 16 parts";
  uint64_t used = 0;
  auto take = [&](int pin) {
    if (pin < 0 || pin > 39 || (used & (1ULL << pin))) return false;
    used |= 1ULL << pin;
    return true;
  };
  int matrices = 0, readers = 0, servos = 0, scales = 0, rangers = 0;
  for (JsonObjectConst part : parts) {
    const char* type = part["t"] | "";
    const char* id = part["id"] | "";
    int pin = part["pin"] | -1;
    int pin2 = part["pin2"] | -1;
    String where = String("part \"") + id + "\": ";
    if (!known(type)) return where + "this firmware does not know \"" + type + "\"; load the newest one";
    bool battery = strcmp(type, "battery") == 0;
    if (!battery) {
      if (id[0] == '\0' || strlen(id) > 32) return where + "it needs a short id";
      for (const char* c = id; *c; c++) {
        if (!((*c >= 'a' && *c <= 'z') || (*c >= '0' && *c <= '9') || *c == '_')) {
          return where + "an id is lowercase letters, digits and underscores";
        }
      }
      int same = 0;
      for (JsonObjectConst other : parts) same += strcmp(other["id"] | "", id) == 0;
      if (same > 1) return where + "the id is used twice";
    }
    bool reads = strcmp(type, "stop") == 0 || strcmp(type, "button") == 0 || strcmp(type, "counter") == 0;
    bool fine = reads ? canButton(pin, board) : battery ? pin >= 32 && canRead(pin, board) : canDrive(pin, board);
    if (strcmp(type, "scale") == 0) fine = canRead(pin, board) && canDrive(pin2, board);
    if (strcmp(type, "tag") == 0 || strcmp(type, "distance") == 0) {
      fine = canDrive(pin, board) && canDrive(pin2, board);
    }
    if (!fine) return where + "GPIO " + pin + " cannot be used for this on this board";
    if (!take(pin)) return where + "GPIO " + pin + " is used twice";
    if (pin2 >= 0 && !(strcmp(type, "stop") == 0 ? canButton(pin2, board) : canDrive(pin2, board))) {
      return where + "GPIO " + pin2 + " cannot be used for this on this board";
    }
    if (pin2 >= 0 && !take(pin2)) return where + "GPIO " + pin2 + " is used twice";
    int n = part["n"] | 0;
    if (strcmp(type, "strip") == 0 && (n < 1 || n > 600)) return where + "a strip has 1 to 600 LEDs";
    if (strcmp(type, "digits") == 0 && (n < 1 || n > 10)) return where + "a segment has 1 to 10 LEDs";
    if (strcmp(type, "matrix") == 0) {
      if (n < 1 || n > 16) return where + "a display has 1 to 16 blocks";
      if (board == "eth") return where + "the network board has no free pins for a display; use Wi-Fi";
      if (++matrices > 1 || !take(23) || !take(18)) return where + "a display needs GPIO 18 and 23 for itself";
    }
    if (strcmp(type, "tag") == 0) {
      if (board == "eth") return where + "the network board has no free pins for a tag reader; use Wi-Fi";
      if (++readers > 1 || !take(18) || !take(19) || !take(23)) return where + "a reader needs GPIO 18, 19 and 23";
    }
    servos += strcmp(type, "servo") == 0;
    scales += strcmp(type, "scale") == 0;
    rangers += strcmp(type, "distance") == 0;
    if (servos > 1 || scales > 1 || rangers > 1) return where + "there can be only one of these on a board";
    for (const char* key : {"until", "never"}) {
      const char* other = part[key] | "";
      if (other[0] == '\0') continue;
      bool until = strcmp(key, "until") == 0;
      const char* wanted = until ? "button" : "relay";
      bool found = false;
      for (JsonObjectConst one : parts) {
        found |= strcmp(one["id"] | "", other) == 0 && strcmp(one["t"] | "", wanted) == 0;
        // On its open contact the switch would hold the part back until it is pressed, and a broken wire would not stop
        // it.
        if (until && strcmp(one["id"] | "", other) == 0 && !(one["open"] | false)) {
          return where + "the switch that stops it has to be on its closed contact (\"open\": true)";
        }
      }
      if (!found || strcmp(other, id) == 0) return where + "there is no " + wanted + " called \"" + other + "\"";
    }
  }
  return "";
}

static void addPart(JsonObjectConst part, JsonArrayConst all) {
  const char* type = part["t"] | "";
  const char* id = part["id"] | "";
  const char* name = part["name"] | "";
  int pin = part["pin"] | -1;
  int pin2 = part["pin2"] | -1;
  int n = part["n"] | 0;
  bool low = part["low"] | false;

  if (strcmp(type, "stop") == 0) {
    SafetyStop stop = dev->safetyStop(id, pin, INPUT_PULLUP, name);
    if (pin2 >= 0) stop.alsoOpen(pin2);
  } else if (strcmp(type, "button") == 0) {
    // `open`: a switch wired normally closed reads 1 when it opens, so a broken wire reads "reached".
    dev->digitalPin(id, pin, INPUT_PULLUP, !(part["open"] | false), part["ms"] | 20, name);
  } else if (strcmp(type, "counter") == 0) {
    dev->counterPin(id, pin, INPUT_PULLUP, FALLING, part["us"] | 2000, name);
  } else if (strcmp(type, "lamp") == 0) {
    dev->digitalOut(id, pin, low, name);
    selfTest.push_back(pin);
    selfTestLow.push_back(low);
  } else if (strcmp(type, "relay") == 0) {
    dev->relay(id, pin, low, name);
    if (part["moving"] | false) dev->moving(id);
    dev->onLimits(id, part["max"] | 0, part["rest"] | 0);
    int until = pinOf(all, part["until"] | "");
    int never = -1;
    bool neverLow = false;
    for (JsonObjectConst other : all) {
      if (strcmp(other["id"] | "", part["never"] | "?") == 0) {
        never = other["pin"] | -1;
        neverLow = other["low"] | false;
      }
    }
    if (until >= 0 || never >= 0) {
      if (until >= 0) pinMode(until, INPUT_PULLUP);
      dev->onlyWhile(id, [until, never, neverLow]() {
        if (until >= 0 && digitalRead(until) == HIGH) return false;
        return never < 0 || digitalRead(never) == (neverLow ? HIGH : LOW);
      });
    }
  } else if (strcmp(type, "servo") == 0) {
    servoPin = pin;
    servoMin = part["min"] | 1000;
    servoMax = part["max"] | 2000;
    dev->pwm(id, moveServo, name);
    dev->holdsPlace(id);
  } else if (strcmp(type, "strip") == 0) {
    LedStrip strip = dev->ledStrip(id, pin, n, NEO_GRB + NEO_KHZ800, name);
    strip.limit(part["limit"] | 0.5).whenOffline(offlineLook());
    stripTests.push_back(strip.pixels());
  } else if (strcmp(type, "matrix") == 0 || strcmp(type, "digits") == 0) {
    Face* face = new Face();
    face->clock = strcmp(part["show"] | "clock", "clock") == 0;
    if (strcmp(type, "matrix") == 0) {
      face->matrix = new MD_Parola(MD_MAX72XX::FC16_HW, pin, n);
      face->matrix->begin();
      face->matrix->setIntensity(constrain((int)((part["limit"] | 0.4) * 15), 0, 15));
      face->matrix->setTextAlignment(PA_CENTER);
      face->matrix->displayClear();
    } else {
      face->perSegment = n;
      face->limit = (uint8_t)constrain((int)((part["limit"] | 0.5) * 255), 1, 255);
      face->strip = new Adafruit_NeoPixel(clockface::pixels(n), pin, NEO_GRB + NEO_KHZ800);
      face->strip->begin();
      face->strip->show();
      stripTests.push_back(face->strip);
    }
    faces.push_back(face);
    dev->display(id, [face](const char* text) { face->message = text; }, name);
  } else if (strcmp(type, "scale") == 0) {
    scale = new HX711();
    scale->begin(pin, pin2);
    weight = dev->analog(id, name);
    weight.deadband(50).minInterval(200);
  } else if (strcmp(type, "tag") == 0) {
    SPI.begin();
    reader = new MFRC522(pin, pin2);
    reader->PCD_Init();
    tag = dev->text(id, name);
  } else if (strcmp(type, "distance") == 0) {
    rangerSda = pin;
    rangerScl = pin2;
    ranger = new VL53L0X();
    distance = dev->analog(id, name);
    distance.unit("mm").range(0, 2000).deadband(5).minInterval(50);
  } else if (strcmp(type, "battery") == 0) {
    batteryPin = pin;
    batteryFull = part["full"] | 2100;
    batteryEmpty = part["empty"] | 1650;
    return;
  }
  // The FMS keeps nothing the board says, and the JSON it comes from stays in `settings`, so these stay valid.
  const char* job = part["job"] | "";
  if (job[0] != '\0') dev->job(id, job);
}

void addParts(JsonArrayConst parts) {
  for (JsonObjectConst part : parts) addPart(part, parts);
}

// Whether an output moves something, so that a test holds it only as long as a finger is on the button.
bool anyMoving(const char* channel) {
  for (JsonObjectConst part : settings.parts.as<JsonArrayConst>()) {
    if (strcmp(part["id"] | "", channel) != 0) continue;
    const char* type = part["t"] | "";
    return strcmp(type, "relay") == 0 || strcmp(type, "servo") == 0;
  }
  return false;
}

static void startRanger() {
  Wire.begin(rangerSda, rangerScl);
  ranger->setTimeout(100);
  rangerFound = ranger->init();
  if (rangerFound) {
    ranger->startContinuous(50);
  } else {
    Serial.println("The distance sensor does not answer: check its four wires.");
  }
}

void beginParts(bool showOff) {
  if (ranger != nullptr) startRanger();
  if (!showOff) return;
  // Lamps and strips light up once, so that somebody who just plugged the board in sees that the wiring is right.
  // Nothing that moves or makes a noise does: that is what the test on the setup page is for.
  if (selfTest.empty() && stripTests.empty()) return;
  for (size_t i = 0; i < selfTest.size(); i++) {
    pinMode(selfTest[i], OUTPUT);
    digitalWrite(selfTest[i], selfTestLow[i] ? LOW : HIGH);
  }
  for (uint32_t color : {0x600000u, 0x006000u, 0x000060u}) {
    for (Adafruit_NeoPixel* strip : stripTests) {
      strip->begin();
      strip->fill(color);
      strip->show();
    }
    delay(250);
  }
  for (size_t i = 0; i < selfTest.size(); i++) digitalWrite(selfTest[i], selfTestLow[i] ? HIGH : LOW);
  for (Adafruit_NeoPixel* strip : stripTests) {
    strip->clear();
    strip->show();
  }
}

static void showFace(Face& face) {
  const FieldState& field = dev->field();
  clockface::Moment moment;
  moment.fms = dev->fmsHeard() && field.valid;
  moment.state = field.state;
  moment.left = field.phaseRemainingNow();
  moment.toStart = field.t0 > 0 && dev->clockSynced() ? (field.t0 - dev->fieldTimeMs()) / 1000.0f : NAN;
  char clock[8];
  clockface::format(moment, clock, sizeof(clock));
  // Without the FMS the message is gone, so a sign goes dark rather than show the last team.
  String text = !face.message.isEmpty() ? face.message : face.clock ? String(clock) : String("");
  uint32_t color = clockface::color(moment, !face.message.isEmpty());
  if (text == face.shown && color == face.shownColor) return;
  face.shown = text;
  face.shownColor = color;
  if (face.matrix != nullptr) {
    face.matrix->print(text.c_str());
    return;
  }
  uint8_t segments[4];
  bool colon = clockface::digits(text.c_str(), segments);
  face.strip->clear();
  uint32_t lit = Adafruit_NeoPixel::Color(((color >> 16) & 0xff) * face.limit / 255,
                                          ((color >> 8) & 0xff) * face.limit / 255, (color & 0xff) * face.limit / 255);
  int total = clockface::pixels(face.perSegment);
  for (int i = 0; i < total; i++) {
    if (clockface::lit(i, face.perSegment, segments, colon)) face.strip->setPixelColor(i, lit);
  }
  face.strip->show();
}

void loopParts() {
  uint32_t now = millis();
  for (Face* face : faces) showFace(*face);

  if (scale != nullptr && scale->is_ready()) {
    double raw = scale->read();
    smoothed = weighed ? smoothed + (raw - smoothed) * 0.3 : raw;
    weighed = true;
    weight.set(round(smoothed));
  }
  if (reader != nullptr && reader->PICC_IsNewCardPresent() && reader->PICC_ReadCardSerial()) {
    char uid[21] = "";
    for (byte i = 0; i < reader->uid.size && i < 10; i++) snprintf(uid + 2 * i, 3, "%02x", reader->uid.uidByte[i]);
    // A tag the settings know is sent as its meaning, any other as its number, ready to copy into the settings.
    const char* text = uid;
    for (JsonObjectConst part : settings.parts.as<JsonArrayConst>()) {
      const char* meaning = part["tags"][uid] | "";
      if (meaning[0] != '\0') text = meaning;
    }
    tag.set(text);
    reader->PICC_HaltA();
  }
  if (ranger != nullptr && (int32_t)(now - nextRange) >= 0) {
    nextRange = now + 50;
    if (!rangerFound) {
      nextRange = now + 5000;
      startRanger();
    } else {
      uint16_t mm = ranger->readRangeContinuousMillimeters();
      if (ranger->timeoutOccurred()) {
        rangerFound = false;
      } else {
        distance.set(mm > 2000 ? 2000 : mm);
      }
    }
  }
  if (batteryPin >= 0 && (int32_t)(now - nextBattery) >= 0) {
    nextBattery = now + 5000;
    int mv = analogReadMilliVolts(batteryPin);
    int percent = (mv - batteryEmpty) * 100 / max(1, batteryFull - batteryEmpty);
    dev->battery(constrain(percent, 0, 100));
  }
}
