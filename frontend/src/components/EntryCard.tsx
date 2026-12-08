import { formatItemCalc, formatYuan } from "../format";
import type { Entry } from "../types";

interface Props {
  entry: Entry;
  canEdit?: boolean;
  showAttachments?: boolean;
  getAttachmentUrl: (id: string) => string;
  onView: () => void;
  onPreviewImage: (url: string) => void;
  onEdit?: () => void;
  onDelete?: () => void;
}

export function EntryCard({
  entry,
  canEdit,
  showAttachments = true,
  getAttachmentUrl,
  onView,
  onPreviewImage,
  onEdit,
  onDelete,
}: Props) {
  return (
    <article
      className="card entry-card"
      style={{ cursor: "pointer" }}
      onClick={onView}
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

      {showAttachments && entry.attachments.length > 0 && (
        <div className="thumbs" onClick={(e) => e.stopPropagation()}>
          {entry.attachments.map((att) => (
            <img
              key={att.id}
              className="thumb"
              src={getAttachmentUrl(att.id)}
              alt={att.filename}
              loading="lazy"
              onClick={() => onPreviewImage(getAttachmentUrl(att.id))}
            />
          ))}
        </div>
      )}

      <div className="entry-footer">
        <span className="running-bal">班费剩余：¥{formatYuan(entry.runningBalanceCents)}</span>
        {canEdit && onEdit && onDelete && (
          <div className="row" style={{ gap: 6 }} onClick={(e) => e.stopPropagation()}>
            <button type="button" className="btn btn-sm" onClick={onEdit}>
              编辑
            </button>
            <button type="button" className="btn btn-sm btn-danger" onClick={onDelete}>
              删除
            </button>
          </div>
        )}
      </div>
    </article>
  );
}
