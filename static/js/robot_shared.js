// What the robot page and the page of a recording share: asking the API, words, and the graph. Whatever comes from the
// robot or from people goes in as text and never as HTML.

const RobotShared = (function () {
  const make = function (tag, classes, text) {
    const node = $(document.createElement(tag)).addClass(classes || "");
    return text === undefined ? node : node.text(text);
  };
  const icon = (name) => make("i", "bi " + name).attr("aria-hidden", "true");
  // The name of a value, which may go on in the next line after each part of it.
  const valueName = (name) => make("td").append(name.split(/(?<=[\/.])/).flatMap((part) => [document.createTextNode(part),
    make("wbr")]));
  const sentence = (text) => text ? text.charAt(0).toUpperCase() + text.slice(1).replace(/([^.!?])$/, "$1.") : "";

  const ask = async function (method, path, body) {
    let response;
    try {
      response = await fetch("/api/v1/robot" + path, {
        method: method, body: body && JSON.stringify(body), headers: body ? {"Content-Type": "application/json"} : {},
        signal: AbortSignal.timeout(20000),
      });
    } catch (error) {
      throw new Error("Galaxia does not answer. Check that it is running on the field's computer.");
    }
    const answer = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error(sentence(answer.error) || "Galaxia answered " + response.status + ".");
    }
    return answer;
  };
  const query = function (names, more) {
    const search = new URLSearchParams(more);
    names.forEach((name) => search.append("name", name));
    return "?" + search;
  };

  const modes = {auto: "Autonomous", teleop: "Driving", test: "Test", disabled: "Disabled", "": "Enabled"};
  const ends = {
    disabled: "Disabled by the driver", e_stop: "Emergency stop", lost: "The link to the robot was lost",
    restarted: "The robot program started again", split: "Went on in the next recording", by_hand: "Stopped by hand",
    interrupted: "Galaxia was closed",
  };

  const number = function (value) {
    if (typeof value !== "number") {
      return "–";
    }
    const size = Math.abs(value);
    return Number(value.toFixed(size >= 1000 ? 0 : size >= 100 ? 1 : size >= 1 ? 2 : 4)).toString();
  };
  const shown = function (value, unit) {
    if (value === null || value === undefined) {
      return "–";
    }
    if (typeof value === "boolean") {
      return value ? "On" : "Off";
    }
    return typeof value === "number" ? number(value) + (unit ? " " + unit : "") : value;
  };
  const length = (seconds) => seconds < 60 ? Math.round(seconds) + " s" :
    Math.floor(seconds / 60) + ":" + String(Math.round(seconds) % 60).padStart(2, "0") + " min";
  const when = function (time) {
    const day = moment(time);
    return (day.isSame(moment(), "day") ? "" : day.format("D MMM") + ", ") + day.format("HH:mm:ss");
  };

  // The name of a recording: what people called it, or else what the robot did.
  const nameOf = function (recording) {
    if (recording.title) {
      return recording.title;
    }
    const done = recording.modes.map((change) => change.mode).filter((mode) => mode !== "disabled");
    const words = [...new Set(done)].map((mode) => modes[mode] || mode);
    return words.length ? words.join(", then ").replace(/, then (.)/g, (_, letter) => ", then " + letter.toLowerCase()) :
      "Recorded by hand";
  };
  // What the field did meanwhile: a practice run with its driver, or a match.
  const fieldOf = (recording) => recording.run ? "practice run" + (recording.driver ? ", " + recording.driver : "") :
    recording.match ? "match " + recording.match : "";
  const codeOf = function (code) {
    if (!code) {
      return "";
    }
    const parts = [code.version || code.project, code.branch, code.changed ? "with changes not committed" : ""];
    return parts.filter(Boolean).join(", ");
  };

  const svg = function (tag, attributes) {
    const node = document.createElementNS("http://www.w3.org/2000/svg", tag);
    Object.entries(attributes).forEach(([name, value]) => node.setAttribute(name, value));
    return node;
  };
  const roundSteps = function (low, high, count) {
    const rough = (high - low) / count;
    const power = Math.pow(10, Math.floor(Math.log10(rough)));
    const step = [1, 2, 5, 10].map((one) => one * power).find((one) => one >= rough);
    const steps = [];
    for (let at = Math.ceil(low / step - 1e-9) * step; at <= high + step * 1e-6; at += step) {
      steps.push(Number(at.toPrecision(12)));
    }
    return steps;
  };

  // Whole minutes or hours between two times of the day, in seconds since 1970.
  const clockSteps = function (from, to, most) {
    const step = [60, 300, 600, 1800, 3600, 7200, 14400, 28800].find((one) => (to - from) / one <= most) || 86400;
    const offset = new Date(to * 1000).getTimezoneOffset() * 60;
    const steps = [];
    for (let at = Math.ceil((from - offset) / step) * step + offset; at <= to; at += step) {
      steps.push(at);
    }
    return steps;
  };

  // A value at a moment: it holds from the time it was set until the next one.
  const valueAt = function (series, at) {
    let low = 0;
    let high = series.times.length;
    while (low < high) {
      const middle = (low + high) >> 1;
      if (series.times[middle] <= at) {
        low = middle + 1;
      } else {
        high = middle;
      }
    }
    return low ? series.values[low - 1] : null;
  };

  // chart makes one graph. draw takes {series: [{color, label, unit, kind, times, values}], from, to, limits, bands,
  // moments, clock, exactClock}, the last two to write times that are of the day. onHover is told the time under the pointer, or null, so that graphs above each other show the same moment;
  // onChoose is told the stretch that was dragged over.
  const chart = function (name, onHover, onChoose) {
    const height = 156;
    const edge = {left: 46, right: 8, top: 16, bottom: 20}; // The names of the modes are above the lines.
    const box = make("div", "robot-chart");
    const now = make("span", "robot-chart-now num");
    const actions = make("span");
    const tip = make("div", "robot-tip d-none");
    const image = svg("svg", {role: "img", height: height, "aria-label": "Graph of " + name});
    box.append(make("div", "robot-chart-head").append(make("span", "robot-chart-name", name), now, actions), image, tip);
    let data = null;
    let width = 0;
    let dragFrom = null;
    const x = (at) => edge.left + (at - data.from) / (data.to - data.from) * (width - edge.left - edge.right);
    const timeAt = function (event) {
      const share = (event.originalEvent.clientX - image.getBoundingClientRect().left - edge.left) / (width - edge.left - edge.right);
      return data.from + Math.min(Math.max(share, 0), 1) * (data.to - data.from);
    };

    const draw = function (next) {
      data = next;
      width = Math.max(image.clientWidth || box.width() || 400, 200);
      image.setAttribute("viewBox", "0 0 " + width + " " + height);
      image.replaceChildren();
      const flags = data.series.some((series) => series.kind === "flag");
      let low = Infinity;
      let high = -Infinity;
      data.series.forEach((series) => series.values.forEach(function (value) {
        if (typeof value === "number") {
          low = Math.min(low, value);
          high = Math.max(high, value);
        }
      }));
      if (flags) {
        low = 0;
        high = 1;
      } else if (low > high) {
        low = 0;
        high = 1;
      } else if (high - low < 1e-6) {
        low -= 1;
        high += 1;
      }
      // A limit that is near shows how near.
      (data.limits || []).forEach(function (limit) {
        const span = high - low;
        if (limit > low - span && limit < high + span) {
          low = Math.min(low, limit);
          high = Math.max(high, limit);
        }
      });
      const room = (high - low) * 0.08;
      low -= room;
      high += room;
      const y = (value) => edge.top + (high - value) / (high - low) * (height - edge.top - edge.bottom);
      const add = (tag, attributes, text) => {
        const node = svg(tag, attributes);
        if (text !== undefined) {
          node.textContent = text;
        }
        image.append(node);
        return node;
      };

      (data.bands || []).forEach(function (band) {
        const from = Math.max(band.from, data.from);
        const to = Math.min(band.to, data.to);
        if (to > from) {
          add("rect", {class: "mode", x: x(from), y: edge.top, width: x(to) - x(from),
            height: height - edge.top - edge.bottom});
          if (x(to) - x(from) > 75) {
            add("text", {x: x(from) + 4, y: edge.top - 5}, band.name);
          }
        }
      });
      (flags ? [0, 1] : roundSteps(low, high, 4)).forEach(function (step) {
        add("line", {class: "grid", x1: edge.left, x2: width - edge.right, y1: y(step), y2: y(step)});
        add("text", {x: edge.left - 6, y: y(step) + 4, "text-anchor": "end"}, flags ? (step ? "On" : "Off") : number(step));
      });
      (data.clock ? clockSteps : roundSteps)(data.from, data.to, Math.max(Math.floor(width / 110), 2)).forEach(function (step) {
        add("text", {x: x(step), y: height - 5, "text-anchor": step >= data.to ? "end" : "middle"},
          data.clock ? data.clock(step) : data.live && step === 0 ? "now" : number(step) + " s");
      });
      (data.limits || []).filter((limit) => limit > low && limit < high).forEach(function (limit) {
        add("line", {class: "limit", x1: edge.left, x2: width - edge.right, y1: y(limit), y2: y(limit)});
      });
      (data.moments || []).filter((at) => at >= data.from && at <= data.to).forEach(function (at) {
        add("line", {class: "moment", x1: x(at), x2: x(at), y1: edge.top, y2: height - edge.bottom});
      });
      [...data.series].reverse().forEach(function (series) { // The first one is on top.
        let path = "";
        let before = null;
        const height = (value) => y(typeof value === "boolean" ? Number(value) : value).toFixed(1);
        series.times.forEach(function (time, i) {
          const value = series.values[i];
          if (value === null || typeof value === "string") {
            before = null;
            return;
          }
          const at = x(Math.min(Math.max(time, data.from), data.to)).toFixed(1);
          path += before === null ? "M" + at + "," + height(value) : "H" + at + "V" + height(value);
          before = value;
        });
        const end = Math.min(series.end === undefined ? data.to : series.end, data.to);
        if (before !== null && end >= data.from) {
          path += "H" + x(end).toFixed(1);
        }
        if (path) {
          add("path", {class: "line", d: path, stroke: series.color});
        }
      });
      const latest = data.series.length === 1 && data.live ? data.series[0] : null;
      now.text(latest ? shown(latest.values.at(-1), latest.unit) : "");
    };

    // point shows the values at a moment, or takes them away.
    const point = function (at) {
      image.querySelectorAll(".cross").forEach((node) => node.remove());
      tip.toggleClass("d-none", at === null || !data);
      if (at === null || !data) {
        return;
      }
      image.append(svg("line", {class: "cross", x1: x(at), x2: x(at), y1: edge.top, y2: height - edge.bottom}));
      tip.empty().append(make("div", "text-secondary", data.clock ? data.exactClock(at) :
        number(Math.round(at * 100) / 100) + " s"));
      data.series.forEach((series) => tip.append(make("div").append(
        make("span", "robot-key").css("background", series.color),
        document.createTextNode((series.label ? series.label + ": " : "") + shown(valueAt(series, at), series.unit)))));
      const right = x(at) > width / 2;
      tip.css({left: right ? "auto" : x(at) + 10, right: right ? width - x(at) + 10 : "auto"});
    };

    $(image).on("pointermove", function (event) {
      if (!data) {
        return;
      }
      const at = timeAt(event);
      onHover(at);
      image.querySelectorAll(".chosen").forEach((node) => node.remove());
      if (dragFrom !== null) {
        image.append(svg("rect", {class: "chosen", x: Math.min(x(dragFrom), x(at)), y: edge.top,
          width: Math.abs(x(at) - x(dragFrom)), height: height - edge.top - edge.bottom}));
      }
    }).on("pointerleave", () => dragFrom === null && onHover(null));
    if (onChoose) {
      $(image).on("pointerdown", function (event) {
        if (data && event.originalEvent.pointerType !== "touch") {
          dragFrom = timeAt(event);
          image.setPointerCapture(event.originalEvent.pointerId);
        }
      }).on("pointerup pointercancel", function (event) {
        image.querySelectorAll(".chosen").forEach((node) => node.remove());
        const from = dragFrom;
        dragFrom = null;
        if (from !== null && event.type === "pointerup" && Math.abs(x(timeAt(event)) - x(from)) > 10) {
          onChoose(Math.min(from, timeAt(event)), Math.max(from, timeAt(event)));
        }
      });
    }
    return {box: box, actions: actions, draw: draw, point: point, redraw: () => data && draw(data)};
  };

  return {ask, chart, codeOf, ends, fieldOf, icon, length, make, modes, nameOf, number, query, shown, valueName, when};
})();
