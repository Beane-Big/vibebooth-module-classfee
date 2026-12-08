export interface MeInfo {
  id: string;
  name: string;
}

export type MemberRole = "owner" | "admin" | "member";

export interface ContactUser {
  userId: string;
  displayName: string;
  photo?: string;
}

export interface ClassMember {
  classId: string;
  userId: string;
  role: MemberRole;
  displayName: string;
  photo?: string;
  joinedAt: string;
}

export interface ClassInfo {
  id: string;
  ownerId: string;
  ownerName: string;
  name: string;
  studentCount: number;
  note: string;
  expenseCategories: string[];
  incomeCategories: string[];
  myRole?: MemberRole;
  createdAt: string;
  updatedAt: string;
}

export interface Term {
  id: string;
  classId: string;
  grade: string;
  semester: string;
  sortOrder: number;
  createdAt: string;
  updatedAt: string;
}

export interface LedgerSummary {
  totalIncomeCents: number;
  totalExpenseCents: number;
  balanceCents: number;
  pendingReimburseCents: number;
  entryCount: number;
}

export interface TermWithSummary extends Term {
  summary: LedgerSummary;
}

export interface ClassWithTerms extends ClassInfo {
  terms: TermWithSummary[];
}

export interface EntryItem {
  id: string;
  entryId: string;
  title: string;
  quantity: number;
  unitPriceCents: number;
  formula: string;
  amountCents: number;
  payer: string;
  reimbursed: boolean;
  reimbursedAt: string;
  note: string;
  sortOrder: number;
}

export interface Attachment {
  id: string;
  entryId: string;
  termId: string;
  classId: string;
  filename: string;
  contentType: string;
  sizeBytes: number;
  createdAt: string;
}

export interface Entry {
  id: string;
  termId: string;
  classId: string;
  kind: "income" | "expense";
  title: string;
  category: string;
  occurredOn: string;
  sortOrder: number;
  note: string;
  totalCents: number;
  runningBalanceCents: number;
  items: EntryItem[];
  attachments: Attachment[];
  createdAt: string;
  updatedAt: string;
}

export interface ReimburseItem {
  itemId: string;
  entryId: string;
  entryTitle: string;
  occurredOn: string;
  title: string;
  formula: string;
  amountCents: number;
  reimbursed: boolean;
  reimbursedAt: string;
  note: string;
}

export interface PayerReimbursement {
  payer: string;
  pendingCents: number;
  reimbursedCents: number;
  totalCents: number;
  pendingCount: number;
  items: ReimburseItem[];
}

export interface CategoryStat {
  category: string;
  amountCents: number;
  count: number;
}

export interface AuditLog {
  id: string;
  termId: string;
  classId: string;
  actorId: string;
  actorName: string;
  action: "create_entry" | "update_entry" | "delete_entry" | "reimburse" | string;
  entryId: string;
  entryTitle: string;
  summary: string;
  createdAt: string;
}

export interface TermDetail {
  class: ClassInfo;
  term: Term;
  summary: LedgerSummary;
  entries: Entry[];
  reimbursements: PayerReimbursement[];
  categories: CategoryStat[];
  auditLogs: AuditLog[];
}

export interface ShareLink {
  id: string;
  classId: string;
  token: string;
  code: string;
  expiresAt: string;
  revoked: boolean;
  showAttachments: boolean;
  viewCount: number;
  createdAt: string;
}

export interface PublicShareData {
  className: string;
  studentCount: number;
  note: string;
  ownerName: string;
  expiresAt: string;
  needCode: boolean;
  unlocked: boolean;
  showAttachments: boolean;
  updatedAt?: string;
  terms?: TermWithSummary[];
  activeTerm?: Term;
  summary?: LedgerSummary;
  entries?: Entry[];
  categories?: CategoryStat[];
  auditLogs?: AuditLog[];
}
