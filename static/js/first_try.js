// The first evening on the real field. The server keeps the answers and looks at the field; this shows both, on every
// device that has the page open, and never writes over a note that somebody is typing.

$(function () {
  const page = $("#firstTry");
  const answers = {
    worked: ["Worked", "text-bg-success"], failed: ["Did not work", "text-bg-danger"], skipped: ["Skipped", "text-bg-secondary"],
  };
  const timers = {}; // Of the notes that are not kept yet, by step.
  let state = null;
  let asked = 0; // So that a slow answer does not take back a newer one.
  let shown = 0;
  let sending = 0; // While an answer is under way, a look at the state could be from before it.

  const stepOf = function (element) { return $(element).closest(".try-step"); };
  const setText = function (element, text) {
    if (element.text() !== text) { // The same words again would be read out again.
      element.text(text);
    }
  };

  const show = function (now, number) {
    if (number < shown) {
      return;
    }
    shown = number;
    state = now;
    const left = now.steps.length - now.worked - now.failed - now.skipped;
    setText($("#tryCount"), now.worked + " worked, " + now.failed + " did not, " + now.skipped + " skipped, " + left + " to go");
    setText($("#tryNoGo").toggleClass("d-none", !now.noGo), now.noGo);
    $("#tryNext").prop("disabled", !next());
    now.steps.forEach(function (step) {
      const card = $("#step-" + step.id);
      const words = answers[step.answer];
      card.attr("data-answer", step.answer).attr("data-held", String(Boolean(step.stop)));
      card.find(".try-answer").attr("class", "badge try-answer " + (words ? words[1] : step.stop ? "text-bg-danger" : ""))
        .text(words ? words[0] : step.stop ? "Do not do it" : "");
      setText(card.find(".try-stop").toggleClass("d-none", !step.stop), step.stop);
      setText(card.find(".try-first").toggleClass("d-none", !step.first || Boolean(step.stop)), step.first);
      card.find("[data-answer]").each(function () {
        $(this).attr("aria-pressed", String($(this).attr("data-answer") === step.answer));
      });
      if (step.fact) {
        card.find(".try-fact").attr("data-state", step.fact.state);
        setText(card.find(".try-fact-words"), step.fact.words);
      }
      const note = card.find(".try-note");
      if (!(step.id in timers) && !note.is(":focus")) {
        note.val(step.note);
      }
    });
  };

  // The first step that is still to do and that nothing speaks against.
  const next = function () {
    return state.steps.find(function (step) { return !step.answer && !step.stop; });
  };

  const request = function (method, path, body) {
    const number = ++asked;
    sending += method === "POST" ? 1 : 0;
    return DevicePages.request(method, path, body).then(function (now) {
      if (!now.steps) {
        throw new Error("Galaxia asks you to sign in again. Load this page again."); // The login page came instead.
      }
      show(now, number);
    }).finally(function () {
      sending -= method === "POST" ? 1 : 0;
    });
  };

  const open = function (id) {
    const card = $("#step-" + id);
    if (card.length) {
      page.find(".try-step").not(card).prop("open", false);
      card.prop("open", true);
      card[0].scrollIntoView({block: "start"});
      history.replaceState(null, "", "#step-" + id);
    }
  };

  const look = function () {
    return request("GET", "/first-try/state").catch(function () {
      setText($("#tryCount"), "No connection to Galaxia. What the field sees is old.");
      page.find(".try-fact").attr("data-state", "off");
    });
  };

  page.on("click", ".try-answers [data-answer]", function () {
    const id = stepOf(this).attr("data-step");
    // The same press again takes the answer back.
    const answer = $(this).attr("aria-pressed") === "true" ? "" : $(this).attr("data-answer");
    request("POST", "/first-try/answer", {step: id, answer: answer}).catch(DevicePages.fail);
  });

  const keepNote = function (id) {
    const card = $("#step-" + id);
    const saved = card.find(".try-saved");
    clearTimeout(timers[id]);
    const text = card.find(".try-note").val();
    return request("POST", "/first-try/answer", {step: id, note: text}).then(function () {
      if (card.find(".try-note").val() === text) {
        delete timers[id];
        saved.text("Note kept.");
      }
    }).catch(function () {
      // It stays marked as not kept, so that nothing writes over it, and is tried again.
      saved.text("The note is not kept yet: no connection to Galaxia. Trying again.");
      timers[id] = setTimeout(keepNote, 3000, id);
    });
  };
  page.on("input", ".try-note", function () {
    const id = stepOf(this).attr("data-step");
    stepOf(this).find(".try-saved").text("…");
    clearTimeout(timers[id]);
    timers[id] = setTimeout(keepNote, 800, id);
  });

  $("#tryNext").on("click", function () {
    const step = next();
    if (step) {
      open(step.id);
    }
  });
  $("#tryReport").on("click", function (event) {
    const waiting = Object.keys(timers);
    if (waiting.length === 0) {
      return;
    }
    event.preventDefault(); // First what was typed a moment ago.
    Promise.all(waiting.map(keepNote)).then(function () {
      if (Object.keys(timers).length === 0) {
        location.href = "/first-try/report";
      }
    });
  });
  $("#tryAgain").on("click", function () {
    if (confirm("Start over with no answers? Save the report first. The old answers stay in a file on the field " +
        "computer. A stop that did not work is put away with them: try it again before a robot drives.")) {
      Object.keys(timers).forEach(function (id) {
        clearTimeout(timers[id]);
        delete timers[id];
      });
      request("POST", "/first-try/again", {}).catch(DevicePages.fail);
    }
  });

  look().then(function () {
    if (location.hash.startsWith("#step-")) {
      open(location.hash.slice("#step-".length));
    }
  });
  setInterval(function () {
    if (sending === 0) {
      look();
    }
  }, 3000);
});
