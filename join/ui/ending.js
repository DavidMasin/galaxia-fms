"use strict";
// Warns that this computer's time at the robot ends soon, and tells the program that somebody could see it: the field
// gives a robot that is driving longer when nobody was warned.

(() => {
  const title = document.title;

  async function look() {
    let ending = null;
    let more = "";
    try {
      ({ ending, more } = await (await fetch("/api/status")).json());
    } catch (error) {
      return; // The rest of the page says that the program does not run.
    }
    $("endingCard").classList.toggle("hidden", !ending);
    if (!ending) {
      document.title = title;
      return;
    }
    const heading = ending.over ? "This computer's time is over" : "This computer loses the robot soon";
    // Only a change is written, so that a screen reader says it once.
    if ($("endingTitle").textContent !== heading) $("endingTitle").textContent = heading;
    if ($("endingText").textContent !== ending.text) $("endingText").textContent = ending.text;
    document.title = heading;
    $("endingMore").disabled = more === "asked";
    $("endingMore").textContent = more === "asked" ? "Asked. Somebody at the field has to say yes" : "Ask for one more hour";
    if (document.visibilityState === "visible") {
      fetch("/api/end-seen", { method: "POST", headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ at: ending.at }) }).catch(() => {});
    }
  }

  $("endingMore").addEventListener("click", async () => {
    $("endingMore").disabled = true;
    await fetch("/api/ask", { method: "POST" }).catch(() => {});
    setTimeout(look, 1500);
  });

  look();
  setInterval(look, 5000);
  document.addEventListener("visibilitychange", look);
})();
