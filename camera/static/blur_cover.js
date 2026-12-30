// Covers the areas of a camera's picture that somebody chose to blur, wherever that picture is shown. The covers are the
// picture itself in a few large, soft blocks: that takes hardly any work, and nobody can sharpen it again.
//
//   import { cover } from "/static/blur_cover.js";
//   cover(place, name, player);
//
// A picture is not shown before it is known what of it to cover. OBS shows the live stream's cameras through this.

const BLOCKS = 8;  // Along the longer side of an area.

let known;  // By camera; undefined until the camera program has said it once.

async function ask() {
  try {
    const answer = await fetch("/blur.json", { cache: "no-store" });
    if (answer.ok) known = (await answer.json()).cameras || {};
    else if (answer.status === 404) known = {};  // A camera program that cannot blur.
  } catch { }  // What was known goes on.
  setTimeout(ask, 1000);
}

// Where a picture lies in its place, as CSS puts it there with object-fit.
export function lie(place, picture, fit) {
  const scale = Math[fit === "contain" ? "min" : "max"](place.width / picture.width, place.height / picture.height);
  const width = picture.width * scale, height = picture.height * scale;
  return { x: (place.width - width) / 2, y: (place.height - height) / 2, width, height };
}

export function cover(place, name, player) {
  if (!cover.asks) {
    cover.asks = true;
    ask();
  }
  const covers = [];
  place.style.visibility = "hidden";

  function draw() {
    if (!place.isConnected) return;
    requestAnimationFrame(draw);
    if (!known) return;
    const areas = known[name]?.areas || [], media = player.media;
    while (covers.length > areas.length) covers.pop().remove();
    while (covers.length < areas.length) {
      const canvas = document.createElement("canvas");
      canvas.className = "blur-cover";
      canvas.style.cssText = "position: absolute; background: #333; border-radius: 0";
      // Right above the picture, and below a label or a button.
      (covers.at(-1) || player.image).after(canvas);
      covers.push(canvas);
    }
    const picture = { width: media?.videoWidth || media?.naturalWidth || 0, height: media?.videoHeight || media?.naturalHeight || 0 };
    const size = { width: place.clientWidth, height: place.clientHeight };
    if (areas.length && picture.width && size.width) {
      const lies = lie(size, picture, getComputedStyle(media).objectFit);
      areas.forEach((area, i) => {
        const canvas = covers[i], width = area.width * picture.width, height = area.height * picture.height;
        const block = Math.max(width, height) / BLOCKS;
        const across = Math.max(1, Math.round(width / block)), down = Math.max(1, Math.round(height / block));
        if (canvas.width !== across || canvas.height !== down) [canvas.width, canvas.height] = [across, down];
        // A pixel more on each side, as the browser rounds.
        canvas.style.left = `${lies.x + area.x * lies.width - 1}px`;
        canvas.style.top = `${lies.y + area.y * lies.height - 1}px`;
        canvas.style.width = `${area.width * lies.width + 2}px`;
        canvas.style.height = `${area.height * lies.height + 2}px`;
        try {
          canvas.getContext("2d").drawImage(media, area.x * picture.width, area.y * picture.height, width, height,
            0, 0, across, down);
        } catch { }  // Between two pictures. The cover stays as it was.
      });
    }
    // With areas that have no place yet there is no picture either.
    place.style.visibility = "";
  }
  draw();
}
