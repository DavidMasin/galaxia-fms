// The bell in the navigation bar: what somebody at the field should know now, as the server's notices say. A new one that
// matters also shows for a moment in the corner, once in this browser. An older Galaxia, or somebody who may see nothing,
// has no bell.

$(function () {
  const bell = $("#noticeBell");
  const menu = bell.find(".dropdown-menu");
  const showForMs = 12000;
  // A notice of a while ago is no news any more when a page is opened.
  const newsForMs = 5 * 60 * 1000;
  let current = null;
  let toast = null;
  let toastId = 0;
  // Set by the first message and with each one after: how far this computer's clock is from the field's.
  let clockAheadMs = 0;
  let retryMs = 1000;

  const remembered = function (key) {
    try {
      return Number(localStorage.getItem(key)) || 0;
    } catch (error) {
      return 0; // The browser keeps nothing for pages.
    }
  };
  const remember = function (key, id) {
    try {
      localStorage.setItem(key, Math.max(id, remembered(key)));
    } catch (error) {
      // Then it shows again on the next page.
    }
  };
  let seenHere = remembered("noticesSeen");
  let shownHere = remembered("noticesShown");

  const when = function (at) {
    const time = moment(at).subtract(-clockAheadMs, "ms");
    return time.isSame(moment(), "day") ? time.format("HH:mm") : time.format("MMM D, HH:mm");
  };

  // Everything in a notice is text: a computer or a robot may have named itself in it.
  const card = function (notice, link) {
    const icon = {info: "bi-info-circle", warning: "bi-exclamation-triangle", problem: "bi-exclamation-triangle-fill"};
    const words = $("<div>").append(
      $("<div class='notice-title'>").text(notice.title),
      $("<div class='notice-text'>").text(notice.text),
      $("<div class='notice-when'>").text(when(notice.at) + (notice.count > 1 ? ", " + notice.count + " times" : "") +
        (notice.overAt ? ", over since " + when(notice.overAt) : "")),
    );
    const element = link && notice.page ? $("<a>").attr("href", notice.page) : $("<div>");
    return element.addClass("notice notice-" + notice.level).toggleClass("notice-over", notice.overAt !== null)
      .append($("<i class='bi'>").addClass(icon[notice.level] || icon.info), words);
  };

  const isOpen = function () { return menu.hasClass("show"); };
  const seen = function () { return Math.max(current.seen, seenHere, remembered("noticesSeen")); };
  const unseen = function () {
    const before = seen();
    return current.notices.filter(function (notice) {
      return notice.id > before && notice.overAt === null && notice.level !== "info";
    });
  };

  const drawList = function (newerThan) {
    menu.empty();
    if (current.notices.length === 0) {
      menu.append($("<div class='notice notice-text'>").text("Nothing to tell. What needs somebody shows up here."));
    }
    current.notices.forEach(function (notice) {
      menu.append(card(notice, true).toggleClass("notice-new", notice.id > newerThan));
    });
  };

  const drawCount = function () {
    const count = unseen().length;
    bell.removeClass("d-none").find(".notice-count").toggleClass("d-none", count === 0).text(count > 9 ? "9+" : count);
    bell.children("button").attr("aria-label", count === 0 ? "Notices" : "Notices, " + count + " new");
  };

  const look = function () {
    if (current.notices.length === 0 || current.notices[0].id <= seen()) {
      return;
    }
    seenHere = current.notices[0].id;
    remember("noticesSeen", seenHere);
    fetch("/api/v1/notices/seen", {
      method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify({id: seenHere}),
    }).catch(function () {});
  };

  const closeToast = function () {
    if (toast !== null) {
      toast.remove();
      toast = null;
      toastId = 0;
    }
  };

  const showToast = function () {
    const shown = current.notices.find(function (notice) { return notice.id === toastId; });
    if (toast !== null && (!shown || shown.overAt !== null)) {
      closeToast();
    }
    if (document.visibilityState !== "visible" || isOpen()) {
      return;
    }
    shownHere = Math.max(shownHere, remembered("noticesShown"));
    const news = unseen().find(function (notice) {
      return notice.id > shownHere && notice.overAt === null &&
        Date.now() - clockAheadMs - new Date(notice.at).getTime() < newsForMs;
    });
    if (!news) {
      return;
    }
    closeToast();
    shownHere = news.id;
    remember("noticesShown", shownHere);
    // It comes up over whatever somebody is about to press, so pressing it only opens the list and never leaves the page.
    const words = card(news, false).attr({role: "button", tabindex: 0}).on("click keydown", function (event) {
      if (event.type === "click" || event.key === "Enter") {
        event.stopPropagation();
        bootstrap.Dropdown.getOrCreateInstance(bell.children("button")[0]).show();
      }
    });
    const mine = $("<div class='notice-toast' role='status'>").append(
      words, $("<button type='button' class='btn-close' aria-label='Close'>").on("click", closeToast));
    toast = mine;
    toastId = news.id;
    $("body").append(mine);
    setTimeout(function () {
      if (toast === mine) {
        closeToast();
      }
    }, showForMs);
  };

  const receive = function (data) {
    clockAheadMs = Date.now() - new Date(data.now).getTime();
    const before = current === null ? 0 : seen();
    current = data;
    if (isOpen()) {
      drawList(before);
      look();
    }
    drawCount();
    showToast();
  };

  bell.on("show.bs.dropdown", function () {
    closeToast();
    drawList(seen());
    look();
    drawCount();
  });
  document.addEventListener("visibilitychange", function () {
    if (current !== null) {
      showToast();
    }
  });

  // Not the pages' shared websocket: this one is beside the page, and says nothing over it when it is lost.
  const connect = function () {
    const socket = new WebSocket((location.protocol === "https:" ? "wss://" : "ws://") + location.host + "/api/v1/notices/ws");
    let opened = false;
    let heardAt = Date.now();
    const watch = setInterval(function () {
      if (Date.now() - heardAt > 25000) {
        socket.close(); // The server sends something every ten seconds.
      }
    }, 5000);
    socket.onopen = function () { opened = true; };
    socket.onmessage = function (event) {
      heardAt = Date.now();
      retryMs = 1000;
      const message = JSON.parse(event.data);
      if (message.type === "notices") {
        receive(message.data);
      }
    };
    socket.onclose = function () {
      clearInterval(watch);
      if (!opened) {
        retryMs = Math.min(60000, retryMs * 2); // Most likely it is refused, as nobody is signed in.
      }
      setTimeout(connect, retryMs);
    };
  };
  connect();
});
