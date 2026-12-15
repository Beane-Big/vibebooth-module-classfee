import { formatYuan, formatYuanPlain } from "../format";
import { useBodyScrollLock } from "../hooks/useBodyScrollLock";
import type { Entry } from "../types";

interface Props {
  entry: Entry;
  canEdit?: boolean;
  showAttachments?: boolean;
  getAttachmentUrl: (id: string) => string;
  onPreviewImage: (url: string) => void;
  onEdit?: () => void;
  onDelete?: () => void;
  onClose: () => void;
}

export function EntryDetailModal({
  entry,
  canEdit,
  showAttachments = true,
  getAttachmentUrl,
  onPreviewImage,
  onEdit,
  onDelete,
  onClose,
}: Props) {
  useBodyScrollLock(true);
  return (
    <div className="modal-backdrop is-sheet" onClick={onClose}>
      <div className="modal is-sheet" onClick={(e) => e.stopPropagation()}>
        <header className="sheet-header">
          <div className="row" style={{ gap: 8 }}>
            <h3 style={{ margin: 0, fontSize: 18 }}>账单详情</h3>
            <span className={`chip ${entry.kind === "income" ? "chip-success" : "chip-accent"}`}>
              {entry.kind === "income" ? "收入" : "支出"}
            </span>
          </div>
          <button type="button" className="btn btn-sm" onClick={onClose}>关闭</button>
        </header>

        <div className="sheet-body">
          <div className="stack">
            <div className="row-between">
              <strong style={{ fontSize: 18 }}>{entry.title}</strong>
              <strong
                style={{ fontSize: 22, fontVariantNumeric: "tabular-nums" }}
                className={entry.kind === "income" ? "num-income" : ""}
              >
                {entry.kind === "income" ? "+" : "-"}¥{formatYuan(entry.totalCents)}
              </strong>
            </div>

            <div className="grid-2">
              <div className="item-box" style={{ gap: 4 }}>
                <span className="muted" style={{ fontSize: 12 }}>日期</span>
                <strong style={{ fontSize: 14 }}>{entry.occurredOn}</strong>
              </div>
              <div className="item-box" style={{ gap: 4 }}>
                <span className="muted" style={{ fontSize: 12 }}>分类</span>
                <strong style={{ fontSize: 14 }}>{entry.category || "未分类"}</strong>
              </div>
            </div>

            <div className="stack" style={{ gap: 8 }}>
              <span style={{ fontSize: 13, fontWeight: 600, color: "var(--muted)" }}>明细项</span>
              {entry.items.map((it, idx) => (
                <div key={it.id} className="item-box">
                  <div className="row-between wrap">
                    <strong>{entry.items.length > 1 ? `${idx + 1}. ${it.title}` : it.title}</strong>
                    <strong style={{ fontVariantNumeric: "tabular-nums" }}>¥{formatYuan(it.amountCents)}</strong>
                  </div>
                  <div className="row-between wrap" style={{ fontSize: 13 }}>
                    <span className="muted">
                      数量：{it.quantity} × 单价：¥{formatYuanPlain(it.unitPriceCents)}
                    </span>
                    {it.payer && (
                      <span className={`chip ${it.reimbursed ? "chip-success" : "chip-warn"}`}>
                        {it.payer} · {it.reimbursed ? "已报销" : "待报销"}
                      </span>
                    )}
                  </div>
                  {it.note && <div className="muted">{it.note}</div>}
                </div>
              ))}
            </div>

            {entry.note && (
              <div className="item-box" style={{ gap: 4 }}>
                <span className="muted" style={{ fontSize: 12 }}>备注</span>
                <div style={{ fontSize: 14 }}>{entry.note}</div>
              </div>
            )}

            {showAttachments && entry.attachments.length > 0 && (
              <div className="stack" style={{ gap: 6 }}>
                <span style={{ fontSize: 13, fontWeight: 600, color: "var(--muted)" }}>小票 / 凭证</span>
                <div className="thumbs" style={{ marginTop: 0 }}>
                  {entry.attachments.map((att) => (
                    <img
                      key={att.id}
                      className="thumb"
                      src={getAttachmentUrl(att.id)}
                      alt={att.filename}
                      onClick={() => onPreviewImage(getAttachmentUrl(att.id))}
                    />
                  ))}
                </div>
              </div>
            )}

            <div className="row-between" style={{ paddingTop: 6 }}>
              <span className={`running-bal ${entry.runningBalanceCents < 0 ? "is-neg" : ""}`}>
                班费剩余：¥{formatYuan(entry.runningBalanceCents)}
              </span>
            </div>
          </div>
        </div>

        {canEdit && (onEdit || onDelete) && (
          <footer className="sheet-footer">
            {onDelete ? (
              <button type="button" className="btn btn-danger" onClick={onDelete}>
                删除
              </button>
            ) : (
              <span />
            )}
            {onEdit && (
              <button type="button" className="btn btn-primary" style={{ flex: 1 }} onClick={onEdit}>
                编辑此记录
              </button>
            )}
          </footer>
        )}
      </div>
    </div>
  );
}
