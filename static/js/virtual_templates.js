// The virtual devices people can start from, on the virtual devices and the Field electronics pages.

// Kinds of device to start from. Each is an ordinary manifest; the page adds nothing a real board could not send.
const VIRTUAL_TEMPLATES = [
  {
    label: "Button", id: "virtual-button", name: "Virtual button",
    channels: [{id: "button", dir: "in", type: "digital", name: "Button"}],
  },
  {
    label: "Beam-break counter", id: "virtual-counter", name: "Virtual beam break",
    channels: [
      {id: "count", dir: "in", type: "counter", name: "Count"},
      {id: "beam", dir: "in", type: "digital", name: "Beam broken"},
    ],
  },
  {
    label: "E-stop box", id: "virtual-estop", name: "Virtual E-stop box",
    channels: [
      {id: "stop", dir: "in", type: "digital", safety: true, name: "E-stop"},
      {id: "light", dir: "out", type: "digital", name: "Indicator"},
    ],
  },
  {
    label: "Analog sensor", id: "virtual-sensor", name: "Virtual analog sensor",
    channels: [{id: "level", dir: "in", type: "analog", name: "Level", unit: "kg", min: 0, max: 40}],
  },
  {
    label: "RFID reader", id: "virtual-rfid", name: "Virtual RFID reader",
    channels: [{id: "tag", dir: "in", type: "text", name: "Tag"}],
  },
  {
    label: "LED strip (30 px)", id: "virtual-strip", name: "Virtual LED strip",
    channels: [{id: "strip", dir: "out", type: "led_strip", pixels: 30, name: "Strip"}],
  },
  {
    label: "Stack light (4 relays)", id: "virtual-stack", name: "Virtual stack light",
    channels: [
      {id: "red", dir: "out", type: "relay", name: "Red lamp"},
      {id: "amber", dir: "out", type: "relay", name: "Amber lamp"},
      {id: "green", dir: "out", type: "relay", name: "Green lamp"},
      {id: "buzzer", dir: "out", type: "relay", name: "Buzzer"},
    ],
  },
];
