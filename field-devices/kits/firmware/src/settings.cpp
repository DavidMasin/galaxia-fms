#include <Preferences.h>

#include "kit.h"

Settings settings;

static Preferences store;

String boardId() {
  uint64_t mac = ESP.getEfuseMac();
  char text[7];
  snprintf(text, sizeof(text), "%02x%02x%02x", (unsigned)((mac >> 24) & 0xff), (unsigned)((mac >> 32) & 0xff),
           (unsigned)((mac >> 40) & 0xff));
  return text;
}

// The device's password to the FMS: made on the first start and kept through updates and new settings.
String deviceToken() {
  store.begin("galaxia", false);
  String token = store.getString("token", "");
  if (token.length() != 32) {
    char made[33];
    for (int i = 0; i < 16; i++) snprintf(made + i * 2, 3, "%02x", (unsigned)(esp_random() & 0xff));
    token = made;
    store.putString("token", token);
  }
  store.end();
  return token;
}

static bool validId(const String& id) {
  if (id.length() < 1 || id.length() > 40 || id == "plc" || id == "inline") return false;
  for (char c : id) {
    if (!((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-')) return false;
  }
  return true;
}

static String read(JsonObjectConst from, Settings& to) {
  to.kind = from["kind"] | "";
  to.id = from["id"] | "";
  to.name = from["name"] | "";
  to.place = from["place"] | "";
  to.board = from["board"] | "devkit";
  to.net = from["net"] | "wifi";
  to.ssid = from["ssid"] | "";
  to.pass = from["pass"] | "";
  to.fms = from["fms"] | "";
  to.port = from["port"] | 1883;
  to.parts.set(from["parts"]);
  if (!validId(to.kind)) return "the kind of device is missing or not a valid name";
  if (to.id.isEmpty()) to.id = (to.kind + "-" + boardId()).substring(0, 40);
  if (!validId(to.id)) return "the id must be 1 to 40 lowercase letters, digits and dashes";
  if (to.name.isEmpty()) to.name = to.id;
  if (to.name.length() > 60) return "the name is longer than 60 characters";
  if (to.net != "wifi" && to.net != "eth" && to.net != "usb") return "net must be wifi, eth or usb";
  if (to.board != "devkit" && to.board != "eth") return "board must be devkit or eth";
  if (to.net == "eth" && to.board != "eth") return "this board has no network socket";
  if (to.net == "wifi" && (to.ssid.isEmpty() || to.ssid.length() > 32)) return "the Wi-Fi name is missing or too long";
  if (to.net == "wifi" && !to.pass.isEmpty() && (to.pass.length() < 8 || to.pass.length() > 63)) {
    return "a Wi-Fi password has 8 to 63 characters";
  }
  if (to.net != "usb" && (to.fms.isEmpty() || to.fms.length() > 60)) return "the FMS's address is missing";
  return checkParts(to.parts.as<JsonArrayConst>(), to.board, to.net);
}

void loadSettings() {
  store.begin("galaxia", true);
  String text = store.getString("kit", "");
  store.end();
  JsonDocument doc;
  if (text.isEmpty() || deserializeJson(doc, text)) return;
  String problem = read(doc.as<JsonObjectConst>(), settings);
  settings.configured = problem.isEmpty();
  if (!settings.configured) Serial.printf("The settings on this board cannot be used: %s\n", problem.c_str());
}

String saveSettings(JsonObjectConst wanted) {
  JsonDocument doc;
  doc.set(wanted);
  // A setup page never gets to see the Wi-Fi password, so it leaves it out to keep the one that is there.
  if (doc["pass"].isNull() && settings.configured && settings.ssid == (doc["ssid"] | "")) doc["pass"] = settings.pass;
  Settings checked;
  String problem = read(doc.as<JsonObjectConst>(), checked);
  if (!problem.isEmpty()) return problem;
  doc["id"] = checked.id;
  doc["name"] = checked.name;
  String text;
  serializeJson(doc, text);
  if (text.length() > 3900) return "too many parts for one board";
  store.begin("galaxia", false);
  bool ok = store.putString("kit", text) == text.length();
  store.end();
  return ok ? "" : "the board could not store the settings";
}

void forgetSettings() {
  store.begin("galaxia", false);
  store.clear();
  store.end();
}
