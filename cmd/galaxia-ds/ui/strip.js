"use strict";
// The strip (strip.go): what the app says, in words, in one line. What does not fit is counted at the end.
const box = document.getElementById("items");
let shown = "";
let answered = Date.now();

function part(tag, name, text) {
  const node = document.createElement(tag);
  node.className = name;
  node.textContent = text;
  return node;
}

function itemNode(item) {
  const node = part(item.link ? "a" : "span", `item ${item.kind} ${item.level || ""}`, "");
  if (item.link) Object.assign(node, { href: item.link, target: "_blank", rel: "noopener" });
  if (item.title) node.title = item.title;
  if (item.level) node.append(part("span", "mark", ""));
  if (item.label) node.append(part("span", "label", item.label));
  node.append(part("span", "text", item.text));
  if (item.ask) {
    const button = part("button", "ask", "Ask for more");
    button.onclick = async () => {
      button.disabled = true;
      button.textContent = "Asking…";
      const response = await fetch("/api/reach/ask", { method: "POST" }).catch(() => null);
      if (!response || !response.ok) button.textContent = "Not asked: try again";
      button.disabled = false;
    };
    node.append(button);
  }
  if (item.mark) node.append(markButton());
  return node;
}

// Only for the mouse: the Driver Station hears Space and Enter from every window, so nobody should learn to press them
// here. It acts as it is pressed, because what stands beside it changes every second and the button with it.
let marked = "Mark this moment";
function markButton() {
  const button = part("button", "ask now", marked);
  button.title = "Puts a mark on the film, to find this moment again";
  button.tabIndex = -1;
  const say = (text) => {
    marked = text;
    for (const one of document.querySelectorAll(".now")) one.textContent = text;
  };
  button.onpointerdown = async (event) => {
    event.preventDefault();
    if (event.button || marked === "Marking…") return;
    say("Marking…");
    const response = await fetch("/api/recordings/mark", { method: "POST" }).catch(() => null);
    say(response?.ok ? "Marked" : "Not marked");
    setTimeout(() => { if (marked !== "Marking…") say("Mark this moment"); }, 1500);
  };
  button.onmousedown = (event) => event.preventDefault(); // It does not take the keyboard.
  button.onclick = (event) => { event.preventDefault(); event.stopPropagation(); }; // Nor follow the link it stands in.
  return button;
}

// fit hides what does not fit whole, half a sensor's name says nothing: from the end, and last what needs a look.
function fit() {
  const nodes = [...box.children];
  for (const node of nodes) node.hidden = false;
  const more = document.getElementById("more");
  more.textContent = "";
  const calm = (node) => !node.matches(".warn, .bad");
  const rest = nodes.slice(1).reverse();
  let hidden = 0;
  for (const node of [...rest.filter(calm), ...rest.filter((node) => !calm(node))]) {
    if (box.scrollWidth <= box.clientWidth) break;
    node.hidden = true;
    more.textContent = `and ${++hidden} more`;
  }
  more.title = nodes.filter((node) => node.hidden).map((node) => [...node.children].map((child) => child.textContent).join(" ").trim()).join("\n");
}

function show(items) {
  const key = JSON.stringify(items);
  if (key === shown) return;
  shown = key;
  // A button keeps the keyboard's place and what it says while only something else on the strip changed.
  const old = [...box.children];
  box.replaceChildren(...items.map((item, i) => {
    const same = JSON.stringify(item);
    if (old[i] && old[i].dataset.item === same) return old[i];
    const node = itemNode(item);
    node.dataset.item = same;
    return node;
  }));
  fit();
}

// The field ends this computer's time sooner after a warning that was seen than after one that nobody saw.
let told = false;
function tell(items) {
  const wanted = items.some((item, i) => item.tell && box.children[i] && !box.children[i].hidden);
  if (wanted && !told && document.visibilityState === "visible") {
    told = true;
    setTimeout(() => { told = false; }, 5000); // Asked again while the field has not heard it.
    fetch("/api/reach/end-seen", { method: "POST" }).catch(() => {});
  }
}

async function refresh() {
  try {
    const response = await fetch("/api/strip", { signal: AbortSignal.timeout(2000) });
    if (!response.ok) throw new Error(response.statusText);
    const { items } = await response.json();
    show(items);
    tell(items);
    answered = Date.now();
  } catch (error) {
    // What was true before must not stand here as if it still were.
    if (Date.now() - answered > 2500) show([{ kind: "robot", text: "Galaxia Driver Station does not answer", level: "warn" }]);
  }
  setTimeout(refresh, 400);
}
refresh();
document.getElementById("hide").onclick = () => fetch("/api/strip/hide", { method: "POST" }).catch(() => {});
window.addEventListener("resize", fit);
document.fonts.ready.then(fit);
