// The sounds of driver practice, on the devices where somebody switched them on: the count-in, the match's own sounds, a tone
// for each cycle, and the name of a target, because the driver looks at the robot and not at a screen.

const PracticeSounds = (function () {
  let context = null;
  let playing = null;
  let countIn = [];
  const on = () => $("#practiceSounds").prop("checked");

  const file = function (path) {
    const sound = new Audio("/static/audio/" + path + ".wav");
    sound.play().catch(function (error) {
      if (error.name === "NotAllowedError") {
        // The browser wants a press on this page first, so the switch says how it is.
        $("#practiceSounds").prop("checked", false);
      }
    });
    return sound;
  };

  // Tones, each [hertz, seconds after the first, how long].
  const tones = function (list) {
    if (!on()) {
      return;
    }
    context = context || new AudioContext();
    context.resume();
    list.forEach(function ([hertz, after, length]) {
      const tone = context.createOscillator(), volume = context.createGain(), at = context.currentTime + after;
      tone.frequency.value = hertz;
      volume.gain.setValueAtTime(0.4, at);
      volume.gain.exponentialRampToValueAtTime(0.001, at + length);
      tone.connect(volume).connect(context.destination);
      tone.start(at);
      tone.stop(at + length);
    });
  };

  // Only a voice of this computer: others send the words to their maker.
  const say = function (text) {
    if (!on() || !window.speechSynthesis) {
      return;
    }
    const voice = speechSynthesis.getVoices().filter(voice => voice.localService)
      .sort((a, b) => b.lang.startsWith("en") - a.lang.startsWith("en"))[0];
    if (voice) {
      speechSynthesis.cancel();
      const words = new SpeechSynthesisUtterance(text);
      words.voice = voice;
      speechSynthesis.speak(words);
    }
  };

  const stopCountIn = function () {
    countIn.forEach(clearTimeout);
    countIn = [];
  };

  return {
    count: () => tones([[1100, 0, 0.15]]),
    // A sound that the match itself plays.
    match: function (name) {
      if (on()) {
        if (playing !== null) {
          playing.pause();
        }
        playing = file(encodeURIComponent(name));
      }
    },
    // Plays what goes with the change from one message to the next.
    follow: function (before, now) {
      if (now.state !== "countdown") {
        stopCountIn();
      }
      if (before === null) {
        return;
      }
      if (now.state === "countdown" && before.state !== "countdown") {
        [3, 2, 1, 0].filter(beat => now.startsInSec - beat > -0.2).forEach(beat => countIn.push(setTimeout(
          () => on() && file("countdown/" + (beat === 0 ? "go" : beat)), Math.max(0, now.startsInSec - beat) * 1000)));
      }
      if (now.state === "running" && now.runId === before.runId && now.drill && before.drill) {
        if (now.drill.count > before.drill.count) {
          tones([[1100, 0, 0.15]]);
        }
        if (now.drill.target && (!before.drill.target || before.drill.target.since !== now.drill.target.since)) {
          tones([[660, 0, 0.12], [880, 0.12, 0.2]]);
          say(now.drill.target.name);
        }
      }
      if (now.state === "over" && before.state === "running" && now.lastRun && now.lastRun.standing &&
          now.lastRun.standing.best) {
        // After the sound of the end.
        tones([[523, 1.5, 0.2], [659, 1.7, 0.2], [784, 1.9, 0.2], [1047, 2.1, 0.5]]);
      }
    },
  };
})();
