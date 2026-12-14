(function () {
  const topBtn = document.getElementById('fn-top');
  const bottomBtn = document.getElementById('fn-bottom');
  const listBtn = document.getElementById('fn-list');
  if (!topBtn) return;

  const reduceMotion = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const behavior = reduceMotion ? 'auto' : 'smooth';

  topBtn.addEventListener('click', () => {
    window.scrollTo({ top: 0, behavior });
  });

  bottomBtn.addEventListener('click', () => {
    window.scrollTo({ top: document.documentElement.scrollHeight, behavior });
  });

  listBtn.addEventListener('click', () => {
    const ref = document.referrer;
    const sameOrigin = ref && ref.startsWith(location.origin);
    if (sameOrigin && history.length > 1) {
      history.back();
      return;
    }
    // 兜底：优先用 URL 里的 from 参数，其次首页
    const from = new URLSearchParams(location.search).get('from');
    location.href = from && /^\d+$/.test(from)
      ? (from === '1' ? '/' : `/page/${from}/`)
      : '/';
  });

  // 滚动时：到顶隐藏"回顶部"，到底隐藏"回底部"，让按钮更聪明
  const onScroll = () => {
    const y = window.scrollY;
    const max = document.documentElement.scrollHeight - window.innerHeight;
    topBtn.classList.toggle('is-hidden', y < 80);
    bottomBtn.classList.toggle('is-hidden', y > max - 120);
  };
  onScroll();
  window.addEventListener('scroll', onScroll, { passive: true });
})();
