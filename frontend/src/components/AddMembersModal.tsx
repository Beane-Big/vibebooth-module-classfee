import { useMemo, useState } from "react";
import { useBodyScrollLock } from "../hooks/useBodyScrollLock";
import type { ContactUser } from "../types";

interface Props {
  contacts: ContactUser[];
  onClose: () => void;
  onConfirm: (selected: ContactUser[]) => Promise<void>;
}

export function AddMembersModal({ contacts, onClose, onConfirm }: Props) {
  useBodyScrollLock(true);
  const [query, setQuery] = useState("");
  const [picked, setPicked] = useState<Set<string>>(() => new Set());
  const [saving, setSaving] = useState(false);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return contacts;
    return contacts.filter((c) => c.displayName.toLowerCase().includes(q));
  }, [contacts, query]);

  function toggle(userId: string) {
    setPicked((prev) => {
      const next = new Set(prev);
      if (next.has(userId)) next.delete(userId);
      else next.add(userId);
      return next;
    });
  }

  async function handleConfirm() {
    if (picked.size === 0) return;
    setSaving(true);
    try {
      const selected = contacts.filter((c) => picked.has(c.userId));
      await onConfirm(selected);
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="row-between" style={{ marginBottom: 12 }}>
          <h3 style={{ margin: 0, fontSize: 18 }}>添加班级成员</h3>
          <button type="button" className="btn btn-sm" onClick={onClose}>关闭</button>
        </div>

        <input
          className="input"
          placeholder="搜索好友"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          style={{ marginBottom: 12 }}
        />

        {filtered.length === 0 ? (
          <div className="empty-state" style={{ padding: "28px 0" }}>暂无可添加的互为好友联系人</div>
        ) : (
          <div className="stack" style={{ gap: 6, maxHeight: 340, overflowY: "auto", marginBottom: 14 }}>
            {filtered.map((c) => {
              const checked = picked.has(c.userId);
              const initial = (c.displayName || "?").slice(0, 1);
              return (
                <div
                  key={c.userId}
                  onClick={() => toggle(c.userId)}
                  style={{
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "space-between",
                    gap: 12,
                    padding: "10px 12px",
                    borderRadius: 12,
                    cursor: "pointer",
                    background: checked ? "rgba(47, 111, 222, 0.12)" : "rgba(127, 127, 127, 0.06)",
                    border: checked ? "1px solid var(--accent)" : "1px solid transparent",
                  }}
                >
                  <div className="row" style={{ gap: 10 }}>
                    {c.photo ? (
                      <img
                        src={c.photo}
                        alt={c.displayName}
                        style={{ width: 34, height: 34, borderRadius: "50%", objectFit: "cover" }}
                      />
                    ) : (
                      <div
                        style={{
                          width: 34,
                          height: 34,
                          borderRadius: "50%",
                          background: "var(--accent)",
                          color: "#fff",
                          display: "flex",
                          alignItems: "center",
                          justifyContent: "center",
                          fontSize: 14,
                          fontWeight: 700,
                        }}
                      >
                        {initial}
                      </div>
                    )}
                    <strong style={{ fontSize: 14 }}>{c.displayName}</strong>
                  </div>
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => {}}
                    style={{ width: 18, height: 18, accentColor: "var(--accent)", pointerEvents: "none" }}
                  />
                </div>
              );
            })}
          </div>
        )}

        <div className="row-between">
          <span className="muted">已选 {picked.size} 人</span>
          <div className="row" style={{ gap: 8 }}>
            <button type="button" className="btn" onClick={onClose}>取消</button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={saving || picked.size === 0}
              onClick={handleConfirm}
            >
              {saving ? "添加中…" : `确定添加 (${picked.size})`}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
