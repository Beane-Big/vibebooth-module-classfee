import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { formatYuan, formatYuanPlain, parseQuantity, parseYuanToCents, todayISO } from "../format";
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

interface PendingFile {
  key: string;
  file: File;
  previewUrl: string;
}

interface Props {
  classInfo: ClassInfo;
  termId: string;
  initialKind: "income" | "expense";
  editing?: Entry | null;
  payerSuggestions?: string[];
  onPreviewImage?: (url: string) => void;
  onClose: () => void;
  onSaved: () => void;
  onCategoriesUpdated: (cls: ClassInfo) => void;
}

function makeKey() {
  return Math.random().toString(36).slice(2, 10);
}

function shouldStartDetailed(editing?: Entry | null): boolean {
  if (!editing || editing.items.length === 0) return false;
  if (editing.items.length > 1) return true;
  const only = editing.items[0];
  if (only.quantity !== 1) return true;
  if (only.title.trim() && only.title.trim() !== editing.title.trim()) return true;
  if (only.note.trim()) return true;
  return false;
}

export function EntryModal({
  classInfo,
  termId,
  initialKind,
  editing,
  payerSuggestions = [],
  onPreviewImage,
  onClose,
  onSaved,
  onCategoriesUpdated,
}: Props) {
  useBodyScrollLock(true);
  const titleRefs = useRef<Record<string, HTMLInputElement | null>>({});
  const pendingFocusKey = useRef<string | null>(null);
  const formRef = useRef<HTMLFormElement | null>(null);

  const initialDetailed = useMemo(() => shouldStartDetailed(editing), [editing]);
  const [detailedMode, setDetailedMode] = useState(initialDetailed);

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

  // Simple mode fields
  const initialSingle = editing?.items[0];
  const [simpleAmount, setSimpleAmount] = useState(() =>
    initialSingle ? formatYuanPlain(initialSingle.amountCents) : "",
  );
  const [hasPayer, setHasPayer] = useState(() => Boolean(initialSingle?.payer?.trim()));
  const [simplePayer, setSimplePayer] = useState(() => initialSingle?.payer ?? "");
  const [simpleReimbursed, setSimpleReimbursed] = useState(() => Boolean(initialSingle?.reimbursed));

  // Detailed mode items
  const [items, setItems] = useState<DraftItem[]>(() => {
    if (editing && editing.items.length > 0) {
      return editing.items.map((it) => {
        const qty = it.quantity > 0 ? it.quantity : 1;
        const unitCents = it.unitPriceCents > 0 ? it.unitPriceCents : Math.round(it.amountCents / qty);
        return {
          key: it.id,
          title: it.title,
          quantity: String(qty),
          unitPrice: formatYuanPlain(unitCents),
          payer: it.payer,
          reimbursed: it.reimbursed,
          note: it.note,
        };
      });
    }
    return [{ key: makeKey(), title: "", quantity: "1", unitPrice: "", payer: "", reimbursed: false, note: "" }];
  });

  const [existingAttachments, setExistingAttachments] = useState<Attachment[]>(editing?.attachments ?? []);
  const [pendingFiles, setPendingFiles] = useState<PendingFile[]>([]);
  const pendingFilesRef = useRef<PendingFile[]>([]);
  pendingFilesRef.current = pendingFiles;

  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [dirty, setDirty] = useState(false);

  useEffect(() => {
    return () => {
      for (const pf of pendingFilesRef.current) {
        URL.revokeObjectURL(pf.previewUrl);
      }
    };
  }, []);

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

  function markDirty() {
    if (!dirty) setDirty(true);
  }

  function requestClose() {
    if (saving) return;
    if (dirty && !window.confirm("当前内容尚未保存，确定放弃？")) return;
    onClose();
  }

  function switchKind(next: "income" | "expense") {
    markDirty();
    setKind(next);
    const list = next === "income" ? incomeCats : expenseCats;
    if (!list.includes(category)) setCategory(list[0] ?? "");
  }

  function enterDetailedMode() {
    markDirty();
    setItems((prev) => {
      if (prev.length === 1) {
        const cur = prev[0];
        return [
          {
            ...cur,
            title: cur.title || title.trim(),
            quantity: cur.quantity || "1",
            unitPrice: simpleAmount.trim() || cur.unitPrice,
            payer: kind === "expense" && hasPayer ? simplePayer : "",
            reimbursed: kind === "expense" && hasPayer ? simpleReimbursed : false,
          },
        ];
      }
      return prev;
    });
    setDetailedMode(true);
  }

  function enterSimpleMode() {
    if (items.length > 1) return;
    markDirty();
    const only = items[0];
    const q = parseQuantity(only.quantity);
    const u = parseYuanToCents(only.unitPrice);
    if (q !== null && u !== null) {
      setSimpleAmount(formatYuanPlain(Math.round(q * u)));
    } else if (only.unitPrice.trim()) {
      setSimpleAmount(only.unitPrice.trim());
    }
    if (!title.trim() && only.title.trim()) {
      setTitle(only.title.trim());
    }
    const p = only.payer.trim();
    setHasPayer(Boolean(p));
    setSimplePayer(p);
    setSimpleReimbursed(Boolean(p && only.reimbursed));
    setDetailedMode(false);
  }

  function updateItem(key: string, patch: Partial<DraftItem>) {
    markDirty();
    setItems((prev) => prev.map((it) => (it.key === key ? { ...it, ...patch } : it)));
  }

  function addItem() {
    markDirty();
    const key = makeKey();
    pendingFocusKey.current = key;
    setItems((prev) => [...prev, { key, title: "", quantity: "1", unitPrice: "", payer: "", reimbursed: false, note: "" }]);
  }

  function removeItem(key: string) {
    markDirty();
    setItems((prev) => (prev.length > 1 ? prev.filter((it) => it.key !== key) : prev));
  }

  function fillPerStudent(perStudent: number) {
    if (!classInfo.studentCount || classInfo.studentCount <= 0) return;
    markDirty();
    const defaultTitle = title.trim() || "收取班费";
    if (!title.trim()) setTitle(defaultTitle);
    setDetailedMode(true);
    setItems((prev) => {
      const next = [...prev];
      next[0] = {
        ...next[0],
        title: next[0].title.trim() || defaultTitle,
        quantity: String(classInfo.studentCount),
        unitPrice: String(perStudent),
      };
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
      markDirty();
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

  const totalCents = detailedMode
    ? itemTotals.reduce<number>((acc, v) => acc + (v ?? 0), 0)
    : (parseYuanToCents(simpleAmount) ?? 0);

  async function handleRemoveExistingAtt(attId: string) {
    try {
      await deleteAttachment(attId);
      setExistingAttachments((prev) => prev.filter((a) => a.id !== attId));
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除凭证失败");
    }
  }

  function handleSelectFiles(files: File[]) {
    if (files.length === 0) return;
    markDirty();
    const added: PendingFile[] = files.map((file) => ({
      key: makeKey(),
      file,
      previewUrl: URL.createObjectURL(file),
    }));
    setPendingFiles((prev) => [...prev, ...added]);
  }

  function handleRemovePendingFile(key: string) {
    markDirty();
    setPendingFiles((prev) => {
      const target = prev.find((p) => p.key === key);
      if (target) URL.revokeObjectURL(target.previewUrl);
      return prev.filter((p) => p.key !== key);
    });
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setError("");
    const trimmedTitle = title.trim();
    if (!trimmedTitle) {
      setError("请填写名称");
      return;
    }
    if (occurredOn > todayISO()) {
      setError("日期不能晚于今天");
      return;
    }

    let builtItems;
    if (!detailedMode) {
      const cents = parseYuanToCents(simpleAmount);
      if (cents === null) {
        setError("请填写正确的金额");
        return;
      }
      const payerName = kind === "expense" && hasPayer ? simplePayer.trim() : "";
      if (kind === "expense" && hasPayer && !payerName) {
        setError("请填写垫付人");
        return;
      }
      builtItems = [
        {
          title: trimmedTitle,
          quantity: 1,
          unitPriceCents: cents,
          amountCents: cents,
          payer: payerName,
          reimbursed: payerName !== "" ? simpleReimbursed : false,
          note: items[0]?.note.trim() ?? "",
        },
      ];
    } else {
      builtItems = [];
      for (let i = 0; i < items.length; i++) {
        const it = items[i];
        const itemTitle = it.title.trim() || (items.length === 1 ? trimmedTitle : "");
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
    }

    setSaving(true);
    try {
      const payload = {
        kind,
        title: trimmedTitle,
        category,
        occurredOn,
        note: note.trim(),
        items: builtItems,
      };
      const saved = editing ? await updateEntry(editing.id, payload) : await createEntry(termId, payload);
      for (const pf of pendingFiles) {
        await uploadAttachment(saved.id, pf.file);
      }
      onSaved();
    } catch (err) {
      setError(err instanceof Error ? err.message : "保存失败");
    } finally {
      setSaving(false);
    }
  }

  return (
    <div className="modal-backdrop is-page">
      <div className="modal is-page" onClick={(e) => e.stopPropagation()}>
        <header className="sheet-header">
          <h3 style={{ margin: 0, fontSize: 18 }}>{editing ? "编辑记录" : "记一笔"}</h3>
          <strong
            style={{ fontSize: 18, fontVariantNumeric: "tabular-nums" }}
            className={kind === "income" ? "num-income" : ""}
          >
            {kind === "income" ? "+" : "-"}¥{formatYuan(totalCents)}
          </strong>
        </header>

        <div className="sheet-body">
          <form ref={formRef} className="stack" onSubmit={handleSubmit}>
            {error && <div className="error-box">{error}</div>}

            <div className="row-between wrap">
              <div className="seg">
                <button type="button" className={kind === "expense" ? "active" : ""} onClick={() => switchKind("expense")}>
                  支出
                </button>
                <button type="button" className={kind === "income" ? "active" : ""} onClick={() => switchKind("income")}>
                  收入
                </button>
              </div>
              <div className="seg">
                <button
                  type="button"
                  className={!detailedMode ? "active" : ""}
                  disabled={detailedMode && items.length > 1}
                  onClick={enterSimpleMode}
                >
                  单笔
                </button>
                <button
                  type="button"
                  className={detailedMode ? "active" : ""}
                  onClick={enterDetailedMode}
                >
                  多明细
                </button>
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

            {!detailedMode && (
              <div className="field">
                <label>金额（元）</label>
                <div className="amount-input-wrap">
                  <span className="amount-prefix">¥</span>
                  <input
                    className={`amount-input ${kind === "income" ? "num-income" : ""}`}
                    type="text"
                    inputMode="decimal"
                    placeholder="0.00"
                    value={simpleAmount}
                    onChange={(e) => {
                      markDirty();
                      setSimpleAmount(e.target.value);
                    }}
                    required
                  />
                </div>
              </div>
            )}

            <div className="grid-2">
              <div className="field">
                <label>{kind === "income" ? "收入名称" : "支出名称"}</label>
                <input
                  className="input"
                  value={title}
                  onChange={(e) => {
                    markDirty();
                    setTitle(e.target.value);
                  }}
                  required
                />
              </div>
              <div className="field">
                <label>日期</label>
                <input
                  className="input"
                  type="date"
                  max={todayISO()}
                  value={occurredOn}
                  onChange={(e) => {
                    markDirty();
                    setOccurredOn(e.target.value);
                  }}
                  required
                />
              </div>
            </div>

            <div className="field">
              <label>分类</label>
              <div className="row wrap" style={{ gap: 8 }}>
                {categories.map((c) => (
                  <button
                    key={c}
                    type="button"
                    className={`btn btn-sm ${category === c ? "btn-primary" : ""}`}
                    onClick={() => {
                      markDirty();
                      setCategory(c);
                    }}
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
                      style={{ width: 130, padding: "6px 10px" }}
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

            {!detailedMode && kind === "expense" && (
              <div className="item-box" style={{ gap: 10 }}>
                <div className="row-between wrap">
                  <span style={{ fontSize: 13, fontWeight: 600, color: "var(--muted)" }}>付款方式</span>
                  <div className="seg">
                    <button
                      type="button"
                      className={!hasPayer ? "active" : ""}
                      onClick={() => {
                        markDirty();
                        setHasPayer(false);
                      }}
                    >
                      班费出钱
                    </button>
                    <button
                      type="button"
                      className={hasPayer ? "active" : ""}
                      onClick={() => {
                        markDirty();
                        setHasPayer(true);
                      }}
                    >
                      家长垫付
                    </button>
                  </div>
                </div>

                {hasPayer && (
                  <>
                    <div className="row wrap" style={{ justifyContent: "space-between" }}>
                      <input
                        className="input"
                        style={{ flex: 1, minWidth: 160 }}
                        placeholder="垫付人姓名"
                        value={simplePayer}
                        onChange={(e) => {
                          markDirty();
                          setSimplePayer(e.target.value);
                        }}
                      />
                      <label className="row" style={{ gap: 6, fontSize: 14, cursor: "pointer" }}>
                        <input
                          type="checkbox"
                          checked={simpleReimbursed}
                          onChange={(e) => {
                            markDirty();
                            setSimpleReimbursed(e.target.checked);
                          }}
                        />
                        已报销
                      </label>
                    </div>
                    {payerSuggestions.length > 0 && (
                      <div className="row wrap" style={{ gap: 6 }}>
                        {payerSuggestions.map((name) => (
                          <button
                            key={name}
                            type="button"
                            className={`chip-pick ${simplePayer.trim() === name ? "active" : ""}`}
                            onClick={() => {
                              markDirty();
                              setSimplePayer(name);
                            }}
                          >
                            {name}
                          </button>
                        ))}
                      </div>
                    )}
                  </>
                )}
              </div>
            )}

            {detailedMode && (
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
                        />
                      </div>

                      <div className="grid-2">
                        <div className="field">
                          <label>数量</label>
                          <input
                            className="input"
                            type="text"
                            inputMode="decimal"
                            value={it.quantity}
                            onChange={(e) => updateItem(it.key, { quantity: e.target.value })}
                            required
                          />
                        </div>
                        <div className="field">
                          <label>单价（元）</label>
                          <input
                            className="input"
                            type="text"
                            inputMode="decimal"
                            value={it.unitPrice}
                            onChange={(e) => updateItem(it.key, { unitPrice: e.target.value })}
                            required
                          />
                        </div>
                      </div>

                      {subCents !== null && (
                        <div className="row-between" style={{ fontSize: 14 }}>
                          <span className="muted">小计</span>
                          <strong style={{ fontVariantNumeric: "tabular-nums" }}>¥{formatYuan(subCents)}</strong>
                        </div>
                      )}

                      {kind === "expense" && (
                        <>
                          <div className="row wrap" style={{ justifyContent: "space-between" }}>
                            <input
                              className="input"
                              style={{ flex: 1, minWidth: 140 }}
                              placeholder="垫付人（班费出钱留空）"
                              value={it.payer}
                              onChange={(e) => updateItem(it.key, { payer: e.target.value })}
                            />
                            {it.payer.trim() && (
                              <label className="row" style={{ gap: 6, fontSize: 14, cursor: "pointer" }}>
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
                          {payerSuggestions.length > 0 && (
                            <div className="row wrap" style={{ gap: 6 }}>
                              {payerSuggestions.map((name) => (
                                <button
                                  key={name}
                                  type="button"
                                  className={`chip-pick ${it.payer.trim() === name ? "active" : ""}`}
                                  onClick={() => updateItem(it.key, { payer: it.payer.trim() === name ? "" : name })}
                                >
                                  {name}
                                </button>
                              ))}
                            </div>
                          )}
                        </>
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
            )}

            <div className="field">
              <label>小票 / 凭证</label>
              <div className="row wrap">
                <label className="btn" style={{ cursor: "pointer" }}>
                  + 拍照 / 选小票
                  <input
                    type="file"
                    accept="image/*"
                    multiple
                    hidden
                    onChange={(e) => {
                      handleSelectFiles(Array.from(e.target.files ?? []));
                      e.target.value = "";
                    }}
                  />
                </label>
              </div>
              {(existingAttachments.length > 0 || pendingFiles.length > 0) && (
                <div className="thumbs">
                  {existingAttachments.map((att) => (
                    <div key={att.id} className="thumb-wrap">
                      <img
                        className="thumb"
                        src={attachmentUrl(att.id)}
                        alt={att.filename}
                        onClick={() => onPreviewImage?.(attachmentUrl(att.id))}
                      />
                      <button
                        type="button"
                        className="thumb-remove"
                        aria-label="删除凭证"
                        onClick={() => handleRemoveExistingAtt(att.id)}
                      >
                        ×
                      </button>
                    </div>
                  ))}
                  {pendingFiles.map((pf) => (
                    <div key={pf.key} className="thumb-wrap">
                      <img
                        className="thumb"
                        src={pf.previewUrl}
                        alt={pf.file.name}
                        onClick={() => onPreviewImage?.(pf.previewUrl)}
                      />
                      <button
                        type="button"
                        className="thumb-remove"
                        aria-label="移除图片"
                        onClick={() => handleRemovePendingFile(pf.key)}
                      >
                        ×
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="field">
              <label>备注</label>
              <input
                className="input"
                value={note}
                onChange={(e) => {
                  markDirty();
                  setNote(e.target.value);
                }}
              />
            </div>
          </form>
        </div>

        <footer className="sheet-footer">
          <button type="button" className="btn" onClick={requestClose}>
            取消
          </button>
          <button
            type="button"
            className="btn btn-primary btn-lg"
            style={{ flex: 1 }}
            disabled={saving}
            onClick={() => formRef.current?.requestSubmit()}
          >
            {saving ? "保存中…" : "保存"}
          </button>
        </footer>
      </div>
    </div>
  );
}
