// Item 78: the offline degraded-mode banner, shared by Find, Home's matches and the saved-search check dialog.
//
// "Offline" is decided without a probe of its own: the search response says `offline: true` when every source it
// tried was unreachable (DNS, connection, timeout; never a rate limit), or the browser says navigator.onLine is false.
// The banner is calm on purpose: a plain note with a Try again button, no red. It clears itself when the browser
// fires `online`, or when a retry's results are not offline anymore (the caller mounts again with the new data).
window.OfflineBanner = (() => {
  const {el} = window.DomHelpers;
  const hosts = new Set();

  const isOffline = data => Boolean(data?.offline) || (typeof navigator !== "undefined" && navigator.onLine === false);

  const boardsPhrase = n => (n === 1 ? "1 saved board" : `${n.toLocaleString()} saved boards`);

  // The sentence, in English; the page translates it as it is drawn. `from` names where the results were saved.
  const message = (shown, from, emptyText) => {
    if (shown <= 0) return emptyText || "You appear to be offline. Nothing is saved on this computer for this search yet, so there are no results to show.";
    return shown === 1
      ? `You appear to be offline. Showing 1 cached result from ${from}.`
      : `You appear to be offline. Showing ${shown.toLocaleString()} cached results from ${from}.`;
  };

  const clear = host => {
    host.replaceChildren();
    host.hidden = true;
    hosts.delete(host);
  };

  // Draws the banner into `host` when `data` is offline and empties it otherwise. Returns true while it is showing.
  //   shown     results on screen that came from saved listings (default: the response's from_cache, then its postings)
  //   from      where they were saved, e.g. "the last completed check" (default: the boards saved on this computer)
  //   emptyText the sentence for when nothing is saved
  //   onRetry   called by Try again; may return a promise
  const mount = (host, data, {shown, from, emptyText, onRetry} = {}) => {
    if (!host) return false;
    if (!isOffline(data)) {
      clear(host);
      return false;
    }
    const count = shown ?? data?.from_cache ?? data?.postings?.length ?? 0;
    const place = from || boardsPhrase(Math.max(0, data?.boards_cached || 0));
    const retry = el("button", {type: "button", class: "quiet", text: "Try again"});
    retry.addEventListener("click", async () => {
      retry.disabled = true;
      try {
        await onRetry?.();
      } catch { /* the caller shows its own error */ }
      if (retry.isConnected) retry.disabled = false;
    });
    host.replaceChildren(el("p", {class: "offline-text", text: message(count, place, emptyText)}), onRetry ? retry : null);
    host.classList.add("offline-banner");
    host.setAttribute("role", "status");
    host.hidden = false;
    hosts.add(host);
    return true;
  };

  window.addEventListener("online", () => {
    for (const host of [...hosts]) clear(host);
  });

  return {isOffline, mount, message, boardsPhrase};
})();
