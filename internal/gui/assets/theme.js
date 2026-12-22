// Apply the saved theme and text size (boot.js) before styles first apply.
// A theme requested by the page's address takes precedence. Waiting for
// app.js at the foot of the page let the header paint in the system theme
// and default size first, then change as the page loaded.
(function () {
  var asked = new URLSearchParams(location.search).get("theme");
  var prefs = window.bootPrefs;
  var saved = prefs && prefs.theme;
  var theme = asked || (saved && saved !== "system" ? saved : "");
  if (theme) document.documentElement.dataset.theme = theme;
  if (prefs && prefs.colorblind) document.documentElement.dataset.colorblind = "1";
  // magpie keeps its animations still, as with the system's Reduce Motion
  document.documentElement.dataset.motion = "reduce";
  if (prefs && prefs.noBird) document.documentElement.dataset.bird = "off";
  if (prefs) document.documentElement.style.setProperty("--zoom", prefs.web ? 1 : (prefs.textSize || 100) / 100);
})();

// Apply the stylesheets' reduced-motion rules, their media set to all, so
// every animation and transition in the page stands still
(function () {
  window.holdStill = function () {
    document.documentElement.dataset.motion = "reduce";
    for (var i = 0, s = document.styleSheets; i < s.length; i++) {
      var rules;
      try { rules = s[i].cssRules; } catch (e) { continue; }
      for (var j = 0; j < rules.length; j++)
        if (rules[j].media && /reduced-motion: *reduce/.test(rules[j].media.mediaText)) rules[j].media.mediaText = "all";
    }
  };
})();
