// A recording's small pictures, and where its films' whole pictures lie. Everything is in seconds since the
// recording's start. A page works without any of it: what is not there gives null or false.

const nothing = { state: "none", why: "", films: [] };

const load = async id => {
  try {
    const response = await fetch(`/recordings/${encodeURIComponent(id)}/strip`);
    return response.ok ? await response.json() : nothing;
  } catch {
    return nothing;
  }
};

const nearest = (sorted, wanted) => {
  let from = 0, to = sorted.length - 1;
  while (from < to) {
    const middle = (from + to) >> 1;
    if (sorted[middle] < wanted) from = middle + 1; else to = middle;
  }
  return from > 0 && wanted - sorted[from - 1] <= sorted[from] - wanted ? from - 1 : from;
};

// Which of a film's single pictures it shows at a moment.
function pictureAt(film, moment) {
  let index = 0, starts = 0;
  for (const [count, each] of film.pictures) {
    // A hair later, as a moment that is meant to be a picture's start can be rounded to just before it.
    const inside = Math.floor((moment - starts) / each + 1e-3);
    if (inside < count) return index + Math.max(inside, 0);
    index += count;
    starts += count * each;
  }
  return index - 1;
}

// The middle of a single picture, so that rounding never shows the one before it.
function middleOf(film, wanted) {
  let index = 0, starts = 0;
  for (const [count, each] of film.pictures) {
    if (wanted < index + count) return starts + (wanted - index + 0.5) * each;
    index += count;
    starts += count * each;
  }
  return null;
}

// Never fails. id: the recording's.
export async function previews(id) {
  let known = await load(id), asked = performance.now();
  const covers = (film, at) => at >= film.starts_at && at <= film.starts_at + film.seconds;
  // No camera: the first that filmed that moment.
  const filmOf = (camera, at) => known.films.find(film => (!camera || film.camera === camera) && covers(film, at));

  return {
    get state() { return known.state; },
    get films() { return known.films; },

    // Shows the small picture nearest to a moment as an element's background, at whatever size that has.
    show(element, camera, at) {
      if (known.state === "waiting" && performance.now() - asked > 5000) {
        asked = performance.now();
        load(id).then(answer => { if (answer !== nothing) known = answer; });
      }
      const film = filmOf(camera, at);
      if (!film?.picture || !film.times.length) {
        element.style.backgroundImage = "";
        return false;
      }
      const index = nearest(film.times, at - film.starts_at), rows = Math.ceil(film.times.length / film.columns);
      const place = (which, of) => of > 1 ? `${100 * which / (of - 1)}%` : "0%";
      Object.assign(element.style, {
        aspectRatio: `${film.width} / ${film.height}`,
        backgroundImage: `url("${film.picture}")`,
        backgroundSize: `${100 * film.columns}% ${100 * rows}%`,
        backgroundPosition: `${place(index % film.columns, film.columns)} ${place(Math.floor(index / film.columns), rows)}`,
      });
      return true;
    },

    // The nearest moment that a player shows without decoding what comes before it.
    whole(camera, at) {
      const film = filmOf(camera, at);
      if (!film?.whole.length || !film.pictures.length) return null;
      const moment = film.whole[nearest(film.whole, at - film.starts_at)];
      return film.starts_at + middleOf(film, pictureAt(film, moment));
    },

    // The next single picture (by 1), or the one before (-1).
    step(camera, at, by) {
      const film = filmOf(camera, at);
      if (!film?.pictures.length) return null;
      const index = pictureAt(film, at - film.starts_at) + by;
      const moment = index < 0 ? null : middleOf(film, index);
      return moment === null ? null : film.starts_at + moment;
    },
  };
}
