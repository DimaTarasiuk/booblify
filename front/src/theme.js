const DESIGN_KEY = "booblify_design";
const THEME_KEY = "booblify_theme";

const listeners = new Set();

const TOKENS = {
  classic: {
    bg: "#e0e5ec",
    card: "#e0e5ec",
    chip: "#e0e5ec",
    input: "#e0e5ec",
    text: "#4b5563",
    textMuted: "#9ca3af",
    textSecondary: "#6b7280",
    chipLabel: "#9ca3af",
    primary: "#6b8fb5",
    accentPink: "#c084a0",
    shadow: "rgba(184, 190, 199, 0.9)",
    shadowD: "#b8bec7",
    shadowL: "#ffffff",
    highlight: "#ffffff",
    selectedFrom: "#6b8fb5",
    selectedMid: "#6b8fb5",
    selectedTo: "#6b8fb5",
    divider: "rgba(163, 177, 198, 0.35)",
    scrim: "rgba(75, 85, 99, 0.25)",
    send: "#868e99",
    myBubble: "#ffffff",
    theirBubble: "#f5e8ee",
    theirBubbleShadow: "#d9b8c8",
    bubbleMale: "#dbeafe",
    bubbleMaleShadow: "#a9bfdc",
    bubbleFemale: "#fce7f3",
    bubbleFemaleShadow: "#e0b4cc",
    onlineRing: "rgb(224, 229, 236)",
    onlineOff: "#c5cad3",
    femaleChip: "rgba(236, 42, 131, 0.7)",
    femaleCta: "rgba(229, 69, 195, 0.79)",
    logoShadow: "drop-shadow(0 1px 1px rgba(255, 255, 255, 0.9)) drop-shadow(0 1px 2px rgba(107, 143, 181, 0.35))",
    wave: "none",
    colorScheme: "light",
  },
  light: {
    bg: "#EAF0FA",
    card: "#E8EEF9",
    chip: "#E8EEF9",
    input: "#E8EEF9",
    text: "#17233D",
    textMuted: "#8B98AE",
    textSecondary: "#65748F",
    chipLabel: "#65748F",
    primary: "#347FF2",
    accentPink: "#E75FA8",
    shadow: "rgba(112, 132, 170, 0.22)",
    shadowD: "rgba(112, 132, 170, 0.22)",
    shadowL: "rgba(255, 255, 255, 0.95)",
    highlight: "rgba(255, 255, 255, 0.85)",
    selectedFrom: "#65A5FF",
    selectedMid: "#347FF2",
    selectedTo: "#155DDB",
    divider: "rgba(112, 132, 170, 0.22)",
    scrim: "rgba(23, 35, 61, 0.28)",
    send: "#347FF2",
    myBubble: "#F2F6FF",
    theirBubble: "#E7EEFB",
    theirBubbleShadow: "rgba(112, 132, 170, 0.28)",
    bubbleMale: "#dbeafe",
    bubbleMaleShadow: "rgba(112, 132, 170, 0.28)",
    bubbleFemale: "#fce7f3",
    bubbleFemaleShadow: "rgba(196, 91, 140, 0.22)",
    onlineRing: "#EAF0FA",
    onlineOff: "#b7c2d6",
    femaleChip: "#347FF2",
    femaleCta: "#347FF2",
    logoShadow: "drop-shadow(0 1px 1px rgba(255, 255, 255, 0.9)) drop-shadow(0 1px 2px rgba(52, 127, 242, 0.28))",
    wave: "radial-gradient(circle at 15% 10%, rgba(255,255,255,0.8), transparent 40%), radial-gradient(circle at 92% 8%, rgba(101,165,255,0.18), transparent 36%), linear-gradient(145deg, #EAF0FA, #E4EBF7)",
    colorScheme: "light",
  },
  dark: {
    bg: "#11151D",
    card: "#1C2432",
    chip: "#243044",
    input: "#161C28",
    text: "#F4F7FC",
    textMuted: "#A8B3C7",
    textSecondary: "#C5CEDD",
    primary: "#2878F0",
    accentPink: "#E08BB4",
    chipLabel: "#F4F7FC",
    shadow: "rgba(0, 0, 0, 0.45)",
    shadowD: "rgba(0, 0, 0, 0.45)",
    shadowL: "rgba(255, 255, 255, 0.08)",
    highlight: "rgba(186, 204, 232, 0.22)",
    selectedFrom: "#438BFF",
    selectedMid: "#2878F0",
    selectedTo: "#1558D6",
    divider: "rgba(168, 179, 199, 0.18)",
    scrim: "rgba(0, 0, 0, 0.55)",
    send: "#2878F0",
    myBubble: "#2A3850",
    theirBubble: "#243044",
    theirBubbleShadow: "rgba(0, 0, 0, 0.35)",
    bubbleMale: "#1E3354",
    bubbleMaleShadow: "rgba(0, 0, 0, 0.35)",
    bubbleFemale: "#3A2740",
    bubbleFemaleShadow: "rgba(0, 0, 0, 0.35)",
    onlineRing: "#11151D",
    onlineOff: "#5C677A",
    femaleChip: "#2878F0",
    femaleCta: "#2878F0",
    logoShadow: "drop-shadow(0 1px 1px rgba(0, 0, 0, 0.45)) drop-shadow(0 1px 2px rgba(67, 139, 255, 0.35))",
    wave: "radial-gradient(110% 70% at 0% 0%, rgba(67,139,255,0.16), transparent 50%), radial-gradient(80% 50% at 100% 8%, rgba(21,88,214,0.18), transparent 46%), linear-gradient(180deg, rgba(17,21,29,0) 60%, rgba(8,10,14,0.55) 100%)",
    colorScheme: "dark",
  },
};

function readStored(key, fallback) {
  try {
    return localStorage.getItem(key) || fallback;
  } catch {
    return fallback;
  }
}

function normalizeDesign(value) {
  return value === "classic" ? "classic" : "new";
}

function normalizeTheme(value) {
  return value === "dark" ? "dark" : "light";
}

// Classic tokens and setDesign stay available. The visible switch only changes theme.
let design = "new";
let theme = normalizeTheme(readStored(THEME_KEY, "light"));
let snapshot = null;

export function appearanceKey() {
  return design === "classic" ? "classic" : theme;
}

export function currentTokens() {
  return TOKENS[appearanceKey()];
}

export function getAppearance() {
  if (!snapshot || snapshot.design !== design || snapshot.theme !== theme) {
    snapshot = { design, theme, key: appearanceKey(), tokens: currentTokens(), isNew: design === "new" };
  }
  return snapshot;
}

export function isNewDesign() {
  return design === "new";
}

function applyAppearance() {
  if (typeof document === "undefined") return;
  const root = document.documentElement;
  const tokens = currentTokens();
  const effectiveTheme = design === "classic" ? "light" : theme;
  root.dataset.design = design;
  root.dataset.theme = effectiveTheme;
  root.style.colorScheme = tokens.colorScheme;
  const map = {
    "--bg": tokens.bg,
    "--card": tokens.card,
    "--chip": tokens.chip,
    "--input": tokens.input,
    "--text": tokens.text,
    "--text-muted": tokens.textMuted,
    "--text-secondary": tokens.textSecondary,
    "--chip-label": tokens.chipLabel,
    "--primary": tokens.primary,
    "--accent-pink": tokens.accentPink,
    "--shadow": tokens.shadow,
    "--shadow-d": tokens.shadowD,
    "--shadow-l": tokens.shadowL,
    "--highlight": tokens.highlight,
    "--selected-from": tokens.selectedFrom,
    "--selected-to": tokens.selectedTo,
    "--selected": tokens.selectedMid && tokens.selectedMid !== tokens.selectedFrom
      ? `linear-gradient(135deg, ${tokens.selectedFrom}, ${tokens.selectedMid}, ${tokens.selectedTo})`
      : tokens.selectedFrom,
    "--divider": tokens.divider,
    "--scrim": tokens.scrim,
    "--send": tokens.send,
    "--my-bubble": tokens.myBubble,
    "--their-bubble": tokens.theirBubble,
    "--online-ring": tokens.onlineRing,
    "--online-off": tokens.onlineOff,
    "--wave": tokens.wave,
    "--logo-shadow": tokens.logoShadow,
  };
  Object.entries(map).forEach(([name, value]) => root.style.setProperty(name, value));
  const meta = document.querySelector('meta[name="theme-color"]');
  if (meta) meta.setAttribute("content", tokens.bg.startsWith("#") ? tokens.bg : "#EAF0FA");
  root.style.background = tokens.bg;
  if (document.body) document.body.style.background = tokens.bg;
}

function persist() {
  try {
    localStorage.setItem(DESIGN_KEY, design);
    localStorage.setItem(THEME_KEY, theme);
  } catch {
  }
}

function emit() {
  applyAppearance();
  listeners.forEach((fn) => fn());
}

export function setDesign(next) {
  design = normalizeDesign(next);
  persist();
  emit();
}

export function setTheme(next) {
  theme = normalizeTheme(next);
  persist();
  emit();
}

export function subscribeAppearance(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function selectedGradient() {
  const tokens = currentTokens();
  if (tokens.selectedMid && tokens.selectedMid !== tokens.selectedFrom) {
    return `linear-gradient(135deg, ${tokens.selectedFrom}, ${tokens.selectedMid}, ${tokens.selectedTo})`;
  }
  return tokens.selectedFrom;
}

applyAppearance();
