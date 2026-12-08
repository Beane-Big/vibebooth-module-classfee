import { useCallback, useEffect, useMemo, useState } from "react";
import { AddMembersModal } from "./components/AddMembersModal";
import { AuditLogList } from "./components/AuditLogList";
import { EntryModal } from "./components/EntryModal";
import { LedgerModal } from "./components/LedgerModal";
import { Lightbox } from "./components/Lightbox";
import { Nav, type TabId } from "./components/Nav";
import { formatClassFullName, formatItemCalc, formatWechatReport, formatYuan } from "./format";
import {
  addMembers,
  attachmentUrl,
  createShare,
  deleteEntry,
  deleteLedger,
  exportCsvUrl,
  fetchContacts,
  getLedgerDetail,
  leaveLedger,
  listLedgers,
  listMembers,
  listShares,
  reimbursePayer,
  removeMember,
  revokeShare,
  setItemReimbursed,
  setMemberRole,
  updateCategories,
} from "./platform";
import type { ContactUser, Entry, Ledger, LedgerDetail, LedgerMember, LedgerWithSummary, ShareLink } from "./types";

const LAST_LEDGER_KEY = "classfee_last_ledger";

const ROLE_LABELS: Record<string, string> = {
  owner: "创建者",
  admin: "管理员",
  member: "同学家长",
};

export function App() {
  const [tab, setTab] = useState<TabId>("timeline");
  const [ledgers, setLedgers] = useState<LedgerWithSummary[]>([]);
  const [activeId, setActiveId] = useState<string>("");
  const [detail, setDetail] = useState<LedgerDetail | null>(null);
  const [shares, setShares] = useState<ShareLink[]>([]);
  const [members, setMembers] = useState<LedgerMember[]>([]);
  const [contacts, setContacts] = useState<ContactUser[]>([]);
  const [contactsDegraded, setContactsDegraded] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [toast, setToast] = useState("");

  // Filters
  const [kindFilter, setKindFilter] = useState<"all" | "expense" | "income">("all");
  const [descOrder, setDescOrder] = useState(true);

  // Modals
  const [ledgerModal, setLedgerModal] = useState<{ mode: "create" | "edit" | "carry"; ledger?: Ledger | null; carryFrom?: LedgerWithSummary | null } | null>(null);
  const [entryModal, setEntryModal] = useState<{ kind: "income" | "expense"; editing?: Entry | null } | null>(null);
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

  const refreshLedgers = useCallback(async (preferId?: string) => {
    const res = await listLedgers();
    setLedgers(res.ledgers);
    const saved = preferId || localStorage.getItem(LAST_LEDGER_KEY) || "";
    const picked = res.ledgers.find((l) => l.id === saved)?.id || res.ledgers[0]?.id || "";
    setActiveId(picked);
    if (picked) localStorage.setItem(LAST_LEDGER_KEY, picked);
    return picked;
  }, []);

  const refreshDetail = useCallback(async (id: string) => {
    if (!id) {
      setDetail(null);
      setShares([]);
      setMembers([]);
      return;
    }
    const [d, sh, mem] = await Promise.all([getLedgerDetail(id), listShares(id), listMembers(id)]);
    setDetail(d);
    setShares(sh.shares);
    setMembers(mem.members);
  }, []);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    Promise.all([
      refreshLedgers().then((id) => (alive && id ? refreshDetail(id) : undefined)),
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
  }, [refreshLedgers, refreshDetail]);

  const handleSelectLedger = async (id: string) => {
    setActiveId(id);
    localStorage.setItem(LAST_LEDGER_KEY, id);
    try {
      await refreshDetail(id);
    } catch (err) {
      setError(err instanceof Error ? err.message : "加载失败");
    }
  };

  const activeLedgerSummary = useMemo(
    () => ledgers.find((l) => l.id === activeId) ?? null,
    [ledgers, activeId],
  );

  const myRole = detail?.ledger.myRole ?? activeLedgerSummary?.myRole ?? "member";
  const isOwner = myRole === "owner";
  const canEdit = myRole === "owner" || myRole === "admin";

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
      await Promise.all([refreshLedgers(activeId), refreshDetail(activeId)]);
      showToast("已删除");
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除失败");
    }
  }

  async function handleToggleItemReimburse(itemId: string, reimbursed: boolean) {
    try {
      await setItemReimbursed(itemId, reimbursed);
      await Promise.all([refreshLedgers(activeId), refreshDetail(activeId)]);
      showToast(reimbursed ? "已标记报销" : "已恢复待报销");
    } catch (err) {
      setError(err instanceof Error ? err.message : "操作失败");
    }
  }

  async function handleReimburseAll(payer: string) {
    if (!activeId) return;
    try {
      await reimbursePayer(activeId, payer, true);
      await Promise.all([refreshLedgers(activeId), refreshDetail(activeId)]);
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
    if (!activeId) return;
    setCreatingShare(true);
    try {
      await createShare(activeId, {
        code: shareCode.trim(),
        expireDays: shareDays,
        showAttachments: shareShowAtt,
      });
      setShareCode("");
      await refreshDetail(activeId);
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
      await refreshDetail(activeId);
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
    const title = detail ? formatClassFullName(detail.ledger) : "班费";
    const text = sh.code ? `${title}班费公示：${url}\n提取码：${sh.code}` : `${title}班费公示：${url}`;
    try {
      await navigator.clipboard.writeText(text);
      showToast("已复制");
    } catch {
      window.prompt("复制公示链接：", text);
    }
  }

  async function handleAddCategory(kind: "expense" | "income") {
    if (!detail) return;
    const raw = (kind === "expense" ? newExpCat : newIncCat).trim();
    if (!raw) return;
    const nextExp = kind === "expense" ? [...detail.ledger.expenseCategories, raw] : detail.ledger.expenseCategories;
    const nextInc = kind === "income" ? [...detail.ledger.incomeCategories, raw] : detail.ledger.incomeCategories;
    try {
      await updateCategories(detail.ledger.id, { expenseCategories: nextExp, incomeCategories: nextInc });
      if (kind === "expense") setNewExpCat("");
      else setNewIncCat("");
      await refreshDetail(activeId);
      showToast("已添加分类");
    } catch (err) {
      setError(err instanceof Error ? err.message : "添加失败");
    }
  }

  async function handleRemoveCategory(kind: "expense" | "income", tag: string) {
    if (!detail) return;
    const cur = kind === "expense" ? detail.ledger.expenseCategories : detail.ledger.incomeCategories;
    if (cur.length <= 1) return;
    const nextExp = kind === "expense" ? cur.filter((c) => c !== tag) : detail.ledger.expenseCategories;
    const nextInc = kind === "income" ? cur.filter((c) => c !== tag) : detail.ledger.incomeCategories;
    try {
      await updateCategories(detail.ledger.id, { expenseCategories: nextExp, incomeCategories: nextInc });
      await refreshDetail(activeId);
    } catch (err) {
      setError(err instanceof Error ? err.message : "删除失败");
    }
  }

  async function handleConfirmAddMembers(selected: ContactUser[]) {
    if (!detail || selected.length === 0) return;
    try {
      await addMembers(
        detail.ledger.id,
        selected.map((c) => ({ userId: c.userId, displayName: c.displayName })),
      );
      setShowAddMembers(false);
      await refreshDetail(activeId);
      showToast(`已添加 ${selected.length} 位成员`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "添加成员失败");
    }
  }

  async function handleToggleAdmin(m: LedgerMember) {
    if (!detail) return;
    const nextRole = m.role === "admin" ? "member" : "admin";
    try {
      await setMemberRole(detail.ledger.id, m.userId, nextRole);
      await refreshDetail(activeId);
      showToast(nextRole === "admin" ? `已设 ${m.displayName} 为管理员` : `已取消 ${m.displayName} 的管理员`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "设置失败");
    }
  }

  async function handleRemoveMember(m: LedgerMember) {
    if (!detail) return;
    if (!window.confirm(`确定将「${m.displayName}」移出班级？`)) return;
    try {
      await removeMember(detail.ledger.id, m.userId);
      await refreshDetail(activeId);
      showToast("已移出班级");
    } catch (err) {
      setError(err instanceof Error ? err.message : "移出失败");
    }
  }

  async function handleLeaveLedger() {
    if (!detail) return;
    if (!window.confirm(`确定退出「${formatClassFullName(detail.ledger)}」？`)) return;
    try {
      await leaveLedger(detail.ledger.id);
      const nextId = await refreshLedgers();
      await refreshDetail(nextId);
      setTab("timeline");
      showToast("已退出班级");
    } catch (err) {
      setError(err instanceof Error ? err.message : "退出失败");
    }
  }

  async function handleDeleteLedger() {
    if (!detail) return;
    if (!window.confirm(`确定解散「${formatClassFullName(detail.ledger)}」并删除其所有流水和凭证？此操作不可恢复。`)) return;
    try {
      await deleteLedger(detail.ledger.id);
      const nextId = await refreshLedgers();
      await refreshDetail(nextId);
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

      {ledgers.length > 0 && <Nav tab={tab} pendingCount={pendingReimburseCount} onChange={setTab} />}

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
        ) : ledgers.length === 0 ? (
          <div className="card empty-state stack" style={{ alignItems: "center", padding: "48px 20px" }}>
            <h2 style={{ margin: 0, color: "var(--text)", fontSize: 20 }}>班费账本</h2>
            <button type="button" className="btn btn-primary" onClick={() => setLedgerModal({ mode: "create" })}>
              + 创建班级
            </button>
          </div>
        ) : (
          <div className="stack">
            {/* Top-left: 几年级哪个学期几班 + 切换班级 */}
            <div className="ledger-bar">
              <div className="row wrap" style={{ gap: 8 }}>
                {ledgers.length > 1 ? (
                  <select
                    className="ledger-select"
                    value={activeId}
                    onChange={(e) => handleSelectLedger(e.target.value)}
                    aria-label="切换班级"
                  >
                    {ledgers.map((l) => (
                      <option key={l.id} value={l.id}>
                        {formatClassFullName(l)}
                      </option>
                    ))}
                  </select>
                ) : (
                  detail && (
                    <h1 style={{ margin: 0, fontSize: 20, fontWeight: 800 }}>
                      {formatClassFullName(detail.ledger)}
                    </h1>
                  )
                )}
                {detail && detail.ledger.studentCount > 0 && (
                  <span className="chip">{detail.ledger.studentCount} 人</span>
                )}
                <span className={`chip ${isOwner ? "chip-accent" : myRole === "admin" ? "chip-success" : ""}`}>
                  {ROLE_LABELS[myRole] || "成员"}
                </span>
              </div>
              <div className="row" style={{ gap: 6 }}>
                {canEdit && activeLedgerSummary && (
                  <button
                    type="button"
                    className="btn btn-sm"
                    onClick={() => setLedgerModal({ mode: "carry", carryFrom: activeLedgerSummary })}
                  >
                    + 新增年级/学期
                  </button>
                )}
                <button type="button" className="btn btn-sm" onClick={() => setLedgerModal({ mode: "create" })}>
                  + 创建班级
                </button>
              </div>
            </div>

            {detail && tab === "timeline" && (
              <>
                {/* Hero Summary Card */}
                <section className="card">
                  <div className="row-between">
                    <span className="muted">班费剩余</span>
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
                    <button type="button" className="btn" onClick={handleCopyWechat}>
                      复制群账单
                    </button>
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
                    <article key={entry.id} className="card entry-card">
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

                      {(entry.items.length > 1 || entry.items.some((it) => formatItemCalc(it) || it.payer)) && (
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
                        <div className="thumbs">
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
                          <div className="row" style={{ gap: 6 }}>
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
                {/* Reimbursements */}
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

                {/* Category Breakdown */}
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

            {detail && tab === "share" && (
              <>
                {/* Public Share (Owner & Admin) */}
                {canEdit && (
                  <section className="card stack">
                    <h2 className="card-title" style={{ margin: 0 }}>微信群免登录公示</h2>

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
                          {creatingShare ? "生成中…" : "生成公示链接"}
                        </button>
                      </div>
                    </div>

                    {shares.length === 0 ? (
                      <div className="muted" style={{ textAlign: "center", padding: "10px 0" }}>暂无生效中的公示链接</div>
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
                )}

                {/* Class Members (WeChat-style multi-select add) */}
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

                {/* Category Tags (Owner & Admin) */}
                {canEdit && (
                  <section className="card stack">
                    <h2 className="card-title" style={{ margin: 0 }}>班级分类标签</h2>

                    <div className="field">
                      <label>支出分类</label>
                      <div className="row wrap" style={{ gap: 6 }}>
                        {detail.ledger.expenseCategories.map((c) => (
                          <span key={c} className="chip">
                            {c}
                            {detail.ledger.expenseCategories.length > 1 && (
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
                        {detail.ledger.incomeCategories.map((c) => (
                          <span key={c} className="chip">
                            {c}
                            {detail.ledger.incomeCategories.length > 1 && (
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

                {/* Export */}
                <section className="card stack">
                  <h2 className="card-title" style={{ margin: 0 }}>导出与文本账单</h2>
                  <div className="row wrap">
                    <button type="button" className="btn" onClick={handleCopyWechat}>
                      复制微信群文本账单
                    </button>
                    <a className="btn" href={exportCsvUrl(detail.ledger.id)}>
                      导出 CSV（Excel）
                    </a>
                  </div>
                </section>

                {/* Ledger Settings */}
                <section className="card stack">
                  <h2 className="card-title" style={{ margin: 0 }}>班级管理</h2>
                  <div className="row wrap">
                    {isOwner && (
                      <button
                        type="button"
                        className="btn"
                        onClick={() => setLedgerModal({ mode: "edit", ledger: detail.ledger })}
                      >
                        编辑班级 / 年级学期
                      </button>
                    )}
                    {canEdit && activeLedgerSummary && (
                      <button
                        type="button"
                        className="btn"
                        onClick={() => setLedgerModal({ mode: "carry", carryFrom: activeLedgerSummary })}
                      >
                        新增年级 / 学期
                      </button>
                    )}
                    {isOwner ? (
                      <button type="button" className="btn btn-danger" onClick={handleDeleteLedger}>
                        解散当前班级
                      </button>
                    ) : (
                      <button type="button" className="btn btn-danger" onClick={handleLeaveLedger}>
                        退出当前班级
                      </button>
                    )}
                  </div>
                </section>
              </>
            )}
          </div>
        )}
      </main>

      {ledgerModal && (
        <LedgerModal
          editing={ledgerModal.mode === "edit" ? ledgerModal.ledger : null}
          carryFrom={ledgerModal.mode === "carry" ? ledgerModal.carryFrom : null}
          onClose={() => setLedgerModal(null)}
          onSaved={async (saved) => {
            setLedgerModal(null);
            await refreshLedgers(saved.id);
            await refreshDetail(saved.id);
            showToast("已保存");
          }}
        />
      )}

      {entryModal && activeId && detail && (
        <EntryModal
          ledger={detail.ledger}
          initialKind={entryModal.kind}
          editing={entryModal.editing}
          onClose={() => setEntryModal(null)}
          onCategoriesUpdated={(updated) => {
            setDetail((prev) => (prev ? { ...prev, ledger: { ...prev.ledger, expenseCategories: updated.expenseCategories, incomeCategories: updated.incomeCategories } } : prev));
          }}
          onSaved={async () => {
            setEntryModal(null);
            await Promise.all([refreshLedgers(activeId), refreshDetail(activeId)]);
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
