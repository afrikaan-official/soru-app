# Google Stitch brief — soruapp

Bu dosya Stitch'e yapistirilmak uzere hazirlanmistir. Ingilizce yazilmistir
(Stitch Ingilizce talimatlari daha tutarli isliyor) ama **arayuz metinleri
Turkce ve gercektir** — gercek dize uzunluklariyla tasarim yapilsin diye.

Tamamini tek seferde yapistirabilirsin, ya da `SCREEN` basliklarina gore
ekran ekran verebilirsin. Ekran ekran gitmek genelde daha iyi sonuc verir.

---

## PROMPT (buradan asagisini kopyala)

### PRODUCT

A mobile app for Turkish high-school students preparing for the TYT/AYT
university entrance exams. The student photographs a single exam question and
gets a step-by-step solution.

Platforms: iOS and Android. Design mobile-first, portrait only.
Audience: ages 16–18, Turkish, studying under stress, often late at night.
Current scope: Mathematics, Geometry and Physics only.

### DESIGN PRINCIPLES — these override normal app-design instincts

1. **Calm, not energetic.** This is a study tool used by a tired, anxious
   student. No confetti, no gamification, no streaks, no badges, no mascot,
   no bright gradients, no celebratory animation.
2. **No chat interface.** The solution is a structured card with numbered
   steps — never a message bubble, never a typing indicator.
3. **Minimal chrome.** No bottom tab bar with 4–5 tabs. The home screen has
   one primary action. Every element must earn its place.
4. **The loading animation must be SECONDARY, not a hero.** While the solution
   is being computed the student is answering a question on the same screen.
   The animation must not compete for attention with that question. Make it
   small, quiet and peripheral.
5. **Readable at night.** Full dark mode, and it is the mode most students
   will use. Design dark mode first if you have to choose.

### TYPOGRAPHY — hard requirement

Turkish text uses ı İ ş Ş ğ Ğ ü Ü ö Ö ç Ç. Pick a typeface with complete
Turkish support and a true dotless ı. Reject display fonts that lack them.
Suggested: Inter, Manrope, or Figtree.

Mathematical formulas are rendered by a separate math engine (KaTeX-style)
with their own baseline and optical size. Leave generous line-height in any
block that can contain a formula; never set tight leading there.

### COLOR

Primary: a calm, trustworthy blue — around #2F6FED.
Use green only for "correct" and red only for "incorrect"; nowhere else.
Backgrounds near-neutral. Low saturation overall.
Provide both light and dark themes.

---

### SCREEN 1 — Splash

Shown for ~1 second at launch while the app signs in anonymously in the
background.

- App mark: a camera focus/viewfinder bracket with a circle in the centre
  (suggesting "frame the question"). Simple, single-weight, no gradient.
- App name below the mark. Use the placeholder "soruapp" — the real name is
  not decided yet, so design the lockup so a 6–10 character name fits.
- Nothing else. No tagline, no loading text, no progress bar.
- Provide light and dark versions.

### SCREEN 2 — Home / Capture

The first screen after splash. The student is signed in anonymously; there is
no login screen and no sign-up wall.

Content:
- Centred app mark (same as splash, smaller)
- Headline: "Soruyu çek, çözümü al"
- Subtext: "Tek soru kadraja girsin. Yakın ve ışıklı çekim daha iyi sonuç verir."
- Primary button, full width: "Fotoğraf çek" with a camera icon
- Secondary text button: "Galeriden seç" with a gallery icon
- Small, quiet quota indicator somewhere unobtrusive: "Bugün 2 soru hakkın var"
  (free users get 3 per day). It must NOT look like a warning or a paywall nag.

### SCREEN 3 — Crop

After the photo is taken. The student drags a rectangle around ONE question.

- Full-bleed photo with a draggable crop rectangle, corner handles
- Dimmed area outside the crop
- Short hint at top: "Tek soruyu kadraja al"
- Bottom: "Yeniden çek" (text) and "Devam" (primary)

### SCREEN 4 — Solving  ← THE MOST IMPORTANT SCREEN

This screen covers a 15–20 second wait, and how it is filled determines
whether the app feels fast or slow. It has three sequential states on ONE
screen. Design all three.

**State A (0–2 seconds): reading**
- App bar title: "Çözülüyor"
- A small, quiet progress animation (see ANIMATION SPEC below)
- Status line: "Soruyu okuyorum..."

**State B (2 seconds onward): the question appears — the key moment**
- A compact chip near the top showing what the app recognised, with a small
  check icon: "TYT Fizik · Basınç"
  This chip is the emotional core of the screen. It proves the app understood
  the photo. Give it presence, but keep it compact.
- Below it, the real content of this state:
  - Headline: "Sen ne işaretledin?"
  - Subtext: "Önce cevabını seç, sonra çözüme bakalım."
  - Five large, equally sized option buttons in one row: A B C D E
    They must be comfortably tappable with a thumb.
  - Text button below: "İşaretlemedim, direkt çözümü göster"
  - Small footnote at the bottom: "Cevabını seçtikten sonra çözüm açılacak."
- The progress animation continues, but SMALL and peripheral — the student's
  attention belongs to the question, not to the spinner.

**State C: student answered, solution not ready yet**
- Chip stays
- The option row is replaced by a quiet status line: "Çözüm hazırlanıyor..."
- Show the option the student picked, subtly, so they remember their choice

### SCREEN 5 — Solution

- App bar: topic name as title, e.g. "Basınç". A flag icon on the right for
  "Bu çözüm yanlış".
- Top banner, the first thing seen:
  - If correct: green, check icon, "Doğru!" on the left, "Cevap: C" on the right
  - If wrong: red, cross icon, "Senin cevabın A" on the left, "Cevap: C" right
  - If the student skipped: neutral, just "Doğru cevap" and the letter
- Numbered steps, 3–6 of them. Each step:
  - A small circled number
  - A short bold title, e.g. "Hacim artınca basınç düşer"
  - A body paragraph that can contain rendered formulas inline
  - Generous vertical spacing between steps — this is studied, not skimmed
- A "rule" card near the bottom, visually distinct (tinted surface):
  - Label: "Akılda kalsın"
  - One sentence the student should memorise, may contain a formula
- A "distractors" section at the very bottom:
  - Section label: "Sık tuzaklar"
  - Rows of: option letter + one sentence explaining the mistake that leads there
  - Lighter visual weight than the steps — this is supplementary

### SCREEN 6 — Error states

Three distinct states. The tone differs and that difference matters.

**6a — Photo unreadable (student can fix this)**
- Icon: a crossed-out image
- "Fotoğraf okunamadı. Daha yakından ve ışıklı bir ortamda çek."
- Primary button: "Tekrar çek"

**6b — Multiple questions (student can fix this)**
- "Fotoğrafta birden fazla soru var. Tek soruyu kırparak tekrar dene."
- Primary button: "Tekrar çek"

**6c — Subject not supported (student CANNOT fix this)**
- Different icon — a book or graduation cap, NOT an error icon
- "TYT Kimya sorularını henüz çözemiyoruz."
- Below it, the open subjects as quiet chips: "Matematik  Geometri  Fizik"
- Button: "Geri dön" — NOT "Tekrar dene"
- This state must not feel like the student did something wrong.

**6d — Daily limit reached**
- "Günlük soru hakkın doldu."
- Line: "Yarın 3 yeni hakkın olacak."
- Secondary action leading to the premium screen — a calm offer, not a wall

### SCREEN 7 — Weak topics (premium feature)

A list showing where the student is losing points. Data comes from the
answers they gave before seeing solutions.

- Title: "Eksiklerin"
- Each row: topic name, subject label, a success percentage, and a slim
  horizontal bar. Example row: "Basınç · TYT Fizik — %42 (12 soru)"
- Sorted worst first
- Empty state: "Birkaç soru daha çöz, eksiklerini çıkaralım."

### SCREEN 8 — Premium

One plan only. Do not design a three-column plan comparison.

- Title: "Sınırsıza yakın çöz"
- Benefit list, 3–4 items max, plain language:
  - "Günde 30 soru"
  - "Eksik konu analizi"
  - "Konu anlatım videoları"
- Two price options side by side: monthly, and yearly with a discount badge
- Primary button: "Başlat"
- Small print: "İstediğin zaman iptal edebilirsin."

---

## ANIMATION SPEC — solving indicator

Deliver this as a set of key frames; the motion itself will be implemented in
code.

**Intent:** convey "reading and thinking", calmly. The student should feel
accompanied, not rushed.

**Explicitly avoid:** a spinning circle, a bouncing dot row, a percentage
counter, a progress bar that pretends to know how long it will take, anything
that pulses fast enough to create urgency.

**Concept:** a small horizontal scan line sweeping across a simplified,
abstract representation of a question — three or four short rounded bars
standing in for lines of text. The scan line passes over them left to right;
each bar it crosses changes from grey to the primary blue and stays blue.
When it reaches the end, it loops back and the bars reset to grey.

- Size: roughly 48×48 dp. Small.
- Cycle: about 2 seconds, with a soft ease-in-out.
- Opacity: around 70% so it recedes behind the answer question.
- Dark mode: grey bars become a dark neutral, the blue stays recognisable.

Provide these frames: 0%, 25%, 50%, 75%, 100% of the cycle, in light and dark.

**Position:** State A — centred, since it is the only thing on screen.
State B — moves to a small, fixed spot (top-right of the chip, or inline with
the status line). This positional change is deliberate: it signals that the
app's work has moved to the background and the student's turn has begun.

## SPLASH ANIMATION SPEC

- The viewfinder brackets draw themselves in from the four corners inward
  over ~400 ms, then the centre circle fades in over ~200 ms.
- The app name fades up underneath, ~200 ms.
- Total under 1 second. No bounce, no overshoot.
- Must look finished even as a single static frame — on fast devices the
  splash can disappear before the animation completes.

## DELIVERABLES REQUESTED

- All 8 screens, light and dark
- The three states of SCREEN 4 as separate frames
- The four error states as separate frames
- Animation key frames as described above
- A short style sheet: colours with hex values, type scale, spacing scale,
  corner radii, and the button styles used
