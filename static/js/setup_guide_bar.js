// A line on top of the pages the guide for a new field leads to, with the way back to it. It is there only in the
// browser tab that came from the guide.

$(function () {
  const key = "setupGuideStep";
  const guidePath = "/setup/guide";
  let timer = null;
  let step = null;
  try {
    if (location.pathname === guidePath) {
      sessionStorage.removeItem(key);
      $(document).on("click", "a[data-guide]", function () { sessionStorage.setItem(key, $(this).attr("data-guide")); });
      return;
    }
    step = sessionStorage.getItem(key);
  } catch (error) {
    return; // The browser keeps nothing for pages.
  }
  if (step === null) {
    return;
  }

  const text = $("<span class='me-auto'>");
  const back = $("<a class='btn btn-secondary btn-sm'>").attr("href", guidePath).text("Back to the steps");
  const close = $("<button type='button' class='btn-close' aria-label='Leave the guide'>");
  const bar = $("<div class='alert alert-secondary d-flex flex-wrap align-items-center gap-2 py-2' id='guideBar' " +
    "role='status'>").append(text, back, close);
  close.on("click", function () {
    sessionStorage.removeItem(key);
    clearInterval(timer);
    bar.remove();
  });

  const look = function () {
    $.getJSON(guidePath + "/state").done(function (guide) {
      const index = guide.steps.findIndex(function (one) { return one.id === step; });
      if (index < 0) {
        return;
      }
      const now = guide.steps[index];
      const next = guide.steps.find(function (one) { return one.next; });
      let words = "Step " + (index + 1) + " of " + guide.steps.length + ": " + now.title + ".";
      if (now.state === "done") {
        words = "Step " + (index + 1) + " is done. " + (next ? "When you are finished here, next: " + next.title + "." :
          "That was the last one.");
      }
      // The same words again would be read out again.
      if (text.text() !== words) {
        text.text(words);
      }
      if (!bar[0].isConnected) {
        $(".container.page").prepend(bar);
      }
    });
  };
  look();
  timer = setInterval(look, 3000);
});
