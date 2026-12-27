// The ready-made devices' firmware: what its files share.
#pragma once

#include <Arduino.h>
#include <Galaxia.h>

#define KIT_FIRMWARE "1.0.0"

// What this board is and how it reaches the FMS, kept in flash. The parts stay as JSON: parts.cpp reads them.
struct Settings {
  bool configured = false;
  String kind;  // team-stop, match-timer, ...
  String id;
  String name;
  String place;
  String board;  // devkit or eth
  String net;    // wifi, eth or usb
  String ssid;
  String pass;
  String fms;
  uint16_t port = 1883;
  JsonDocument parts;
};

extern Settings settings;
extern GalaxiaDevice* dev;
extern bool setupMode;

// settings.cpp
void loadSettings();
String deviceToken();
String saveSettings(JsonObjectConst wanted);  // empty, or what is wrong with them
void forgetSettings();
String boardId();  // the last three bytes of the board's address, in hex

// parts.cpp
String checkParts(JsonArrayConst parts, const String& board, const String& net);
void addParts(JsonArrayConst parts);
void beginParts(bool showOff);
void loopParts();
bool anyMoving(const char* channel);

// setup.cpp: the same questions and answers over USB and from the board's own page
void handleRequest(JsonObjectConst request, JsonDocument& answer);
void startHotspot();
void loopSetup();
void readUsb();
const char* connectionState();

// update.cpp
void onUpdateCommand(JsonObjectConst command);
void loopUpdate();
void confirmFirmware();

#ifdef GALAXIA_SIMULATED
bool simulatedRequest(JsonObjectConst request);  // simulated_pins.cpp
void watchSimulatedPins();
#endif
