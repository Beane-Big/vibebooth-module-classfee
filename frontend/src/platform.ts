import type {
  Attachment,
  ClassInfo,
  ClassMember,
  ClassWithTerms,
  ContactUser,
  Entry,
  MeInfo,
  MemberRole,
  ShareLink,
  Term,
  TermDetail,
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

// --- Classes ---

export function listClasses(): Promise<{ classes: ClassWithTerms[] }> {
  return apiFetch<{ classes: ClassWithTerms[] }>("/classes");
}

export function createClass(payload: { name: string; studentCount?: number; note?: string }): Promise<ClassInfo> {
  return apiFetch<ClassInfo>("/classes", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function updateClass(id: string, payload: { name: string; studentCount: number; note: string }): Promise<ClassInfo> {
  return apiFetch<ClassInfo>(`/classes/${encodeURIComponent(id)}`, {
    method: "PATCH",
    body: JSON.stringify(payload),
  });
}

export function updateCategories(
  classId: string,
  payload: { expenseCategories: string[]; incomeCategories: string[] },
): Promise<ClassInfo> {
  return apiFetch<ClassInfo>(`/classes/${encodeURIComponent(classId)}/categories`, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export function deleteClass(id: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/classes/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

// --- Class Members ---

export function listMembers(classId: string): Promise<{ members: ClassMember[] }> {
  return apiFetch<{ members: ClassMember[] }>(`/classes/${encodeURIComponent(classId)}/members`);
}

export function addMembers(classId: string, members: { userId: string; displayName: string }[]): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/classes/${encodeURIComponent(classId)}/members`, {
    method: "POST",
    body: JSON.stringify({ members }),
  });
}

export function setMemberRole(classId: string, userId: string, role: Exclude<MemberRole, "owner">): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/classes/${encodeURIComponent(classId)}/members/${encodeURIComponent(userId)}`, {
    method: "PATCH",
    body: JSON.stringify({ role }),
  });
}

export function removeMember(classId: string, userId: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/classes/${encodeURIComponent(classId)}/members/${encodeURIComponent(userId)}`, {
    method: "DELETE",
  });
}

export function leaveClass(classId: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/classes/${encodeURIComponent(classId)}/leave`, {
    method: "POST",
  });
}

// --- Terms ---

export function createTerm(
  classId: string,
  payload: {
    grade: string;
    semester: string;
    carryFromTermId?: string;
    carryTitle?: string;
    carryBalanceCents?: number;
  },
): Promise<Term> {
  return apiFetch<Term>(`/classes/${encodeURIComponent(classId)}/terms`, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function updateTerm(termId: string, payload: { grade: string; semester: string }): Promise<Term> {
  return apiFetch<Term>(`/terms/${encodeURIComponent(termId)}`, {
    method: "PATCH",
    body: JSON.stringify(payload),
  });
}

export function deleteTerm(termId: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/terms/${encodeURIComponent(termId)}`, {
    method: "DELETE",
  });
}

export function getTermDetail(termId: string): Promise<TermDetail> {
  return apiFetch<TermDetail>(`/terms/${encodeURIComponent(termId)}/detail`);
}

export function exportCsvUrl(termId: string): string {
  return `${API_BASE}/terms/${encodeURIComponent(termId)}/export.csv`;
}

// --- Entries, Reimbursements & Attachments ---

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

export function createEntry(termId: string, payload: UpsertEntryPayload): Promise<Entry> {
  return apiFetch<Entry>(`/terms/${encodeURIComponent(termId)}/entries`, {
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

export function reimbursePayer(termId: string, payer: string, reimbursed: boolean): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/terms/${encodeURIComponent(termId)}/reimburse-payer`, {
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

// --- Class-level Shares ---

export function listShares(classId: string): Promise<{ shares: ShareLink[] }> {
  return apiFetch<{ shares: ShareLink[] }>(`/classes/${encodeURIComponent(classId)}/shares`);
}

export function createShare(
  classId: string,
  payload: { code?: string; expireDays?: number; showAttachments?: boolean },
): Promise<ShareLink> {
  return apiFetch<ShareLink>(`/classes/${encodeURIComponent(classId)}/shares`, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function revokeShare(shareId: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>(`/shares/${encodeURIComponent(shareId)}`, {
    method: "DELETE",
  });
}
