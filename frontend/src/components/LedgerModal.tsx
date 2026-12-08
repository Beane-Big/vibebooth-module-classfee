import { useState, type FormEvent } from "react";
import { GRADE_OPTIONS, SEMESTER_OPTIONS, formatYuan, parseQuantity, parseYuanToCents } from "../format";
import { createLedger, updateLedger } from "../platform";
import type { Ledger, LedgerWithSummary } from "../types";

interface Props {
  editing?: Ledger | null;
  carryFrom?: LedgerWithSummary | null;
  onClose: () => void;
  onSaved: (ledger: Ledger) => void;
}

function initSelect(val: string | undefined, options: string[], fallback: string): { select: string; custom: string } {
  const v = (val ?? "").trim();
  if (!v) return { select: fallback, custom: "" };
  if (options.includes(v)) return { select: v, custom: "" };
  return { select: "__custom__", custom: v };
}

export function LedgerModal({ editing, carryFrom, onClose, onSaved }: Props) {
  const initGrade = initSelect(editing?.grade ?? carryFrom?.grade, GRADE_OPTIONS, "一年级");
  const initSemester = initSelect(
    editing?.semester ?? (carryFrom?.semester === "上学期" ? "下学期" : ""),
    SEMESTER_OPTIONS,
    "上学期",
  );

  const [gradeSelect, setGradeSelect] = useState(initGrade.select);
  const [gradeCustom, setGradeCustom] = useState(initGrade.custom);
  const [semesterSelect, setSemesterSelect] = useState(initSemester.select);
  const [semesterCustom, setSemesterCustom] = useState(initSemester.custom);
  const [name, setName] = useState(editing?.name ?? carryFrom?.name ?? "");
  const [studentCount, setStudentCount] = useState(
    editing?.studentCount ? String(editing.studentCount) : carryFrom?.studentCount ? String(carryFrom.studentCount) : "",
  );
  const [note, setNote] = useState(editing?.note ?? "");
  const [initTitle, setInitTitle] = useState("期初班费");
  const [initQty, setInitQty] = useState("");
  const [initUnitPrice, setInitUnitPrice] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  const grade = gradeSelect === "__custom__" ? gradeCustom.trim() : gradeSelect;
  const semester = semesterSelect === "__custom__" ? semesterCustom.trim() : semesterSelect;
  const previewFullName = `${grade}${semester}${name.trim()}`;

  const effectiveQty = parseQuantity(initQty || studentCount || "1");
  const parsedUnit = parseYuanToCents(initUnitPrice);
  const initTotalCents =
    effectiveQty !== null && parsedUnit !== null ? Math.round(effectiveQty * parsedUnit) : null;

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!name.trim()) {
      setError("请填写班级");
      return;
    }
    const count = studentCount.trim() ? Math.max(0, Math.floor(Number(studentCount) || 0)) : 0;
    setSaving(true);
    try {
      if (editing) {
        const res = await updateLedger(editing.id, {
          name: name.trim(),
          grade,
          semester,
          studentCount: count,
          note: note.trim(),
        });
        onSaved(res);
      } else {
        let initialQuantity = 0;
        let initialUnitPriceCents = 0;
        let initialBalanceCents = 0;
        if (!carryFrom && initUnitPrice.trim()) {
          if (effectiveQty === null || parsedUnit === null) {
            setError("期初数量或单价不正确");
            setSaving(false);
            return;
          }
          initialQuantity = effectiveQty;
          initialUnitPriceCents = parsedUnit;
          initialBalanceCents = Math.round(effectiveQty * parsedUnit);
        }
        const res = await createLedger({
          name: name.trim(),
          grade,
          semester,
          studentCount: count,
          note: note.trim(),
          initialQuantity,
          initialUnitPriceCents,
          initialBalanceCents,
          initialTitle: !carryFrom ? initTitle.trim() : "",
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
            {editing ? "编辑班级信息" : carryFrom ? "结转新建学期" : "创建班级"}
          </h3>
          <button type="button" className="btn btn-sm" onClick={onClose}>关闭</button>
        </div>

        <form className="stack" onSubmit={handleSubmit}>
          {error && <div className="error-box">{error}</div>}

          <div className="grid-2">
            <div className="field">
              <label>年级</label>
              <select className="select" value={gradeSelect} onChange={(e) => setGradeSelect(e.target.value)}>
                {GRADE_OPTIONS.map((g) => (
                  <option key={g} value={g}>{g}</option>
                ))}
                <option value="__custom__">自定义</option>
              </select>
              {gradeSelect === "__custom__" && (
                <input
                  className="input"
                  value={gradeCustom}
                  onChange={(e) => setGradeCustom(e.target.value)}
                  placeholder="输入年级"
                />
              )}
            </div>

            <div className="field">
              <label>学期</label>
              <select className="select" value={semesterSelect} onChange={(e) => setSemesterSelect(e.target.value)}>
                {SEMESTER_OPTIONS.map((s) => (
                  <option key={s} value={s}>{s}</option>
                ))}
                <option value="__custom__">自定义</option>
              </select>
              {semesterSelect === "__custom__" && (
                <input
                  className="input"
                  value={semesterCustom}
                  onChange={(e) => setSemesterCustom(e.target.value)}
                  placeholder="输入学期"
                />
              )}
            </div>
          </div>

          <div className="grid-2">
            <div className="field">
              <label>班级</label>
              <input className="input" value={name} onChange={(e) => setName(e.target.value)} required />
            </div>
            <div className="field">
              <label>班级人数</label>
              <input className="input" type="number" min={0} value={studentCount} onChange={(e) => setStudentCount(e.target.value)} />
            </div>
          </div>

          {previewFullName && (
            <div className="row-between" style={{ fontSize: 13 }}>
              <span className="muted">展示名称</span>
              <strong>{previewFullName}</strong>
            </div>
          )}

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
              <div className="field">
                <label>期初班费名目</label>
                <input className="input" value={initTitle} onChange={(e) => setInitTitle(e.target.value)} />
              </div>
              <div className="grid-2">
                <div className="field">
                  <label>数量</label>
                  <input
                    className="input"
                    type="number"
                    min="0"
                    step="any"
                    value={initQty}
                    onChange={(e) => setInitQty(e.target.value)}
                    placeholder={studentCount || "1"}
                  />
                </div>
                <div className="field">
                  <label>单价（元）</label>
                  <input
                    className="input"
                    type="number"
                    min="0"
                    step="0.01"
                    value={initUnitPrice}
                    onChange={(e) => setInitUnitPrice(e.target.value)}
                  />
                </div>
              </div>
              {initTotalCents !== null && (
                <div className="row-between">
                  <span className="muted">期初合计</span>
                  <strong className="num-income">¥{formatYuan(initTotalCents)}</strong>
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
