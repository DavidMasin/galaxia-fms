// The guide for a new field. The server knows what is done; this loads the page again when that changes.

$(function () {
  const guide = $("#setupGuide");
  let shown = null;

  $(".guide-qr").each(function () {
    const qr = qrcode(0, "M");
    qr.addData($(this).attr("data-link"));
    qr.make();
    $(this).html(qr.createSvgTag({cellSize: 4, margin: 8, scalable: true}));
  });

  const reload = function () {
    // Without the message of the step before.
    location.replace(location.pathname);
  };

  // Loading the page again would lose what somebody is typing.
  const typing = function () {
    return guide.find("input[type=text], input[type=password]").get().some(function (input) {
      return input === document.activeElement || input.value !== input.defaultValue;
    });
  };

  const look = function () {
    DevicePages.request("GET", "/setup/guide/state").then(function (state) {
      const now = JSON.stringify(state);
      if (shown === null) {
        shown = now;
      } else if (now !== shown && !typing()) {
        reload();
      }
    }).catch(function () { /* The FMS is starting again, or the login ran out: the page stays as it is. */ });
  };
  look();
  setInterval(look, 2000);

  const change = function (body) {
    DevicePages.post("/setup/guide/change", body).then(reload).catch(DevicePages.fail);
  };
  guide.on("click", ".guide-skip", function () {
    change({step: $(this).attr("data-step"), skip: $(this).attr("data-skip") === "true"});
  });
  $("#hideGuide").on("click", function () { change({hidden: true}); });

  $("#rehearse").on("click", function () {
    if (confirm("This plays a real match on the field: lights, sounds and moving parts work, and every robot is " +
      "bypassed. Is everyone off the field?")) {
      DevicePages.post("/setup/automation/rehearsal", {}).then(reload).catch(DevicePages.fail);
    }
  });
});
