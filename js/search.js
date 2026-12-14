(async function () {
  const input = document.getElementById('q');
  const list = document.getElementById('results');
  if (!input) return;

  let index = null;
  const cache = {}; // chunkFile -> items

  async function loadIndex() {
    if (index) return index;
    try {
      index = await (await fetch('/search-index.json')).json();
    } catch (e) {
      index = { total: 0, chunks: [] };
    }
    return index;
  }

  async function loadChunk(file) {
    if (cache[file]) return cache[file];
    try {
      cache[file] = await (await fetch('/' + file)).json();
    } catch (e) {
      cache[file] = [];
    }
    return cache[file];
  }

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

  input.addEventListener('input', async () => {
    const q = input.value.trim().toLowerCase();
    if (!q) { list.innerHTML = ''; return; }

    const idx = await loadIndex();
    const hits = [];
    for (const c of idx.chunks) {
      const items = await loadChunk(c.file);
      for (const it of items) {
        if (
          it.title.toLowerCase().includes(q) ||
          (it.tags || []).join(' ').toLowerCase().includes(q) ||
          it.text.toLowerCase().includes(q)
        ) {
          hits.push(it);
          if (hits.length >= 50) break;
        }
      }
      if (hits.length >= 50) break;
    }
    render(hits);
  });
})();
