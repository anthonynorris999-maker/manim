// Runs before the first paint so the saved theme and text size never flash.
(function () {
  try {
    var look = JSON.parse(localStorage.getItem('lawbot-look') || '{}');
    ['theme', 'size', 'face', 'motion'].forEach(function (k) {
      if (look[k] && look[k] !== 'auto') document.documentElement.setAttribute('data-' + k, look[k]);
    });
  } catch (e) { /* first run */ }
})();
