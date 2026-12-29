// The line of one driver's results in one exercise. Every run has the same room, so that an evening of ten runs can be read
// beside a week without any; the days stand below.

const PracticeChart = (function () {
  const HEIGHT = 200, TOP = 26, BOTTOM = 28, RIGHT = 16;

  // Round numbers for the axis that take in every value: at most five, in steps of 1, 2 or 5.
  const ticks = function (values) {
    let low = Math.min(...values), high = Math.max(...values);
    if (low === high) {
      [low, high] = [Math.max(0, low - 1), high + 1];
    }
    const rough = (high - low) / 3, size = Math.pow(10, Math.floor(Math.log10(rough)));
    const step = [1, 2, 5, 10].map(one => one * size).find(one => one >= rough);
    const first = Math.floor(low / step + 1e-9), last = Math.ceil(high / step - 1e-9);
    return Array.from({length: last - first + 1}, (_, index) => Number(((first + index) * step).toPrecision(12)));
  };

  // The first run of each day, leaving out days whose words would run into the ones before.
  const days = function (points, place, room) {
    const found = [];
    let day = "", edge = -Infinity;
    points.forEach(function (point, index) {
      const text = moment(point.at).format("D MMM");
      if (text !== day && place(index) >= edge + room) {
        found.push({index: index, text: text});
        edge = place(index);
      }
      day = text;
    });
    return found;
  };

  const draw = function (box, exercise) {
    const width = Math.max(260, box.clientWidth), points = exercise.points;
    const scale = ticks(points.map(point => point.value));
    const left = 12 + 8 * Math.max(...scale.map(value => String(value).length));
    const x = index => points.length === 1 ? (left + width - RIGHT) / 2 :
      left + 8 + index * (width - RIGHT - left - 16) / (points.length - 1);
    // The best is written on the side of the line where nothing can lie: above it, or below it where less is better.
    const less = exercise.better !== "more", foot = HEIGHT - BOTTOM - (less ? 20 : 0);
    const y = value => TOP + (scale.at(-1) - value) / (scale.at(-1) - scale[0]) * (foot - TOP);
    const node = function (name, attributes, text) {
      const made = document.createElementNS("http://www.w3.org/2000/svg", name);
      Object.entries(attributes).forEach(([key, value]) => made.setAttribute(key, value));
      made.textContent = text || "";
      svg.append(made);
      return made;
    };
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 " + width + " " + HEIGHT);
    svg.setAttribute("role", "img");
    svg.setAttribute("aria-label", exercise.name + ", " + points.length + " results. The best is " + exercise.best.text +
      ". They are in the table below.");
    scale.forEach(function (value) {
      node("line", {class: "chart-grid", x1: left, x2: width - RIGHT, y1: y(value), y2: y(value)});
      node("text", {class: "chart-axis", x: left - 6, y: y(value) + 4, "text-anchor": "end"}, String(value));
    });
    days(points, x, 52).forEach(day => node("text",
      {class: "chart-axis", x: Math.min(x(day.index), width - 24), y: HEIGHT - 8, "text-anchor": "middle"}, day.text));
    const cross = node("line", {class: "chart-cross", y1: TOP, y2: foot, visibility: "hidden"});
    node("polyline", {class: "chart-line", points: points.map((point, index) => x(index) + "," + y(point.value)).join(" ")});
    const best = points.findIndex(point => point.runId === exercise.best.runId);
    points.forEach(function (point, index) {
      // With many runs the line is enough; the best and the last stay marked.
      if (points.length <= 40 || index === best || index === points.length - 1) {
        node("circle", {class: "chart-dot", cx: x(index), cy: y(point.value), r: index === best ? 6 : 4});
      }
    });
    const words = "Best " + exercise.best.text, room = words.length * 4;
    node("text", {
      class: "chart-label", x: Math.min(Math.max(x(best), left + room), width - RIGHT - room), "text-anchor": "middle",
      y: y(exercise.best.value) + (less ? 20 : -12),
    }, words);

    const tip = document.createElement("div");
    tip.className = "chart-tip d-none";
    const hide = function () {
      cross.setAttribute("visibility", "hidden");
      tip.classList.add("d-none");
    };
    svg.addEventListener("pointermove", function (event) {
      const at = (event.clientX - svg.getBoundingClientRect().left) / svg.clientWidth * width;
      const index = points.reduce((near, _, one) => Math.abs(x(one) - at) < Math.abs(x(near) - at) ? one : near, 0);
      cross.setAttribute("x1", x(index));
      cross.setAttribute("x2", x(index));
      cross.setAttribute("visibility", "visible");
      const value = document.createElement("b");
      value.textContent = points[index].text;
      tip.replaceChildren(value, moment(points[index].at).format(" D MMM, HH:mm"));
      tip.classList.remove("d-none");
      const place = x(index) / width * box.clientWidth;
      tip.style.left = Math.min(Math.max(0, place - tip.offsetWidth / 2), box.clientWidth - tip.offsetWidth) + "px";
    });
    svg.addEventListener("pointerleave", hide);
    box.replaceChildren(svg, tip);
  };

  return {draw: draw, ticks: ticks, days: days};
})();
