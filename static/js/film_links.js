// The way from a recording of the robot, or from a practice run, to its film and to its run in DogLog. A page puts an
// element from place() where the links belong, and it is filled here, and again when something changed. Without a camera
// program, or with an older one, it stays empty. What is reported is put on the page as text, never as HTML.

const FilmLinks = (function () {
  const REFRESH_MS = 10000;
  const RECEIVER = "http://localhost:8791/";
  const WORDS = {waiting: "Waiting for DogLog", copying: "Copying to DogLog", problem: "DogLog problem"};

  let view = null;
  let started = false;

  // Finds the recording of the cameras that has the film: of the robot's recording, or of the practice run, with an id.
  // On the computer that has one it comes first, then a whole recording before a clip cut out of it.
  const find = function (view, kind, id) {
    const found = (view ? view.receivers : []).flatMap((receiver) => receiver.recordings
      .filter((recording) => kind === "run" ? recording.run === Number(id) : (recording.robots || []).includes(String(id)))
      .map((recording) => ({recording: recording, receiver: receiver})));
    const order = (entry) => (entry.receiver.here ? 0 : 2) + (entry.recording.kind === "clip" ? 1 : 0);
    return found.sort((a, b) => order(a) - order(b))[0] || null;
  };

  const hasFilm = (entry) => entry.recording.cameras.length > 0 && !entry.recording.goingOn;

  // The films can be seen only on the computer that has them.
  const filmAddress = function (entry) {
    if (!entry || !hasFilm(entry) || !entry.receiver.here || !entry.receiver.live) {
      return "";
    }
    const id = encodeURIComponent(entry.recording.id);
    return RECEIVER + (entry.recording.robotData || entry.recording.robotLog ? "recordings/review?id=" + id :
      "#recording=" + id);
  };

  // What to say of a recording's run in DogLog: a link, or a word and what is behind it. Null when there is nothing.
  const doglog = function (recording) {
    const run = recording.doglog;
    if (!run || run.state === "off") {
      return null;
    }
    if (run.state === "registered") {
      return run.link ? {link: run.link} : {text: "In DogLog" + (run.run ? " as " + run.run : "")};
    }
    return WORDS[run.state] ? {text: WORDS[run.state], more: run.problem || "", bad: run.state === "problem"} : null;
  };

  const link = (address, text, about) => $("<a target='_blank' rel='noopener noreferrer'></a>").attr("href", address)
    .attr("aria-label", about ? text + ", " + about : null).text(text);

  // The link or the word for DogLog. In a list what is behind the word is only a hint; with more it is written out.
  const doglogNode = function (recording, about, more) {
    const said = doglog(recording);
    if (!said) {
      return null;
    }
    if (said.link) {
      return link(said.link, "Open in DogLog Studio", about);
    }
    return $("<span></span>").addClass(said.bad ? "text-warning-emphasis" : "text-secondary")
      .attr("title", more ? null : said.more || null).text(said.text + (more && said.more ? ". " + said.more : ""));
  };

  const fill = function (place) {
    const {kind, id, about, more} = place.data("film");
    const entry = find(view, kind, id);
    const address = filmAddress(entry);
    const key = entry ? JSON.stringify([address, entry.receiver.computer, entry.recording.doglog, hasFilm(entry)]) : "";
    // Only what changed is drawn again, so that the keyboard's place on a link is not lost.
    if (place.data("filmKey") === key) {
      return;
    }
    place.data("filmKey", key).empty();
    if (!entry) {
      return;
    }
    if (address) {
      place.append(link(address, more ? "Watch the film" : "Film", about));
    } else if (more && hasFilm(entry)) {
      place.append($("<span class='text-secondary'></span>").text("The film is on " +
        (entry.receiver.computer || entry.receiver.address) + (entry.receiver.live ? ". Open this page there to watch it." :
        ", which does not answer now.")));
    }
    place.append(doglogNode(entry.recording, about, more));
    if (more) {
      place.find("a").addClass("btn btn-secondary");
    }
  };

  const refresh = async function () {
    let allowed = true;
    if (!document.hidden) {
      try {
        const response = await fetch("/api/v1/cameras", {signal: AbortSignal.timeout(5000)});
        allowed = ![401, 403, 404].includes(response.status);
        if (response.ok) {
          view = await response.json();
          $(".film-links").each((_, element) => fill($(element)));
        }
      } catch (error) {
        // The links are something extra. They stay as they are, and are asked for again.
      }
    }
    if (allowed) {
      setTimeout(refresh, REFRESH_MS);
    }
  };

  // place makes the element for a recording of the robot ("robot") or a practice run ("run"). about says for screen
  // readers which one it is; more is for a page of its own, where there is room for whole sentences.
  const place = function (kind, id, about, more) {
    const element = $("<span class='film-links'></span>").toggleClass("film-links-more", Boolean(more))
      .data("film", {kind: kind, id: id, about: about, more: more});
    fill(element);
    if (!started) {
      started = true;
      refresh();
    }
    return element;
  };

  return {doglog, doglogNode, filmAddress, find, place};
})();
