import { useState, type FormEvent } from "react";
import { evalFormulaCents, formatYuan } from "../format";
import { createLedger, updateLedger } from "../platform";
import type { Ledger, LedgerWithSummary } from "../types";

interface Props {
  editing?: Ledger | null;
  carryFrom?: LedgerWithSummary | null;
  onClose: () => void;
  onSaved: (ledger: Ledger) => void;
}

export function LedgerModal({ editing, carryFrom, onClose, onSaved }: Props) {
  const [name, setName] = useState(editing?.name ?? carryFrom?.name ?? "");
  const [term, setTerm] = useState(editing?.term ?? "");
  const [studentCount, setStudentCount] = useState(
    editing?.studentCount ? String(editing.studentCount) : carryFrom?.studentCount ? String(carryFrom.studentCount) : "",
  );
  const [note, setNote] = useState(editing?.note ?? "");
  const [initialFormula, setInitialFormula] = useState("");
  const [initialTitle, setInitialTitle] = useState("期初班费");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  const parsedInit = evalFormulaCents(initialFormula);

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const count = studentCount.trim() ? Math.max(0, Math.floor(Number(studentCount) || 0)) : 0;
    setSaving(true);
    try {
      if (editing) {
        const res = await updateLedger(editing.id, { name: name.trim(), term: term.trim(), studentCount: count, note: note.trim() });
        onSaved(res);
      } else {
        let initialBalanceCents = 0;
        if (!carryFrom && initialFormula.trim()) {
          if (parsedInit.error || parsedInit.cents === null) {
            setError(parsedInit.error || "期初金额格式不正确");
            setSaving(false);
            return;
          }
          initialBalanceCents = parsedInit.cents;
        }
        const res = await createLedger({
          name: name.trim(),
          term: term.trim(),
          studentCount: count,
          note: note.trim(),
          initialBalanceCents,
          initialFormula: !carryFrom ? initialFormula.trim() : "",
          initialTitle: !carryFrom ? initialTitle.trim() : "",
          carryFromLedgerId: carryFrom?.id,
        });
        onSaved(res);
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
          <h3 style={{ margin: 0, fontSize: 18 }}>
            {editing ? "编辑账本" : carryFrom ? "结转新建账本" : "新建班费账本"}
          </h3>
          <button type="button" className="btn btn-sm" onClick={onClose}>关闭</button>
        </div>

        <form className="stack" onSubmit={handleSubmit}>
          {error && <div className="error-box">{error}</div>}

          <div className="grid-2">
            <div className="field">
              <label>班级 / 账本名称</label>
              <input className="input" value={name} onChange={(e) => setName(e.target.value)} required />
            </div>
            <div className="field">
              <label>年级 / 学期</label>
              <input className="input" value={term} onChange={(e) => setTerm(e.target.value)} />
            </div>
          </div>

          <div className="field">
            <label>班级人数</label>
            <input className="input" type="number" min={0} value={studentCount} onChange={(e) => setStudentCount(e.target.value)} />
          </div>

          {carryFrom && (
            <div className="item-box">
              <div className="row-between">
                <span className="muted">结转余额</span>
                <strong className="num-income">¥{formatYuan(Math.max(0, carryFrom.summary.balanceCents))}</strong>
              </div>
            </div>
          )}

          {!editing && !carryFrom && (
            <div className="item-box">
              <div className="grid-2">
                <div className="field">
                  <label>期初收入名目</label>
                  <input className="input" value={initialTitle} onChange={(e) => setInitialTitle(e.target.value)} />
                </div>
                <div className="field">
                  <label>期初金额或算式</label>
                  <input className="input" value={initialFormula} onChange={(e) => setInitialFormula(e.target.value)} />
                </div>
              </div>
              {initialFormula.trim() && (
                <div className="row-between">
                  <span className="muted">计算结果</span>
                  {parsedInit.error ? (
                    <span className="num-danger" style={{ fontSize: 13 }}>{parsedInit.error}</span>
                  ) : (
                    <strong className="num-income">¥{formatYuan(parsedInit.cents ?? 0)}</strong>
                  )}
                </div>
              )}
            </div>
          )}

          <div className="field">
            <label>备注</label>
            <input className="input" value={note} onChange={(e) => setNote(e.target.value)} />
          </div>

          <div className="row" style={{ justifyContent: "flex-end", marginTop: 6 }}>
            <button type="button" className="btn" onClick={onClose}>取消</button>
            <button type="submit" className="btn btn-primary" disabled={saving || !name.trim()}>
              {saving ? "保存中…" : "保存"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
