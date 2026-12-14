(function () {
  const prose = document.querySelector('.prose');
  if (!prose) return;

  const SEL = 'h1[id], h2[id], h3[id], h4[id], h5[id], h6[id]';
  const heads = Array.from(prose.querySelectorAll(SEL));
  if (heads.length === 0) {
    document.querySelectorAll('.toc-panel, .toc-mobile').forEach(el => el.remove());
    return;
  }

  const levelOf = h => parseInt(h.tagName.charAt(1), 10); // H2 -> 2

  // 通用嵌套：用栈维护"当前层级的父节点"
  function buildNav(nav) {
    const root = document.createElement('ul');
    // stack[i] 表示层级 i 对应的 <ul>，stack[0] 永远是 root
    const stack = [root];

    heads.forEach(h => {
      const lv = levelOf(h);

      // 弹出比当前层级更深（或相等）的 ul，直到栈顶层级 < 当前层级
      while (stack.length > lv) stack.pop();
      // 补齐中间缺失的层级（比如 h2 直接跳 h4）
      while (stack.length < lv) {
        const filler = document.createElement('ul');
        stack[stack.length - 1].appendChild(filler);
        stack.push(filler);
      }

      const li = document.createElement('li');
      li.className = 'lv' + lv;
      const a = document.createElement('a');
      a.href = '#' + h.id;
      a.textContent = h.textContent;
      a.dataset.target = h.id;
      li.appendChild(a);

      stack[stack.length - 1].appendChild(li);
    });

    nav.appendChild(root);
  }

  document.querySelectorAll('.toc-body').forEach(buildNav);

  // 桌面端：默认收起，点击展开/收起
  const panel = document.getElementById('toc-panel');
  const toggle = document.getElementById('toc-toggle');
  if (panel && toggle) {
    toggle.addEventListener('click', () => {
      const open = panel.classList.toggle('open');
      panel.setAttribute('aria-hidden', open ? 'false' : 'true');
    });
  }

  // 点击目录项后，桌面端收起面板
  document.querySelectorAll('.toc-body a').forEach(a => {
    a.addEventListener('click', () => {
      if (panel && panel.classList.contains('open')) {
        panel.classList.remove('open');
        panel.setAttribute('aria-hidden', 'true');
      }
    });
  });

  // 当前章节高亮
  const links = new Map();
  document.querySelectorAll('.toc-body a').forEach(a => {
    links.set(a.dataset.target, a);
  });
  const observer = new IntersectionObserver(entries => {
    entries.forEach(e => {
      if (!e.isIntersecting) return;
      document.querySelectorAll('.toc-body a.active').forEach(x => x.classList.remove('active'));
      const a = links.get(e.target.id);
      if (a) a.classList.add('active');
    });
  }, { rootMargin: '0px 0px -70% 0px', threshold: 0 });
  heads.forEach(h => observer.observe(h));
})();
