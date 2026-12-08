import { useState, type FormEvent } from "react";
import { GRADE_OPTIONS, SEMESTER_OPTIONS, formatClassTermName, formatYuan, parseSignedYuanToCents } from "../format";
import { useBodyScrollLock } from "../hooks/useBodyScrollLock";
import { nextGradeOf } from "../lunar";
import { createTerm, updateTerm } from "../platform";
import type { ClassInfo, Term, TermWithSummary } from "../types";

interface Props {
  classInfo: ClassInfo;
  editing?: Term | null;
  carryFrom?: TermWithSummary | null;
  suggestedGrade?: string;
  suggestedSemester?: string;
  requiredFirst?: boolean;
  onClose: () => void;
  onSaved: (term: Term) => void;
}

function initSelect(val: string | undefined, options: string[], fallback: string): { select: string; custom: string } {
  const v = (val ?? "").trim();
  if (!v) return { select: fallback, custom: "" };
  if (options.includes(v)) return { select: v, custom: "" };
  return { select: "__custom__", custom: v };
}

export function TermModal({
  classInfo,
  editing,
  carryFrom,
  suggestedGrade,
  suggestedSemester,
  requiredFirst,
  onClose,
  onSaved,
}: Props) {
  useBodyScrollLock(true);
  const defaultGrade = editing
    ? editing.grade
    : suggestedGrade ||
      (carryFrom
        ? carryFrom.semester === "下学期"
          ? nextGradeOf(carryFrom.grade)
          : carryFrom.grade || "一年级"
        : "一年级");

  const defaultSemester = editing
    ? editing.semester
    : suggestedSemester ||
      (carryFrom ? (carryFrom.semester === "上学期" ? "下学期" : "上学期") : "上学期");

  const initG = initSelect(defaultGrade, GRADE_OPTIONS, "一年级");
  const initS = initSelect(defaultSemester, SEMESTER_OPTIONS, "上学期");

  const [gradeSelect, setGradeSelect] = useState(initG.select);
  const [gradeCustom, setGradeCustom] = useState(initG.custom);
  const [semesterSelect, setSemesterSelect] = useState(initS.select);
  const [semesterCustom, setSemesterCustom] = useState(initS.custom);

  const defaultCarryCents = carryFrom ? carryFrom.summary.balanceCents : 0;
  const [carryBalanceInput, setCarryBalanceInput] = useState(carryFrom ? String(defaultCarryCents / 100) : "");
  const [carryTitleManual, setCarryTitleManual] = useState(false);
  const [carryTitle, setCarryTitle] = useState(() => {
    if (!carryFrom) return "";
    return defaultGrade !== carryFrom.grade && carryFrom.grade ? "上学年结余" : "上学期结余";
  });

  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  const grade = gradeSelect === "__custom__" ? gradeCustom.trim() : gradeSelect;
  const semester = semesterSelect === "__custom__" ? semesterCustom.trim() : semesterSelect;
  const displayName = formatClassTermName(classInfo.name, grade, semester);

  function handleGradeChange(nextVal: string) {
    setGradeSelect(nextVal);
    if (carryFrom && !carryTitleManual) {
      const nextG = nextVal === "__custom__" ? gradeCustom.trim() : nextVal;
      setCarryTitle(nextG && carryFrom.grade && nextG !== carryFrom.grade ? "上学年结余" : "上学期结余");
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!grade || !semester) {
      setError("请选择或填写年级和学期");
      return;
    }
    setSaving(true);
    try {
      if (editing) {
        const res = await updateTerm(editing.id, { grade, semester });
        onSaved(res);
      } else {
        let carryBalanceCents: number | undefined;
        if (carryFrom) {
          const parsed = carryBalanceInput.trim() ? parseSignedYuanToCents(carryBalanceInput) : 0;
          if (parsed === null) {
            setError("结转余额格式不正确");
            setSaving(false);
            return;
          }
          carryBalanceCents = parsed;
        }
        const res = await createTerm(classInfo.id, {
          grade,
          semester,
          carryFromTermId: carryFrom?.id,
          carryTitle: carryFrom ? carryTitle.trim() || "上学期结余" : undefined,
          carryBalanceCents,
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
    <div className="modal-backdrop" onClick={requiredFirst ? undefined : onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="row-between" style={{ marginBottom: 14 }}>
          <h3 style={{ margin: 0, fontSize: 18 }}>
            {editing ? "编辑年级 / 学期" : "新增年级 / 学期"}
          </h3>
          {!requiredFirst && (
            <button type="button" className="btn btn-sm" onClick={onClose}>关闭</button>
          )}
        </div>

        <form className="stack" onSubmit={handleSubmit}>
          {error && <div className="error-box">{error}</div>}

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
                    if (carryFrom && !carryTitleManual) {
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

          {displayName && (
            <div className="row-between" style={{ fontSize: 13 }}>
              <span className="muted">展示名称</span>
              <strong>{displayName}</strong>
            </div>
          )}

          {!editing && carryFrom && (
            <div className="item-box">
              <div className="grid-2">
                <div className="field">
                  <label>结转名称</label>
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
                    step="0.01"
                    value={carryBalanceInput}
                    onChange={(e) => setCarryBalanceInput(e.target.value)}
                  />
                </div>
              </div>
              <div className="row-between" style={{ fontSize: 12 }}>
                <span className="muted">上期余额</span>
                <strong className={defaultCarryCents < 0 ? "num-danger" : "num-income"}>¥{formatYuan(defaultCarryCents)}</strong>
              </div>
            </div>
          )}

          <div className="row" style={{ justifyContent: "flex-end", marginTop: 6 }}>
            {!requiredFirst && (
              <button type="button" className="btn" onClick={onClose}>取消</button>
            )}
            <button type="submit" className="btn btn-primary" disabled={saving || !grade || !semester}>
              {saving ? "保存中…" : "确定"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
