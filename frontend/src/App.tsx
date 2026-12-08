import { useCallback, useEffect, useMemo, useState } from "react";
import { EntryModal } from "./components/EntryModal";
import { LedgerModal } from "./components/LedgerModal";
import { Lightbox } from "./components/Lightbox";
import { Nav, type TabId } from "./components/Nav";
import { formatWechatReport, formatYuan } from "./format";
import {
  attachmentUrl,
  createShare,
  deleteEntry,
  deleteLedger,
  exportCsvUrl,
  getLedgerDetail,
  listLedgers,
  listShares,
  reimbursePayer,
  revokeShare,
  setItemReimbursed,
} from "./platform";
import type { Entry, Ledger, LedgerDetail, LedgerWithSummary, ShareLink } from "./types";

const LAST_LEDGER_KEY = "classfee_last_ledger";

export function App() {
  const [tab, setTab] = useState<TabId>("timeline");
  const [ledgers, setLedgers] = useState<LedgerWithSummary[]>([]);
  const [activeId, setActiveId] = useState<string>("");
  const [detail, setDetail] = useState<LedgerDetail | null>(null);
  const [shares, setShares] = useState<ShareLink[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [toast, setToast] = useState("");

  // Filters
  const [kindFilter, setKindFilter] = useState<"all" | "expense" | "income">("all");
  const [descOrder, setDescOrder] = useState(true);

  // Modals
  const [ledgerModal, setLedgerModal] = useState<{ mode: "create" | "edit" | "carry"; ledger?: Ledger | null; carryFrom?: LedgerWithSummary | null } | null>(null);
  const [entryModal, setEntryModal] = useState<{ kind: "income" | "expense"; editing?: Entry | null } | null>(null);
  const [lightboxSrc, setLightboxSrc] = useState<string | null>(null);

  // Share form
  const [shareCode, setShareCode] = useState("");
  const [shareDays, setShareDays] = useState(30);
  const [shareShowAtt, setShareShowAtt] = useState(true);
  const [creatingShare, setCreatingShare] = useState(false);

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
      return;
    }
    const [d, sh] = await Promise.all([getLedgerDetail(id), listShares(id)]);
    setDetail(d);
    setShares(sh.shares);
  }, []);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    refreshLedgers()
      .then((id) => (alive && id ? refreshDetail(id) : undefined))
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

  const displayedEntries = useMemo(() => {
    if (!detail) return [];
    const list = detail.entries.filter((e) => kindFilter === "all" || e.kind === kindFilter);
    return descOrder ? [...list].reverse() : list;
  }, [detail, kindFilter, descOrder]);

  const pendingReimburseCount = useMemo(
    () => detail?.reimbursements.reduce((acc, r) => acc + r.pendingCount, 0) ?? 0,
    [detail],
  );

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
      showToast("已复制微信群账单");
    } catch {
      window.prompt("复制以下内容到微信群：", text);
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
    const title = detail ? (detail.ledger.term ? `${detail.ledger.name}（${detail.ledger.term}）` : detail.ledger.name) : "班费";
    const text = sh.code ? `${title}班费公示：${url}\n提取码：${sh.code}` : `${title}班费公示：${url}`;
    try {
      await navigator.clipboard.writeText(text);
      showToast("已复制公示链接");
    } catch {
      window.prompt("复制公示链接：", text);
    }
  }

  async function handleDeleteLedger() {
    if (!detail) return;
    if (!window.confirm(`确定删除账本「${detail.ledger.name}」及其所有流水和凭证？此操作不可恢复。`)) return;
    try {
      await deleteLedger(detail.ledger.id);
      const nextId = await refreshLedgers();
      await refreshDetail(nextId);
      setTab("timeline");
      showToast("账本已删除");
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
              + 新建班费账本
            </button>
          </div>
        ) : (
          <div className="stack">
            {/* Ledger Switcher */}
            <div className="ledger-bar">
              <div className="row">
                <select
                  className="ledger-select"
                  value={activeId}
                  onChange={(e) => handleSelectLedger(e.target.value)}
                  aria-label="切换账本"
                >
                  {ledgers.map((l) => (
                    <option key={l.id} value={l.id}>
                      {l.term ? `${l.name} · ${l.term}` : l.name}
                    </option>
                  ))}
                </select>
                {detail && detail.ledger.studentCount > 0 && (
                  <span className="chip">{detail.ledger.studentCount} 人</span>
                )}
              </div>
              <button type="button" className="btn btn-sm" onClick={() => setLedgerModal({ mode: "create" })}>
                + 新建账本
              </button>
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
                    <button type="button" className="btn btn-primary" onClick={() => setEntryModal({ kind: "expense" })}>
                      + 记支出
                    </button>
                    <button type="button" className="btn btn-success" onClick={() => setEntryModal({ kind: "income" })}>
                      + 记收入
                    </button>
                    <button type="button" className="btn" onClick={handleCopyWechat}>
                      复制群账单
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

                      {(entry.items.length > 1 || entry.items.some((it) => it.formula || it.payer)) && (
                        <div className="entry-items">
                          {entry.items.map((it) => (
                            <div key={it.id} className="entry-item-row">
                              <div className="row wrap" style={{ gap: 6 }}>
                                <span>{it.title}</span>
                                {it.formula && <span className="formula-tag">{it.formula}</span>}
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
                          ))}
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
                          {pr.pendingCents > 0 && (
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
                                <button
                                  type="button"
                                  className={`btn btn-sm ${it.reimbursed ? "" : "btn-primary"}`}
                                  onClick={() => handleToggleItemReimburse(it.itemId, !it.reimbursed)}
                                >
                                  {it.reimbursed ? "撤销报销" : "标记已报"}
                                </button>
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
                {/* Public Share */}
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
                  <h2 className="card-title" style={{ margin: 0 }}>账本管理</h2>
                  <div className="row wrap">
                    <button
                      type="button"
                      className="btn"
                      onClick={() => setLedgerModal({ mode: "edit", ledger: detail.ledger })}
                    >
                      编辑账本信息
                    </button>
                    {activeLedgerSummary && (
                      <button
                        type="button"
                        className="btn"
                        onClick={() => setLedgerModal({ mode: "carry", carryFrom: activeLedgerSummary })}
                      >
                        结转余额到新学期
                      </button>
                    )}
                    <button type="button" className="btn btn-danger" onClick={handleDeleteLedger}>
                      删除当前账本
                    </button>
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
          ledgerId={activeId}
          studentCount={detail.ledger.studentCount}
          initialKind={entryModal.kind}
          editing={entryModal.editing}
          onClose={() => setEntryModal(null)}
          onSaved={async () => {
            setEntryModal(null);
            await Promise.all([refreshLedgers(activeId), refreshDetail(activeId)]);
            showToast("已保存");
          }}
        />
      )}

      <Lightbox src={lightboxSrc} onClose={() => setLightboxSrc(null)} />
    </div>
  );
}
