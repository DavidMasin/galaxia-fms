// Small helpers of the documentation site. Every page also works without them.
(function () {
  "use strict";

  // A picture opens large when it is pressed. Pressing it again shows it at its full size, to scroll around in.
  var pictures = Array.prototype.filter.call(
    document.querySelectorAll(".md-content article img"),
    function (img) { return !img.closest("a") && !img.classList.contains("no-zoom"); }
  );
  if (pictures.length && window.HTMLDialogElement) {
    var dialog = document.createElement("dialog");
    dialog.className = "zoom";
    var close = document.createElement("button");
    close.type = "button";
    close.className = "zoom__close";
    close.textContent = "Close";
    var large = document.createElement("img");
    dialog.append(close, large);
    document.body.append(dialog);

    dialog.addEventListener("click", function (event) {
      if (event.target === large) large.classList.toggle("zoom__full");
      else dialog.close();
    });

    pictures.forEach(function (img) {
      function open() {
        large.src = img.currentSrc || img.src;
        large.alt = img.alt;
        // On a phone a picture that fits the screen is no larger than on the page, so it starts at the larger size. A
        // picture of a phone's screen is the exception: it can be read as it is.
        large.classList.toggle("zoom__full", window.innerWidth < 700 && img.naturalWidth > 1.3 * window.innerWidth &&
          img.naturalHeight < 1.6 * img.naturalWidth);
        dialog.setAttribute("aria-label", img.alt || "Picture");
        dialog.showModal();
        dialog.scrollTo(0, 0);
      }
      img.classList.add("zoomable");
      img.tabIndex = 0;
      img.setAttribute("role", "button");
      img.setAttribute("aria-label", (img.alt ? img.alt + ". " : "") + "Open large");
      img.addEventListener("click", open);
      img.addEventListener("keydown", function (event) {
        if (event.key === "Enter" || event.key === " ") { event.preventDefault(); open(); }
      });
    });
  }

  // Paper cannot be pressed: closed parts are opened for printing and closed again after it.
  var opened = [];
  window.addEventListener("beforeprint", function () {
    opened = Array.prototype.slice.call(document.querySelectorAll(".md-content details:not([open])"));
    opened.forEach(function (part) { part.open = true; });
  });
  window.addEventListener("afterprint", function () {
    opened.forEach(function (part) { part.open = false; });
    opened = [];
  });
})();
