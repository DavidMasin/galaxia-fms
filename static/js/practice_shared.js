// What the pages of driver practice share: asking the API, and times in words.

const PRACTICE_API = "/api/v1/practice";

const practiceSentence = text => text ? text.charAt(0).toUpperCase() + text.slice(1) : "";

const practiceTime = function (seconds) {
  const whole = Math.max(0, Math.round(seconds));
  return Math.floor(whole / 60) + ":" + String(whole % 60).padStart(2, "0");
};

// Sends a request, and gives the answer or throws an Error with the reason in words.
const practiceSend = async function (method, path, body) {
  const headers = body === undefined ? {} : {"Content-Type": "application/json"};
  let response;
  try {
    response = await fetch(PRACTICE_API + path, {
      method: method, headers: headers, body: body === undefined ? undefined : JSON.stringify(body),
      signal: AbortSignal.timeout(5000),
    });
  } catch (error) {
    throw new Error("Galaxia did not answer. Nothing was changed as far as this page knows.");
  }
  const answer = response.status === 204 ? null : await response.json().catch(() => null);
  if (!response.ok) {
    const error = new Error(answer && answer.error ? answer.error : "Galaxia refused this (" + response.status + ").");
    error.refused = true;
    throw error;
  }
  return answer;
};

// What the big clock shows, so many seconds after the message came. A drill with a goal counts up, since its time is its
// result; everything else counts down.
const practiceClockText = function (message, passed) {
  const running = message.state === "running";
  if (message.state === "countdown") {
    const left = Math.ceil(message.startsInSec - passed);
    if (left <= 3) {
      return String(Math.max(1, left));
    }
  }
  const run = message.lastRun;
  if (message.state === "over" && run !== null && run.drill && run.drill.goal > 0) {
    return practiceTime(run.seconds);
  }
  if (message.drill && message.drill.goal > 0) {
    return practiceTime(running ? Math.floor(message.elapsedSec + passed) : 0);
  }
  return practiceTime(message.state === "over" ? 0 :
    Math.ceil(Math.max(0, message.remainingSec - (running ? passed : 0)) - 0.05));
};
