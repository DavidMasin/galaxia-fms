// The code with this page's address, for phones.

(function () {
  const place = document.getElementById("qr");
  if (place) {
    const qr = qrcode(0, "M");
    qr.addData(place.dataset.link);
    qr.make();
    place.innerHTML = qr.createSvgTag({cellSize: 4, margin: 16, scalable: true});
  }
})();
