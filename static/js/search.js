(async function () {
  const input = document.getElementById('q');
  const list = document.getElementById('results');
  if (!input) return;
  let data = [];
  try {
    data = await (await fetch('/search.json')).json();
  } catch (e) { return; }
  const render = (items) => {
    list.innerHTML = '';
    for (const it of items) {
      const li = document.createElement('li');
      const a = document.createElement('a');
      a.href = it.url; a.className = 'post-title'; a.textContent = it.title;
      li.appendChild(a);
      list.appendChild(li);
    }
  };
  input.addEventListener('input', () => {
    const q = input.value.trim().toLowerCase();
    if (!q) { list.innerHTML = ''; return; }
    render(data.filter(it =>
      it.title.toLowerCase().includes(q) ||
      (it.tags || []).join(' ').toLowerCase().includes(q) ||
      it.text.toLowerCase().includes(q)
    ).slice(0, 50));
  });
})();
