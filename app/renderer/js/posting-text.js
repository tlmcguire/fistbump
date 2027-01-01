// Give the plain text from job boards and pasted listings a readable structure.
window.PostingText = (() => {
  // Copied listings often put the dash directly against the first word ("-SQL"). Accept that
  // form as well as the usual spaced marker without treating inline hyphens as bullets.
  const bullet = /^(?:[•·▪◦‣●○■□►▸✓✔]\s*|[-–—]\s*|[+*]\s+)(.+)$/;
  const numbered = /^(\d{1,2})[.)]\s+(.+)$/;
  const commonHeading = /^(?:(?:(?:minimum|basic|required|preferred|desired|essential|key|job|role) )?(?:requirements|qualifications|responsibilities|duties|skills)|(?:essential|desirable|eligibility) criteria|nice[- ]to[- ]haves?|who (?:we are|you are)|what (?:you(?:['’]ll| will)? (?:do|bring|need)|we offer)|about (?:us|the (?:company|role|team))|(?:the|your) role|benefits(?: and perks)?|compensation(?: and benefits)?|salary(?: range)?|how to apply)$/i;

  function render(target, text, headingTag = "h3") {
    const content = document.createDocumentFragment();
    const make = (tag, value) => {
      const element = document.createElement(tag);
      if (value !== undefined) element.textContent = value;
      return element;
    };
    let paragraph = [];
    let list = null;
    const flush = () => {
      if (paragraph.length) content.append(make("p", paragraph.join("\n")));
      paragraph = [];
    };
    for (const raw of text.split(/\r\n?|[\n\u2028\u2029]/)) {
      const line = raw.trim();
      const ordered = line.match(numbered);
      const marker = ordered || line.match(bullet);
      if (marker) {
        flush();
        const tag = ordered ? "ol" : "ul";
        if (list?.localName !== tag) {
          list = make(tag);
          if (ordered && ordered[1] !== "1") list.start = Number(ordered[1]);
          content.append(list);
        }
        list.append(make("li", ordered ? ordered[2] : marker[1]));
        continue;
      }
      list = null;
      const heading = line.replace(/^(?:#{1,6}\s+|\*{2}|_{2})|(?:\*{2}|_{2})$/g, "");
      const [label, ...rest] = heading.split(":");
      const explicit = heading !== line || (rest.length === 1 && !rest[0]);
      if (label.trim() && label.length <= 72 && (explicit || commonHeading.test(label.trim()))) {
        flush();
        content.append(make(headingTag, label.trim()));
        if (rest.join(":").trim()) paragraph.push(rest.join(":").trim());
      } else if (line) {
        paragraph.push(line);
      } else {
        flush();
      }
    }
    flush();
    target.replaceChildren(content);
  }

  return {render};
})();
