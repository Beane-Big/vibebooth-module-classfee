export type TabId = "timeline" | "stats" | "share" | "settings";

interface Props {
  tab: TabId;
  pendingCount: number;
  canShare: boolean;
  onQuickAdd?: () => void;
  onChange: (t: TabId) => void;
}

export function Nav({ tab, pendingCount, canShare, onQuickAdd, onChange }: Props) {
  return (
    <div className="nav-wrap">
      <nav className="nav" aria-label="主导航">
        <button type="button" className={`nav-btn ${tab === "timeline" ? "active" : ""}`} onClick={() => onChange("timeline")}>
          流水
        </button>
        <button type="button" className={`nav-btn ${tab === "stats" ? "active" : ""}`} onClick={() => onChange("stats")}>
          报销
          {pendingCount > 0 && <span className="chip chip-warn" style={{ padding: "1px 6px", fontSize: 11 }}>{pendingCount}</span>}
        </button>
        {onQuickAdd && (
          <button type="button" className="nav-add-btn" onClick={onQuickAdd}>
            + 记一笔
          </button>
        )}
        {canShare && (
          <button type="button" className={`nav-btn ${tab === "share" ? "active" : ""}`} onClick={() => onChange("share")}>
            分享
          </button>
        )}
        <button type="button" className={`nav-btn ${tab === "settings" ? "active" : ""}`} onClick={() => onChange("settings")}>
          设置
        </button>
      </nav>
    </div>
  );
}
