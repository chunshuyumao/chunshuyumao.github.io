package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ---------- 配置 ----------

type Config struct {
	Site struct {
		Title       string `yaml:"title"`
		Author      string `yaml:"author"`
		Description string `yaml:"description"`
		BaseURL     string `yaml:"baseURL"`
		Lang        string `yaml:"lang"`
		PerPage     int    `yaml:"perPage"`
	} `yaml:"site"`
	Pandoc struct {
		Args []string `yaml:"args"`
	} `yaml:"pandoc"`
	Build struct {
		OutputDir   string `yaml:"outputDir"`
		ContentDir  string `yaml:"contentDir"`
		TemplateDir string `yaml:"templateDir"`
		StaticDir   string `yaml:"staticDir"`
	} `yaml:"build"`
	Deploy struct {
		Remote  string `yaml:"remote"`
		Branch  string `yaml:"branch"`
		Message string `yaml:"message"`
	} `yaml:"deploy"`
}

func loadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := yaml.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.Site.PerPage <= 0 {
		c.Site.PerPage = 10
	}
	if c.Build.OutputDir == "" {
		c.Build.OutputDir = "public"
	}
	if c.Build.ContentDir == "" {
		c.Build.ContentDir = "content"
	}
	if c.Build.TemplateDir == "" {
		c.Build.TemplateDir = "templates"
	}
	if c.Build.StaticDir == "" {
		c.Build.StaticDir = "static"
	}
	if c.Deploy.Branch == "" {
		c.Deploy.Branch = "main"
	}
	if len(c.Pandoc.Args) == 0 {
		c.Pandoc.Args = []string{
			"-f", "markdown+footnotes+east_asian_line_breaks+tex_math_dollars+pipe_tables+strikeout",
			"-t", "html5", "--wrap=none", "--math-method=mathml",
			"--syntax-highlight=tango",
		}
	}
	return &c, nil
}

// ---------- 文章模型 ----------

type Post struct {
	Title       string    `yaml:"title"`
	Date        time.Time `yaml:"-"`
	RawDate     string    `yaml:"date"`
	Tags        []string  `yaml:"tags"`
	Description string    `yaml:"description"`
	Slug        string    `yaml:"slug"`
	Draft       bool      `yaml:"draft"`

	BodyHTML template.HTML // Pandoc 输出
	Plain    string        // 纯文本摘要，供搜索
	URL      string
	Year     int
}

var fmRe = regexp.MustCompile(`(?s)^---\s*\n(.*?)\n---\s*\n?(.*)$`)

func parsePost(path string) (*Post, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m := fmRe.FindSubmatch(raw)
	if m == nil {
		return nil, fmt.Errorf("%s: 缺少 YAML front matter", path)
	}
	p := &Post{}
	if err := yaml.Unmarshal(m[1], p); err != nil {
		return nil, fmt.Errorf("%s: front matter 解析失败: %w", path, err)
	}
	// 日期
	t, err := parseDate(p.RawDate)
	if err != nil {
		return nil, fmt.Errorf("%s: date 无效: %w", path, err)
	}
	p.Date = t
	p.Year = t.Year()

	// slug
	if p.Slug == "" {
		base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		// 去掉 YYYY-MM-DD- 前缀
		if len(base) > 11 && base[4] == '-' && base[7] == '-' && base[10] == '-' {
			base = base[11:]
		}
		p.Slug = base
	}
	if p.Slug == "" {
		return nil, fmt.Errorf("%s: 无法推断 slug，请在 front matter 中显式指定", path)
	}
	p.URL = "/posts/" + p.Slug + "/"

	// 正文交给 Pandoc
	body := string(m[2])
	html, err := runPandocCached(body)
	if err != nil {
		return nil, fmt.Errorf("%s: pandoc 失败: %w", path, err)
	}
	p.BodyHTML = template.HTML(html)
	p.Plain = stripHTML(html)
	return p, nil
}

func parseDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("无法解析 %q", s)
}

var globalCfg *Config

func runPandoc(md string) (string, error) {
	cmd := exec.Command("pandoc", globalCfg.Pandoc.Args...)
	cmd.Stdin = strings.NewReader(md)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%v: %s", err, errb.String())
	}
	return out.String(), nil
}

// ---------- Pandoc 结果缓存 ----------

var cacheDir string // 由 doBuild 设置，如 .cache/pandoc

func hashKey(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0}) // 分隔符，防止拼接歧义
	}
	return hex.EncodeToString(h.Sum(nil))
}

func runPandocCached(md string) (string, error) {
	if cacheDir == "" {
		return runPandoc(md)
	}
	argsKey := strings.Join(globalCfg.Pandoc.Args, "\x00")
	key := hashKey(md, argsKey)
	cachePath := filepath.Join(cacheDir, key+".html")

	if b, err := os.ReadFile(cachePath); err == nil {
		return string(b), nil
	}
	html, err := runPandoc(md)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(cacheDir, 0755); err == nil {
		_ = os.WriteFile(cachePath, []byte(html), 0644)
	}
	return html, nil
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

func stripHTML(s string) string {
	s = tagRe.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > 300 {
		s = string(r[:300])
	}
	return s
}

// ---------- 模板数据 ----------

type PageData struct {
	Site        *Config
	Title       string
	Description string
	Canonical   string
	Posts       []*Post
	Post        *Post
	Tags        []TagCount
	Years       []YearGroup
	PrevURL     string
	NextURL     string
	PageNum     int
	TotalPages  int
	Query       string
	IsHome      bool
	IsNotFound  bool

	PrevPost *Post
	NextPost *Post

	ContentTemplate string
}

type TagCount struct {
	Name  string
	Count int
	URL   string
}

type YearGroup struct {
	Year  int
	Posts []*Post
}

// ---------- 构建 ----------

type Builder struct {
	cfg   *Config
	posts []*Post
	tpl   *template.Template
}

func NewBuilder(cfg *Config) (*Builder, error) {
	files, err := filepath.Glob(filepath.Join(cfg.Build.TemplateDir, "*.html"))
	if err != nil {
		return nil, err
	}
	tpl, err := template.New("").Funcs(template.FuncMap{
		"fmtDate": func(t time.Time) string { return t.Format("2006-01-02") },
		"fmtCN":   func(t time.Time) string { return t.Format("2006年1月2日") },
		"urlSafe": urlSafe,
	}).ParseFiles(files...)
	if err != nil {
		return nil, err
	}
	return &Builder{cfg: cfg, tpl: tpl}, nil
}

func (b *Builder) LoadPosts() error {
	entries, err := os.ReadDir(b.cfg.Build.ContentDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		p, err := parsePost(filepath.Join(b.cfg.Build.ContentDir, e.Name()))
		if err != nil {
			return err
		}
		if p.Draft {
			continue
		}
		b.posts = append(b.posts, p)
	}
	sort.Slice(b.posts, func(i, j int) bool {
		return b.posts[i].Date.After(b.posts[j].Date)
	})
	return nil
}

func (b *Builder) Build() error {
	out := b.cfg.Build.OutputDir
	// 增量构建：不再 RemoveAll，保留旧产物。需要彻底重来时用 `blog clean`。
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}

	// 文章页
	for i, p := range b.posts {
		data := &PageData{
			Site:        b.cfg,
			Title:       p.Title,
			Description: p.Description,
			Canonical:   b.cfg.Site.BaseURL + p.URL,
			Post:        p,
		}
		if i+1 < len(b.posts) {
			data.PrevPost = b.posts[i+1]
		}
		if i > 0 {
			data.NextPost = b.posts[i-1]
		}
		if err := b.render("post.html", filepath.Join(out, "posts", p.Slug, "index.html"), data); err != nil {
			return err
		}
	}

	// 首页分页
	if err := b.buildList("/", "", b.posts, true); err != nil {
		return err
	}

	// 标签
	tags := b.collectTags()
	for _, t := range tags {
		var ps []*Post
		for _, p := range b.posts {
			for _, pt := range p.Tags {
				if pt == t.Name {
					ps = append(ps, p)
				}
			}
		}
		if err := b.buildList("/tags/"+urlSafe(t.Name)+"/", "标签："+t.Name, ps, false); err != nil {
			return err
		}
	}
	// 标签索引
	if err := b.render("list.html", filepath.Join(out, "tags", "index.html"), &PageData{
		Site:  b.cfg,
		Title: "标签",
		Tags:  tags,
	}); err != nil {
		return err
	}

	// 归档
	years := b.collectYears()
	if err := b.render("list.html", filepath.Join(out, "archives", "index.html"), &PageData{
		Site:  b.cfg,
		Title: "归档",
		Years: years,
	}); err != nil {
		return err
	}

	// 搜索页
	if err := b.render("list.html", filepath.Join(out, "search", "index.html"), &PageData{
		Site:  b.cfg,
		Title: "搜索",
	}); err != nil {
		return err
	}

	// 404
	if err := b.render("list.html", filepath.Join(out, "404.html"), &PageData{
		Site:       b.cfg,
		Title:      "页面未找到",
		IsNotFound: true,
	}); err != nil {
		return err
	}

	// search 分片
	if err := b.writeSearchJSON(); err != nil {
		return err
	}

	// RSS
	if err := b.writeRSS(); err != nil {
		return err
	}

	// sitemap + robots
	if err := b.writeSitemap(); err != nil {
		return err
	}
	if err := b.writeRobots(); err != nil {
		return err
	}

	// 静态资源
	if err := copyDir(b.cfg.Build.StaticDir, out); err != nil {
		return err
	}

	if err := os.WriteFile(filepath.Join(b.cfg.Build.OutputDir, ".nojekyll"), []byte{}, 0644); err != nil {
		return err
	}
	return nil
}

func (b *Builder) buildList(basePath, title string, posts []*Post, isHome bool) error {
	per := b.cfg.Site.PerPage
	total := (len(posts) + per - 1) / per
	if total == 0 {
		total = 1
	}
	for i := 0; i < total; i++ {
		start := i * per
		end := min(start+per, len(posts))
		data := &PageData{
			Site:       b.cfg,
			Title:      title,
			Posts:      posts[start:end],
			PageNum:    i + 1,
			TotalPages: total,
			IsHome:     isHome,
		}
		if i > 0 {
			data.PrevURL = pageURL(basePath, i)
		}
		if i < total-1 {
			data.NextURL = pageURL(basePath, i+2)
		}
		var outPath string
		if i == 0 {
			outPath = filepath.Join(b.cfg.Build.OutputDir, basePath, "index.html")
		} else {
			outPath = filepath.Join(b.cfg.Build.OutputDir, basePath, "page", fmt.Sprint(i+1), "index.html")
		}
		if err := b.render("list.html", outPath, data); err != nil {
			return err
		}
	}
	return nil
}

func pageURL(base string, n int) string {
	// 规范化 base：确保以 / 开头、不以 / 结尾（根路径除外），避免拼出 "//page/2/"
	if base == "" {
		base = "/"
	}
	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	}
	if len(base) > 1 {
		base = strings.TrimRight(base, "/") + "/"
	}
	if n <= 1 {
		return base
	}
	return fmt.Sprintf("%spage/%d/", base, n)
}

func (b *Builder) render(name, outPath string, data any) error {
	if pd, ok := data.(*PageData); ok {
		switch name {
		case "post.html":
			pd.ContentTemplate = "post-content"
		case "list.html":
			pd.ContentTemplate = "list-content"
		}
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	return b.tpl.ExecuteTemplate(f, "base", data)
}

func (b *Builder) collectTags() []TagCount {
	m := map[string]int{}
	for _, p := range b.posts {
		for _, t := range p.Tags {
			m[t]++
		}
	}
	var out []TagCount
	for k, v := range m {
		out = append(out, TagCount{Name: k, Count: v, URL: "/tags/" + urlSafe(k) + "/"})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (b *Builder) collectYears() []YearGroup {
	m := map[int][]*Post{}
	for _, p := range b.posts {
		m[p.Year] = append(m[p.Year], p)
	}
	var ys []int
	for y := range m {
		ys = append(ys, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(ys)))
	var out []YearGroup
	for _, y := range ys {
		out = append(out, YearGroup{Year: y, Posts: m[y]})
	}
	return out
}

// ---------- search 分片 ----------

func (b *Builder) writeSearchJSON() error {
	type item struct {
		Title string   `json:"title"`
		URL   string   `json:"url"`
		Tags  []string `json:"tags"`
		Text  string   `json:"text"`
	}

	const chunkSize = 50

	var all []item
	for _, p := range b.posts {
		all = append(all, item{p.Title, p.URL, p.Tags, p.Plain})
	}

	outDir := b.cfg.Build.OutputDir

	// 清掉旧分片，避免残留
	old, _ := filepath.Glob(filepath.Join(outDir, "search-*.json"))
	for _, f := range old {
		_ = os.Remove(f)
	}

	type chunkMeta struct {
		File  string `json:"file"`
		Count int    `json:"count"`
	}
	var chunks []chunkMeta

	for i := 0; i < len(all); i += chunkSize {
		end := min(i+chunkSize, len(all))
		part := all[i:end]
		name := fmt.Sprintf("search-%d.json", i/chunkSize)
		data, err := json.Marshal(part)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(outDir, name), data, 0644); err != nil {
			return err
		}
		chunks = append(chunks, chunkMeta{File: name, Count: len(part)})
	}

	index := struct {
		Total  int         `json:"total"`
		Chunks []chunkMeta `json:"chunks"`
	}{Total: len(all), Chunks: chunks}

	data, err := json.Marshal(index)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, "search-index.json"), data, 0644)
}

// ---------- RSS ----------

func (b *Builder) writeRSS() error {
	var buf bytes.Buffer
	esc := func(s string) string {
		r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
		return r.Replace(s)
	}
	fmt.Fprintf(&buf, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel>
<title>%s</title>
<link>%s</link>
<description>%s</description>
<language>%s</language>
`, esc(b.cfg.Site.Title), esc(b.cfg.Site.BaseURL), esc(b.cfg.Site.Description), esc(b.cfg.Site.Lang))

	limit := min(len(b.posts), 20)
	for _, p := range b.posts[:limit] {
		fmt.Fprintf(&buf, `<item>
<title>%s</title>
<link>%s%s</link>
<guid>%s%s</guid>
<pubDate>%s</pubDate>
<description>%s</description>
</item>
`, esc(p.Title), esc(b.cfg.Site.BaseURL), esc(p.URL),
			esc(b.cfg.Site.BaseURL), esc(p.URL),
			p.Date.Format(time.RFC1123Z), esc(p.Description))
	}
	buf.WriteString("</channel></rss>\n")
	return os.WriteFile(filepath.Join(b.cfg.Build.OutputDir, "rss.xml"), buf.Bytes(), 0644)
}

// ---------- sitemap / robots ----------

func (b *Builder) writeSitemap() error {
	var buf bytes.Buffer
	esc := func(s string) string {
		r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")
		return r.Replace(s)
	}
	base := strings.TrimRight(b.cfg.Site.BaseURL, "/")

	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")

	add := func(loc string, lastmod time.Time, priority string) {
		fmt.Fprintf(&buf, "  <url>\n    <loc>%s</loc>\n", esc(base+loc))
		if !lastmod.IsZero() {
			fmt.Fprintf(&buf, "    <lastmod>%s</lastmod>\n", lastmod.Format("2006-01-02"))
		}
		fmt.Fprintf(&buf, "    <priority>%s</priority>\n  </url>\n", priority)
	}

	add("/", time.Time{}, "1.0")
	for _, p := range b.posts {
		add(p.URL, p.Date, "0.8")
	}
	add("/tags/", time.Time{}, "0.4")
	add("/archives/", time.Time{}, "0.4")
	add("/search/", time.Time{}, "0.2")

	buf.WriteString("</urlset>\n")
	return os.WriteFile(filepath.Join(b.cfg.Build.OutputDir, "sitemap.xml"), buf.Bytes(), 0644)
}

func (b *Builder) writeRobots() error {
	base := strings.TrimRight(b.cfg.Site.BaseURL, "/")
	content := "User-agent: *\nAllow: /\n\nSitemap: " + base + "/sitemap.xml\n"
	return os.WriteFile(filepath.Join(b.cfg.Build.OutputDir, "robots.txt"), []byte(content), 0644)
}

// ---------- 工具 ----------

func urlSafe(s string) string {
	// 标签名用作路径：保留字母数字和常见符号，其余转 -
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			sb.WriteRune(r)
		case r == '-', r == '_':
			sb.WriteRune(r)
		default:
			// 中文标签：直接保留 UTF-8 字节，浏览器会编码
			if r > 127 {
				sb.WriteRune(r)
			} else {
				sb.WriteByte('-')
			}
		}
	}
	return strings.Trim(sb.String(), "-")
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}

// ---------- main：子命令 ----------

func main() {
	cmd := "build"
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		cmd = os.Args[1]
		os.Args = append(os.Args[:1], os.Args[2:]...)
	}

	switch cmd {
	case "build":
		runBuild()
	case "serve":
		runServe()
	case "deploy":
		runDeploy()
	case "clean":
		runClean()
	case "new":
		runNew()
	case "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", cmd)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Print(`用法:
  blog build [-serve] [-port N] [-config path]   构建（可选同时起本地预览）
  blog serve [-port N] [-config path]            仅起静态服务器，不重新构建
  blog deploy [-skip-build] [-config path]       构建并发布到 GitHub Pages
  blog clean [-config path]                      清空输出目录
  blog new <slug> [-title T] [-tags a,b] [-config path]   新建文章模板
`)
}

func mustLoadConfig(path string) *Config {
	cfg, err := loadConfig(path)
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}
	globalCfg = cfg
	return cfg
}

func doBuild(cfg *Config) {
	if _, err := exec.LookPath("pandoc"); err != nil {
		log.Fatal("未找到 pandoc，请先安装：https://pandoc.org/installing.html")
	}
	cacheDir = filepath.Join(".cache", "pandoc")

	b, err := NewBuilder(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := b.LoadPosts(); err != nil {
		log.Fatal(err)
	}
	if err := b.Build(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("构建完成：%d 篇文章 → %s/\n", len(b.posts), cfg.Build.OutputDir)
}

func doServe(cfg *Config, port int) {
	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("预览：http://localhost%s/  (Ctrl+C 停止)\n", addr)
	if err := http.ListenAndServe(addr, http.FileServer(http.Dir(cfg.Build.OutputDir))); err != nil {
		log.Fatal(err)
	}
}

func runBuild() {
	fs := flag.NewFlagSet("build", flag.ExitOnError)
	cfgPath := fs.String("config", "config.yaml", "配置文件")
	serve := fs.Bool("serve", false, "构建后启动本地预览")
	port := fs.Int("port", 4000, "预览端口")
	fs.Parse(os.Args[1:])

	cfg := mustLoadConfig(*cfgPath)
	doBuild(cfg)
	if *serve {
		doServe(cfg, *port)
	}
}

func runServe() {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	cfgPath := fs.String("config", "config.yaml", "配置文件")
	port := fs.Int("port", 4000, "监听端口")
	fs.Parse(os.Args[1:])

	cfg := mustLoadConfig(*cfgPath)
	if fi, err := os.Stat(cfg.Build.OutputDir); err != nil || !fi.IsDir() {
		log.Fatalf("%s 不存在，请先执行 blog build", cfg.Build.OutputDir)
	}
	doServe(cfg, *port)
}

func runDeploy() {
	fs := flag.NewFlagSet("deploy", flag.ExitOnError)
	cfgPath := fs.String("config", "config.yaml", "配置文件")
	skipBuild := fs.Bool("skip-build", false, "跳过构建，直接推送现有输出目录")
	fs.Parse(os.Args[1:])

	cfg := mustLoadConfig(*cfgPath)
	if cfg.Deploy.Remote == "" {
		log.Fatal("config.yaml 中 deploy.remote 未配置")
	}
	if !*skipBuild {
		doBuild(cfg)
	}
	if err := deployToGitHub(cfg); err != nil {
		log.Fatal(err)
	}
}

func runClean() {
	fs := flag.NewFlagSet("clean", flag.ExitOnError)
	cfgPath := fs.String("config", "config.yaml", "配置文件")
	fs.Parse(os.Args[1:])

	cfg := mustLoadConfig(*cfgPath)
	if err := cleanOutput(cfg); err != nil {
		log.Fatal(err)
	}
}

func cleanOutput(cfg *Config) error {
	out := cfg.Build.OutputDir
	if out == "" || out == "/" || out == "." {
		return fmt.Errorf("拒绝清理危险路径: %q", out)
	}
	if err := os.RemoveAll(out); err != nil {
		return err
	}
	fmt.Printf("已清理 %s/\n", out)
	return nil
}

const postTemplate = `---
title: %s
date: %s
tags: [%s]
description: ""
slug: %s
draft: true
---

<!--
  写作说明（本注释不会出现在渲染结果里，可删除）：

  front matter 字段：
    title       必填，文章标题
    date        必填，支持以下格式之一：
                  2006-01-02
                  2006-01-02 15:04
                  2006-01-02 15:04:05
                  2006-01-02T15:04:05Z07:00（RFC3339）
    tags        可选，字符串数组，如 [Go, 博客]
    description 可选，用于 <meta> 与 RSS 摘要
    slug        可选，缺省取文件名（去掉 YYYY-MM-DD- 前缀）
    draft       true 时不参与构建

  正文使用 Pandoc 渲染，默认启用的扩展：
    footnotes          脚注：文字[1](@ref)  ……  [1](@ref): 注释内容
    tex_math_dollars   数学：行内 $E=mc^2$，块级 $$...$$
    pipe_tables        表格：| a | b | 配 --- 分隔行
    strikeout          删除线：~~text~~
  代码高亮由 --syntax-highlight=tango 控制。

  图片、链接等标准 Markdown 语法均可用。
-->

# 正文标题

在这里开始写正文。

## 二级标题

一段普通段落，支持 **加粗**、*斜体*、~~删除线~~、`+"行内代码`。"+`

### 列表

- 项目一
- 项目二

### 代码块

` + "```go" + `
package main

func main() {
    println("hello")
}
` + "```" + `

### 表格

| 列 A | 列 B |
| ---- | ---- |
| 1    | 2    |

### 数学公式

行内 $a^2 + b^2 = c^2$，块级：

$$
\int_0^1 x^2 \, dx = \frac{1}{3}
$$

### 脚注

这里有一个脚注[^note]。

[^note]: 这是脚注内容。

### 引用

> 引用块示例。
`

func runNew() {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	cfgPath := fs.String("config", "config.yaml", "配置文件")
	title := fs.String("title", "", "文章标题（缺省用 slug）")
	tags := fs.String("tags", "", "逗号分隔的标签")
	fs.Parse(os.Args[1:])

	args := fs.Args()
	if len(args) == 0 {
		log.Fatal("用法: blog new <slug> [-title T] [-tags a,b]")
	}
	slug := args[0]

	cfg := mustLoadConfig(*cfgPath)

	t := *title
	if t == "" {
		t = slug
	}
	tagList := ""
	if *tags != "" {
		parts := strings.Split(*tags, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		tagList = strings.Join(parts, ", ")
	}

	now := time.Now()
	name := now.Format("2006-01-02") + "-" + slug + ".md"
	path := filepath.Join(cfg.Build.ContentDir, name)
	if _, err := os.Stat(path); err == nil {
		log.Fatalf("%s 已存在", path)
	}
	if err := os.MkdirAll(cfg.Build.ContentDir, 0755); err != nil {
		log.Fatal(err)
	}

	content := fmt.Sprintf(postTemplate, t, now.Format("2006-01-02 15:04"), tagList, slug)
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("已创建 %s\n", path)
}

func deployToGitHub(cfg *Config) error {
	out := cfg.Build.OutputDir
	if fi, err := os.Stat(out); err != nil || !fi.IsDir() {
		return fmt.Errorf("%s 不存在，请先构建", out)
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		return fmt.Errorf("%s/index.html 不存在，疑似构建失败，拒绝推送", out)
	}

	remote := cfg.Deploy.Remote
	branch := cfg.Deploy.Branch
	if branch == "" {
		branch = "main"
	}
	msg := cfg.Deploy.Message
	if msg == "" {
		msg = "deploy: " + time.Now().Format("2006-01-02 15:04:05")
	}

	tmp, err := os.MkdirTemp("", "blog-deploy-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	if err := copyDir(out, tmp); err != nil {
		return err
	}

	run := func(args ...string) error {
		c := exec.Command("git", args...)
		c.Dir = tmp
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		if err := c.Run(); err != nil {
			return fmt.Errorf("git %s 失败: %w", strings.Join(args, " "), err)
		}
		return nil
	}

	// 用临时目录里独立的 git 仓库强推，不污染源码仓库
	steps := [][]string{
		{"init", "-q"},
		{"checkout", "-q", "-b", branch},
		{"add", "-A"},
		{"commit", "-q", "-m", msg, "--allow-empty"},
		{"remote", "add", "origin", remote},
		{"push", "-f", "origin", branch},
	}
	for _, s := range steps {
		if err := run(s...); err != nil {
			return err
		}
	}
	fmt.Printf("已发布 %s → %s (%s 分支)\n", out, remote, branch)
	return nil
}
