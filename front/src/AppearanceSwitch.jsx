import { getAppearance, setTheme, subscribeAppearance } from "./theme.js";
import { useSyncExternalStore } from "react";

function useAppearance() {
  return useSyncExternalStore(subscribeAppearance, getAppearance, getAppearance);
}

function SunIcon() {
  return (
    <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round">
      <circle cx="12" cy="12" r="4" />
      <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
    </svg>
  );
}

function MoonIcon() {
  return (
    <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M20 14.5A8 8 0 1 1 9.5 4 6.5 6.5 0 0 0 20 14.5z" />
    </svg>
  );
}

export default function AppearanceSwitch() {
  const appearance = useAppearance();
  const dark = appearance.theme === "dark";
  return (
    <button
      type="button"
      className="theme-switch"
      role="switch"
      aria-checked={dark}
      aria-label={dark ? "Темна тема" : "Світла тема"}
      onClick={() => setTheme(dark ? "light" : "dark")}
    >
      <span className="theme-switch-icon theme-switch-sun" aria-hidden="true"><SunIcon /></span>
      <span className="theme-switch-icon theme-switch-moon" aria-hidden="true"><MoonIcon /></span>
      <span className="theme-switch-knob" />
    </button>
  );
}

export function ThemeSwitchCorner() {
  return (
    <div className="theme-switch-corner">
      <AppearanceSwitch />
    </div>
  );
}
