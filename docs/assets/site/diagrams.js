// Runs after Mermaid and before the theme, only on pages with a diagram. The theme draws each diagram inside a closed
// shadow root, where the site's stylesheet cannot reach. This opens it and puts two things right.
(function () {
  "use strict";
  var attach = Element.prototype.attachShadow;
  Element.prototype.attachShadow = function (options) {
    return attach.call(this, this.classList.contains("mermaid") ? { mode: "open" } : options);
  };

  // A wide diagram keeps its words readable and scrolls sideways, like a table, instead of shrinking to fit a phone.
  var SMALLEST = 0.8, SMALLEST_ON_COMPUTER = 0.65;
  // Mermaid puts the diagram's own id before the arrowheads' ids, so the theme's colours for them do not match.
  var ARROWHEADS = '[id$="arrowhead"] path, [id$="filled-head"] path, [id$="crosshead"] path, [id$="sequencenumber"] ' +
    "{ fill: var(--md-mermaid-sequence-message-line-color) !important; stroke: var(--md-mermaid-sequence-message-line-color) !important; }";

  function adjust(host) {
    var svg = host.shadowRoot && host.shadowRoot.querySelector("svg");
    if (!svg) return;
    var style = document.createElement("style");
    var width = svg.viewBox.baseVal.width;
    style.textContent = ARROWHEADS +
      " @media screen { svg { min-width: " + Math.round(width * SMALLEST) + "px; } }" +
      " @media screen and (min-width: 700px) { svg { min-width: " + Math.round(width * SMALLEST_ON_COMPUTER) + "px; } }";
    host.shadowRoot.append(style);
    if (host.scrollWidth > host.clientWidth) host.tabIndex = 0; // So that the arrow keys can scroll it.
  }

  new MutationObserver(function (changes) {
    changes.forEach(function (change) {
      change.addedNodes.forEach(function (node) {
        if (node.nodeType === 1 && node.matches("div.mermaid")) adjust(node);
      });
    });
  }).observe(document.body, { childList: true, subtree: true });
})();
