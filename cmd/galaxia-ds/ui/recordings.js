"use strict";
// What the recordings' window shows while the camera program does not run here, or is one from before its library. As
// soon as there is a library, the window goes there.
const make = (tag, properties = {}, ...children) => {
  const node = Object.assign(document.createElement(tag), properties);
  node.append(...children);
  return node;
};
const main = document.getElementById("main");
let shown = "";

const minutes = (seconds) => `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, "0")}`;
// An evening goes on after midnight.
const dayOf = (at) => new Date(new Date(at).getTime() - 5 * 3600e3)
  .toLocaleDateString("en-GB", { weekday: "long", day: "numeric", month: "long", year: "numeric" });

function off() {
  return [make("section", { className: "card" },
    make("h1", {}, "The camera program is not running"),
    make("p", {}, "It makes the recordings on this computer and has them. This page goes on by itself when it runs."),
    make("ol", {},
      make("li", {}, "Open the folder ", make("b", {}, "galaxia-cameras"), " on this computer."),
      make("li", {}, "Start ", make("b", {}, "start-receiver.bat"), " in it. From then on it starts with the computer.")),
    make("p", { className: "muted" }, "No such folder? Then another computer receives the cameras, and the recordings can only be seen there."))];
}

function none(address) {
  return [make("section", { className: "card" },
    make("h1", {}, "The camera program here keeps no recordings"),
    make("p", {}, "It runs and shows the cameras, but this version or its settings do not record."),
    make("p", {}, make("a", { className: "btn", href: address }, "Open the cameras page")))];
}

function old(address, list) {
  const nodes = [make("section", { className: "card" },
    make("h1", {}, "Recordings"),
    make("p", { className: "muted" }, "The camera program here is an older one, so this is a plain list. A newer one has pictures, search, and all cameras at once."))];
  if (!list.length) nodes.push(make("p", {}, "Nothing has been recorded on this computer yet."));
  let day = "";
  for (const one of list) {
    if (dayOf(one.started) !== day) nodes.push(make("h2", {}, day = dayOf(one.started)));
    const names = new Set((one.cameras || []).filter((camera) => camera.file).map((camera) => camera.name));
    const cells = [make("span", {}, new Date(one.started).toLocaleTimeString("en-GB").slice(0, 5)),
      make("b", {}, [one.match || "Recording", one.run && one.run.part, one.run && one.run.driver].filter(Boolean).join(", ")),
      make("span", {}, `${names.size} ${names.size === 1 ? "camera" : "cameras"}`),
      make("span", {}, one.going_on ? "Recording now" : minutes(one.seconds))];
    nodes.push(one.going_on ? make("div", { className: "row" }, ...cells)
      : make("a", { className: "row", href: `${address}recordings/review?${new URLSearchParams({ id: one.id })}` }, ...cells));
  }
  return nodes;
}

async function look() {
  let view;
  try {
    view = await (await fetch("/api/recordings")).json();
  } catch {
    return main.replaceChildren(make("p", {}, "Galaxia Driver Station is closed. Start it again to see the recordings."));
  }
  if (view.state === "ready") return location.replace(view.address);
  const now = JSON.stringify(view);
  if (now === shown) return;
  shown = now;
  main.replaceChildren(...(view.state === "off" ? off() : view.state === "none" ? none(view.address) : old(view.address, view.list)));
}

(async () => {
  for (;;) {
    await look();
    await new Promise((done) => setTimeout(done, 3000));
  }
})();
