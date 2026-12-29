// Marks the page that is open in the navigation bar: its own entry, and the menu that holds it.

$(function () {
  const here = location.pathname;
  let best = null;
  $("#mainMenu a[href^='/']").each(function () {
    const url = new URL(this.href);
    // A page under another (/setup/teams/254/edit) belongs to the longest entry that it is under, and an entry with a
    // query (the line referee's panel) is only for exactly that address.
    const matches = url.search ? url.pathname === here && url.search === location.search :
      here === url.pathname || here.startsWith(url.pathname + "/");
    const length = url.pathname.length + url.search.length;
    if (matches && (best === null || length > best.length)) {
      best = {link: this, length: length};
    }
  });
  if (best === null) {
    return;
  }
  $(best.link).addClass("current").attr("aria-current", "page")
    .closest(".dropdown").children(".nav-link").addClass("current");
});
