---
title: Without our library
description: Connect any program or board to Galaxia FMS over HTTP, MQTT or WebSocket - the protocol in short, with programs that run.
---

# Without our library

How to connect something that none of [our libraries](index.md) is for, such as a PLC, another language or a board that we do not
know. For people who have written a network program before. Every rule is in [Field devices](../devices.md); this is the short way in.

> [!NOTE]
> **Tried in simulation only.** The programs on this page ran against a real FMS program on one computer, and not on a field.

## Choose the way in

| Way | Address | Take it for |
|---|---|---|
| HTTP | `http://<fms>:8080/api/v1/devices/...` | The simplest: a script that sends something now and then. No stop buttons |
| MQTT | `<fms>:1883` | Everything else. Most boards have a library for it |
| WebSocket | `ws://<fms>:8080/api/v1/devices/ws` | A program without MQTT |
| USB | 115200 baud, one JSON object in each line | A board without a network |

`<fms>` is the address of the computer with the FMS, such as `10.0.100.5`. Nothing here is encrypted: the token can be read by
others on the same network, so use it nowhere else.

## The shortest: HTTP

First tell the FMS what the device is. This is its **manifest**:

```sh
FMS=http://10.0.100.5:8080
TOKEN="<your token>"

curl -X PUT "$FMS/api/v1/devices/counter-1/manifest" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"proto":1,"id":"counter-1","name":"My counter","channels":[{"id":"count","dir":"in","type":"counter"}]}'
```

It answers `{"approved":false}`. Press **Approve** on **Setup → Devices**. Then send the total, first 0 and after each ball the new total:

```sh
curl -X POST "$FMS/api/v1/devices/counter-1/in/count" \
  -H "Authorization: Bearer $TOKEN" -d '{"v":0}'
curl -X POST "$FMS/api/v1/devices/counter-1/in/count" \
  -H "Authorization: Bearer $TOKEN" -d '{"v":1}'
```

An answer without text (status 204) means yes. The device counts as gone 15 seconds after its last message, so send something
more often than that. How to read outputs over HTTP is in [HTTP](../devices.md#http).

## A whole device: MQTT

```mermaid
sequenceDiagram
    participant D as Device
    participant F as FMS
    D->>F: connect (id, token, last will "offline")
    D->>F: manifest, kept by the broker
    D->>F: status, every 5 seconds
    D->>F: subscribe to the field, its outputs and commands
    F->>D: the clock, every second
    D->>F: in/count {"v":0}
    D->>F: in/count {"v":1}
    F->>D: out/lamp {"v":1}
```

This one has a counter and a lamp. It is in Python with [paho-mqtt](https://pypi.org/project/paho-mqtt/) 2 (`pip install paho-mqtt`), and
uses nothing that other MQTT libraries do not have:

```python
import json
import time

import paho.mqtt.client as mqtt

FMS = "10.0.100.5"
ID = "counter-1"
TOKEN = "<your token>"
TOPIC = "galaxia/v1/dev/" + ID + "/"
MANIFEST = {
    "proto": 1,
    "id": ID,
    "name": "My counter",
    "channels": [
        {"id": "count", "dir": "in", "type": "counter"},
        {"id": "lamp", "dir": "out", "type": "digital"},
    ],
}

total = 0
seq = 0
last_clock = 0.0


def send(topic, value, retain=False):
    client.publish(TOPIC + topic, json.dumps(value), qos=0, retain=retain)


def send_total():
    global seq
    seq += 1
    send("in/count", {"v": total, "seq": seq})


def lamp(on):
    print("lamp", "on" if on else "off")


def on_connect(client, userdata, flags, reason, properties):
    if reason.is_failure:
        print("The FMS refused the device:", reason)
        return
    send("manifest", MANIFEST, retain=True)
    send("status", {"online": True}, retain=True)
    send_total()  # Where the count starts.
    client.subscribe("galaxia/v1/field/#")
    client.subscribe(TOPIC + "out/+")  # Refused until the device is approved.
    client.subscribe(TOPIC + "cmd")


def on_message(client, userdata, message):
    global last_clock
    command = json.loads(message.payload) if message.payload else {}
    if message.topic == "galaxia/v1/field/clock":
        last_clock = time.monotonic()
    elif message.topic == TOPIC + "out/lamp":
        lamp(command.get("v", 0) != 0)  # An empty message means off.


client = mqtt.Client(mqtt.CallbackAPIVersion.VERSION2, client_id=ID)
client.username_pw_set(ID, TOKEN)
client.will_set(TOPIC + "status", json.dumps({"online": False}), retain=True)
client.on_connect = on_connect
client.on_message = on_message
client.on_disconnect = lambda *_: lamp(False)
client.connect_async(FMS, 1883, keepalive=15)
client.loop_start()

while True:
    time.sleep(5)  # Your own program goes here.
    total += 1
    send_total()
    send("status", {"online": True}, retain=True)
    if time.monotonic() - last_clock > 2.5:
        lamp(False)  # Connected, but the FMS says nothing any more.
```

Start it, press **Approve**, and it counts one every five seconds on **Setup → Devices**. The FMS ends the connection when you approve: the
library connects again, and only then may it hear its outputs.

## What a good device does

- **Connects again by itself**, also right after it was approved.
- **Sends the manifest first**, then the status, then the present value of each input.
- **Counts up and sends the total**, not "one more". Then a lost message loses nothing.
- **Drops what it could not send.** A button that was pressed during a break must not arrive seconds later.
- **Switches its outputs off without the FMS**: when the connection is lost, or after 2.5 seconds without `field/clock`.
- **Says `"moving": true` only if it obeys `ttl`**: a command for a moving part is good for that many milliseconds, and the part stops
  unless the command is repeated. [Moving parts](../devices.md#moving-parts) has the rules. Do not build one before you have read them.
- **Sends a heartbeat every 200 ms if it has a stop button**, and wires the button normally closed: [Safety](../devices.md#safety).

> [!WARNING]
> A stop button through your own program and the FMS is an extra stop. The robot's main breaker stays within reach.
>
> **In two modes it stops no robot:** in **Normal mode** and in
> [FMS mode, driver stations in control](../field-modes.md#fms-mode-with-the-driver-stations-in-control).
> There only the Driver Station's own stop and the main breaker stop a robot.
> What each stop does in each mode: [Stopping a robot](https://galaxia5987.github.io/galaxia-fms/run/stops/).

## If it does not work

| You see | It means |
|---|---|
| MQTT code 2 | The id is not allowed: lowercase letters, digits and dashes, and not `plc` or `inline` |
| MQTT code 4, HTTP 401 | Wrong token. Is the MQTT user name the id? |
| MQTT code 5, HTTP 403 | Blocked. Over HTTP also: not approved yet |
| HTTP 400, 422 | The FMS cannot read the message, or refuses it. The answer says why |
| The subscription to `out/+` is refused | The device is not approved yet |
| Nothing counts | The first total is only the start. Send 0 first, and is the device approved? |

**Setup → Devices** shows the last thing that the FMS refused from each device, and why.

## Next

- [Field devices](../devices.md): every topic, field and rule
- [The same device without a board](../devices.md#the-device-pages): `galaxia-fms device sim`, to compare with yours
- [How our libraries behave](https://github.com/Galaxia5987/galaxia-fms/blob/main/sdk/README.md#behaviour-shared-by-every-sdk), choice by choice
