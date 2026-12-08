import type {
  Attachment,
  ContactUser,
  Entry,
  Ledger,
  LedgerDetail,
  LedgerMember,
  LedgerWithSummary,
  MeInfo,
  MemberRole,
  ShareLink,
} from "./types";

const API_BASE = "/api/classfee";
let redirectingToLogin = false;

function redirectToLogin() {
  if (redirectingToLogin) return;
  redirectingToLogin = true;
  const next = location.pathname + location.search;
  location.href = "/login?next=" + encodeURIComponent(next);
}

export async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const isFormData = init?.body instanceof FormData;
  const headers: Record<string, string> = isFormData ? {} : { "Content-Type": "application/json" };

  const res = await fetch(`${API_BASE}${path}`, {
    credentials: "same-origin",
    headers: {
      ...headers,
      ...(init?.headers as Record<string, string> | undefined),
    },
    ...init,
  });

  if (res.status === 401) {
    redirectToLogin();
    throw new Error("需要登录");
  }

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || `请求失败 (${res.status})`);
  }
  return data as T;
}

export function fetchMe(): Promise<MeInfo> {
  return apiFetch<MeInfo>("/me");
}

export function fetchContacts(): Promise<{ contacts: ContactUser[]; degraded: boolean }> {
  return apiFetch<{ contacts: ContactUser[]; degraded: boolean }>("/contacts");
}

export function listLedgers(): Promise<{ ledgers: LedgerWithSummary[] }> {
  return apiFetch<{ ledgers: LedgerWithSummary[] }>("/ledgers");
}

export function createLedger(payload: {
  name: string;
  grade?: string;
  semester?: string;
  studentCount?: number;
  note?: string;
  initialQuantity?: number;
  initialUnitPriceCents?: number;
  initialBalanceCents?: number;
  initialTitle?: string;
  carryFromLedgerId?: string;
}): Promise<Ledger> {
  return apiFetch<Ledger>("/ledgers", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function updateLedger(
  id: string,
  payload: { name: string; grade: string; semester: string; studentCount: number; note: string },
): Promise<Ledger> {
  return apiFetch<Ledger>(`/ledgers/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify(payload),
  });
}

export function updateCategories(
  id: string,
  payload: { expenseCategories: string[]; incomeCategories: string[] },
): Promise<Ledger> {
  return apiFetch<Ledger>(`/ledgers/${encodeURIComponent(id)}/categories`, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export function deleteLedger(id: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/ledgers/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

export function getLedgerDetail(id: string): Promise<LedgerDetail> {
  return apiFetch<LedgerDetail>(`/ledgers/${encodeURIComponent(id)}/detail`);
}

export function listMembers(ledgerId: string): Promise<{ members: LedgerMember[] }> {
  return apiFetch<{ members: LedgerMember[] }>(`/ledgers/${encodeURIComponent(ledgerId)}/members`);
}

export function addMember(ledgerId: string, userId: string, displayName: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/ledgers/${encodeURIComponent(ledgerId)}/members`, {
    method: "POST",
    body: JSON.stringify({ userId, displayName }),
  });
}

export function setMemberRole(ledgerId: string, userId: string, role: Exclude<MemberRole, "owner">): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/ledgers/${encodeURIComponent(ledgerId)}/members/${encodeURIComponent(userId)}`, {
    method: "PATCH",
    body: JSON.stringify({ role }),
  });
}

export function removeMember(ledgerId: string, userId: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/ledgers/${encodeURIComponent(ledgerId)}/members/${encodeURIComponent(userId)}`, {
    method: "DELETE",
  });
}

export function leaveLedger(ledgerId: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/ledgers/${encodeURIComponent(ledgerId)}/leave`, {
    method: "POST",
  });
}

export interface UpsertEntryPayload {
  kind: "income" | "expense";
  title: string;
  category: string;
  occurredOn: string;
  note: string;
  items: {
    title: string;
    quantity: number;
    unitPriceCents: number;
    formula?: string;
    amountCents: number;
    payer: string;
    reimbursed: boolean;
    note: string;
  }[];
}

export function createEntry(ledgerId: string, payload: UpsertEntryPayload): Promise<Entry> {
  return apiFetch<Entry>(`/ledgers/${encodeURIComponent(ledgerId)}/entries`, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function updateEntry(entryId: string, payload: UpsertEntryPayload): Promise<Entry> {
  return apiFetch<Entry>(`/entries/${encodeURIComponent(entryId)}`, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export function deleteEntry(entryId: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/entries/${encodeURIComponent(entryId)}`, {
    method: "DELETE",
  });
}

export function setItemReimbursed(itemId: string, reimbursed: boolean): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/items/${encodeURIComponent(itemId)}/reimburse`, {
    method: "POST",
    body: JSON.stringify({ reimbursed }),
  });
}

export function reimbursePayer(ledgerId: string, payer: string, reimbursed: boolean): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/ledgers/${encodeURIComponent(ledgerId)}/reimburse-payer`, {
    method: "POST",
    body: JSON.stringify({ payer, reimbursed }),
  });
}

export function uploadAttachment(entryId: string, file: File): Promise<Attachment> {
  const form = new FormData();
  form.append("file", file);
  return apiFetch<Attachment>(`/entries/${encodeURIComponent(entryId)}/attachments`, {
    method: "POST",
    body: form,
  });
}

export function deleteAttachment(id: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/attachments/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

export function attachmentUrl(id: string): string {
  return `${API_BASE}/attachments/${encodeURIComponent(id)}`;
}

export function listShares(ledgerId: string): Promise<{ shares: ShareLink[] }> {
  return apiFetch<{ shares: ShareLink[] }>(`/ledgers/${encodeURIComponent(ledgerId)}/shares`);
}

export function createShare(
  ledgerId: string,
  payload: { code?: string; expireDays?: number; showAttachments?: boolean },
): Promise<ShareLink> {
  return apiFetch<ShareLink>(`/ledgers/${encodeURIComponent(ledgerId)}/shares`, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function revokeShare(shareId: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/shares/${encodeURIComponent(shareId)}`, {
    method: "DELETE",
  });
}

export function exportCsvUrl(ledgerId: string): string {
  return `${API_BASE}/ledgers/${encodeURIComponent(ledgerId)}/export.csv`;
}
