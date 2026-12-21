import { formatDateTime, NEU_BG, neu, TEXT, TEXT_MUTED, ACCENT, SCRIM, cardShadow } from "./shared.js";

export default function AnnouncementPopup({ queue, onAck }) {
  if (!queue.length) return null;
  const current = queue[0];
  const rest = queue.length - 1;

  return (
    <div style={{
      position: "fixed",
      inset: 0,
      zIndex: 100,
      background: SCRIM,
      display: "flex",
      alignItems: "center",
      justifyContent: "center",
      padding: 20,
    }}>
      <div
        key={current.id}
        role="dialog"
        aria-modal="true"
        style={{
          width: "100%",
          maxWidth: 340,
          maxHeight: "80vh",
          display: "flex",
          flexDirection: "column",
          gap: 14,
          padding: "24px 22px",
          borderRadius: 24,
          background: NEU_BG,
          boxShadow: cardShadow(),
          fontFamily: "'Nunito', sans-serif",
          animation: "fadeUp 0.2s ease both",
        }}
      >
        <div style={{ display: "flex", justifyContent: "space-between", alignItems: "baseline", gap: 8 }}>
          <span style={{ fontSize: 15, fontWeight: 800, color: TEXT }}>Оголошення</span>
          {rest > 0 && (
            <span style={{ fontSize: 11, fontWeight: 700, color: TEXT_MUTED }}>ще {rest}</span>
          )}
        </div>
        <div style={{ fontSize: 11, fontWeight: 700, color: TEXT_MUTED }}>
          {formatDateTime(current.created_at)}
        </div>
        <div style={{
          overflowY: "auto",
          fontSize: 14,
          fontWeight: 600,
          color: TEXT,
          lineHeight: 1.5,
          whiteSpace: "pre-wrap",
          wordBreak: "break-word",
        }}>
          {current.text}
        </div>
        <button
          type="button"
          className="neu-press"
          onClick={() => onAck(current.id)}
          style={{
            padding: "12px 0",
            border: "none",
            borderRadius: 50,
            background: NEU_BG,
            boxShadow: neu(false, 4, 8),
            cursor: "pointer",
            fontFamily: "'Nunito', sans-serif",
            fontSize: 14,
            fontWeight: 800,
            color: ACCENT,
          }}
        >
          {rest > 0 ? "Далі →" : "Ок"}
        </button>
      </div>
    </div>
  );
}
