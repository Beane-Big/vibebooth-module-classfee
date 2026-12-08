import { useCallback, useEffect, useMemo, useState } from "react";
import { AddMembersModal } from "./components/AddMembersModal";
import { AuditLogList } from "./components/AuditLogList";
import { ClassModal } from "./components/ClassModal";
import { EntryDetailModal } from "./components/EntryDetailModal";
import { EntryModal } from "./components/EntryModal";
import { Lightbox } from "./components/Lightbox";
import { Nav, type TabId } from "./components/Nav";
import { TermModal } from "./components/TermModal";
import { formatClassTermName, formatItemCalc, formatTermLabel, formatWechatReport, formatYuan } from "./format";
import { dismissTermPrompt, getNewTermSuggestion, isTermPromptDismissed } from "./lunar";
import {
  addMembers,
  attachmentUrl,
  createShare,
  deleteClass,
  deleteEntry,
  deleteTerm,
  exportCsvUrl,
  fetchContacts,
  getTermDetail,
  leaveClass,
  listClasses,
  listMembers,
  listShares,
  reimbursePayer,
  removeMember,
  revokeShare,
  setItemReimbursed,
  setMemberRole,
  updateCategories,
} from "./platform";
import type {
  ClassInfo,
  ClassMember,
  ClassWithTerms,
  ContactUser,
  Entry,
  ShareLink,
  Term,
  TermDetail,
  TermWithSummary,
} from "./types";

const LAST_CLASS_KEY = "classfee_last_class";
const LAST_TERM_KEY = "classfee_last_term";

const ROLE_LABELS: Record<string, string> = {
  owner: "创建者",
  admin: "管理员",
  member: "同学家长",
};

export function App() {
  const [tab, setTab] = useState<TabId>("timeline");
  const [classes, setClasses] = useState<ClassWithTerms[]>([]);
  const [activeClassId, setActiveClassId] = useState("");
  const [activeTermId, setActiveTermId] = useState("");
  const [detail, setDetail] = useState<TermDetail | null>(null);
  const [shares, setShares] = useState<ShareLink[]>([]);
  const [members, setMembers] = useState<ClassMember[]>([]);
  const [contacts, setContacts] = useState<ContactUser[]>([]);
  const [contactsDegraded, setContactsDegraded] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [toast, setToast] = useState("");
  const [promptDismissTick, setPromptDismissTick] = useState(0);

  // Filters
  const [kindFilter, setKindFilter] = useState<"all" | "expense" | "income">("all");
  const [descOrder, setDescOrder] = useState(true);

  // Modals
  const [classModal, setClassModal] = useState<{ mode: "create" | "edit"; cls?: ClassInfo | null } | null>(null);
  const [termModal, setTermModal] = useState<{
    classInfo: ClassInfo;
    editing?: Term | null;
    carryFrom?: TermWithSummary | null;
    suggestedGrade?: string;
    suggestedSemester?: string;
    requiredFirst?: boolean;
  } | null>(null);
  const [entryModal, setEntryModal] = useState<{ kind: "income" | "expense"; editing?: Entry | null } | null>(null);
  const [viewingEntry, setViewingEntry] = useState<Entry | null>(null);
  const [showAddMembers, setShowAddMembers] = useState(false);
  const [showAuditLogs, setShowAuditLogs] = useState(false);
  const [lightboxSrc, setLightboxSrc] = useState<string | null>(null);

  // Share form
  const [shareCode, setShareCode] = useState("");
  const [shareDays, setShareDays] = useState(30);
  const [shareShowAtt, setShareShowAtt] = useState(true);
  const [creatingShare, setCreatingShare] = useState(false);

  // Category tag form
  const [newExpCat, setNewExpCat] = useState("");
  const [newIncCat, setNewIncCat] = useState("");

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast((cur) => (cur === msg ? "" : cur)), 2400);
  }, []);

  const refreshClassAux = useCallback(async (classId: string) => {
    if (!classId) {
      setShares([]);
      setMembers([]);
      return;
    }
    const [sh, mem] = await Promise.all([listShares(classId), listMembers(classId)]);
    setShares(sh.shares);
    setMembers(mem.members);
  }, []);

  const refreshTermDetail = useCallback(async (termId: string) => {
    if (!termId) {
      setDetail(null);
      return;
    }
    const d = await getTermDetail(termId);
    setDetail(d);
  }, []);

  const refreshAll = useCallback(
    async (preferClassId?: string, preferTermId?: string) => {
      const res = await listClasses();
      setClasses(res.classes);

      const savedClass = preferClassId || localStorage.getItem(LAST_CLASS_KEY) || "";
      const pickedClass = res.classes.find((c) => c.id === savedClass) || res.classes[0] || null;
      const cid = pickedClass?.id || "";
      setActiveClassId(cid);
      if (cid) localStorage.setItem(LAST_CLASS_KEY, cid);

      const savedTerm = preferTermId || localStorage.getItem(LAST_TERM_KEY) || "";
      const pickedTerm =
        pickedClass?.terms.find((t) => t.id === savedTerm) || pickedClass?.terms[0] || null;
      const tid = pickedTerm?.id || "";
      setActiveTermId(tid);
      if (tid) localStorage.setItem(LAST_TERM_KEY, tid);

      await Promise.all([
        cid ? refreshClassAux(cid) : Promise.resolve().then(() => { setShares([]); setMembers([]); }),
        tid ? refreshTermDetail(tid) : Promise.resolve().then(() => setDetail(null)),
      ]);
      return { classObj: pickedClass, termObj: pickedTerm };
    },
    [refreshClassAux, refreshTermDetail],
  );

  useEffect(() => {
    let alive = true;
    setLoading(true);
    Promise.all([
      refreshAll(),
      fetchContacts()
        .then((res) => {
          if (!alive) return;
          setContacts(res.contacts);
          setContactsDegraded(res.degraded);
        })
        .catch(() => alive && setContactsDegraded(true)),
    ])
      .catch((err) => alive && setError(err instanceof Error ? err.message : "加载失败"))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, [refreshAll]);

  const activeClass = useMemo(
    () => classes.find((c) => c.id === activeClassId) ?? null,
    [classes, activeClassId],
  );

  const activeTerm = useMemo(
    () => activeClass?.terms.find((t) => t.id === activeTermId) ?? null,
    [activeClass, activeTermId],
  );

  const myRole = activeClass?.myRole ?? "member";
  const isOwner = myRole === "owner";
  const canEdit = myRole === "owner" || myRole === "admin";

  useEffect(() => {
    if (!canEdit && tab === "share") {
      setTab("timeline");
    }
  }, [canEdit, tab]);

  // 9月1日后（新学年）或农历正月十五后（新学期）提醒
  const newTermPrompt = useMemo(() => {
    void promptDismissTick;
    if (!activeClass || !canEdit || activeClass.terms.length === 0) return null;
    const suggestion = getNewTermSuggestion(activeClass.terms);
    if (!suggestion) return null;
    if (isTermPromptDismissed(activeClass.id, suggestion.periodKey)) return null;
    return suggestion;
  }, [activeClass, canEdit, promptDismissTick]);

  const handleSelectClass = async (cid: string) => {
    const picked = classes.find((c) => c.id === cid);
    if (!picked) return;
    setActiveClassId(cid);
    localStorage.setItem(LAST_CLASS_KEY, cid);
    const tid = picked.terms[0]?.id || "";
    setActiveTermId(tid);
    if (tid) localStorage.setItem(LAST_TERM_KEY, tid);
    try {
      await Promise.all([refreshClassAux(cid), refreshTermDetail(tid)]);
    } catch (err) {
      setError(err instanceof Error ? err.message : "加载失败");
    }
  };

  const handleSelectTerm = async (tid: string) => {
    setActiveTermId(tid);
    localStorage.setItem(LAST_TERM_KEY, tid);
    try {
      await refreshTermDetail(tid);
    } catch (err) {
      setError(err instanceof Error ? err.message : "加载失败");
    }
  };

  const displayedEntries = useMemo(() => {
    if (!detail) return [];
    const list = detail.entries.filter((e) => kindFilter === "all" || e.kind === kindFilter);
    return descOrder ? [...list].reverse() : list;
  }, [detail, kindFilter, descOrder]);

  const pendingReimburseCount = useMemo(
    () => detail?.reimbursements.reduce((acc, r) => acc + r.pendingCount, 0) ?? 0,
    [detail],
  );

  const availableContacts = useMemo(() => {
    const memberIds = new Set(members.map((m) => m.userId));
    return contacts.filter((c) => !memberIds.has(c.userId));
  }, [contacts, members]);

  async function handleDeleteEntry(entry: Entry) {
    if (!window.confirm(`确定删除「${entry.title}」？`)) return;
    try {
      await deleteEntry(entry.id);
      await refreshAll(activeClassId, activeTermId);
      showToast("已删除");
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除失败");
    }
  }

  async function handleToggleItemReimburse(itemId: string, reimbursed: boolean) {
    try {
      await setItemReimbursed(itemId, reimbursed);
      await refreshAll(activeClassId, activeTermId);
      showToast(reimbursed ? "已标记报销" : "已恢复待报销");
    } catch (err) {
      setError(err instanceof Error ? err.message : "操作失败");
    }
  }

  async function handleReimburseAll(payer: string) {
    if (!activeTermId) return;
    try {
      await reimbursePayer(activeTermId, payer, true);
      await refreshAll(activeClassId, activeTermId);
      showToast(`已将 ${payer} 的垫付标记为已报销`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "操作失败");
    }
  }

  async function handleCopyWechat() {
    if (!detail) return;
    const text = formatWechatReport(detail);
    try {
      await navigator.clipboard.writeText(text);
      showToast("已复制");
    } catch {
      window.prompt("复制以下内容：", text);
    }
  }

  async function handleCreateShare() {
    if (!activeClassId) return;
    setCreatingShare(true);
    try {
      await createShare(activeClassId, {
        code: shareCode.trim(),
        expireDays: shareDays,
        showAttachments: shareShowAtt,
      });
      setShareCode("");
      await refreshClassAux(activeClassId);
      showToast("已生成公示链接");
    } catch (err) {
      setError(err instanceof Error ? err.message : "生成失败");
    } finally {
      setCreatingShare(false);
    }
  }

  async function handleRevokeShare(shareId: string) {
    if (!window.confirm("确定撤销此公示链接？撤销后家长将无法打开。")) return;
    try {
      await revokeShare(shareId);
      await refreshClassAux(activeClassId);
      showToast("已撤销公示链接");
    } catch (err) {
      setError(err instanceof Error ? err.message : "撤销失败");
    }
  }

  function shareUrl(token: string) {
    return `${location.origin}/apps/classfee/s/${token}`;
  }

  async function copyShareText(sh: ShareLink) {
    const url = shareUrl(sh.token);
    const title = activeClass && activeTerm
      ? formatClassTermName(activeClass.name, activeTerm.grade, activeTerm.semester)
      : activeClass?.name || "班费";
    const text = sh.code ? `${title}班费公示：${url}\n提取码：${sh.code}` : `${title}班费公示：${url}`;
    try {
      await navigator.clipboard.writeText(text);
      showToast("已复制");
    } catch {
      window.prompt("复制公示链接：", text);
    }
  }

  async function handleAddCategory(kind: "expense" | "income") {
    if (!activeClass) return;
    const raw = (kind === "expense" ? newExpCat : newIncCat).trim();
    if (!raw) return;
    const nextExp = kind === "expense" ? [...activeClass.expenseCategories, raw] : activeClass.expenseCategories;
    const nextInc = kind === "income" ? [...activeClass.incomeCategories, raw] : activeClass.incomeCategories;
    try {
      await updateCategories(activeClass.id, { expenseCategories: nextExp, incomeCategories: nextInc });
      if (kind === "expense") setNewExpCat("");
      else setNewIncCat("");
      await refreshAll(activeClassId, activeTermId);
      showToast("已添加分类");
    } catch (err) {
      setError(err instanceof Error ? err.message : "添加失败");
    }
  }

  async function handleRemoveCategory(kind: "expense" | "income", tag: string) {
    if (!activeClass) return;
    const cur = kind === "expense" ? activeClass.expenseCategories : activeClass.incomeCategories;
    if (cur.length <= 1) return;
    const nextExp = kind === "expense" ? cur.filter((c) => c !== tag) : activeClass.expenseCategories;
    const nextInc = kind === "income" ? cur.filter((c) => c !== tag) : activeClass.incomeCategories;
    try {
      await updateCategories(activeClass.id, { expenseCategories: nextExp, incomeCategories: nextInc });
      await refreshAll(activeClassId, activeTermId);
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除失败");
    }
  }

  async function handleConfirmAddMembers(selected: ContactUser[]) {
    if (!activeClass || selected.length === 0) return;
    try {
      await addMembers(
        activeClass.id,
        selected.map((c) => ({ userId: c.userId, displayName: c.displayName })),
      );
      setShowAddMembers(false);
      await refreshClassAux(activeClass.id);
      showToast(`已添加 ${selected.length} 位成员`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "添加成员失败");
    }
  }

  async function handleToggleAdmin(m: ClassMember) {
    if (!activeClass) return;
    const nextRole = m.role === "admin" ? "member" : "admin";
    try {
      await setMemberRole(activeClass.id, m.userId, nextRole);
      await refreshClassAux(activeClass.id);
      showToast(nextRole === "admin" ? `已设 ${m.displayName} 为管理员` : `已取消 ${m.displayName} 的管理员`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "设置失败");
    }
  }

  async function handleRemoveMember(m: ClassMember) {
    if (!activeClass) return;
    if (!window.confirm(`确定将「${m.displayName}」移出班级？`)) return;
    try {
      await removeMember(activeClass.id, m.userId);
      await refreshClassAux(activeClass.id);
      showToast("已移出班级");
    } catch (err) {
      setError(err instanceof Error ? err.message : "移出失败");
    }
  }

  async function handleDeleteTerm() {
    if (!activeClass || !activeTerm) return;
    if (!window.confirm(`确定删除「${formatClassTermName(activeClass.name, activeTerm.grade, activeTerm.semester)}」及其所有流水？此操作不可恢复。`)) return;
    try {
      await deleteTerm(activeTerm.id);
      await refreshAll(activeClass.id);
      setTab("timeline");
      showToast("学期已删除");
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除失败");
    }
  }

  async function handleLeaveClass() {
    if (!activeClass) return;
    if (!window.confirm(`确定退出「${activeClass.name}」？`)) return;
    try {
      await leaveClass(activeClass.id);
      await refreshAll();
      setTab("timeline");
      showToast("已退出班级");
    } catch (err) {
      setError(err instanceof Error ? err.message : "退出失败");
    }
  }

  async function handleDeleteClass() {
    if (!activeClass) return;
    if (!window.confirm(`确定解散「${activeClass.name}」并删除所有学期的流水和凭证？此操作不可恢复。`)) return;
    try {
      await deleteClass(activeClass.id);
      await refreshAll();
      setTab("timeline");
      showToast("班级已解散");
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除失败");
    }
  }

  return (
    <div className="app">
      <div className="backdrop" />
      {toast && <div className="toast">{toast}</div>}

      {classes.length > 0 && <Nav tab={tab} canEdit={canEdit} pendingCount={pendingReimburseCount} onChange={setTab} />}

      <main className="content">
        {error && (
          <div className="error-box" style={{ marginBottom: 14 }}>
            <div className="row-between">
              <span>{error}</span>
              <button type="button" className="btn btn-sm" onClick={() => setError("")}>关闭</button>
            </div>
          </div>
        )}

        {loading ? (
          <div className="card empty-state">加载中…</div>
        ) : classes.length === 0 ? (
          <div className="card empty-state stack" style={{ alignItems: "center", padding: "48px 20px" }}>
            <h2 style={{ margin: 0, color: "var(--text)", fontSize: 20 }}>班费账本</h2>
            <button type="button" className="btn btn-primary" onClick={() => setClassModal({ mode: "create" })}>
              + 创建班级
            </button>
          </div>
        ) : (
          activeClass && (
            <div className="stack">
              {/* 左上角：班级展示 + 编辑班级图标按钮 */}
              <div className="ledger-bar">
                <div className="row wrap" style={{ gap: 8 }}>
                  {classes.length > 1 ? (
                    <select
                      className="ledger-select"
                      value={activeClassId}
                      onChange={(e) => handleSelectClass(e.target.value)}
                      aria-label="切换班级"
                    >
                      {classes.map((c) => (
                        <option key={c.id} value={c.id}>
                          {c.name}
                        </option>
                      ))}
                    </select>
                  ) : (
                    <h1 style={{ margin: 0, fontSize: 20, fontWeight: 800 }}>{activeClass.name}</h1>
                  )}
                  {isOwner && (
                    <button
                      type="button"
                      className="btn btn-icon"
                      title="编辑班级"
                      aria-label="编辑班级"
                      onClick={() => setClassModal({ mode: "edit", cls: activeClass })}
                    >
                      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round">
                        <path d="M12 20h9" />
                        <path d="M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4L16.5 3.5z" />
                      </svg>
                    </button>
                  )}
                  {activeClass.studentCount > 0 && <span className="chip">{activeClass.studentCount} 人</span>}
                  <span className={`chip ${isOwner ? "chip-accent" : myRole === "admin" ? "chip-success" : ""}`}>
                    {ROLE_LABELS[myRole] || "成员"}
                  </span>
                </div>
                <button type="button" className="btn btn-sm" onClick={() => setClassModal({ mode: "create" })}>
                  + 创建班级
                </button>
              </div>

              {/* 扁平年级+学期切换栏 */}
              <div className="row wrap" style={{ gap: 8 }}>
                {activeClass.terms.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    className={`btn btn-sm ${t.id === activeTermId ? "btn-primary" : ""}`}
                    onClick={() => handleSelectTerm(t.id)}
                  >
                    {formatTermLabel(t)}
                  </button>
                ))}
                {canEdit && (
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() =>
                      setTermModal({
                        classInfo: activeClass,
                        carryFrom: activeClass.terms[0] ?? null,
                      })
                    }
                  >
                    + 新增学期
                  </button>
                )}
              </div>

              {/* 新学年（9月1日后）/ 新学期（农历正月十五后）提醒 */}
              {newTermPrompt && (
                <section className="card" style={{ padding: "14px 16px" }}>
                  <div className="row-between wrap" style={{ gap: 10 }}>
                    <div style={{ fontSize: 14 }}>
                      <strong>已进入{newTermPrompt.label}</strong>
                      <span className="muted" style={{ marginLeft: 8 }}>
                        尚未创建「{formatClassTermName(activeClass.name, newTermPrompt.suggestedGrade, newTermPrompt.suggestedSemester)}」
                      </span>
                    </div>
                    <div className="row" style={{ gap: 6 }}>
                      <button
                        type="button"
                        className="btn btn-sm btn-primary"
                        onClick={() =>
                          setTermModal({
                            classInfo: activeClass,
                            carryFrom: newTermPrompt.carryFromTerm,
                            suggestedGrade: newTermPrompt.suggestedGrade,
                            suggestedSemester: newTermPrompt.suggestedSemester,
                          })
                        }
                      >
                        立即创建
                      </button>
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={() => {
                          dismissTermPrompt(activeClass.id, newTermPrompt.periodKey);
                          setPromptDismissTick((n) => n + 1);
                        }}
                      >
                        不再提示
                      </button>
                    </div>
                  </div>
                </section>
              )}

              {/* 班级尚未创建年级/学期时强制引导 */}
              {activeClass.terms.length === 0 ? (
                <div className="card empty-state stack" style={{ alignItems: "center", padding: "36px 20px" }}>
                  <div>请先为「{activeClass.name}」创建年级 / 学期</div>
                  {canEdit && (
                    <button
                      type="button"
                      className="btn btn-primary"
                      onClick={() => setTermModal({ classInfo: activeClass, requiredFirst: true })}
                    >
                      + 创建年级 / 学期
                    </button>
                  )}
                </div>
              ) : (
                <>
                  {detail && tab === "timeline" && (
                    <>
                      {/* Hero Summary Card */}
                      <section className="card">
                        <div className="row-between">
                          <span className="muted">
                            {formatClassTermName(activeClass.name, detail.term.grade, detail.term.semester)} · 班费剩余
                          </span>
                          <span className="muted">{detail.summary.entryCount} 笔记录</span>
                        </div>
                        <div className={`hero-balance ${detail.summary.balanceCents < 0 ? "num-danger" : ""}`}>
                          ¥{formatYuan(detail.summary.balanceCents)}
                        </div>
                        <div className="stat-grid">
                          <div className="stat-cell">
                            <div className="stat-label">总收入</div>
                            <div className="stat-val num-income">+¥{formatYuan(detail.summary.totalIncomeCents)}</div>
                          </div>
                          <div className="stat-cell">
                            <div className="stat-label">总支出</div>
                            <div className="stat-val num-expense">-¥{formatYuan(detail.summary.totalExpenseCents)}</div>
                          </div>
                          <div className="stat-cell" style={{ cursor: "pointer" }} onClick={() => setTab("stats")}>
                            <div className="stat-label">待报销</div>
                            <div className={`stat-val ${detail.summary.pendingReimburseCents > 0 ? "num-warn" : ""}`}>
                              ¥{formatYuan(detail.summary.pendingReimburseCents)}
                            </div>
                          </div>
                        </div>
                        <div className="row wrap" style={{ marginTop: 14 }}>
                          {canEdit && (
                            <>
                              <button type="button" className="btn btn-primary" onClick={() => setEntryModal({ kind: "expense" })}>
                                + 记支出
                              </button>
                              <button type="button" className="btn btn-success" onClick={() => setEntryModal({ kind: "income" })}>
                                + 记收入
                              </button>
                            </>
                          )}
                          <button type="button" className="btn" onClick={() => setShowAuditLogs(true)}>
                            操作记录 ({detail.auditLogs.length})
                          </button>
                        </div>
                      </section>

                      {/* Filter bar */}
                      <div className="row-between wrap">
                        <div className="seg">
                          <button type="button" className={kindFilter === "all" ? "active" : ""} onClick={() => setKindFilter("all")}>
                            全部
                          </button>
                          <button type="button" className={kindFilter === "expense" ? "active" : ""} onClick={() => setKindFilter("expense")}>
                            支出
                          </button>
                          <button type="button" className={kindFilter === "income" ? "active" : ""} onClick={() => setKindFilter("income")}>
                            收入
                          </button>
                        </div>
                        <button type="button" className="btn btn-sm" onClick={() => setDescOrder((v) => !v)}>
                          {descOrder ? "最新在前" : "按时间正序"}
                        </button>
                      </div>

                      {/* Timeline */}
                      {displayedEntries.length === 0 ? (
                        <div className="card empty-state">暂无记录</div>
                      ) : (
                        displayedEntries.map((entry) => (
                          <article
                            key={entry.id}
                            className="card entry-card"
                            style={{ cursor: "pointer" }}
                            onClick={() => setViewingEntry(entry)}
                          >
                            <div className="entry-head">
                              <div>
                                <div className="row wrap" style={{ gap: 6, marginBottom: 4 }}>
                                  <h3 className="entry-title">{entry.title}</h3>
                                  {entry.category && <span className="chip">{entry.category}</span>}
                                </div>
                                <div className="muted">{entry.occurredOn}</div>
                              </div>
                              <div className={`entry-amount ${entry.kind === "income" ? "num-income" : ""}`}>
                                {entry.kind === "income" ? "+" : "-"}¥{formatYuan(entry.totalCents)}
                              </div>
                            </div>

                            {entry.items.length > 0 && (
                              <div className="entry-items">
                                {entry.items.map((it) => {
                                  const calc = formatItemCalc(it);
                                  return (
                                    <div key={it.id} className="entry-item-row">
                                      <div className="row wrap" style={{ gap: 6 }}>
                                        <span>{it.title}</span>
                                        {calc && <span className="formula-tag">{calc}</span>}
                                        {it.payer && (
                                          <span className={`chip ${it.reimbursed ? "chip-success" : "chip-warn"}`}>
                                            {it.payer} · {it.reimbursed ? "已报销" : "待报销"}
                                          </span>
                                        )}
                                      </div>
                                      <strong style={{ fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap" }}>
                                        ¥{formatYuan(it.amountCents)}
                                      </strong>
                                    </div>
                                  );
                                })}
                              </div>
                            )}

                            {entry.note && <div className="muted" style={{ marginTop: 8 }}>{entry.note}</div>}

                            {entry.attachments.length > 0 && (
                              <div className="thumbs" onClick={(e) => e.stopPropagation()}>
                                {entry.attachments.map((att) => (
                                  <img
                                    key={att.id}
                                    className="thumb"
                                    src={attachmentUrl(att.id)}
                                    alt={att.filename}
                                    loading="lazy"
                                    onClick={() => setLightboxSrc(attachmentUrl(att.id))}
                                  />
                                ))}
                              </div>
                            )}

                            <div className="entry-footer">
                              <span className="running-bal">班费剩余：¥{formatYuan(entry.runningBalanceCents)}</span>
                              {canEdit && (
                                <div className="row" style={{ gap: 6 }} onClick={(e) => e.stopPropagation()}>
                                  <button
                                    type="button"
                                    className="btn btn-sm"
                                    onClick={() => setEntryModal({ kind: entry.kind, editing: entry })}
                                  >
                                    编辑
                                  </button>
                                  <button type="button" className="btn btn-sm btn-danger" onClick={() => handleDeleteEntry(entry)}>
                                    删除
                                  </button>
                                </div>
                              )}
                            </div>
                          </article>
                        ))
                      )}
                    </>
                  )}

                  {detail && tab === "stats" && (
                    <>
                      <section className="card stack">
                        <div className="row-between">
                          <h2 className="card-title" style={{ margin: 0 }}>垫付与报销</h2>
                          <span className={detail.summary.pendingReimburseCents > 0 ? "chip chip-warn" : "chip chip-success"}>
                            待报销 ¥{formatYuan(detail.summary.pendingReimburseCents)}
                          </span>
                        </div>

                        {detail.reimbursements.length === 0 ? (
                          <div className="empty-state" style={{ padding: "18px 0" }}>暂无垫付记录</div>
                        ) : (
                          detail.reimbursements.map((pr) => (
                            <div key={pr.payer} className="item-box">
                              <div className="row-between wrap">
                                <div className="row">
                                  <strong>{pr.payer}</strong>
                                  {pr.pendingCents > 0 ? (
                                    <span className="chip chip-warn">待报销 ¥{formatYuan(pr.pendingCents)}</span>
                                  ) : (
                                    <span className="chip chip-success">已结清</span>
                                  )}
                                </div>
                                {canEdit && pr.pendingCents > 0 && (
                                  <button type="button" className="btn btn-sm btn-success" onClick={() => handleReimburseAll(pr.payer)}>
                                    全部标记已报销
                                  </button>
                                )}
                              </div>
                              <div className="stack" style={{ gap: 6, marginTop: 4 }}>
                                {pr.items.map((it) => (
                                  <div key={it.itemId} className="row-between" style={{ fontSize: 13 }}>
                                    <div>
                                      <span>{it.entryTitle} · {it.title}</span>
                                      <span className="muted" style={{ marginLeft: 8 }}>{it.occurredOn}</span>
                                    </div>
                                    <div className="row" style={{ gap: 8 }}>
                                      <strong style={{ fontVariantNumeric: "tabular-nums" }}>¥{formatYuan(it.amountCents)}</strong>
                                      {canEdit && (
                                        <button
                                          type="button"
                                          className={`btn btn-sm ${it.reimbursed ? "" : "btn-primary"}`}
                                          onClick={() => handleToggleItemReimburse(it.itemId, !it.reimbursed)}
                                        >
                                          {it.reimbursed ? "撤销报销" : "标记已报"}
                                        </button>
                                      )}
                                    </div>
                                  </div>
                                ))}
                              </div>
                            </div>
                          ))
                        )}
                      </section>

                      <section className="card stack">
                        <h2 className="card-title" style={{ margin: 0 }}>支出分类统计</h2>
                        {detail.categories.length === 0 ? (
                          <div className="empty-state" style={{ padding: "18px 0" }}>暂无支出</div>
                        ) : (
                          detail.categories.map((cat) => {
                            const pct = detail.summary.totalExpenseCents > 0
                              ? Math.round((cat.amountCents / detail.summary.totalExpenseCents) * 100)
                              : 0;
                            return (
                              <div key={cat.category}>
                                <div className="row-between" style={{ fontSize: 14 }}>
                                  <span>{cat.category} <span className="muted">({cat.count} 笔)</span></span>
                                  <strong style={{ fontVariantNumeric: "tabular-nums" }}>
                                    ¥{formatYuan(cat.amountCents)} <span className="muted">{pct}%</span>
                                  </strong>
                                </div>
                                <div className="bar-track">
                                  <div className="bar-fill" style={{ width: `${pct}%` }} />
                                </div>
                              </div>
                            );
                          })
                        )}
                      </section>
                    </>
                  )}
                </>
              )}

              {/* 分享 Tab（仅创建者/管理员可见） */}
              {tab === "share" && canEdit && (
                <>
                  <section className="card stack">
                    <h2 className="card-title" style={{ margin: 0 }}>分享链接</h2>

                    <div className="item-box">
                      <div className="grid-2">
                        <div className="field">
                          <label>有效期</label>
                          <select className="select" value={shareDays} onChange={(e) => setShareDays(Number(e.target.value))}>
                            <option value={7}>7 天</option>
                            <option value={30}>30 天</option>
                            <option value={90}>90 天</option>
                            <option value={0}>长期有效</option>
                          </select>
                        </div>
                        <div className="field">
                          <label>提取码（可留空）</label>
                          <input
                            className="input"
                            maxLength={12}
                            value={shareCode}
                            onChange={(e) => setShareCode(e.target.value)}
                          />
                        </div>
                      </div>
                      <div className="row-between wrap" style={{ marginTop: 4 }}>
                        <label className="row" style={{ fontSize: 13, cursor: "pointer" }}>
                          <input
                            type="checkbox"
                            checked={shareShowAtt}
                            onChange={(e) => setShareShowAtt(e.target.checked)}
                          />
                          允许查看小票凭证
                        </label>
                        <button type="button" className="btn btn-primary btn-sm" disabled={creatingShare} onClick={handleCreateShare}>
                          {creatingShare ? "生成中…" : "生成分享链接"}
                        </button>
                      </div>
                    </div>

                    {shares.length === 0 ? (
                      <div className="muted" style={{ textAlign: "center", padding: "10px 0" }}>暂无生效中的分享链接</div>
                    ) : (
                      shares.map((sh) => (
                        <div key={sh.id} className="item-box">
                          <div className="row-between wrap">
                            <div className="row wrap" style={{ gap: 6 }}>
                              <span className="chip chip-accent">已浏览 {sh.viewCount} 次</span>
                              {sh.code && <span className="chip chip-warn">提取码 {sh.code}</span>}
                              <span className="chip">
                                {sh.expiresAt ? `至 ${sh.expiresAt.slice(0, 10)}` : "长期有效"}
                              </span>
                              {!sh.showAttachments && <span className="chip">隐藏凭证</span>}
                            </div>
                            <div className="row" style={{ gap: 6 }}>
                              <button type="button" className="btn btn-sm btn-primary" onClick={() => copyShareText(sh)}>
                                复制链接
                              </button>
                              <a className="btn btn-sm" href={shareUrl(sh.token)} target="_blank" rel="noreferrer">
                                预览
                              </a>
                              <button type="button" className="btn btn-sm btn-danger" onClick={() => handleRevokeShare(sh.id)}>
                                撤销
                              </button>
                            </div>
                          </div>
                        </div>
                      ))
                    )}
                  </section>

                  {activeTerm && (
                    <section className="card stack">
                      <h2 className="card-title" style={{ margin: 0 }}>导出与文本账单</h2>
                      <div className="row wrap">
                        <button type="button" className="btn" onClick={handleCopyWechat}>
                          复制微信群文本账单
                        </button>
                        <a className="btn" href={exportCsvUrl(activeTerm.id)}>
                          导出 CSV（Excel）
                        </a>
                      </div>
                    </section>
                  )}
                </>
              )}

              {/* 设置 Tab */}
              {tab === "settings" && (
                <>
                  {/* Class Members */}
                  <section className="card stack">
                    <div className="row-between">
                      <div className="row" style={{ gap: 8 }}>
                        <h2 className="card-title" style={{ margin: 0 }}>班级成员</h2>
                        <span className="chip">{members.length} 人</span>
                      </div>
                      {isOwner && !contactsDegraded && (
                        <button type="button" className="btn btn-primary btn-sm" onClick={() => setShowAddMembers(true)}>
                          + 添加成员
                        </button>
                      )}
                    </div>

                    <div className="stack" style={{ gap: 8 }}>
                      {members.map((m) => (
                        <div key={m.userId} className="item-box">
                          <div className="row-between wrap">
                            <div className="row" style={{ gap: 8 }}>
                              <strong>{m.displayName}</strong>
                              <span className={`chip ${m.role === "owner" ? "chip-accent" : m.role === "admin" ? "chip-success" : ""}`}>
                                {ROLE_LABELS[m.role] || m.role}
                              </span>
                            </div>
                            {isOwner && m.role !== "owner" && (
                              <div className="row" style={{ gap: 6 }}>
                                <button type="button" className="btn btn-sm" onClick={() => handleToggleAdmin(m)}>
                                  {m.role === "admin" ? "取消管理员" : "设为管理员"}
                                </button>
                                <button type="button" className="btn btn-sm btn-danger" onClick={() => handleRemoveMember(m)}>
                                  移出
                                </button>
                              </div>
                            )}
                          </div>
                        </div>
                      ))}
                    </div>
                  </section>

                  {/* Category Tags */}
                  {canEdit && (
                    <section className="card stack">
                      <h2 className="card-title" style={{ margin: 0 }}>班级分类标签</h2>

                      <div className="field">
                        <label>支出分类</label>
                        <div className="row wrap" style={{ gap: 6 }}>
                          {activeClass.expenseCategories.map((c) => (
                            <span key={c} className="chip">
                              {c}
                              {activeClass.expenseCategories.length > 1 && (
                                <button
                                  type="button"
                                  style={{ border: 0, background: "transparent", cursor: "pointer", color: "inherit", padding: 0 }}
                                  onClick={() => handleRemoveCategory("expense", c)}
                                >
                                  ×
                                </button>
                              )}
                            </span>
                          ))}
                        </div>
                        <div className="row" style={{ marginTop: 4 }}>
                          <input
                            className="input"
                            style={{ flex: 1 }}
                            value={newExpCat}
                            onChange={(e) => setNewExpCat(e.target.value)}
                            placeholder="新增支出分类"
                          />
                          <button
                            type="button"
                            className="btn btn-sm btn-primary"
                            disabled={!newExpCat.trim()}
                            onClick={() => handleAddCategory("expense")}
                          >
                            添加
                          </button>
                        </div>
                      </div>

                      <div className="field">
                        <label>收入分类</label>
                        <div className="row wrap" style={{ gap: 6 }}>
                          {activeClass.incomeCategories.map((c) => (
                            <span key={c} className="chip">
                              {c}
                              {activeClass.incomeCategories.length > 1 && (
                                <button
                                  type="button"
                                  style={{ border: 0, background: "transparent", cursor: "pointer", color: "inherit", padding: 0 }}
                                  onClick={() => handleRemoveCategory("income", c)}
                                >
                                  ×
                                </button>
                              )}
                            </span>
                          ))}
                        </div>
                        <div className="row" style={{ marginTop: 4 }}>
                          <input
                            className="input"
                            style={{ flex: 1 }}
                            value={newIncCat}
                            onChange={(e) => setNewIncCat(e.target.value)}
                            placeholder="新增收入分类"
                          />
                          <button
                            type="button"
                            className="btn btn-sm btn-primary"
                            disabled={!newIncCat.trim()}
                            onClick={() => handleAddCategory("income")}
                          >
                            添加
                          </button>
                        </div>
                      </div>
                    </section>
                  )}

                  {/* Class & Term Management */}
                  <section className="card stack">
                    <h2 className="card-title" style={{ margin: 0 }}>班级与学期管理</h2>
                    <div className="row wrap">
                      {canEdit && activeTerm && (
                        <button
                          type="button"
                          className="btn"
                          onClick={() => setTermModal({ classInfo: activeClass, editing: activeTerm })}
                        >
                          编辑当前学期
                        </button>
                      )}
                      {isOwner && activeTerm && activeClass.terms.length > 1 && (
                        <button type="button" className="btn btn-danger" onClick={handleDeleteTerm}>
                          删除当前学期
                        </button>
                      )}
                      {isOwner ? (
                        <button type="button" className="btn btn-danger" onClick={handleDeleteClass}>
                          解散当前班级
                        </button>
                      ) : (
                        <button type="button" className="btn btn-danger" onClick={handleLeaveClass}>
                          退出当前班级
                        </button>
                      )}
                    </div>
                  </section>
                </>
              )}
            </div>
          )
        )}
      </main>

      {viewingEntry && (
        <EntryDetailModal
          entry={viewingEntry}
          canEdit={canEdit}
          attachmentUrlOf={attachmentUrl}
          onPreviewImage={(src) => setLightboxSrc(src)}
          onEdit={() => {
            const target = viewingEntry;
            setViewingEntry(null);
            setEntryModal({ kind: target.kind, editing: target });
          }}
          onClose={() => setViewingEntry(null)}
        />
      )}

      {classModal && (
        <ClassModal
          editing={classModal.mode === "edit" ? classModal.cls : null}
          onClose={() => setClassModal(null)}
          onSaved={async (saved, isNew) => {
            setClassModal(null);
            await refreshAll(saved.id);
            if (isNew) {
              // 创建班级后必须立即设置年级/学期
              setTermModal({ classInfo: saved, requiredFirst: true });
            } else {
              showToast("已保存");
            }
          }}
        />
      )}

      {termModal && (
        <TermModal
          classInfo={termModal.classInfo}
          editing={termModal.editing}
          carryFrom={termModal.carryFrom}
          suggestedGrade={termModal.suggestedGrade}
          suggestedSemester={termModal.suggestedSemester}
          requiredFirst={termModal.requiredFirst}
          onClose={() => setTermModal(null)}
          onSaved={async (savedTerm) => {
            setTermModal(null);
            await refreshAll(savedTerm.classId, savedTerm.id);
            showToast("已保存");
          }}
        />
      )}

      {entryModal && activeClass && activeTermId && (
        <EntryModal
          classInfo={activeClass}
          termId={activeTermId}
          initialKind={entryModal.kind}
          editing={entryModal.editing}
          onClose={() => setEntryModal(null)}
          onCategoriesUpdated={async () => {
            await refreshAll(activeClassId, activeTermId);
          }}
          onSaved={async () => {
            setEntryModal(null);
            await refreshAll(activeClassId, activeTermId);
            showToast("已保存");
          }}
        />
      )}

      {showAddMembers && (
        <AddMembersModal
          contacts={availableContacts}
          onClose={() => setShowAddMembers(false)}
          onConfirm={handleConfirmAddMembers}
        />
      )}

      {showAuditLogs && detail && (
        <div className="modal-backdrop" onClick={() => setShowAuditLogs(false)}>
          <div className="modal" onClick={(e) => e.stopPropagation()}>
            <div className="row-between" style={{ marginBottom: 14 }}>
              <h3 style={{ margin: 0, fontSize: 18 }}>操作记录</h3>
              <button type="button" className="btn btn-sm" onClick={() => setShowAuditLogs(false)}>关闭</button>
            </div>
            <AuditLogList logs={detail.auditLogs} />
          </div>
        </div>
      )}

      <Lightbox src={lightboxSrc} onClose={() => setLightboxSrc(null)} />
    </div>
  );
}
