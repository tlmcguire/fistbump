// Locale-aware formatting (round 5): digits read the way the reader's language reads them, and
// the currency symbol comes from the money itself, so a posting paying in EUR stays EUR. The
// compact "$120k" format stays as it is — unit tests pin it and "k" reads everywhere.
// Falls back to en-US and "$" when the webview has no Intl data for the locale or currency.
window.LocaleFormat = {
  locale() {
    return window.I18n?.locale?.() || undefined;
  },
  // Whole-unit money in the given currency (default USD). Negative values keep their sign.
  money(n, currency = "USD") {
    const value = Math.round(Number(n) || 0);
    try {
      return new Intl.NumberFormat(window.LocaleFormat.locale(), {
        style: "currency",
        currency,
        maximumFractionDigits: 0,
      }).format(value);
    } catch {
      return `$${value.toLocaleString("en-US")}`;
    }
  },
};
