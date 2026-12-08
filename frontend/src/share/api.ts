import type { PublicShareData } from "../types";

export function extractShareToken(): string {
  const m = location.pathname.match(/\/apps\/classfee\/s\/([^/?#]+)/);
  return m ? decodeURIComponent(m[1]) : "";
}

export async function fetchPublicShare(token: string, termId?: string): Promise<PublicShareData> {
  const q = termId ? `?termId=${encodeURIComponent(termId)}` : "";
  const res = await fetch(`/api/classfee/s/${encodeURIComponent(token)}${q}`, {
    credentials: "same-origin",
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || "公示链接无效或已失效");
  }
  return data as PublicShareData;
}

export async function unlockPublicShare(token: string, code: string): Promise<void> {
  const res = await fetch(`/api/classfee/s/${encodeURIComponent(token)}/unlock`, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ code }),
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error((data as { error?: string }).error || "提取码不正确");
  }
}

export function publicAttachmentUrl(token: string, attId: string): string {
  return `/api/classfee/s/${encodeURIComponent(token)}/attachments/${encodeURIComponent(attId)}`;
}
