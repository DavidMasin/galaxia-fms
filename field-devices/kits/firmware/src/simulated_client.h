// Only for tests with a simulated board, which has no network: carries the one connection to the FMS over the second
// serial port. The other end is test/run_qemu.py. Each frame is a type, a length (two bytes, low first) and that many
// bytes: O open, C close, D data, both ways; the other end answers O with O or C.
#pragma once

#include <Arduino.h>
#include <Client.h>

class SimulatedClient : public Client {
 public:
  void begin() {
    port_.setRxBufferSize(16384);
    port_.begin(921600, SERIAL_8N1, 16, 17);
  }
  int connect(IPAddress, uint16_t port) override { return connect("", port); }
  int connect(const char*, uint16_t) override {
    length_ = at_ = 0;
    open_ = false;
    frame('O', nullptr, 0);
    uint32_t start = millis();
    while (!open_ && millis() - start < 2000) {
      if (pump() == 'C') return 0;
      delay(1);
    }
    return open_ ? 1 : 0;
  }
  size_t write(uint8_t b) override { return write(&b, 1); }
  size_t write(const uint8_t* data, size_t size) override {
    if (!open_) return 0;
    for (size_t sent = 0; sent < size; sent += 1024) frame('D', data + sent, min((size_t)1024, size - sent));
    return size;
  }
  int available() override {
    pump();
    return length_ - at_;
  }
  int read() override {
    uint8_t b;
    return read(&b, 1) == 1 ? b : -1;
  }
  int read(uint8_t* out, size_t size) override {
    pump();
    size_t n = min(size, length_ - at_);
    memcpy(out, buffer_ + at_, n);
    at_ += n;
    return n;
  }
  int peek() override { return available() ? buffer_[at_] : -1; }
  void flush() override {}
  void stop() override {
    if (open_) frame('C', nullptr, 0);
    open_ = false;
  }
  uint8_t connected() override {
    pump();
    return open_ || at_ < length_;
  }
  operator bool() override { return open_; }

 private:
  void frame(char type, const uint8_t* data, size_t size) {
    uint8_t head[3] = {(uint8_t)type, (uint8_t)size, (uint8_t)(size >> 8)};
    port_.write(head, 3);
    if (size) port_.write(data, size);
  }
  // Takes in what has arrived; returns the type of the last whole frame that was not data.
  char pump() {
    char last = 0;
    if (at_ == length_) at_ = length_ = 0;
    while (port_.available() > 0) {
      int c = port_.read();
      if (have_ < 3) {
        head_[have_++] = c;
        if (have_ < 3) continue;
        left_ = head_[1] | (head_[2] << 8);
      } else {
        if (length_ < sizeof(buffer_)) buffer_[length_++] = c;
        left_--;
      }
      if (left_ > 0) continue;
      have_ = 0;
      if (head_[0] == 'O') open_ = true;
      if (head_[0] == 'C') open_ = false;
      if (head_[0] != 'D') last = head_[0];
    }
    return last;
  }

  HardwareSerial port_{2};
  bool open_ = false;
  uint8_t buffer_[16384];
  size_t length_ = 0, at_ = 0;
  uint8_t head_[3];
  int have_ = 0;
  size_t left_ = 0;
};
