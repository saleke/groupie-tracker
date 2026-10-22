// Groupie Tracker — progressive enhancement.
//
// The search form works without JavaScript (it submits to /search).
// With JavaScript, every keystroke fires a client-server event:
//   input event -> GET /api/search?q=... (request) -> JSON (response)
// and results are rendered live. No frameworks; output is built with
// textContent so data can never inject markup.
(function () {
  "use strict";

  var PLACEHOLDER = "/static/placeholder.svg";

  // --- image fallback: broken/unreachable images get a placeholder ----
  document.addEventListener(
    "error",
    function (e) {
      var t = e.target;
      if (t && t.tagName === "IMG" && t.src.indexOf(PLACEHOLDER) === -1) {
        t.src = PLACEHOLDER;
      }
    },
    true // error events don't bubble; capture phase
  );

  // --- live search ------------------------------------------------------
  var form = document.getElementById("search-form");
  var input = document.getElementById("q");
  var output = document.getElementById("live-results");
  var statusEl = document.getElementById("live-status");

  if (!form || !input || !output) return;

  var timer = null;
  var controller = null;

  input.addEventListener("input", function () {
    var q = input.value.trim();
    clearTimeout(timer);
    timer = setTimeout(function () {
      search(q);
    }, 150);
  });

  form.addEventListener("submit", function (e) {
    // Let the no-JS fallback work if fetch is unavailable.
    if (typeof window.fetch !== "function") return;
    e.preventDefault();
    clearTimeout(timer);
    search(input.value.trim());
  });

  function search(q) {
    if (typeof window.fetch !== "function") return;
    if (controller) controller.abort();
    controller = new AbortController();

    if (statusEl) statusEl.textContent = "Searching…";

    fetch("/api/search?q=" + encodeURIComponent(q), {
      signal: controller.signal,
      headers: { Accept: "application/json" },
    })
      .then(function (res) {
        if (!res.ok) throw new Error("HTTP " + res.status);
        return res.json();
      })
      .then(function (data) {
        render(data, q);
        if (statusEl) {
          statusEl.textContent =
            data.count + (data.count === 1 ? " result" : " results") +
            (q ? ' for "' + q + '"' : "");
        }
      })
      .catch(function (err) {
        if (err && err.name === "AbortError") return;
        // On failure, hide live results; the no-JS form still works.
        output.hidden = true;
        output.textContent = "";
        if (statusEl) statusEl.textContent = "Live search unavailable; press Search.";
      });
  }

  function render(data, q) {
    output.hidden = false;
    output.textContent = "";

    var artists = (data && data.artists) || [];
    if (artists.length === 0) {
      var p = document.createElement("p");
      p.className = "empty";
      p.textContent = "No artists match" + (q ? ' "' + q + '".' : ".");
      output.appendChild(p);
      return;
    }

    var grid = document.createElement("div");
    grid.className = "grid";

    artists.forEach(function (a) {
      var card = document.createElement("article");
      card.className = "card";

      var link = document.createElement("a");
      link.href = "/artist/" + encodeURIComponent(String(a.id));

      var img = document.createElement("img");
      img.className = "card-img";
      img.alt = a.name ? "Artist image for " + a.name : "Artist image";
      img.src = a.image || PLACEHOLDER;
      img.loading = "lazy";
      link.appendChild(img);
      card.appendChild(link);

      var body = document.createElement("div");
      body.className = "card-body";

      var title = document.createElement("h3");
      title.className = "card-title";
      var titleLink = document.createElement("a");
      titleLink.href = "/artist/" + encodeURIComponent(String(a.id));
      titleLink.textContent = a.name || "Unknown artist";
      title.appendChild(titleLink);
      body.appendChild(title);

      var meta = document.createElement("div");
      meta.className = "card-meta";
      meta.textContent =
        (a.creationDate ? "Since " + a.creationDate : "") +
        (a.firstAlbum ? " · First album " + a.firstAlbum : "");
      body.appendChild(meta);

      if (a.members && a.members.length) {
        var members = document.createElement("div");
        members.className = "card-members";
        members.textContent = a.members.join(", ");
        body.appendChild(members);
      }

      card.appendChild(body);
      grid.appendChild(card);
    });

    output.appendChild(grid);
  }
})();
