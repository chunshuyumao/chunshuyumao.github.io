---
title: typepad 的数学模型
tags:
    - Linux
    - 编程
date: 2026-12-12 13:40:31
---
# 前言

其实这篇文章才是我的目的。我一直很好奇：整个世界的大佬都在用数学
模型模拟这模拟那的，感觉很酷呀，我也要这么干！

其实模拟很简单，“模拟”的本质就是“抽象”。比如“x 的取值范围是 1-2”，
用“抽象”表达就是“钳制变量 x 于 [1,2] 之间”，用数学公式就是
`clamp(x, 1, 2)`。

这种表示一出来，自己简直是数学天才！

然后我就花了好长时间，整理我的代码，进行抽象化。

好了，下面是我的杰作。


# typepad 的数学模型：从击键能量到氛围音乐

下面按“能量 → 状态 → 和声 → 音色 → 空间”的顺序，把整套系统拆成若干数学式子。每个符号都给出含义与对应的代码位置。

## 符号约定

先统一把文里出现过的记号说清楚，后面不再重复解释。

| 符号 | 含义 |
| --- | --- |
| $t^-$ | **左极限**：时刻 $t$ 之前那一瞬间的值，即本次处理之前的旧值 |
| $t^+$ | **右极限**：时刻 $t$ 之后那一瞬间的值 |
| $x'$ | 更新后的**新值**，区别于更新前的 $x$ |
| $x^\ast$ | **目标值**：不直接赋值，而是按步长缓慢靠拢的目标 |
| $[\,P\,]$ | **指示函数**：命题 $P$ 为真取 1，为假取 0 |
| $\xi \sim U(0,1)$ | 取自 $[0,1]$ 均匀分布的随机数 |
| $Q_p$ | 经验 $p$ 分位数（如 $Q_{0.30}$ 是 30% 分位数） |
| $\mathrm{wrap}_{[a,b]}$ | 反复加减小周期，把值折叠进区间 $[a,b]$ |
| $\mathrm{clamp}(x,a,b)$ | 把 $x$ 限制在 $[a,b]$ 内 |

---

## 一、能量注入：击键作为脉冲源

### 1.1 原始能量累积

$$
E_{\text{raw}}(t^+) = \min\left(1,\; E_{\text{raw}}(t^-) + g_k \cdot \Delta n\right)
$$

- $E_{\text{raw}}$：线性慢变量形式的“原始能量”，取值 $[0,1]$。
- $g_k$：每次击键注入的能量，配置项 `key_gain`，默认 $0.07$。
- $\Delta n$：本音频块内新增的有效击键数。
- $\min(1,\cdot)$：饱和上限，约 $1/0.07 \approx 15$ 键达到满能量。

代码在 `engine.c` 的 `tp_engine_process` 第 2 步：

```c
if (key_delta > 0) {
    ...
    e->e_raw += c->key_gain * (float)key_delta;
    if (e->e_raw > 1.0f) e->e_raw = 1.0f;
}
```

关键设计：**按键不携带音高信息**，只贡献标量能量。

“有效击键”的判定在 `keys.c`：只统计 `is_typing_key` 为真的按键（字母、数字、空格、回车、退格、标点、小键盘等），修饰键、功能键、方向键一律不计；并且只算按下沿（`ev.value == 1`），长按重复不重复注入。

### 1.2 能量的快起慢落

原始能量是线性慢变量，但对外输出的能量 $E$ 有非对称的时间常数：

$$
E(t^+) =
\begin{cases}
\min\left(E_{\text{raw}}^\ast,\; E(t^-) + \dfrac{\Delta t}{\tau_a}\right), & E_{\text{raw}}^\ast \ge E(t^-)\\[6pt]
E_{\text{raw}}^\ast, & E_{\text{raw}}^\ast < E(t^-)
\end{cases}
$$

其中 $E_{\text{raw}}^\ast$ 是本块先做完衰减后的 $E_{\text{raw}}$（见 1.3）。

- $\tau_a$：attack 时间常数，配置 `attack_time`，默认 $0.08\,\text{s}$。
- $\Delta t$：音频块时长 $n/f_s$。
- 上升时受 $\tau_a$ 限制（约 80 ms 涌起），下降时直接跟随 $E_{\text{raw}}$。

代码：

```c
if (e->e > e->e_raw) e->e = e->e_raw; /* 释放：跟随线性衰减 */
else    e->e = fminf(e->e_raw, e->e + dt / c->attack_time);
```

### 1.3 原始能量的分段线性衰减

$E_{\text{raw}}$ 的衰减速率由状态决定：

$$
\frac{dE_{\text{raw}}}{dt} = -\frac{k(\text{state})}{\tau_r}, \qquad
k(\text{state}) = \begin{cases}
0.35, & \text{BREATHING}\\
2.00, & \text{FADING}\\
1.00, & \text{PLAYING / SILENT}
\end{cases}
$$

- $\tau_r$：release 时间常数，配置 `release_time`，默认 $12\,\text{s}$。
- $k$：状态相关的衰减倍率。默认档为 1.0，呼吸档几乎不掉能量（保留 pad 陪伴思考），渐弱档加速下沉。

代码：

```c
float k = 1.0f; /* 默认 1.0，对应 PLAYING / SILENT */
if      (e->state == TP_BREATHING) k = 0.35f;
else if (e->state == TP_FADING)    k = 2.00f;
e->e_raw -= dt * k / c->release_time;
if (e->e_raw < 0.0f) e->e_raw = 0.0f;
```

$\tau_a = 0.08$ 与 $\tau_r = 12$ 相差 150 倍，这个**严格不对称**是“击键声不立刻停止”的核心手感来源。

---

## 二、状态机：基于空闲时间的阈值判定

设 $t_{\text{key}}$ 为最后一次有效击键时刻，空闲时长

$$
\Delta_{\text{idle}}(t) = t - t_{\text{key}}
$$

状态转移规则：

$$
\text{state}(t) =
\begin{cases}
\text{PLAYING}, & \Delta_{\text{idle}} \le \theta_b\\
\text{BREATHING}, & \theta_b < \Delta_{\text{idle}} \le \theta_f\\
\text{FADING}, & \Delta_{\text{idle}} > \theta_f
\end{cases}
$$

- $\theta_b$：呼吸阈值，运行时变量 `breath_eff`，初值配置 `breath_after`（默认 $2\,\text{s}$）。
- $\theta_f$：渐弱阈值，运行时变量 `fade_eff`，初值配置 `fade_after`（默认 $15\,\text{s}$）。

代码：

```c
if (idle > e->fade_eff) {
    ... e->state = TP_FADING;
} else if (idle > e->breath_eff) {
    if (e->state == TP_PLAYING) e->state = TP_BREATHING;
}
```

**迟滞不对称**：任意一次击键立即回到 PLAYING，而进入 BREATHING/FADING 需要满足时间条件。所以状态机对“回来”极其敏感，对“离开”极其迟钝。

$$
\text{state}(t^+) = \text{PLAYING} \quad \text{只要}\ \Delta n > 0
$$

代码里同时做的几件事：

```c
if (key_delta > 0) {
    if (now - e->last_key > e->breath_eff) e->streak_start = now;
    e->last_key = now;
    if (e->state == TP_SILENT || e->state == TP_FADING)
        e->swell = 1.0f;
    e->state = TP_PLAYING;
    e->fade_begin = -1.0;
    ...
}
```

**回归上扬**也被这一次击键触发：只要是从 SILENT 或 FADING 被拉回，就置 $S = 1$。

`fade_begin` 被清成 $-1$ 意味着**渐弱不是单向的**：按下式给出的 $F(t)$ 只在没有新击键时才单调下降；一旦中途又开始打字，渐弱立刻撤销、音量回到上扬包络。这是“打字即演奏”最重要的手感保证，公式 4 节只描述了“没人打字”的那条分支。

---

## 三、自适应阈值：从停顿分布学习

### 3.1 停顿样本的筛选

只有满足下式的击键间隔才进入直方图：

$$
0.5\,\text{s} < \Delta < 60\,\text{s}
\quad\text{and}\quad
\Delta > \theta_b
$$

- 下界 $0.5\,\text{s}$：排除打字过程中的正常键间间隔（约 0.2 s），否则阈值会被拉到下限。
- 上界 $60\,\text{s}$：视为离开而非思考。
- $\Delta > \theta_b$：只学习“超过当前呼吸阈值的停顿”。

代码在 `push_pause` 与 `tp_engine_process` 第 1 步：

```c
if (iv < 0.5f)  return;      /* 不算停顿 */
if (iv > 60.0f) return;      /* 那是离开，不是思考 */
...
if (iv > e->breath_eff) { push_pause(e, iv); got = 1; }
```

样本存在容量 64 的环形缓冲里，样本数 $N \le 64$。

### 3.2 分位数估计

设样本集为 $\{\Delta_i\}_{i=1}^{N}$（$N \le 64$），排序后取分位数：

$$
\theta_b^{\ast} = \mathrm{clamp}\big(Q_{0.30},\; 1.5,\; 15\big)
$$

$$
\theta_f^{\ast} = \mathrm{clamp}\big(Q_{0.85} \times 1.25,\; 2.5\,\theta_b^{\ast},\; 60\big)
$$

- $Q_p$：经验 $p$-分位数，用线性插值计算。
- $Q_{0.30}$：大多数思考停顿应落在呼吸档内。
- $Q_{0.85} \times 1.25$：只有比绝大多数停顿更久才开始渐弱，乘 1.25 留余量。

代码在 `recompute_thresholds`：

```c
float b = pct(a, e->hist_n, 0.30f);
float f = pct(a, e->hist_n, 0.85f) * 1.25f;
if (b < 1.5f)  b = 1.5f;
if (b > 15.0f) b = 15.0f;
if (f < b * 2.5f) f = b * 2.5f;
if (f > 60.0f)  f = 60.0f;
```

其中 `pct` 实现线性插值分位数：

```c
float idx = p * (n - 1);
int i = (int)idx;
float fr = idx - i;
if (i + 1 >= n) return a[n - 1];
return a[i] * (1.0f - fr) + a[i + 1] * fr;
```

### 3.3 指数滑动平均更新

阈值不跳变，而是向目标缓慢靠拢：

$$
\theta_b \leftarrow \theta_b + \alpha_b\,(\theta_b^{\ast} - \theta_b),\qquad
\theta_f \leftarrow \theta_f + \alpha_f\,(\theta_f^{\ast} - \theta_f)
$$

步长带冷启动加速：

$$
s = \min\left(\frac{1}{N-3},\,1\right),\qquad
\alpha_b = \max(s,\,0.15),\qquad
\alpha_f = \max(s,\,0.10)
$$

- $N$：当前样本数。$N$ 小时 $s \approx 0.5$，几步就收敛；$N \ge 10$ 后 $s$ 回落到 $0.1$ 以下，$\alpha$ 固定为 $0.15/0.10$。
- 上界的 $\min(\cdot,1)$ 不可省：$N=4,5$ 时 $1/(N-3) > 1$，若直接取 $\alpha>1$，更新会**越过目标值**并来回振荡。

代码：

```c
float step = 1.0f / (float)(e->hist_n - 3);
if (step > 1.0f) step = 1.0f; /* 必须钳到 1，否则冷启动会过冲 */
float ab = step > 0.15f ? step : 0.15f;
float af = step > 0.10f ? step : 0.10f;
e->breath_eff += (b - e->breath_eff) * ab;
e->fade_eff   += (f - e->fade_eff)   * af;
```

另外，自适应只在 $N \ge 5$ 时才会真正计算（`if (!e->cfg.adaptive || e->hist_n < 5) return;`），所以前几次停顿阈值仍是配置里的固定值。

---

## 四、渐弱：乐句边界对齐

进入 FADING 时不立即衰减，而是等到当前和弦走完：

$$
t_{\text{fade}} = t + \mathrm{clamp}\big(T_{\text{chord}} - t_{\text{chord}},\; 0.15,\; 2.0\big)
$$

- $T_{\text{chord}}$：当前和弦总时长。
- $t_{\text{chord}}$：当前和弦已播放时长。
- 钳制到 $[0.15, 2.0]$ 秒：最多再等 2 秒，绝不从句中掐断。

代码：

```c
double remain = e->chord_dur - e->chord_t;
if (remain < 0.15) remain = 0.15;
if (remain > 2.0)  remain = 2.0;
e->fade_begin = now + remain;
```

渐弱包络本身是线性的：

$$
F(t) =
\begin{cases}
1, & t \le t_{\text{fade}}\ \text{or break fading}\\[4pt]
1 - \dfrac{t - t_{\text{fade}}}{T_{\text{out}}}, & t_{\text{fade}} < t < t_{\text{fade}} + T_{\text{out}}\\[6pt]
0, & t \ge t_{\text{fade}} + T_{\text{out}}\ (\text{enter SILENT})
\end{cases}
$$

- $T_{\text{out}}$：配置 `fade_out_time`，默认 $6\,\text{s}$。

代码：

```c
float fade = 1.0f;
if (e->fade_begin >= 0.0) {
    if (now > e->fade_begin) { ... }
}
if (e->state == TP_SILENT) fade = 0.0f;
```

注意：$t_{\text{fade}}$ 被判定为“未进入渐弱”（即 `fade_begin < 0`）时，$F \equiv 1$。这正是上一节说的“渐弱可被击键中断”在包络层面的体现。

---

## 五、回归上扬：swell 包络

击键把状态从 SILENT/FADING 拉回 PLAYING 时，设置 $S = 1$，然后线性衰减：

$$
\frac{dS}{dt} = -\frac{1}{T_s},\qquad T_s = 0.35\,\text{s}
$$

代码：

```c
if (e->state == TP_SILENT || e->state == TP_FADING) e->swell = 1.0f;
...
e->swell -= dt / 0.35f;
if (e->swell < 0.0f) e->swell = 0.0f;
```

swell 进入主增益：

$$
G_{\text{master}} = V \cdot F \cdot (0.5 + 0.5E)\cdot(1 + 0.25S)
$$

- $V$：配置 `volume`。
- $F$：渐弱包络。
- $E$：输出能量。
- $S$：swell，最大提供 $+25\%$ 的瞬时上扬。

代码：

```c
float master = c->volume * fade * (0.5f + 0.5f * E) * (1.0f + 0.25f * e->swell);
```

$(0.5 + 0.5E)$ 意味着音量只有 6 dB 的动态——能量的主要表达手段是**织体厚度与亮度**，而不是响度。

---

## 六、和声漂移：voice leading 与密度耦合

### 6.1 和弦时长随能量变化

$$
T_{\text{chord}} = \big[T_{\max} - (T_{\max} - T_{\min})\,E\big]\cdot(0.9 + 0.2\xi)
$$

- $T_{\min}, T_{\max}$：配置 `chord_min` / `chord_max`，默认 $8$ / $14$ 秒。
- $\xi \sim U(0,1)$：随机抖动因子，避免机械感。

打得越密（$E$ 越高），和弦走得越快——音乐变“忙”而不变“快”。

代码：

```c
float dur = e->cfg.chord_max - (e->cfg.chord_max - e->cfg.chord_min) * e->e;
dur *= 0.9f + 0.2f * rnd01();
```

**冷启动特例**：首次进入非 SILENT 状态时，第一个和弦立即响起，不必等满 $T_{\text{chord}}$：

```c
if (!e->started) {
    e->started = 1;
    start_drone(e);
    e->chord_t = e->chord_dur;      /* 立刻出第一和弦 */
    schedule_chord(e, 0);
}
```

### 6.2 Voice leading：最近音选择

对每个声部 $i$，给定目标和弦音 $T_i$ 与当前音 $P_i$，选最近的八度移位：

$$
P_i' = \arg\min_{k \in \{-2,\dots,2\}} \big|T_i + 12k - P_i\big|
$$

代码：

```c
for (int k = -2; k <= 2; k++) {
    int cand = t + 12 * k;
    int d = cand - prev;
    if (d < 0) d = -d;
    if (d < bd) { bd = d; best = cand; }
}
e->pad[i] = best;
```

四个声部各自独立移动，整体形成平滑的声部进行，而不是整块和弦平移。

### 6.3 调性移调

配置的主音 `root` 是一个音级 $r \in \{0,\dots,11\}$。以 D 大调（$r=2$）为基准表，移调量为：

$$
s = \mathrm{wrap}_{[-6,6]}(r - r_{\text{base}}),\qquad
r_{\text{base}} = \begin{cases}2,&\text{major}\\9,&\text{minor}\end{cases}
$$

所有和弦表音高加上 $s$，再把整体音域钳制回合理区间：低音 $bass_i \in [33,50]$，pad 四声部均值 $\overline{pad_i} \in [58,72]$。

代码：

```c
const int base_pc = c->minor ? 9 : 2;
int shift = c->root - base_pc;
while (shift >  6) shift -= 12;
while (shift < -6) shift += 12;
...
while (e->bass_tab[i] < 33) e->bass_tab[i] += 12;
while (e->bass_tab[i] > 50) e->bass_tab[i] -= 12;
...
while (mean < 58) { ...; mean += 12; }
while (mean > 72) { ...; mean -= 12; }
```

和弦进行固定四步循环，大调为 $\{0,7,9,5\}$（I–V–vi–IV 的骨架），小调为 $\{0,8,3,10\}$。

### 6.4 Drone：主音 + 五度

$$
\text{drone} = \{\,48 + r,\; 48 + r + 7\,\}
$$

长音、滤波压得极暗（截止频率用 $f_d$ 而非 $f$，见第八节），进入 SILENT 时才释放。

```c
int tonic = 48 + (((c->root % 12) + 12) % 12);
e->drone[0] = tonic;
e->drone[1] = tonic + 7;
```

---

## 七、织体分层：能量驱动的平滑门限

每一层（pad / bass / bell）的增益由一个平滑阶跃函数控制：

$$
\ell_{\text{pad}} = \mathrm{smooth}\!\left(\frac{E - (p_{\text{pad}} - 0.12)}{0.18}\right)
$$

$$
\ell_{\text{bass}} = \mathrm{smooth}\!\left(\frac{E - (p_{\text{bass}} - 0.12)}{0.18}\right)
$$

$$
\ell_{\text{bell}} = \mathrm{smooth}\!\left(\frac{E - p_{\text{bell}}}{0.20}\right)
$$

其中平滑阶跃为三次 Hermite：

$$
\mathrm{smooth}(x) = \mathrm{clamp}(x,0,1)^2\big(3 - 2\,\mathrm{clamp}(x,0,1)\big)
$$

- $p_{\text{pad}}, p_{\text{bass}}, p_{\text{bell}}$：配置 `pad_layer` / `bass_layer` / `bell_layer`，默认 $0.15/0.30/0.70$。
- $-0.12$ 与 $0.18$：让 pad 和 bass 的门限略早于配置值打开，过渡更柔和；bell 不提前，必须真的打快了才亮。

代码：

```c
static inline float smooth01(float x)
{
    x = clamp01(x); return x * x * (3.0f - 2.0f * x);
}
...
float lpad  = smooth01((E - (c->pad_layer  - 0.12f)) / 0.18f);
float lbass = smooth01((E - (c->bass_layer - 0.12f)) / 0.18f);
float lbell = smooth01((E -  c->bell_layer)          / 0.20f);
```

各层最终增益：

$$
g_{\text{drone}} = 0.30\,A\,F,\quad
g_{\text{pad}} = 0.55\,A\,F\,\ell_{\text{pad}},\quad
g_{\text{bass}} = 0.50\,A\,F\,\ell_{\text{bass}},\quad
g_{\text{bell}} = 0.45\,A\,F\,\ell_{\text{bell}}
$$

- $A = [\text{state} \ne \text{SILENT}]$：活跃指示。
- $F$：渐弱包络。

代码：

```c
e->synth->lgain[TP_L_DRONE] = act * fade * 0.30f;
e->synth->lgain[TP_L_PAD]   = act * fade * lpad  * 0.55f;
e->synth->lgain[TP_L_BASS]  = act * fade * lbass * 0.50f;
e->synth->lgain[TP_L_BELL]  = act * fade * lbell * 0.45f;
```

**星光（bell）的触发**是一个独立的小循环，密度也随能量变化：

$$
a \leftarrow a + \Delta t \cdot D \cdot \frac{E - p_{\text{bell}}}{1 - p_{\text{bell}}},\qquad
\text{when } a \ge 1 \text{ trigger once，} a \leftarrow a - 1
$$

- $D$：配置 `bell_density`，默认 $2.0$ 次/秒（满能量时）。
- 音高取当前 pad 四声部之一，再抬 1～2 个八度，超过 MIDI 100 则降八度。

```c
if (e->e > c->bell_layer) {
    float lvl = (e->e - c->bell_layer) / (1.0f - c->bell_layer);
    e->bell_acc += dt * c->bell_density * lvl;
    while (e->bell_acc >= 1.0f)
    {
        e->bell_acc -= 1.0f;
        trigger_bell(e);
    }
} else {
    e->bell_acc = 0.0f;
}
```

---

## 八、音色亮度：能量映射到截止频率

$$
f_c = 200 \cdot 2^{4.3E}\ \text{Hz}
$$

- $E=0$ 时 $f_c = 200\,\text{Hz}$（极暗）；$E=1$ 时 $f_c \approx 3900\,\text{Hz}$。
- 指数映射保证低能量区间的感知变化更细腻。

代码：

```c
float cutoff = 200.0f * powf(2.0f, 4.3f * E); /* 200Hz -> ~3.9kHz */
```

该截止频率进入 synth 的 SVF 滤波器系数（主层与 drone 用不同系数，$f_d$ 对应 $0.35 f_c$）：

$$
f = 2\sin\!\left(\pi \frac{f_c}{f_s}\right),\qquad
f_d = 2\sin\!\left(\pi \frac{0.35 f_c}{f_s}\right)
$$

代码在 `tp_synth_render`：

```c
float f  = 2.0f * sinf(M_PI * s->fc_hz / (float)s->sr);
float fd = 2.0f * sinf(M_PI * (s->fc_hz * 0.35f) / (float)s->sr);
```

SVF 差分方程为：

$$
\begin{aligned}
hp &= x - lp - \tfrac{1}{Q}\,bp\\
bp &\leftarrow bp + f\cdot hp\\
lp &\leftarrow lp + f\cdot bp
\end{aligned}
$$

- $x$：输入信号（3 锯齿 + sub 正弦）。
- $lp, bp$：低通/带通状态。
- $Q = 1/\sqrt{2} \approx 0.707$。

代码：

```c
float hp = sig - v->lp - QRECIP * v->bp;
v->bp += ff * hp;
v->lp += ff * v->bp;
out = v->lp;
```

三个锯齿的失谐量在 $\pm 8$ 音分内随机，LFO 再叠一层 $\pm 3$ 音分：

$$
\text{ratio}_k = 1 + (\delta_k + 3\,\mathrm{lfo}) \times 5.776\times10^{-4},\qquad
\delta_k \sim U(-8, 8)\ \text{音分}
$$

其中 $5.776\times10^{-4} \approx \ln 2 / 1200$，是“音分 → 频率比”的小角近似。

---

## 九、空间：能量反向控制湿度

混响与延迟的湿度随能量**反向**变化——能量越低越潮湿，营造“沉入水中”的感觉：

$$
w_r = w_{r0}\,(1 - 0.5E),\qquad
w_d = w_{d0}\,(1 - 0.4E)
$$

- $w_{r0}$：配置 `reverb_wet`，默认 $0.55$。
- $w_{d0}$：配置 `delay_wet`，默认 $0.28$。

代码：

```c
float wet    = c->reverb_wet * (1.0f - 0.5f * E);
float dwet   = c->delay_wet  * (1.0f - 0.4f * E);
```

Freeverb 的梳状滤波器反馈系数：

$$
fb = 0.7 + 0.28\,R,\qquad R = 0.82
$$

- $R$：房间大小 `roomsize`。

代码：

```c
const float fb  = 0.7f + 0.28f * s->roomsize;
```

梳状滤波器内部带一阶阻尼：

$$
y = \text{buf}[i],\quad
\text{store} \leftarrow y\,d_2 + \text{store}\,d_1,\quad
\text{buf}[i] \leftarrow x + \text{store}\cdot fb
$$

- $d_1 = 0.55$，$d_2 = 1 - d_1 = 0.45$。
- 固定增益 $g = 0.015$。

代码：

```c
static float comb_proc(tp_comb *c, float in,
                      float fb, float d1, float d2)
{
    float out = c->buf[c->idx];
    c->store = out * d2 + c->store * d1;
    c->buf[c->idx] = in + c->store * fb;
    if (++c->idx >= c->size) c->idx = 0;
    return out;
}
```

8 个梳状 + 4 个全通，左右声道延迟长度错开 `STEREO_SPREAD = 23` 采样：

$$
y = -x + \text{buf}[i],\qquad
\text{buf}[i] \leftarrow x + 0.5\,\text{buf}[i]
$$

延迟线是**反馈环内低通**，越反馈越暗：

$$
d[n] = x[n] + \big(\text{lpf} * d\big)[n-1],\qquad
\text{lpf} \leftarrow \text{lpf} + 0.40\left(0.36\,d_{\text{out}} - \text{lpf}\right)
$$

- 延迟长度 $1.6 f_s$（主抽头），右声道再取 $0.037 f_s$ 的短抽头做去相关。

```c
s->dl[s->dl_idx] = mono + s->dl_lp;
s->dl_lp += 0.40f * (dlout * 0.36f - s->dl_lp);
```

最终输出：

$$
\begin{aligned}
L &= \mathrm{clip}\Big(\underbrace{x\,(1 - 0.35 w_r)}_{\text{干声}} + r_L\,w_r\,6 + d_L\,w_d\Big)\\[4pt]
R &= \mathrm{clip}\Big(x\,(1 - 0.35 w_r) + r_R\,w_r\,6 + d_R\,w_d\Big)
\end{aligned}
$$

最后过一层软削波，阈值 $0.7$ 以上用 $\tanh$ 过渡：

$$
\mathrm{clip}(x) =
\begin{cases}
0.7 + 0.3\,\tanh\!\dfrac{x-0.7}{0.3}, & x > 0.7\\[6pt]
-0.7 - 0.3\,\tanh\!\dfrac{-x-0.7}{0.3}, & x < -0.7\\[6pt]
x, & \text{otherwise}
\end{cases}
$$

---

## 十、包络与声部：合成器层

每个声部的包络是线性 attack（在 synth 内换成 smoothstep）、hold、线性 release：

$$
\text{env}(t) =
\begin{cases}
s\!\left(\dfrac{t}{t_a}\right), & t < t_a\\
1, & t_a \le t < t_a + T_{\text{hold}}\\[4pt]
1 - \dfrac{t - t_a - T_{\text{hold}}}{t_r}, & t_a + T_{\text{hold}} \le t < t_a + T_{\text{hold}} + t_r\\[6pt]
0, & \text{then (voice releases)}
\end{cases}
$$

其中 $s(u) = u^2(3-2u)$。

| 层 | $t_a$ | $t_r$ | 波形 |
| --- | --- | --- | --- |
| DRONE | 2.5 s | 3.0 s | 3 锯齿 + sub，极暗 |
| PAD | 1.20 s | 2.20 s | 3 锯齿 + sub |
| BASS | 0.90 s | 1.60 s | 同上 |
| BELL | 0.004 s | 2.60 s | FM |

BELL 是 FM 星光，调制比 $1:3.5$，调制指数快速衰减：

$$
y(t) = \sin\Big(2\pi f_c t + I(t)\,\sin(2\pi \cdot 3.5 f_c t)\Big),\qquad
I(t) = 4\,e^{-t/0.28}
$$

```c
float idx = 4.0f * expf(-(float)v->t / 0.28f);
out = sinf(2.0f * M_PI * v->car_ph + idx * 
          sinf(2.0f * M_PI * v->mod_ph));
```

所有层的 LFO 独立于音高：

$$
\text{lfo}(t) = \sin(2\pi \rho t)\cdot \mu,\qquad
\rho \sim U(0.05, 0.22)\,\text{Hz},\quad \mu \sim U(0.15, 0.30)
$$

增益上再叠 $\pm 30\%$ 的缓慢起伏，避免“电子琴感”。

---

## 十一、模型完整形态

$$
\boxed{\ \Delta n\ } \xrightarrow[\text{1.1}]{\;\min(1,\cdot)\;}
E_{\text{raw}} \xrightarrow[\text{1.3}]{\;-\frac{k}{\tau_r}\;}
E \xrightarrow[\text{1.2}]{\;\tau_a\;}
\begin{cases}
\text{织体：}\ell_{\text{pad}},\ell_{\text{bass}},\ell_{\text{bell}} & \text{(七)}\\
\text{亮度：}f_c = 200\cdot 2^{4.3E} & \text{(八)}\\
\text{空间：}w_r,w_d \propto 1 - cE & \text{(九)}\\
\text{和声密度：}T_{\text{chord}} & \text{(六)}
\end{cases}
$$

$$
\Delta_{\text{idle}} \xrightarrow[\text{二}]{\theta_b,\theta_f}\ \text{state}
\xrightarrow[\text{四}]{\;F(t)\;}\ G_{\text{master}}
$$

$\theta_b, \theta_f$ 本身从 $\Delta_{\text{idle}}$ 的隆起部分学来的（第三节）——这是一个**闭环**：打字节奏决定阈值，阈值又决定音乐怎么回应停顿。

---

## 十二、与实现的差异备忘

虽然开玩笑，但模型确实是为可读性做的抽象，
下面几处和 `engine.c` / `synth.c` 并非逐字等价，读代码时留意（特别是
想自己复现的话）：

1. **衰减倍率**：$k$ 的实现是“默认 1.0，只对 BREATHING / FADING 覆盖”，不是三路查表（1.3）。
2. **渐弱可中断**：$F(t)$ 只描述了无新击键的分支；击键会把 `fade_begin` 清成 $-1$（二、四）。
3. **冷启动**：第一个和弦立即响起，`chord_t` 被预置为 `chord_dur`（6.1）；阈值也要攒够 5 个样本才开始自适应（3.3）。
4. **环长**：环形缓冲 64 槽，$N \le 64$，不是 63（3.1 / 3.2）。
5. **步长上界**：$\alpha$ 的 $\min(\cdot,1)$ 是代码里的显式钳制，缺了会在 $N=4,5$ 时过冲（3.3）。
6. **音色参数**：失谐、LFO、FM 调制指数里的常数都是写死在 `synth.c` 里的，未暴露到 `config.toml`（十）。

---

这是 Arch Linux 系统适配的程序，纯数学可迁移部分都在 `engine.[h|c]`
和 `synth.[h|c]` 文件里。

**代码位置索引**

| 章节 | 文件 / 函数 |
| --- | --- |
| 一 | `engine.c` · `tp_engine_process` 第 2、4 步 |
| 二 | `engine.c` · 同函数第 3 步 |
| 三 | `engine.c` · `push_pause` / `recompute_thresholds` / `pct` |
| 四 | `engine.c` · 同函数第 5 步 |
| 五 | `engine.c` · `swell` |
| 六 | `engine.c` · `schedule_chord` / `trigger_bell` / `tp_engine_init` |
| 七 | `engine.c` · 第 7 步 |
| 八 | `engine.c` 第 7 步 + `synth.c` · `tp_synth_render` |
| 九 | `synth.c` · `tp_synth_render` / `comb_proc` / `ap_proc` |
| 十 | `synth.c` · `tp_synth_note_on` / `tp_synth_render` |
| 击键采集 | `keys.c` · `is_typing_key` / `keys_thread` |
