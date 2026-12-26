// A Galaxia field device for an ESP32, ready to flash as it is. It joins the field devices' Wi-Fi, finds the FMS at
// its usual address and shows up on the FMS's Devices page, waiting to be approved. Its id comes from the board
// (esp32-xxxxxx) and its token is made on the first start and kept, so every board flashed with this code is a
// device of its own. Change the settings below only if your field differs.
//
// It has, out of the box:
//   button  a button from GPIO 13 to ground: 1 while pressed
//   count   counts each time GPIO 27 is pulled to ground (a beam-break sensor or a switch)
//   light   an LED or relay on GPIO 26, switched by the FMS; it goes off when the FMS is gone
// Bind them to the game on the FMS (or with a recipe in the field app); unused ones do no harm.

#include <Galaxia.h>
#include <Preferences.h>
#include <WiFi.h>

// ---- Settings -------------------------------------------------------------------------------------------------
const char* WIFI_NAME = "galaxia-devices";      // the field devices' access point (switch port 9)
const char* WIFI_PASSWORD = "galaxia-field";
const char* FMS_ADDRESS = "10.0.100.5";         // the FMS computer
const char* DEVICE_ID = "";                     // empty: esp32-xxxxxx from the board. Or a name: "beam-red-1"
const char* DEVICE_NAME = "";                   // shown on the Devices page; empty: "Field device <id>"
const int BUTTON_PIN = 13;
const int COUNT_PIN = 27;
const int LIGHT_PIN = 26;
// ---------------------------------------------------------------------------------------------------------------

static char deviceId[41];
static char deviceName[64];
static char token[33];
static GalaxiaDevice* dev;

// esp32- and the last three bytes of the board's MAC address, which no other board shares.
static void makeDeviceId() {
  if (DEVICE_ID[0] != '\0') {
    strlcpy(deviceId, DEVICE_ID, sizeof(deviceId));
  } else {
    uint64_t mac = ESP.getEfuseMac();
    snprintf(deviceId, sizeof(deviceId), "esp32-%02x%02x%02x", (unsigned)((mac >> 24) & 0xff),
             (unsigned)((mac >> 32) & 0xff), (unsigned)((mac >> 40) & 0xff));
  }
  if (DEVICE_NAME[0] != '\0') {
    strlcpy(deviceName, DEVICE_NAME, sizeof(deviceName));
  } else {
    snprintf(deviceName, sizeof(deviceName), "Field device %s", deviceId);
  }
}

// The token is the device's password. A new board makes a random one and keeps it in flash, so it survives
// restarts and reflashing; the FMS remembers it when the device is approved.
static void loadToken() {
  Preferences preferences;
  preferences.begin("galaxia", false);
  String saved = preferences.getString("token", "");
  if (saved.length() == 32) {
    strlcpy(token, saved.c_str(), sizeof(token));
  } else {
    for (int i = 0; i < 16; i++) {
      snprintf(token + i * 2, 3, "%02x", (unsigned)(esp_random() & 0xff));
    }
    preferences.putString("token", token);
  }
  preferences.end();
}

void setup() {
  Serial.begin(115200);
  delay(200);
  makeDeviceId();
  loadToken();

  dev = new GalaxiaDevice(deviceId, deviceName);
  dev->digitalPin("button", BUTTON_PIN);
  dev->counterPin("count", COUNT_PIN);
  dev->digitalOut("light", LIGHT_PIN);
  // What they are for, so that the FMS can suggest how to use them. The button could be anything.
  dev->kind("all-rounder");
  dev->job("count", "count");
  dev->job("light", "lamp");
  dev->wifi(WIFI_NAME, WIFI_PASSWORD);
  dev->connect(FMS_ADDRESS, token);

  Serial.printf("\nGalaxia field device %s\n", deviceId);
  Serial.printf("Joining Wi-Fi \"%s\", then the FMS at %s.\n", WIFI_NAME, FMS_ADDRESS);
  Serial.println("Approve it on the FMS: Setup > Devices.");
}

void loop() {
  dev->loop();

  // Say where the device has got to whenever that changes.
  static int shown = -1;
  int now = WiFi.status() != WL_CONNECTED ? 0 : !dev->connected() ? 1 : !dev->approved() ? 2 : 3;
  if (now != shown) {
    shown = now;
    const char* says[] = {"Waiting for Wi-Fi", "On Wi-Fi, reaching the FMS", "Connected, waiting for approval",
                          "Connected and approved"};
    if (now == 0) {
      Serial.println(says[now]);
    } else {
      Serial.printf("%s (address %s)\n", says[now], WiFi.localIP().toString().c_str());
    }
  }
}
