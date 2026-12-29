"use strict";
// The sign hangs on a wall for a whole evening, so it follows what the field says.

(() => {
  const $ = (id) => document.getElementById(id);
  let drawn = "";

  function draw(page) {
    if (page === drawn) return;
    drawn = page;
    const code = qrcode(0, "M");
    code.addData(page);
    code.make();
    $("qr").innerHTML = code.createSvgTag({ cellSize: 4, margin: 16, scalable: true });
    $("qr").setAttribute("aria-label", "QR code of " + page);
  }

  async function look() {
    try {
      const start = await (await fetch("/api/join")).json();
      draw(start.page);
      if ($("address")) {
        $("address").textContent = start.page;
        $("name").textContent = start.short;
        $("short").classList.toggle("hidden", !start.short);
      }
      $("waits").textContent = start.waits;
      $("waits").classList.toggle("hidden", !start.waits);
    } catch (error) {
      // The field app may be starting again. What the sign says is still right.
    }
  }

  draw($("qr").dataset.page);
  setInterval(look, 10000);
})();
