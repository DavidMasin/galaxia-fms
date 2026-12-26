// The one firmware of every ready-made device: stop boxes, lights, timers, counters, sensors, a horn, a gate.
// The board is told once, over USB (galaxia-device-setup) or from a phone, what it is and which part is on which pin.
// It then joins the field by itself and waits to be approved on the FMS. See README.md.

#include <ETH.h>
#include <ESPmDNS.h>
#include <WiFi.h>
#include <esp_task_wdt.h>

#include "kit.h"

GalaxiaDevice* dev = nullptr;
bool setupMode = false;

static const int kBootButton = 0;   // on a DevKit; the network board uses this pin for its network chip
static const int kStatusLed = 2;    // on a DevKit
static const uint32_t kFindAfterMs = 20000;
static const uint32_t kFindEveryMs = 60000;

static NetworkClient ethClient;
static String token;
static String server;

static IPAddress ethAddress() { return ETH.localIP(); }

#ifdef GALAXIA_SIMULATED
// Two bytes of the simulated board's second serial port carry one connection: see test/run_qemu.py.
#include "simulated_client.h"
static SimulatedClient simulatedClient;
#endif

// The board's own light says how far it has got, readable across a table:
//   quick blinking: no network    slow blinking: no FMS    two short flashes: waiting for approval    on: ready
static void showStatus(uint32_t now) {
  if (settings.board == "eth" || dev == nullptr || dev->identifying()) return;
  const char* state = connectionState();
  bool lit;
  if (strcmp(state, "ready") == 0) {
    lit = true;
  } else if (strcmp(state, "pending") == 0) {
    uint32_t t = now % 1500;
    lit = t < 100 || (t >= 250 && t < 350);
  } else if (setupMode) {
    lit = now % 2000 < 1000;
  } else if (strncmp(state, "wifi", 4) == 0 || strcmp(state, "cable") == 0) {
    lit = now % 200 < 100;
  } else {
    lit = now % 1000 < 500;
  }
  digitalWrite(kStatusLed, lit ? HIGH : LOW);
}

// Holding the BOOT button for three seconds opens the board's own setup page. A board that does this leaves the FMS,
// so a stop box counts as pressed meanwhile.
static void watchBootButton(uint32_t now) {
  static uint32_t since = 0;
  if (settings.board == "eth" || setupMode) return;
  if (digitalRead(kBootButton) == HIGH) {
    since = 0;
  } else if (since == 0) {
    since = now | 1;
  } else if (now - since > 3000) {
    since = 0;
    startHotspot();
  }
}

// The FMS usually has the address the board was given. When nobody answers there for a while, ask the network who the
// FMS is (_galaxia-fms._tcp); the address that was given is tried again in between.
static void findServer(uint32_t now) {
  static uint32_t alone = 0;
  static uint32_t nextLook = 0;
  static bool found = false;
#ifndef GALAXIA_SIMULATED
  if (settings.net == "usb" || dev->connected() || setupMode) {
    alone = 0;
    return;
  }
  bool online = settings.net == "eth" ? ETH.hasIP() : WiFi.status() == WL_CONNECTED;
  if (!online) return;
  if (alone == 0) {
    alone = now | 1;
    nextLook = now + kFindAfterMs;
  }
  if ((int32_t)(now - nextLook) < 0) return;
  nextLook = now + kFindEveryMs;
  if (found) {
    found = false;
    server = settings.fms;
    dev->server(server.c_str(), settings.port);
    return;
  }
  static bool started = false;
  if (!started) started = MDNS.begin(settings.id.c_str());
  if (!started || MDNS.queryService("galaxia-fms", "tcp") < 1) return;
  String address = MDNS.address(0).toString();
  if (address == "0.0.0.0" || address == settings.fms) return;
  uint16_t port = MDNS.txt(0, "mqtt").toInt();
  Serial.printf("The FMS answers at %s; trying it there.\n", address.c_str());
  server = address;
  found = true;
  dev->server(server.c_str(), port ? port : settings.port);
#else
  (void)now, (void)alone, (void)nextLook, (void)found;
#endif
}

static void sayState() {
  static String said;
  String state = connectionState();
  if (state == said) return;
  said = state;
  Serial.printf("State: %s\n", state.c_str());
}

void setup() {
  Serial.setRxBufferSize(4096);
  Serial.begin(115200);
  delay(100);
  loadSettings();
  if (settings.board != "eth") {
    pinMode(kBootButton, INPUT_PULLUP);
    pinMode(kStatusLed, OUTPUT);
  }
  token = deviceToken();
  Serial.printf("\nGalaxia ready-made device, firmware %s, board %s\n", KIT_FIRMWARE, boardId().c_str());

  // A board without settings still has a device object, so that everything below works the same; it has no parts.
  if (!settings.configured) {
    settings.id = "new-" + boardId();
    settings.name = "New board " + boardId();
  }
  dev = new GalaxiaDevice(settings.id.c_str(), settings.name.c_str(), KIT_FIRMWARE);
  dev->setBoard(settings.board == "eth" ? "ESP32 with a network socket" : "ESP32 DevKit");
  dev->kind(settings.kind.c_str());
  dev->place(settings.place.c_str());
  dev->ota(true);
  dev->identifyPin(settings.board == "eth" ? -1 : kStatusLed);
  dev->onCommand([](const char* action, JsonObjectConst command) {
    if (strcmp(action, "update") == 0) onUpdateCommand(command);
  });
  if (settings.configured) addParts(settings.parts.as<JsonArrayConst>());

  // The parts show that they work, but only when somebody plugged the board in: not after a crash during a match.
  esp_reset_reason_t why = esp_reset_reason();
  beginParts(settings.configured && (why == ESP_RST_POWERON || why == ESP_RST_EXT));

  if (!settings.configured) {
    Serial.println("This board has no job yet. Give it one with galaxia-device-setup, or join its Wi-Fi.");
    startHotspot();
  } else {
    Serial.printf("%s (%s)\n", settings.name.c_str(), settings.id.c_str());
    server = settings.fms;
#ifdef GALAXIA_SIMULATED
    watchSimulatedPins();
    if (settings.net != "usb") {
      dev->ethernet(simulatedClient);
      simulatedClient.begin();
      dev->connect(server.c_str(), token.c_str(), settings.port);
    } else {
      dev->usb(Serial, false);
      dev->connect();
    }
#else
    if (settings.net == "usb") {
      dev->usb(Serial, false);
      dev->connect();
    } else if (settings.net == "eth") {
      // WT32-ETH01: LAN8720 at address 1, MDC 23, MDIO 18, power 16, clock in on GPIO 0.
      ETH.begin(ETH_PHY_LAN8720, 1, 23, 18, 16, ETH_CLOCK_GPIO0_IN);
      dev->ethernet(ethClient, ethAddress);
      dev->connect(server.c_str(), token.c_str(), settings.port);
    } else {
      dev->wifi(settings.ssid.c_str(), settings.pass.c_str());
      dev->connect(server.c_str(), token.c_str(), settings.port);
    }
#endif
  }
  // A program that hangs is restarted. Until then the FMS has long noticed the silence, and every output with a time
  // limit has been switched off by its own timer.
  // Ten seconds: reaching for an FMS that is not there takes up to five.
  esp_task_wdt_config_t watch = {};
  watch.timeout_ms = 10000;
  watch.trigger_panic = true;
  esp_task_wdt_reconfigure(&watch);
  enableLoopWDT();
}

void loop() {
  uint32_t now = millis();
  readUsb();
  dev->loop();
  loopParts();
  loopSetup();
  loopUpdate();
  watchBootButton(now);
  findServer(now);
  showStatus(now);
  sayState();
  if (dev->connected() && (dev->approved() || settings.net == "usb")) confirmFirmware();
}
