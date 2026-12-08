import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { AuditLogList } from "../components/AuditLogList";
import { EntryDetailModal } from "../components/EntryDetailModal";
import { Lightbox } from "../components/Lightbox";
import { formatClassTermName, formatItemCalc, formatTermLabel, formatYuan } from "../format";
import type { Entry, PublicShareData } from "../types";
import { extractShareToken, fetchPublicShare, publicAttachmentUrl, unlockPublicShare } from "./api";

export function ShareApp() {
  const token = useMemo(() => extractShareToken(), []);
  const [data, setData] = useState<PublicShareData | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [code, setCode] = useState("");
  const [unlockErr, setUnlockErr] = useState("");
  const [unlocking, setUnlocking] = useState(false);
  const [viewTab, setViewTab] = useState<"entries" | "logs">("entries");
  const [kindFilter, setKindFilter] = useState<"all" | "expense" | "income">("all");
  const [descOrder, setDescOrder] = useState(true);
  const [viewingEntry, setViewingEntry] = useState<Entry | null>(null);
  const [lightboxSrc, setLightboxSrc] = useState<string | null>(null);

  const load = useCallback(
    async (termId?: string) => {
      if (!token) {
        setError("公示链接无效");
        setLoading(false);
        return;
      }
      try {
        const res = await fetchPublicShare(token, termId);
        setData(res);
        const title = res.activeTerm
          ? formatClassTermName(res.className, res.activeTerm.grade, res.activeTerm.semester)
          : res.className;
        document.title = `${title} 班费公示`;
      } catch (err) {
        setError(err instanceof Error ? err.message : "加载失败");
      } finally {
        setLoading(false);
      }
    },
    [token],
  );

  useEffect(() => {
    load();
  }, [load]);

  async function handleUnlock(e: FormEvent) {
    e.preventDefault();
    setUnlockErr("");
    setUnlocking(true);
    try {
      await unlockPublicShare(token, code.trim());
      await load();
    } catch (err) {
      setUnlockErr(err instanceof Error ? err.message : "提取码不正确");
    } finally {
      setUnlocking(false);
    }
  }

  const entries = useMemo(() => {
    const list = (data?.entries ?? []).filter((e) => kindFilter === "all" || e.kind === kindFilter);
    return descOrder ? [...list].reverse() : list;
  }, [data, kindFilter, descOrder]);

  const auditLogs = data?.auditLogs ?? [];
  const terms = data?.terms ?? [];
  const activeTerm = data?.activeTerm;
  const displayTitle = data
    ? activeTerm
      ? formatClassTermName(data.className, activeTerm.grade, activeTerm.semester)
      : data.className
    : "";

  return (
    <div className="app">
      <div className="backdrop" />
      <main className="content" style={{ paddingTop: 22 }}>
        {loading ? (
          <div className="card empty-state">加载中…</div>
        ) : error || !data ? (
          <div className="card empty-state">{error || "公示链接已失效"}</div>
        ) : !data.unlocked ? (
          <div className="card stack" style={{ maxWidth: 420, margin: "48px auto" }}>
            <div className="row-between">
              <h1 style={{ margin: 0, fontSize: 20 }}>{data.className}</h1>
              <span className="chip chip-accent">班费公示</span>
            </div>
            <form className="stack" onSubmit={handleUnlock}>
              {unlockErr && <div className="error-box">{unlockErr}</div>}
              <div className="field">
                <label>提取码</label>
                <input
                  className="input"
                  value={code}
                  onChange={(e) => setCode(e.target.value)}
                  autoFocus
                  required
                />
              </div>
              <button type="submit" className="btn btn-primary" disabled={unlocking || !code.trim()}>
                {unlocking ? "验证中…" : "查看班费明细"}
              </button>
            </form>
          </div>
        ) : (
          <div className="stack">
            {/* Term switcher when class has multiple terms */}
            {terms.length > 1 && (
              <div className="row wrap" style={{ gap: 8 }}>
                {terms.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    className={`btn btn-sm ${t.id === activeTerm?.id ? "btn-primary" : ""}`}
                    onClick={() => load(t.id)}
                  >
                    {formatTermLabel(t)}
                  </button>
                ))}
              </div>
            )}

            {/* Header + Summary */}
            <section className="card">
              <div className="row-between wrap" style={{ marginBottom: 8 }}>
                <div className="row wrap" style={{ gap: 8 }}>
                  <h1 style={{ margin: 0, fontSize: 20 }}>{displayTitle}</h1>
                  {data.studentCount > 0 && <span className="chip">{data.studentCount} 人</span>}
                </div>
                <span className="chip chip-accent">班费公示</span>
              </div>

              {data.summary ? (
                <>
                  <div className="muted">当前班费剩余</div>
                  <div className={`hero-balance ${data.summary.balanceCents < 0 ? "num-danger" : ""}`}>
                    ¥{formatYuan(data.summary.balanceCents)}
                  </div>
                  <div className="stat-grid">
                    <div className="stat-cell">
                      <div className="stat-label">总收入</div>
                      <div className="stat-val num-income">+¥{formatYuan(data.summary.totalIncomeCents)}</div>
                    </div>
                    <div className="stat-cell">
                      <div className="stat-label">总支出</div>
                      <div className="stat-val num-expense">-¥{formatYuan(data.summary.totalExpenseCents)}</div>
                    </div>
                    <div className="stat-cell">
                      <div className="stat-label">记录笔数</div>
                      <div className="stat-val">{data.summary.entryCount} 笔</div>
                    </div>
                  </div>
                </>
              ) : (
                <div className="empty-state" style={{ padding: "18px 0" }}>暂无学期账单</div>
              )}
            </section>

            {activeTerm && (
              <>
                {/* Primary view tab: 账单明细 | 操作记录 */}
                <div className="row-between wrap">
                  <div className="seg">
                    <button type="button" className={viewTab === "entries" ? "active" : ""} onClick={() => setViewTab("entries")}>
                      账单明细
                    </button>
                    <button type="button" className={viewTab === "logs" ? "active" : ""} onClick={() => setViewTab("logs")}>
                      操作记录 ({auditLogs.length})
                    </button>
                  </div>

                  {viewTab === "entries" && (
                    <button type="button" className="btn btn-sm" onClick={() => setDescOrder((v) => !v)}>
                      {descOrder ? "最新在前" : "按时间正序"}
                    </button>
                  )}
                </div>

                {viewTab === "entries" ? (
                  <>
                    <div className="row">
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
                    </div>

                    {entries.length === 0 ? (
                      <div className="card empty-state">暂无记录</div>
                    ) : (
                      entries.map((entry) => (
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
                                      {it.payer && <span className="chip">{it.payer}垫付</span>}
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

                          {data.showAttachments && entry.attachments.length > 0 && (
                            <div className="thumbs" onClick={(e) => e.stopPropagation()}>
                              {entry.attachments.map((att) => (
                                <img
                                  key={att.id}
                                  className="thumb"
                                  src={publicAttachmentUrl(token, att.id)}
                                  alt={att.filename}
                                  loading="lazy"
                                  onClick={() => setLightboxSrc(publicAttachmentUrl(token, att.id))}
                                />
                              ))}
                            </div>
                          )}

                          <div className="entry-footer">
                            <span className="running-bal">班费剩余：¥{formatYuan(entry.runningBalanceCents)}</span>
                          </div>
                        </article>
                      ))
                    )}

                    {data.categories && data.categories.length > 0 && data.summary && (
                      <section className="card stack">
                        <h2 className="card-title" style={{ margin: 0 }}>支出分类汇总</h2>
                        {data.categories.map((cat) => {
                          const pct = data.summary!.totalExpenseCents > 0
                            ? Math.round((cat.amountCents / data.summary!.totalExpenseCents) * 100)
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
                        })}
                      </section>
                    )}
                  </>
                ) : (
                  <section className="card stack">
                    <h2 className="card-title" style={{ margin: 0 }}>账单操作记录（不可删除）</h2>
                    <AuditLogList logs={auditLogs} />
                  </section>
                )}
              </>
            )}

            {/* Subtle footer guide */}
            <footer
              style={{
                textAlign: "center",
                fontSize: 12,
                color: "var(--muted)",
                opacity: 0.72,
                padding: "14px 8px 6px",
              }}
            >
              前往{" "}
              <a
                href="https://myapps.vibebooth.cn"
                target="_blank"
                rel="noreferrer"
                style={{ color: "inherit", textDecoration: "underline" }}
              >
                myapps.vibebooth.cn
              </a>{" "}
              注册后可加入班级同步查看
            </footer>
          </div>
        )}
      </main>

      {viewingEntry && data && (
        <EntryDetailModal
          entry={viewingEntry}
          canEdit={false}
          showAttachments={data.showAttachments}
          attachmentUrlOf={(id) => publicAttachmentUrl(token, id)}
          onPreviewImage={(src) => setLightboxSrc(src)}
          onClose={() => setViewingEntry(null)}
        />
      )}

      <Lightbox src={lightboxSrc} onClose={() => setLightboxSrc(null)} />
    </div>
  );
}
