// Setting a board up and trying it without the FMS. The same questions and answers go over USB (one JSON object per line,
// to and from galaxia-device-setup) and over HTTP from the board's own page. That page is there only on a board without
// settings, or after its BOOT button was held: while a board is on the field, nobody can change it over the network.
//
//   {"galaxia":"hello"}                     what the board is and how it is doing
//   {"galaxia":"set","config":{...}}        new settings; the board restarts with them
//   {"galaxia":"values"}                    what every channel reads or shows
//   {"galaxia":"test","ch":"lamp","v":1}    switches an output on for a moment ("p", "c" and so on for a strip)
//   {"galaxia":"networks"}                  the Wi-Fi networks the board hears
//   {"galaxia":"restart"}, {"galaxia":"forget"}

#include <ETH.h>
#include <WebServer.h>
#include <WiFi.h>

#include <map>

#include "kit.h"

extern const char pageHtml[] asm("_binary_src_page_html_start");

static WebServer* web = nullptr;
static uint32_t restartAt = 0;
static bool restarting = false;
static uint32_t hotspotAt = 0;
static uint32_t askedAt = 0;
static const uint32_t kHotspotMs = 10 * 60 * 1000;
static const uint32_t kTestMs = 3000;       // a lamp stays on this long
static const uint32_t kTestMovingMs = 600;  // something that moves, only while the page keeps asking
static std::map<String, uint32_t> tests;    // outputs under test, and when each ends

static volatile uint8_t wifiReason = 0;

static void watchWifi() {
  static bool watching = false;
  if (watching) return;
  watching = true;
  WiFi.onEvent([](arduino_event_id_t, arduino_event_info_t info) { wifiReason = info.wifi_sta_disconnected.reason; },
               ARDUINO_EVENT_WIFI_STA_DISCONNECTED);
}

// One word for how far the board has got; galaxia-device-setup turns it into a sentence.
const char* connectionState() {
  if (!settings.configured) return "new";
  if (setupMode) return "setup";
#ifndef GALAXIA_SIMULATED
  if (settings.net == "wifi" && WiFi.status() != WL_CONNECTED) {
    watchWifi();
    switch (wifiReason) {
      case WIFI_REASON_NO_AP_FOUND:
        return "wifi_missing";
      case WIFI_REASON_4WAY_HANDSHAKE_TIMEOUT:
      case WIFI_REASON_HANDSHAKE_TIMEOUT:
      case WIFI_REASON_AUTH_FAIL:
        return "wifi_password";
      default:
        return "wifi";
    }
  }
  if (settings.net == "eth" && !ETH.hasIP()) return "cable";
#endif
  if (!dev->connected()) {
    if (settings.net == "usb") return "usb";
    switch (dev->refusal()) {
      case 2:
        return "refused_id";
      case 4:
        return "refused_token";
      case 5:
        return "blocked";
      default:
        return "fms";
    }
  }
  if (settings.net != "usb" && !dev->approved()) return "pending";
  return dev->fmsHeard() ? "ready" : "silent";
}

static bool matchRunning() {
  if (!dev->connected()) return false;
  const char* state = dev->field().state;
  return strcmp(state, "running") == 0 || strcmp(state, "countdown") == 0;
}

static void restartSoon() {
  restarting = true;
  restartAt = millis() + 500;
}

static void hello(JsonDocument& answer) {
  answer["fw"] = KIT_FIRMWARE;
  answer["board_id"] = boardId();
  answer["state"] = connectionState();
  answer["up"] = millis() / 1000;
  IPAddress ip = settings.net == "eth" ? ETH.localIP() : WiFi.localIP();
  if (ip != IPAddress()) answer["ip"] = ip.toString();
  if (settings.net == "wifi" && WiFi.status() == WL_CONNECTED) answer["rssi"] = WiFi.RSSI();
  if (!settings.configured) return;
  JsonObject config = answer["config"].to<JsonObject>();
  config["kind"] = settings.kind;
  config["id"] = settings.id;
  config["name"] = settings.name;
  config["place"] = settings.place;
  config["board"] = settings.board;
  config["net"] = settings.net;
  config["ssid"] = settings.ssid;
  config["fms"] = settings.fms;
  config["port"] = settings.port;
  config["parts"] = settings.parts;
}

static String test(JsonObjectConst request) {
  // During a match only the match decides what the field's outputs do.
  if (matchRunning()) return "a match is running";
  String channel = request["ch"] | "";
  bool moving = anyMoving(channel.c_str());
  uint32_t length = moving ? kTestMovingMs : kTestMs;
  JsonDocument command;
  command.set(request);
  command.remove("galaxia");
  command.remove("ch");
  command.remove("at");
  command["ttl"] = length;
  if (!dev->tryOutput(channel.c_str(), command.as<JsonObjectConst>())) return "there is no output called " + channel;
  tests[channel] = millis() + length;
  return "";
}

void handleRequest(JsonObjectConst request, JsonDocument& answer) {
  const char* what = request["galaxia"] | "";
  answer["galaxia"] = what;
  askedAt = millis();
  String problem;
  if (strcmp(what, "hello") == 0) {
    hello(answer);
  } else if (strcmp(what, "set") == 0) {
    problem = matchRunning() ? "a match is running" : saveSettings(request["config"].as<JsonObjectConst>());
    if (problem.isEmpty()) restartSoon();
  } else if (strcmp(what, "values") == 0) {
    dev->values(answer["values"].to<JsonObject>());
    answer["state"] = connectionState();
  } else if (strcmp(what, "test") == 0) {
    problem = test(request);
  } else if (strcmp(what, "networks") == 0) {
    if (dev->connected()) {
      problem = "the board is connected";
    } else {
      feedLoopWDT();
      int found = WiFi.scanNetworks(false, false, false, 200);
      JsonArray list = answer["networks"].to<JsonArray>();
      for (int i = 0; i < found && i < 20; i++) {
        JsonObject one = list.add<JsonObject>();
        one["ssid"] = WiFi.SSID(i);
        one["rssi"] = WiFi.RSSI(i);
      }
      WiFi.scanDelete();
      if (!setupMode && settings.configured && settings.net == "wifi") {
        WiFi.begin(settings.ssid.c_str(), settings.pass.c_str());
      }
    }
  } else if (strcmp(what, "restart") == 0) {
    if (matchRunning()) {
      problem = "a match is running";
    } else {
      restartSoon();
    }
  } else if (strcmp(what, "forget") == 0) {
    if (matchRunning()) {
      problem = "a match is running";
    } else {
      forgetSettings();
      restartSoon();
    }
  } else {
    problem = "this firmware does not know that request";
  }
  answer["ok"] = problem.isEmpty();
  if (!problem.isEmpty()) answer["error"] = problem;
}

// Lines from the USB port: requests from galaxia-device-setup, and messages from the FMS for a board on its USB cable.
void readUsb() {
  static char line[4096];
  static size_t length = 0;
  while (Serial.available() > 0) {
    int c = Serial.read();
    if (c != '\n') {
      if (length < sizeof(line)) line[length++] = (char)c;  // a longer line is ignored as a whole
      continue;
    }
    size_t used = length;
    length = 0;
    if (used >= sizeof(line) || line[0] != '{') continue;
    if (used >= 11 && strncmp(line, "{\"galaxia\":", 11) == 0) {
      JsonDocument request, answer;
      if (deserializeJson(request, line, used)) {
        answer["ok"] = false;
        answer["error"] = "the request is not valid JSON";
      } else {
        handleRequest(request.as<JsonObjectConst>(), answer);
      }
      String text;
      serializeJson(answer, text);
      text += '\n';
      Serial.write(text.c_str(), text.length());
    } else {
#ifdef GALAXIA_SIMULATED
      JsonDocument simulated;
      if (!deserializeJson(simulated, line, used) && simulatedRequest(simulated.as<JsonObjectConst>())) continue;
#endif
      dev->usbLine(line, used);
    }
  }
}

void startHotspot() {
  if (setupMode) return;
  setupMode = true;
  hotspotAt = millis();
  dev->disconnect();
#ifndef GALAXIA_SIMULATED
  if (settings.net == "wifi") WiFi.disconnect();
  String name = "galaxia-setup-" + boardId();
  WiFi.mode(WIFI_AP_STA);
  WiFi.softAP(name.c_str(), "galaxia-field");
  Serial.printf("Setup page: join the Wi-Fi \"%s\" (password galaxia-field) and open http://192.168.4.1\n",
                name.c_str());
  web = new WebServer(80);
  web->on("/api", HTTP_POST, []() {
    JsonDocument request, answer;
    // Only this page's own script may ask. Another site open on the same phone cannot send this type without the
    // browser asking first, and nobody answers that question here.
    if (web->header("Content-Type") != "application/json" || deserializeJson(request, web->arg("plain"))) {
      web->send(400, "application/json", "{\"ok\":false,\"error\":\"the request is not valid JSON\"}");
      return;
    }
    handleRequest(request.as<JsonObjectConst>(), answer);
    String text;
    serializeJson(answer, text);
    web->sendHeader("Cache-Control", "no-store");
    web->send(200, "application/json", text);
  });
  web->on("/", HTTP_GET, []() { web->send_P(200, "text/html; charset=utf-8", pageHtml); });
  web->onNotFound([]() {
    web->sendHeader("Location", "http://192.168.4.1/");
    web->send(302);
  });
  static const char* wanted[] = {"Content-Type"};
  web->collectHeaders(wanted, 1);
  web->begin();
#endif
}

void loopSetup() {
  uint32_t now = millis();
  if (web != nullptr) web->handleClient();
  for (auto it = tests.begin(); it != tests.end();) {
    if ((int32_t)(now - it->second) >= 0) {
      // Back to what the FMS wants, or off.
      dev->endTry(it->first.c_str());
      it = tests.erase(it);
    } else {
      ++it;
    }
  }
  // A board that has its settings does not stay away from the field because somebody forgot it.
  if (setupMode && settings.configured && now - hotspotAt > kHotspotMs && now - askedAt > kHotspotMs) {
    restartSoon();
  }
  if (restarting && (int32_t)(now - restartAt) >= 0) {
    dev->disconnect();
    Serial.flush();
    delay(100);
    ESP.restart();
  }
}
