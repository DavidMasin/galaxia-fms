// The page Notices on phones: the field's Wi-Fi, and the key with which Apple tells phones. The key only goes in: nothing
// gives it out again.

$(function () {
  const address = "/api/v1/setup/phone_notices";

  const show = function (id, words) {
    $(id).toggleClass("d-none", !words).text(words ? words.charAt(0).toUpperCase() + words.slice(1) : "");
  };

  const ask = async function (method, path, body, done) {
    show("#problem", "");
    show("#done", "");
    const buttons = $("main button, form button, #appleKey button").not(":disabled").prop("disabled", true);
    try {
      const response = await fetch(address + path, {
        method: method, headers: body ? {"Content-Type": "application/json"} : {}, body: body && JSON.stringify(body),
      });
      const answer = await response.json();
      if (!response.ok) {
        show("#problem", answer.error || "Galaxia answered " + response.status + ".");
        return null;
      }
      show("#done", typeof done === "function" ? done(answer) : done);
      return answer;
    } catch (error) {
      show("#problem", "Galaxia did not answer. Check that it is running, and open this page again.");
      return null;
    } finally {
      buttons.prop("disabled", false);
    }
  };

  const phones = function (count) { return count === 1 ? "1 phone" : count + " phones"; };

  const draw = function (state, withWifi) {
    if (state === null) {
      return;
    }
    if (withWifi) {
      $("#wifi").val(state.wifi.join("\n"));
    }
    $("#wifiState").text(state.wifi.length === 0
      ? "Off: there is no name yet."
      : "On for phones that switched it on: " + phones(state.listeningPhones) + ".");
    let words = "Off: there is no key, so nothing is sent to Apple.";
    if (state.hasKey) {
      words = "On with the key " + state.keyId + ", for " + phones(state.applePhones) + ". ";
      if (state.problem) {
        words += "The last message did not get through. " + state.problem + ".";
      } else {
        words += state.sentAt ? "Apple took the last message at " + moment(state.sentAt).format("HH:mm, MMM D") + "."
          : "Nothing was sent yet.";
      }
    }
    $("#appleState").text(words).toggleClass("text-warning", state.hasKey && state.problem !== "");
    $("#appleKey").toggleClass("d-none", !state.hasKey);
    $("#keyForm, #keyElsewhere").toggleClass("d-none", state.hasKey);
  };

  const load = async function (withWifi) { draw(await ask("GET", "", null, ""), withWifi); };

  $("#wifiForm").on("submit", async function (event) {
    event.preventDefault();
    draw(await ask("POST", "/wifi", {wifi: $("#wifi").val().split("\n")}, "The name is saved."), true);
  });

  $("#keyForm").on("submit", async function (event) {
    event.preventDefault();
    const file = document.getElementById("keyFile").files[0];
    if (file.size > 10000) {
      show("#problem", "This is not the key file from Apple, whose name is AuthKey_ and ends with .p8.");
      return;
    }
    const state = await ask("POST", "/key", {key: await file.text(), keyId: $("#keyId").val(), teamId: $("#teamId").val()},
      "The key is saved. Now delete the file from Downloads and from the stick.");
    if (state !== null) {
      this.reset();
      draw(state);
    }
  });

  $("#removeKey").on("click", async function () {
    if (confirm("Remove the key? Nothing is sent to Apple then, until there is a key again.")) {
      draw(await ask("DELETE", "/key", null, "The key is removed."));
    }
  });

  $("#tryApple").on("click", async function () {
    const answer = await ask("POST", "/try", null, function (answer) {
      return "Apple took the line for " + answer.sent + " of " + phones(answer.phones) + ".";
    });
    const problem = answer === null ? $("#problem").text() : "";
    const done = $("#done").text();
    await load(false);
    show("#problem", problem);
    show("#done", done);
  });

  load(true);
});
