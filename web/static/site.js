// Photo overlay behaviour on top of htmx: open state, close, keys, swipe, preload.
(function () {
  "use strict";
  // True when the open overlay got its own history entry (opened from the
  // grid), so closing it is a Back. False after a direct permalink visit.
  var openedByPush = false, touch = null;
  // Set between history.back() and its popstate, so a second Esc or ✕
  // in that window does not go back twice.
  var closing = false;

  function container() { return document.getElementById("overlay"); }
  function panel() { return document.querySelector("#overlay .overlay"); }

  // Keep body.overlay-open in step with #overlay. A restored history
  // snapshot only replaces the body's contents, never its class.
  function sync() {
    var c = container();
    document.body.classList.toggle("overlay-open", !!(c && c.children.length));
  }

  function preload() {
    var p = document.querySelector("#overlay [data-preload]");
    if (!p) return;
    // One srcset per neighbour, "|"-separated. Same sizes as the overlay's
    // <img>, so the browser fetches the candidate it will use there.
    p.getAttribute("data-preload").split("|").forEach(function (srcset) {
      if (!srcset) return;
      var img = new Image();
      img.sizes = "100vw";
      img.srcset = srcset;
    });
  }

  function close() {
    var p = panel();
    if (!p || closing) return;
    if (openedByPush) { closing = true; history.back(); return; }
    container().replaceChildren();
    sync();
    history.replaceState(null, "", p.dataset.album);
  }

  function nav(dir) {
    var a = document.querySelector('#overlay [data-nav="' + dir + '"]');
    if (a) a.click();
  }

  function modified(e) { return e.ctrlKey || e.metaKey || e.altKey || e.shiftKey; }

  window.addEventListener("popstate", function () { closing = false; });
  document.addEventListener("htmx:pushedIntoHistory", function () { openedByPush = true; });
  document.addEventListener("htmx:historyRestore", function () { openedByPush = false; sync(); });
  document.addEventListener("htmx:afterSettle", function (e) {
    // A boosted page navigation (e.g. the front-page hero to a permalink)
    // pushes too, but closing that overlay should stay on the album.
    if (e.detail.target !== container()) { openedByPush = false; }
    sync();
    preload();
  });

  // Capture phase, so htmx's handlers on the links never see these clicks.
  document.addEventListener("click", function (e) {
    if (!e.target.closest) return;
    if (modified(e)) {
      // htmx would cancel a modified click on an hx-get link and swap in
      // place; let the browser open its href (new tab, window) instead.
      if (e.target.closest("a[hx-get]")) e.stopPropagation();
      return;
    }
    if (e.button !== 0 || !e.target.closest("#overlay .close")) return;
    e.preventDefault();
    e.stopPropagation();
    close();
  }, true);

  document.addEventListener("keydown", function (e) {
    if (!panel() || modified(e)) return;
    if (e.key === "Escape") close();
    else if (e.key === "ArrowLeft") nav("prev");
    else if (e.key === "ArrowRight") nav("next");
  });

  document.addEventListener("touchstart", function (e) {
    var t = e.touches.length === 1 && panel() ? e.touches[0] : null;
    touch = t && { x: t.clientX, y: t.clientY };
  }, { passive: true });
  document.addEventListener("touchend", function (e) {
    if (!touch || !panel()) return;
    var dx = e.changedTouches[0].clientX - touch.x;
    var dy = e.changedTouches[0].clientY - touch.y;
    touch = null;
    // Pinch-zoomed in: a one-finger drag pans the photo, it is not a swipe.
    if (window.visualViewport && window.visualViewport.scale > 1) return;
    if (Math.abs(dx) > 50 && Math.abs(dx) > Math.abs(dy)) nav(dx < 0 ? "next" : "prev");
  });
  sync();
  preload();
})();
