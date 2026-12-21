import { useState, useSyncExternalStore } from "react";
import ChatPage from "./ChatPage";
import RandomPage from "./RandomPage";
import { ThemeSwitchCorner } from "./AppearanceSwitch.jsx";
import { getAppearance, subscribeAppearance } from "./theme.js";

const VIEW_KEY = "app_view";

function App() {
  useSyncExternalStore(subscribeAppearance, getAppearance, getAppearance);
  const [view, setView] = useState(() => sessionStorage.getItem(VIEW_KEY) || "random");

  const go = (next) => {
    sessionStorage.setItem(VIEW_KEY, next);
    setView(next);
  };

  return (
    <>
      <ThemeSwitchCorner />
      {view === "account"
        ? <ChatPage onOpenRandom={() => go("random")} />
        : <RandomPage onOpenAccount={() => go("account")} />}
    </>
  );
}

export default App
