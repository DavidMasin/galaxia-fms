// What the Programming page and the page with the results of a measurement say in the same words.

const ProgrammingShared = (function () {
  // A value in its unit, with how far off it may be if that is known.
  const value = function (number, unit, exact) {
    if (number === null || number === undefined) { return "–"; }
    const digits = unit === "times" ? (Number.isInteger(number) ? 0 : 1) : 2;
    return number.toFixed(digits) + (exact ? " ± " + exact.toFixed(2) : "") + " " + unit;
  };

  // What a measurement measures.
  const what = function (one) {
    switch (one.kind) {
      case "count":
        return one.stopText + ", within " + one.windowSec + " s after: " + one.startText;
      case "speed":
        return one.startText + " → " + one.stopText + ", " + one.distanceM + " m apart";
      case "test":
        return one.startText + " → " + one.stopText + ", " + one.times + (one.times === 1 ? " time" : " times");
      default:
        return one.startText + " → " + one.stopText;
    }
  };

  const verdict = function (box, verdict) {
    box.attr("data-state", verdict.state).text(verdict.words);
  };

  return {value: value, verdict: verdict, what: what};
})();
