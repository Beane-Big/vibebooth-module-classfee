import { useEffect, useRef, useState, type FormEvent } from "react";
import { formatYuan, parseQuantity, parseYuanToCents, todayISO } from "../format";
import { useBodyScrollLock } from "../hooks/useBodyScrollLock";
import { attachmentUrl, createEntry, deleteAttachment, updateCategories, updateEntry, uploadAttachment } from "../platform";
import type { Attachment, ClassInfo, Entry } from "../types";

interface DraftItem {
  key: string;
  title: string;
  quantity: string;
  unitPrice: string;
  payer: string;
  reimbursed: boolean;
  note: string;
}

interface Props {
  classInfo: ClassInfo;
  termId: string;
  initialKind: "income" | "expense";
  editing?: Entry | null;
  onClose: () => void;
  onSaved: () => void;
  onCategoriesUpdated: (cls: ClassInfo) => void;
}

function makeKey() {
  return Math.random().toString(36).slice(2, 10);
}

export function EntryModal({ classInfo, termId, initialKind, editing, onClose, onSaved, onCategoriesUpdated }: Props) {
  useBodyScrollLock(true);
  const titleRefs = useRef<Record<string, HTMLInputElement | null>>({});
  const pendingFocusKey = useRef<string | null>(null);

  const [kind, setKind] = useState<"income" | "expense">(editing?.kind ?? initialKind);
  const [expenseCats, setExpenseCats] = useState<string[]>(classInfo.expenseCategories);
  const [incomeCats, setIncomeCats] = useState<string[]>(classInfo.incomeCategories);
  const [title, setTitle] = useState(editing?.title ?? "");
  const [category, setCategory] = useState(
    editing?.category ?? (initialKind === "income" ? classInfo.incomeCategories[0] ?? "" : classInfo.expenseCategories[0] ?? ""),
  );
  const [addingCat, setAddingCat] = useState(false);
  const [newCatName, setNewCatName] = useState("");
  const [occurredOn, setOccurredOn] = useState(editing?.occurredOn ?? todayISO());
  const [note, setNote] = useState(editing?.note ?? "");
  const [items, setItems] = useState<DraftItem[]>(() => {
    if (editing && editing.items.length > 0) {
      return editing.items.map((it) => {
        const qty = it.quantity > 0 ? it.quantity : 1;
        const unitCents = it.unitPriceCents > 0 ? it.unitPriceCents : Math.round(it.amountCents / qty);
        return {
          key: it.id,
          title: it.title,
          quantity: String(qty),
          unitPrice: String(unitCents / 100),
          payer: it.payer,
          reimbursed: it.reimbursed,
          note: it.note,
        };
      });
    }
    return [{ key: makeKey(), title: "", quantity: "1", unitPrice: "", payer: "", reimbursed: false, note: "" }];
  });
  const [existingAttachments, setExistingAttachments] = useState<Attachment[]>(editing?.attachments ?? []);
  const [pendingFiles, setPendingFiles] = useState<File[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    const key = pendingFocusKey.current;
    if (!key) return;
    const el = titleRefs.current[key];
    if (el) {
      el.focus();
      el.scrollIntoView({ behavior: "smooth", block: "nearest" });
      pendingFocusKey.current = null;
    }
  }, [items]);

  const categories = kind === "income" ? incomeCats : expenseCats;

  function switchKind(next: "income" | "expense") {
    setKind(next);
    const list = next === "income" ? incomeCats : expenseCats;
    if (!list.includes(category)) setCategory(list[0] ?? "");
  }

  function updateItem(key: string, patch: Partial<DraftItem>) {
    setItems((prev) => prev.map((it) => (it.key === key ? { ...it, ...patch } : it)));
  }

  function addItem() {
    const key = makeKey();
    pendingFocusKey.current = key;
    setItems((prev) => [...prev, { key, title: "", quantity: "1", unitPrice: "", payer: "", reimbursed: false, note: "" }]);
  }

  function removeItem(key: string) {
    setItems((prev) => (prev.length > 1 ? prev.filter((it) => it.key !== key) : prev));
  }

  function fillPerStudent(perStudent: number) {
    if (!classInfo.studentCount || classInfo.studentCount <= 0) return;
    setItems((prev) => {
      const next = [...prev];
      next[0] = { ...next[0], quantity: String(classInfo.studentCount), unitPrice: String(perStudent) };
      return next;
    });
  }

  async function handleQuickAddCategory() {
    const trimmed = newCatName.trim();
    if (!trimmed) return;
    const nextExp = kind === "expense" && !expenseCats.includes(trimmed) ? [...expenseCats, trimmed] : expenseCats;
    const nextInc = kind === "income" && !incomeCats.includes(trimmed) ? [...incomeCats, trimmed] : incomeCats;
    try {
      const updated = await updateCategories(classInfo.id, {
        expenseCategories: nextExp,
        incomeCategories: nextInc,
      });
      setExpenseCats(updated.expenseCategories);
      setIncomeCats(updated.incomeCategories);
      setCategory(trimmed);
      setNewCatName("");
      setAddingCat(false);
      onCategoriesUpdated(updated);
    } catch (err) {
      setError(err instanceof Error ? err.message : "添加分类失败");
    }
  }

  const itemTotals = items.map((it) => {
    const q = parseQuantity(it.quantity);
    const u = parseYuanToCents(it.unitPrice);
    if (q === null || u === null) return null;
    return Math.round(q * u);
  });
  const totalCents = itemTotals.reduce<number>((acc, v) => acc + (v ?? 0), 0);

  async function handleRemoveExistingAtt(attId: string) {
    try {
      await deleteAttachment(attId);
      setExistingAttachments((prev) => prev.filter((a) => a.id !== attId));
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除凭证失败");
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    if (!title.trim()) {
      setError("请填写标题");
      return;
    }
    if (occurredOn > todayISO()) {
      setError("日期不能晚于今天");
      return;
    }

    const builtItems = [];
    for (let i = 0; i < items.length; i++) {
      const it = items[i];
      const itemTitle = it.title.trim();
      if (!itemTitle) {
        setError(`请填写第 ${i + 1} 条明细名称`);
        return;
      }
      const qty = parseQuantity(it.quantity);
      if (qty === null || qty <= 0) {
        setError(`第 ${i + 1} 条明细的数量必须大于 0`);
        return;
      }
      const unitCents = parseYuanToCents(it.unitPrice);
      if (unitCents === null) {
        setError(`第 ${i + 1} 条明细的单价不正确`);
        return;
      }
      builtItems.push({
        title: itemTitle,
        quantity: qty,
        unitPriceCents: unitCents,
        amountCents: Math.round(qty * unitCents),
        payer: kind === "expense" ? it.payer.trim() : "",
        reimbursed: kind === "expense" && it.payer.trim() !== "" ? it.reimbursed : false,
        note: it.note.trim(),
      });
    }

    setSaving(true);
    try {
      const payload = {
        kind,
        title: title.trim(),
        category,
        occurredOn,
        note: note.trim(),
        items: builtItems,
      };
      const saved = editing ? await updateEntry(editing.id, payload) : await createEntry(termId, payload);
      for (const f of pendingFiles) {
        await uploadAttachment(saved.id, f);
      }
      onSaved();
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
          <h3 style={{ margin: 0, fontSize: 18 }}>{editing ? "编辑记录" : "记一笔"}</h3>
          <button type="button" className="btn btn-sm" onClick={onClose}>关闭</button>
        </div>

        <form className="stack" onSubmit={handleSubmit}>
          {error && <div className="error-box">{error}</div>}

          <div className="row-between wrap">
            <div className="seg">
              <button type="button" className={kind === "expense" ? "active" : ""} onClick={() => switchKind("expense")}>
                支出 / 活动
              </button>
              <button type="button" className={kind === "income" ? "active" : ""} onClick={() => switchKind("income")}>
                收入 / 收班费
              </button>
            </div>
            <strong style={{ fontSize: 18, fontVariantNumeric: "tabular-nums" }} className={kind === "income" ? "num-income" : ""}>
              {kind === "income" ? "+" : "-"}¥{formatYuan(totalCents)}
            </strong>
          </div>

          <div className="grid-2">
            <div className="field">
              <label>{kind === "income" ? "收入名称" : "活动 / 支出名称"}</label>
              <input className="input" value={title} onChange={(e) => setTitle(e.target.value)} required />
            </div>
            <div className="field">
              <label>日期</label>
              <input className="input" type="date" max={todayISO()} value={occurredOn} onChange={(e) => setOccurredOn(e.target.value)} required />
            </div>
          </div>

          <div className="field">
            <label>分类</label>
            <div className="row wrap" style={{ gap: 6 }}>
              {categories.map((c) => (
                <button
                  key={c}
                  type="button"
                  className={`btn btn-sm ${category === c ? "btn-primary" : ""}`}
                  onClick={() => setCategory(c)}
                >
                  {c}
                </button>
              ))}
              {!addingCat ? (
                <button type="button" className="btn btn-sm" onClick={() => setAddingCat(true)}>
                  + 新增分类
                </button>
              ) : (
                <div className="row" style={{ gap: 6 }}>
                  <input
                    className="input"
                    style={{ width: 120, padding: "5px 10px", fontSize: 13 }}
                    value={newCatName}
                    onChange={(e) => setNewCatName(e.target.value)}
                    autoFocus
                  />
                  <button type="button" className="btn btn-sm btn-primary" onClick={handleQuickAddCategory}>
                    确定
                  </button>
                  <button type="button" className="btn btn-sm" onClick={() => { setAddingCat(false); setNewCatName(""); }}>
                    取消
                  </button>
                </div>
              )}
            </div>
          </div>

          {kind === "income" && classInfo.studentCount > 0 && (
            <div className="row wrap" style={{ gap: 6 }}>
              <span className="muted">按 {classInfo.studentCount} 人：</span>
              {[50, 100, 200].map((v) => (
                <button key={v} type="button" className="btn btn-sm" onClick={() => fillPerStudent(v)}>
                  {classInfo.studentCount} × {v}元
                </button>
              ))}
            </div>
          )}

          <div className="stack" style={{ gap: 10 }}>
            <span style={{ fontSize: 13, fontWeight: 600, color: "var(--muted)" }}>明细项</span>

            {items.map((it, idx) => {
              const subCents = itemTotals[idx];
              return (
                <div key={it.key} className="item-box">
                  <div className="field">
                    <label>{items.length > 1 ? `明细 ${idx + 1} 名称` : "明细名称"}</label>
                    <input
                      ref={(el) => {
                        titleRefs.current[it.key] = el;
                      }}
                      className="input"
                      value={it.title}
                      onChange={(e) => updateItem(it.key, { title: e.target.value })}
                      required
                    />
                  </div>

                  <div className="grid-2">
                    <div className="field">
                      <label>数量</label>
                      <input
                        className="input"
                        type="number"
                        min="0.0001"
                        step="any"
                        value={it.quantity}
                        onChange={(e) => updateItem(it.key, { quantity: e.target.value })}
                        required
                      />
                    </div>
                    <div className="field">
                      <label>单价（元）</label>
                      <input
                        className="input"
                        type="number"
                        min="0"
                        step="0.01"
                        value={it.unitPrice}
                        onChange={(e) => updateItem(it.key, { unitPrice: e.target.value })}
                        required
                      />
                    </div>
                  </div>

                  {subCents !== null && (
                    <div className="row-between" style={{ fontSize: 12 }}>
                      <span className="muted">小计</span>
                      <strong>¥{formatYuan(subCents)}</strong>
                    </div>
                  )}

                  {kind === "expense" && (
                    <div className="row wrap" style={{ justifyContent: "space-between" }}>
                      <input
                        className="input"
                        style={{ flex: 1, minWidth: 140 }}
                        placeholder="垫付人（班费直付留空）"
                        value={it.payer}
                        onChange={(e) => updateItem(it.key, { payer: e.target.value })}
                      />
                      {it.payer.trim() && (
                        <label className="row" style={{ gap: 6, fontSize: 13, cursor: "pointer" }}>
                          <input
                            type="checkbox"
                            checked={it.reimbursed}
                            onChange={(e) => updateItem(it.key, { reimbursed: e.target.checked })}
                          />
                          已报销
                        </label>
                      )}
                      {items.length > 1 && (
                        <button type="button" className="btn btn-sm btn-danger" onClick={() => removeItem(it.key)}>
                          删除
                        </button>
                      )}
                    </div>
                  )}

                  {kind === "income" && items.length > 1 && (
                    <div className="row" style={{ justifyContent: "flex-end" }}>
                      <button type="button" className="btn btn-sm btn-danger" onClick={() => removeItem(it.key)}>
                        删除
                      </button>
                    </div>
                  )}
                </div>
              );
            })}

            <button type="button" className="btn" style={{ width: "100%" }} onClick={addItem}>
              + 添加明细
            </button>
          </div>

          <div className="field">
            <label>备注</label>
            <input className="input" value={note} onChange={(e) => setNote(e.target.value)} />
          </div>

          <div className="field">
            <label>小票 / 凭证图片</label>
            <div className="row wrap">
              <label className="btn btn-sm" style={{ cursor: "pointer" }}>
                + 选择图片
                <input
                  type="file"
                  accept="image/jpeg,image/png,image/webp,image/gif"
                  multiple
                  hidden
                  onChange={(e) => {
                    const list = Array.from(e.target.files ?? []);
                    if (list.length > 0) setPendingFiles((prev) => [...prev, ...list]);
                    e.target.value = "";
                  }}
                />
              </label>
              {pendingFiles.map((f, idx) => (
                <span key={idx} className="chip">
                  {f.name}
                  <button
                    type="button"
                    style={{ border: 0, background: "transparent", cursor: "pointer", color: "inherit", padding: 0 }}
                    onClick={() => setPendingFiles((prev) => prev.filter((_, i) => i !== idx))}
                  >
                    ×
                  </button>
                </span>
              ))}
            </div>
            {existingAttachments.length > 0 && (
              <div className="thumbs">
                {existingAttachments.map((att) => (
                  <div key={att.id} style={{ position: "relative" }}>
                    <img className="thumb" src={attachmentUrl(att.id)} alt={att.filename} />
                    <button
                      type="button"
                      onClick={() => handleRemoveExistingAtt(att.id)}
                      style={{
                        position: "absolute",
                        top: -6,
                        right: -6,
                        width: 20,
                        height: 20,
                        borderRadius: "50%",
                        border: 0,
                        background: "var(--danger)",
                        color: "#fff",
                        fontSize: 12,
                        cursor: "pointer",
                      }}
                    >
                      ×
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>

          <div className="row" style={{ justifyContent: "flex-end", marginTop: 6 }}>
            <button type="button" className="btn" onClick={onClose}>取消</button>
            <button type="submit" className="btn btn-primary" disabled={saving}>
              {saving ? "保存中…" : "保存"}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
