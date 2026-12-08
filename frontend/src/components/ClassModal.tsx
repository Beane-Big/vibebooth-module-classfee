import { useState, type FormEvent } from "react";
import { useBodyScrollLock } from "../hooks/useBodyScrollLock";
import { createClass, updateClass } from "../platform";
import type { ClassInfo } from "../types";

interface Props {
  editing?: ClassInfo | null;
  onClose: () => void;
  onSaved: (cls: ClassInfo, isNew: boolean) => void;
}

export function ClassModal({ editing, onClose, onSaved }: Props) {
  useBodyScrollLock(true);
  const [name, setName] = useState(editing?.name ?? "");
  const [studentCount, setStudentCount] = useState(editing?.studentCount ? String(editing.studentCount) : "");
  const [note, setNote] = useState(editing?.note ?? "");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError("请填写班级名称");
      return;
    }
    const count = studentCount.trim() ? Math.max(0, Math.floor(Number(studentCount) || 0)) : 0;
    setSaving(true);
    try {
      if (editing) {
        const res = await updateClass(editing.id, { name: name.trim(), studentCount: count, note: note.trim() });
        onSaved(res, false);
      } else {
        const res = await createClass({ name: name.trim(), studentCount: count, note: note.trim() });
        onSaved(res, true);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "保存失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="row-between" style={{ marginBottom: 14 }}>
          <h3 style={{ margin: 0, fontSize: 18 }}>{editing ? "编辑班级" : "创建班级"}</h3>
          <button type="button" className="btn btn-sm" onClick={onClose}>关闭</button>
        </div>

        <form className="stack" onSubmit={handleSubmit}>
          {error && <div className="error-box">{error}</div>}

          <div className="grid-2">
            <div className="field">
              <label>班级</label>
              <input className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus required />
            </div>
            <div className="field">
              <label>班级人数</label>
              <input className="input" type="number" min={0} value={studentCount} onChange={(e) => setStudentCount(e.target.value)} />
            </div>
          </div>

          <div className="field">
            <label>备注</label>
            <input className="input" value={note} onChange={(e) => setNote(e.target.value)} />
          </div>

          <div className="row" style={{ justifyContent: "flex-end", marginTop: 6 }}>
            <button type="button" className="btn" onClick={onClose}>取消</button>
            <button type="submit" className="btn btn-primary" disabled={saving || !name.trim()}>
              {saving ? "保存中…" : editing ? "保存" : "下一步：设置年级/学期"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
