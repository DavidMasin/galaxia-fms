// The workshop screen: draws the tiles of workshop_tiles.js from what Galaxia sends, and says so when it is silent.

$(function () {
  // Galaxia sends something at least every two seconds.
  const lostAfterMs = 6000;
  let message = null;
  let receivedAt = performance.now();
  const drawn = {};

  const make = (tag, classes, text) => $(document.createElement(tag)).addClass(classes).text(text);

  const drawTile = function (tile) {
    const node = $("<section class='tile'></section>").attr({id: "tile-" + tile.id, "data-tone": tile.tone});
    node.append(make("h2", "", tile.title));
    if (tile.big) {
      node.append(make("div", "big" + (tile.short ? " short" : ""), tile.big));
    }
    if (tile.qr) {
      const qr = qrcode(0, "M");
      qr.addData(tile.qr);
      qr.make();
      node.append($("<div class='qr'></div>").html(qr.createSvgTag({cellSize: 4, margin: 8, scalable: true})));
    }
    return node.append(tile.lines.map((line) => make("p", line.look, line.text)));
  };

  // Draws only what changed, as a TV's browser is slow.
  const drawRow = function (row, tiles) {
    const old = drawn[row] || [];
    const same = old.length === tiles.length && old.every((tile, index) => tile.id === tiles[index].id);
    if (!same) {
      $("#" + row).empty().append(tiles.map(drawTile));
    } else {
      tiles.forEach(function (tile, index) {
        if (JSON.stringify(tile) !== JSON.stringify(old[index])) {
          $("#" + row).children().eq(index).replaceWith(drawTile(tile));
        }
      });
    }
    drawn[row] = tiles;
  };

  const setText = function (id, text) {
    const node = document.getElementById(id);
    if (node.textContent !== text) {
      node.textContent = text;
    }
  };

  const draw = function () {
    const passed = performance.now() - receivedAt;
    const lost = passed > lostAfterMs;
    document.getElementById("lost").hidden = !lost;
    setText("lost", "Galaxia does not answer. Nothing here says how things are now.");
    // An old time on the wall is worse than none.
    setText("clock", message === null || lost ? "" : message.clock);
    if (message === null) {
      return;
    }
    const tiles = WorkshopTiles.tiles(message, passed, lost);
    drawRow("mainTiles", tiles.main);
    drawRow("otherTiles", tiles.other);
    setText("foot", tiles.foot);
  };

  // Keeps the TV from going to sleep, where its browser can. Over plain HTTP most cannot.
  const stayAwake = function () {
    if (navigator.wakeLock && document.visibilityState === "visible") {
      navigator.wakeLock.request("screen").catch(function () {});
    }
  };
  document.addEventListener("visibilitychange", stayAwake);
  stayAwake();

  setInterval(draw, 200);
  new CheesyWebsocket("/displays/workshop/websocket", {
    workshop: function (event) {
      if (event.data !== null) {
        message = event.data;
        receivedAt = performance.now();
        draw();
      }
    },
  });
});
