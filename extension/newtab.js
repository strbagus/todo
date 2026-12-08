(function () {
  const DEFAULT_URL = "http://localhost:8089";
  // const DEFAULT_URL = "https://todo.strbagus.com";
  const frame = document.getElementById("app-frame");

  function loadFrame(url) {
    if (frame && frame.src !== url) {
      frame.src = url;
    }
  }

  if (chrome && chrome.storage && chrome.storage.sync) {
    chrome.storage.sync.get({ targetUrl: DEFAULT_URL }, function (data) {
      if (data.targetUrl && data.targetUrl !== frame.src) {
        loadFrame(data.targetUrl);
      }
    });
  }
})();
