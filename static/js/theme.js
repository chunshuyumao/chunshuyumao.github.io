//document.getElementById('theme-toggle')?.addEventListener('click', () => {
//  const root = document.documentElement;
//  const dark = root.dataset.theme === 'dark';
//  root.dataset.theme = dark ? '' : 'dark';
//  localStorage.setItem('theme', dark ? 'light' : 'dark');
//});

(function () {
  function apply(theme) {
    document.documentElement.dataset.theme = theme === 'dark' ? 'dark' : '';
    localStorage.setItem('theme', theme);
  }

  document.addEventListener('click', function (e) {
    var btn = e.target.closest('#theme-toggle');
    if (!btn) return;
    var isDark = document.documentElement.dataset.theme === 'dark';
    apply(isDark ? 'light' : 'dark');
  });
})();
