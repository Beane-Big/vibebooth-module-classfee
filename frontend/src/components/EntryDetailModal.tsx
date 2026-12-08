import { formatItemCalc, formatYuan } from "../format";
import type { Entry } from "../types";

interface Props {
  entry: Entry;
  canEdit?: boolean;
  showAttachments?: boolean;
  attachmentUrlOf: (id: string) => string;
  onPreviewImage: (src: string) => void;
  onEdit?: () => void;
  onClose: () => void;
}

export function EntryDetailModal({
  entry,
  canEdit,
  showAttachments = true,
  attachmentUrlOf,
  onPreviewImage,
  onEdit,
  onClose,
}: Props) {
  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal" onClick={(e) => e.stopPropagation()}>
        <div className="row-between" style={{ marginBottom: 14 }}>
          <h3 style={{ margin: 0, fontSize: 18 }}>账单详情</h3>
          <div className="row" style={{ gap: 6 }}>
            {canEdit && onEdit && (
              <button type="button" className="btn btn-sm btn-primary" onClick={onEdit}>
                编辑
              </button>
            )}
            <button type="button" className="btn btn-sm" onClick={onClose}>
              关闭
            </button>
          </div>
        </div>

        <div className="stack">
          <div className="row-between wrap">
            <div className="row wrap" style={{ gap: 6 }}>
              <span className={`chip ${entry.kind === "income" ? "chip-success" : "chip-accent"}`}>
                {entry.kind === "income" ? "收入 / 收班费" : "支出 / 活动"}
              </span>
              {entry.category && <span className="chip">{entry.category}</span>}
            </div>
            <strong
              style={{ fontSize: 20, fontVariantNumeric: "tabular-nums" }}
              className={entry.kind === "income" ? "num-income" : ""}
            >
              {entry.kind === "income" ? "+" : "-"}¥{formatYuan(entry.totalCents)}
            </strong>
          </div>

          <div className="grid-2">
            <div className="item-box" style={{ gap: 4 }}>
              <span className="muted" style={{ fontSize: 12 }}>
                {entry.kind === "income" ? "收入名称" : "活动 / 支出名称"}
              </span>
              <strong style={{ fontSize: 15 }}>{entry.title}</strong>
            </div>
            <div className="item-box" style={{ gap: 4 }}>
              <span className="muted" style={{ fontSize: 12 }}>日期</span>
              <strong style={{ fontSize: 15 }}>{entry.occurredOn}</strong>
            </div>
          </div>

          <div className="stack" style={{ gap: 8 }}>
            <span style={{ fontSize: 13, fontWeight: 600, color: "var(--muted)" }}>
              明细项（{entry.items.length}）
            </span>
            {entry.items.map((it, idx) => {
              const calc = formatItemCalc(it);
              const qty = it.quantity > 0 ? it.quantity : 1;
              const unitCents = it.unitPriceCents > 0 ? it.unitPriceCents : Math.round(it.amountCents / qty);
              return (
                <div key={it.id} className="item-box" style={{ gap: 6 }}>
                  <div className="row-between wrap">
                    <strong style={{ fontSize: 14 }}>
                      {entry.items.length > 1 ? `${idx + 1}. ` : ""}
                      {it.title}
                    </strong>
                    <strong style={{ fontVariantNumeric: "tabular-nums" }}>¥{formatYuan(it.amountCents)}</strong>
                  </div>
                  <div className="row-between wrap" style={{ fontSize: 12 }}>
                    <span className="muted">
                      {calc ? calc : `数量 ${qty} · 单价 ¥${formatYuan(unitCents)}`}
                    </span>
                    {it.payer && (
                      <span className={`chip ${it.reimbursed ? "chip-success" : "chip-warn"}`}>
                        {it.payer} · {it.reimbursed ? "已报销" : "待报销"}
                      </span>
                    )}
                  </div>
                  {it.note && <div className="muted" style={{ fontSize: 12 }}>{it.note}</div>}
                </div>
              );
            })}
          </div>

          {entry.note && (
            <div className="item-box" style={{ gap: 4 }}>
              <span className="muted" style={{ fontSize: 12 }}>备注</span>
              <div style={{ fontSize: 14 }}>{entry.note}</div>
            </div>
          )}

          {showAttachments && entry.attachments.length > 0 && (
            <div className="field">
              <label>小票 / 凭证图片</label>
              <div className="thumbs" style={{ marginTop: 2 }}>
                {entry.attachments.map((att) => (
                  <img
                    key={att.id}
                    className="thumb"
                    src={attachmentUrlOf(att.id)}
                    alt={att.filename}
                    onClick={() => onPreviewImage(attachmentUrlOf(att.id))}
                  />
                ))}
              </div>
            </div>
          )}

          <div className="entry-footer" style={{ marginTop: 4 }}>
            <span className="running-bal">班费剩余：¥{formatYuan(entry.runningBalanceCents)}</span>
          </div>
        </div>
      </div>
    </div>
  );
}
