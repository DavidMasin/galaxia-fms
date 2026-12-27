// New firmware over the network: {"do":"update","url":"http://<fms>/...","size":...,"sha256":"...","version":"..."}.
// It goes into the half of the flash that is not running, is checked whole before the board switches to it, and has to
// reach the FMS once before it counts; otherwise the board goes back to what it ran before.

#include <HTTPClient.h>
#include <Update.h>
#include <esp_ota_ops.h>
#include <mbedtls/sha256.h>

#include "kit.h"

static String url, wantedHash, wantedVersion;
static size_t wantedSize = 0;
static bool requested = false;
static bool confirmed = false;
static bool onTrial = false;
static const uint32_t kTrialMs = 5 * 60 * 1000;

// Tells the Arduino core to leave that decision to confirmFirmware().
extern "C" bool verifyRollbackLater() { return true; }

void onUpdateCommand(JsonObjectConst command) {
  url = command["url"] | "";
  wantedHash = command["sha256"] | "";
  wantedHash.toLowerCase();
  wantedVersion = command["version"] | "";
  wantedSize = command["size"] | 0;
  requested = true;  // from loop(): this runs inside the MQTT library
}

static String hostOf(const String& address) {
  if (!address.startsWith("http://")) return "";
  int end = address.length();
  for (int i = 7; i < (int)address.length(); i++) {
    if (address[i] == '/' || address[i] == ':' || address[i] == '?' || address[i] == '#') {
      end = i;
      break;
    }
  }
  return address.substring(7, end);
}

static String download() {
  const char* state = dev->field().state;
  if (strcmp(state, "running") == 0 || strcmp(state, "countdown") == 0) return "a match is running";
  if (wantedHash.length() != 64 || wantedSize == 0) return "the FMS sent no size or checksum";
  if (hostOf(url).isEmpty() || hostOf(url) != dev->serverHost()) return "the file is not on the FMS";
#ifdef GALAXIA_SIMULATED
  return "a simulated board has no network for this";
#else
  HTTPClient http;
  http.setConnectTimeout(3000);
  http.setTimeout(3000);
  http.setFollowRedirects(HTTPC_DISABLE_FOLLOW_REDIRECTS);
  if (!http.begin(url)) return "the address is not valid";
  int code = http.GET();
  if (code != 200) return String("the FMS answered ") + code;
  if (http.getSize() > 0 && (size_t)http.getSize() != wantedSize) return "the file has another size";
  if (!Update.begin(wantedSize)) return "it does not fit on this board";
  mbedtls_sha256_context hash;
  mbedtls_sha256_init(&hash);
  mbedtls_sha256_starts(&hash, 0);
  NetworkClient* stream = http.getStreamPtr();
  static uint8_t block[1024];
  size_t done = 0;
  uint32_t lastByte = millis();
  int shown = -1;
  String problem;
  while (done < wantedSize) {
    // The board goes on being a device meanwhile: a stop box keeps its heartbeat.
    feedLoopWDT();
    dev->loop();
    state = dev->field().state;
    if (strcmp(state, "running") == 0 || strcmp(state, "countdown") == 0) {
      problem = "a match started";
      break;
    }
    size_t ready = stream->available();
    if (ready == 0) {
      if (millis() - lastByte > 10000) {
        problem = "the download stopped";
        break;
      }
      delay(1);
      continue;
    }
    size_t want = min(min(ready, sizeof(block)), wantedSize - done);
    int got = stream->read(block, want);
    if (got <= 0) continue;
    lastByte = millis();
    mbedtls_sha256_update(&hash, block, got);
    if (Update.write(block, got) != (size_t)got) {
      problem = "the board could not store it";
      break;
    }
    done += got;
    int percent = done * 100 / wantedSize;
    if (percent / 5 != shown) {
      shown = percent / 5;
      dev->updateStatus((String(percent) + "%").c_str());
    }
  }
  http.end();
  uint8_t digest[32];
  mbedtls_sha256_finish(&hash, digest);
  mbedtls_sha256_free(&hash);
  char hex[65];
  for (int i = 0; i < 32; i++) snprintf(hex + 2 * i, 3, "%02x", digest[i]);
  if (problem.isEmpty() && wantedHash != hex) problem = "the file arrived damaged";
  if (!problem.isEmpty()) {
    Update.abort();
    return problem;
  }
  return Update.end(true) ? "" : "the file is no firmware for this board";
#endif
}

void loopUpdate() {
  static uint32_t started = millis();
  if (!confirmed && !onTrial) {
    esp_ota_img_states_t state;
    onTrial = esp_ota_get_state_partition(esp_ota_get_running_partition(), &state) == ESP_OK &&
              state == ESP_OTA_IMG_PENDING_VERIFY;
    if (!onTrial) confirmed = true;
  }
  if (onTrial && !confirmed && millis() - started > kTrialMs) {
    Serial.println("The new firmware did not reach the FMS; going back to the one before.");
    esp_ota_mark_app_invalid_rollback_and_reboot();
    confirmed = true;  // there is nothing to go back to
  }
  if (!requested) return;
  requested = false;
  Serial.printf("Updating to firmware %s\n", wantedVersion.c_str());
  dev->updateStatus("0%");
  String problem = download();
  if (problem.isEmpty()) {
    dev->updateStatus("restarting");
    dev->loop();
    dev->disconnect();
    delay(200);
    ESP.restart();
  }
  Serial.printf("The update failed: %s\n", problem.c_str());
  dev->updateStatus(("failed: " + problem).c_str());
}

void confirmFirmware() {
  if (confirmed || !onTrial) return;
  confirmed = true;
  esp_ota_mark_app_valid_cancel_rollback();
  Serial.println("The new firmware reached the FMS and stays.");
}
