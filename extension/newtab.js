(function () {
  const DEFAULT_URL = "https://todo.strbagus.com";
  const frame = document.getElementById("app-frame");

  function loadFrame(url) {
    if (frame && frame.src !== url) {
      frame.src = url;
    }
  }

  function ensureIframeCookies(targetUrl, done) {
    if (typeof chrome === "undefined" || !chrome.cookies) {
      done();
      return;
    }
    let host;
    try {
      host = new URL(targetUrl).hostname;
    } catch (_) {
      done();
      return;
    }
    if (!host.endsWith("strbagus.com")) {
      done();
      return;
    }
    chrome.cookies.getAll({ domain: "strbagus.com" }, function (cookies) {
      const authCookies = (cookies || []).filter(
        (c) => (c.name === "access_token" || c.name === "refresh_token") && (c.sameSite !== "no_restriction" || !c.secure)
      );
      if (authCookies.length === 0) {
        done();
        return;
      }
      let pending = authCookies.length;
      authCookies.forEach((c) => {
        const cookieUrl = "https://" + c.domain.replace(/^\./, "") + (c.path || "/");
        const details = {
          url: cookieUrl,
          name: c.name,
          value: c.value,
          domain: c.domain,
          path: c.path || "/",
          secure: true,
          httpOnly: c.httpOnly,
          sameSite: "no_restriction"
        };
        if (c.expirationDate) {
          details.expirationDate = c.expirationDate;
        }
        chrome.cookies.set(details, function () {
          pending -= 1;
          if (pending === 0) done();
        });
      });
    });
  }

  if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.sync) {
    chrome.storage.sync.get({ targetUrl: DEFAULT_URL }, function (data) {
      const url = (data && data.targetUrl) || DEFAULT_URL;
      ensureIframeCookies(url, function () {
        loadFrame(url);
      });
    });
  } else {
    loadFrame(DEFAULT_URL);
  }
})();
