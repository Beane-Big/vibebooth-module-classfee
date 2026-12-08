import { useState, type FormEvent } from "react";
import { GRADE_OPTIONS, SEMESTER_OPTIONS, formatYuan, parseYuanToCents } from "../format";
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

function nextGradeOf(grade: string): string {
  const idx = GRADE_OPTIONS.indexOf(grade);
  if (idx >= 0 && idx + 1 < GRADE_OPTIONS.length) return GRADE_OPTIONS[idx + 1];
  return grade || "一年级";
}

export function LedgerModal({ editing, carryFrom, onClose, onSaved }: Props) {
  const isCreateClass = !editing && !carryFrom;
  const isCarry = !!carryFrom;

  const defaultCarryGrade = carryFrom
    ? carryFrom.semester === "下学期"
      ? nextGradeOf(carryFrom.grade)
      : carryFrom.grade || "一年级"
    : "一年级";
  const defaultCarrySemester = carryFrom
    ? carryFrom.semester === "上学期"
      ? "下学期"
      : "上学期"
    : "上学期";

  const initGrade = initSelect(editing ? editing.grade : defaultCarryGrade, GRADE_OPTIONS, "一年级");
  const initSemester = initSelect(editing ? editing.semester : defaultCarrySemester, SEMESTER_OPTIONS, "上学期");

  const [gradeSelect, setGradeSelect] = useState(initGrade.select);
  const [gradeCustom, setGradeCustom] = useState(initGrade.custom);
  const [semesterSelect, setSemesterSelect] = useState(initSemester.select);
  const [semesterCustom, setSemesterCustom] = useState(initSemester.custom);
  const [name, setName] = useState(editing?.name ?? carryFrom?.name ?? "");
  const [studentCount, setStudentCount] = useState(
    editing?.studentCount ? String(editing.studentCount) : carryFrom?.studentCount ? String(carryFrom.studentCount) : "",
  );
  const [note, setNote] = useState(editing?.note ?? "");

  const defaultCarryCents = carryFrom ? Math.max(0, carryFrom.summary.balanceCents) : 0;
  const [carryBalanceInput, setCarryBalanceInput] = useState(
    carryFrom ? String(defaultCarryCents / 100) : "",
  );
  const [carryTitleManual, setCarryTitleManual] = useState(false);
  const [carryTitle, setCarryTitle] = useState(() => {
    if (!carryFrom) return "";
    return defaultCarryGrade !== carryFrom.grade && carryFrom.grade ? "上学年结余" : "上学期结余";
  });

  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  const grade = gradeSelect === "__custom__" ? gradeCustom.trim() : gradeSelect;
  const semester = semesterSelect === "__custom__" ? semesterCustom.trim() : semesterSelect;
  const previewFullName = isCreateClass ? name.trim() : `${grade}${semester}${name.trim()}`;

  function handleGradeChange(nextVal: string) {
    setGradeSelect(nextVal);
    if (isCarry && carryFrom && !carryTitleManual) {
      const nextG = nextVal === "__custom__" ? gradeCustom.trim() : nextVal;
      setCarryTitle(nextG && carryFrom.grade && nextG !== carryFrom.grade ? "上学年结余" : "上学期结余");
    }
  }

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
      } else if (isCreateClass) {
        const res = await createLedger({
          name: name.trim(),
          studentCount: count,
          note: note.trim(),
        });
        onSaved(res);
      } else {
        const parsedCarry = carryBalanceInput.trim() ? parseYuanToCents(carryBalanceInput) : 0;
        if (parsedCarry === null) {
          setError("结转余额格式不正确");
          setSaving(false);
          return;
        }
        const res = await createLedger({
          name: name.trim(),
          grade,
          semester,
          studentCount: count,
          note: note.trim(),
          carryFromLedgerId: carryFrom?.id,
          carryTitle: carryTitle.trim() || "上学期结余",
          carryBalanceCents: parsedCarry,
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
            {editing ? "编辑班级信息" : isCarry ? "新增年级 / 学期" : "创建班级"}
          </h3>
          <button type="button" className="btn btn-sm" onClick={onClose}>关闭</button>
        </div>

        <form className="stack" onSubmit={handleSubmit}>
          {error && <div className="error-box">{error}</div>}

          {!isCreateClass && (
            <div className="grid-2">
              <div className="field">
                <label>年级</label>
                <select className="select" value={gradeSelect} onChange={(e) => handleGradeChange(e.target.value)}>
                  {GRADE_OPTIONS.map((g) => (
                    <option key={g} value={g}>{g}</option>
                  ))}
                  <option value="__custom__">自定义</option>
                </select>
                {gradeSelect === "__custom__" && (
                  <input
                    className="input"
                    value={gradeCustom}
                    onChange={(e) => {
                      setGradeCustom(e.target.value);
                      if (isCarry && carryFrom && !carryTitleManual) {
                        setCarryTitle(e.target.value.trim() !== carryFrom.grade ? "上学年结余" : "上学期结余");
                      }
                    }}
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
          )}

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

          {!isCreateClass && previewFullName && (
            <div className="row-between" style={{ fontSize: 13 }}>
              <span className="muted">展示名称</span>
              <strong>{previewFullName}</strong>
            </div>
          )}

          {isCarry && carryFrom && (
            <div className="item-box">
              <div className="grid-2">
                <div className="field">
                  <label>结转收入名称</label>
                  <input
                    className="input"
                    value={carryTitle}
                    onChange={(e) => {
                      setCarryTitleManual(true);
                      setCarryTitle(e.target.value);
                    }}
                  />
                </div>
                <div className="field">
                  <label>带入余额（元）</label>
                  <input
                    className="input"
                    type="number"
                    min="0"
                    step="0.01"
                    value={carryBalanceInput}
                    onChange={(e) => setCarryBalanceInput(e.target.value)}
                  />
                </div>
              </div>
              <div className="row-between" style={{ fontSize: 12 }}>
                <span className="muted">原账本余额</span>
                <strong className="num-income">¥{formatYuan(defaultCarryCents)}</strong>
              </div>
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
