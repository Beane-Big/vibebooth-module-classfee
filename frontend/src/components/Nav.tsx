export type TabId = "timeline" | "stats" | "share";

interface Props {
  tab: TabId;
  pendingCount: number;
  onChange: (t: TabId) => void;
}

export function Nav({ tab, pendingCount, onChange }: Props) {
  return (
    <div className="nav-wrap">
      <nav className="nav" aria-label="主导航">
        <button type="button" className={`nav-btn ${tab === "timeline" ? "active" : ""}`} onClick={() => onChange("timeline")}>
          流水
        </button>
        <button type="button" className={`nav-btn ${tab === "stats" ? "active" : ""}`} onClick={() => onChange("stats")}>
          报销与统计
          {pendingCount > 0 && <span className="chip chip-warn" style={{ padding: "1px 6px", fontSize: 11 }}>{pendingCount}</span>}
        </button>
        <button type="button" className={`nav-btn ${tab === "share" ? "active" : ""}`} onClick={() => onChange("share")}>
          公示与设置
        </button>
      </nav>
    </div>
  );
}
