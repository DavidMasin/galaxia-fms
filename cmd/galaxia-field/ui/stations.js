"use strict";
// Driver stations on the Access tab: letting a driver station app in once, by its own key. Uses $, el, api and toast
// from app.js. See docs/access.md.

(() => {
  let timer = null;

  // The tab opens and closes through accessTab (access.js); this part goes with it.
  const accessTab = window.accessTab;
  window.accessTab = (show) => {
    accessTab(show);
    clearInterval(timer);
    if (show) {
      load();
      timer = setInterval(load, 3000);
    }
  };

  async function load() {
    try {
      render(await api("/api/driver-stations"));
    } catch (error) {
      $("#stations-part").classList.remove("hidden");
      $("#stations-list").replaceChildren(el("div", { class: "muted" }, error.message));
    }
  }

  async function change(action, key, done) {
    try {
      render(await api("/api/driver-stations", { method: "POST", body: { action, key } }));
      toast(done);
    } catch (error) {
      toast(error.message, true);
    }
  }

  // Those that ask are above, with the computers that ask for the robot; see joining.js.
  function render(all) {
    const stations = all.filter((station) => station.state !== "asking");
    $("#stations-part").classList.toggle("hidden", !stations.length);
    $("#stations-list").replaceChildren(...stations.map((station) => {
      const about = [station.nameNow && `now called ${station.nameNow}`, station.address || "Not seen since this app started",
        station.mac, station.code && `code ${station.code}`].filter(Boolean).join(" · ");
      const lines = [el("div", { class: "check-title" }, station.name), el("div", { class: "binding-what" }, about)];
      if (station.byAddress) {
        lines.push(el("div", { class: "binding-what" }, "It may also switch the field by its address alone, which another computer can copy" +
          (station.addressRule ? "." : ". That comes from its switch port's rule on the Network tab.")));
      }
      const buttons = [station.addressRule && station.works && el("button", { class: "btn small",
            title: "Its browser, such as the practice timer's page, then needs a sign-in to Galaxia",
            onclick: () => change("keyonly", station.key, "It goes by its key only from now on") }, "Stop going by its address"),
          el("button", { class: "btn small", onclick: () => change("remove", station.key, `${station.name} has to be let in again`) }, "Take it off")];
      return el("div", { class: "binding" }, el("div", {}, ...lines),
        el("div", { class: "pill" + (station.here ? " ok" : "") }, station.here ? "Let in" : "Let in, not running"),
        el("div", { class: "net-buttons" }, ...buttons));
    }));
  }
})();
