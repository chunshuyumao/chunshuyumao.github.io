(function () {
  const COPY = '复制', DONE = '已复制';

  function attach(pre) {
    if (pre.querySelector('.copy-btn')) return;
    const btn = document.createElement('button');
    btn.className = 'copy-btn';
    btn.type = 'button';
    btn.textContent = COPY;
    btn.addEventListener('click', async () => {
      const code = pre.querySelector('code');
      const text = code ? code.innerText : pre.innerText;
      try {
        await navigator.clipboard.writeText(text);
      } catch (e) {
        // 回退：老浏览器或非安全上下文
        const ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        document.execCommand('copy');
        ta.remove();
      }
      btn.textContent = DONE;
      btn.classList.add('done');
      setTimeout(() => {
        btn.textContent = COPY;
        btn.classList.remove('done');
      }, 1500);
    });
    pre.appendChild(btn);
  }

  document.querySelectorAll('.prose pre').forEach(attach);
})();
