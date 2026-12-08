(function () {
  const DEFAULT_URL = "https://todo.strbagus.com";

  function redirect(url) {
    window.location.replace(url || DEFAULT_URL);
  }

  if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.sync) {
    chrome.storage.sync.get({ targetUrl: DEFAULT_URL }, function (data) {
      redirect((data && data.targetUrl) || DEFAULT_URL);
    });
  } else {
    redirect(DEFAULT_URL);
  }
})();
