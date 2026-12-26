"use strict";
// Draws the robot key on the sign-in page as a QR code.
(() => {
  const code = qrcode(0, "L");
  code.addData(document.getElementById("key").textContent, "Byte");
  code.make();
  const image = document.createElement("img");
  image.alt = "";
  image.src = code.createDataURL(6, 8);
  document.getElementById("code").replaceChildren(image);
})();
