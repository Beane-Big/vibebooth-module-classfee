import { formatDateTime } from "../format";
import type { AuditLog } from "../types";

const ACTION_META: Record<string, { label: string; cls: string }> = {
  create_entry: { label: "新增", cls: "chip-success" },
  update_entry: { label: "修改", cls: "chip-accent" },
  delete_entry: { label: "删除", cls: "chip-warn" },
  reimburse: { label: "报销", cls: "" },
};

interface Props {
  logs: AuditLog[];
}

export function AuditLogList({ logs }: Props) {
  if (logs.length === 0) {
    return <div className="empty-state" style={{ padding: "24px 0" }}>暂无操作记录</div>;
  }
  return (
    <div className="stack" style={{ gap: 8 }}>
      {logs.map((log) => {
        const meta = ACTION_META[log.action] ?? { label: "操作", cls: "" };
        return (
          <div key={log.id} className="item-box">
            <div className="row-between wrap" style={{ gap: 6 }}>
              <div className="row" style={{ gap: 6 }}>
                <span className={`chip ${meta.cls}`}>{meta.label}</span>
                <strong style={{ fontSize: 13 }}>{log.actorName || log.actorId}</strong>
              </div>
              <span className="muted" style={{ fontSize: 12 }}>{formatDateTime(log.createdAt)}</span>
            </div>
            <div style={{ fontSize: 13 }}>{log.summary}</div>
          </div>
        );
      })}
    </div>
  );
}
