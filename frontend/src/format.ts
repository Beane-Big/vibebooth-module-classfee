import type { EntryItem, Term, TermDetail } from "./types";

export const GRADE_OPTIONS = [
  "一年级",
  "二年级",
  "三年级",
  "四年级",
  "五年级",
  "六年级",
  "初一",
  "初二",
  "初三",
  "高一",
  "高二",
  "高三",
];

export const SEMESTER_OPTIONS = ["上学期", "下学期", "全学年"];

export const EXPENSE_CATEGORIES = ["活动演出", "学习用品", "班级物资", "节日礼品", "餐饮零食", "其他"];
export const INCOME_CATEGORIES = ["班费收取", "学科余额", "上期结转", "退款返现", "其他"];

export function formatTermLabel(t: Pick<Term, "grade" | "semester">): string {
  return `${t.grade || ""}${t.semester || ""}`;
}

export function formatClassTermName(className: string, grade: string, semester: string): string {
  return `${className || ""}${grade || ""}${semester || ""}`;
}

export function todayISO(): string {
  const d = new Date();
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

export function formatDateTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  const hh = String(d.getHours()).padStart(2, "0");
  const mm = String(d.getMinutes()).padStart(2, "0");
  return `${y}-${m}-${day} ${hh}:${mm}`;
}

export function formatYuan(cents: number): string {
  const neg = cents < 0;
  const abs = Math.abs(Math.round(cents));
  const yuan = Math.floor(abs / 100);
  const fen = abs % 100;
  const str = `${yuan.toLocaleString("zh-CN")}.${String(fen).padStart(2, "0")}`;
  return neg ? `-${str}` : str;
}

export function formatYuanPlain(cents: number): string {
  const neg = cents < 0;
  const abs = Math.abs(Math.round(cents));
  const yuan = Math.floor(abs / 100);
  const fen = abs % 100;
  const trimmed = fen === 0 ? `${yuan}` : fen % 10 === 0 ? `${yuan}.${Math.floor(fen / 10)}` : `${yuan}.${String(fen).padStart(2, "0")}`;
  return neg ? `-${trimmed}` : trimmed;
}

export function formatItemCalc(it: Pick<EntryItem, "quantity" | "unitPriceCents" | "formula" | "amountCents">): string {
  if (it.formula) return it.formula;
  const qty = it.quantity > 0 ? it.quantity : 1;
  const unitCents = it.unitPriceCents > 0 ? it.unitPriceCents : Math.round(it.amountCents / qty);
  return `${qty} × ¥${formatYuanPlain(unitCents)}`;
}

export function parseYuanToCents(raw: string): number | null {
  const s = raw.trim().replace(/[,，¥￥元]/g, "");
  if (!s) return null;
  const n = Number(s);
  if (!Number.isFinite(n) || n < 0 || n > 1e9) return null;
  return Math.round(n * 100);
}

export function parseSignedYuanToCents(raw: string): number | null {
  const s = raw.trim().replace(/[,，¥￥元]/g, "");
  if (!s) return null;
  const n = Number(s);
  if (!Number.isFinite(n) || Math.abs(n) > 1e9) return null;
  return Math.round(n * 100);
}

export function parseQuantity(raw: string): number | null {
  const s = raw.trim();
  if (!s) return null;
  const n = Number(s);
  if (!Number.isFinite(n) || n <= 0 || n > 1e7) return null;
  return n;
}

export function formatWechatReport(detail: TermDetail): string {
  const { class: cls, term, summary, entries } = detail;
  const header = `${formatClassTermName(cls.name, term.grade, term.semester)} 班费明细`;
  const lines: string[] = [
    `【${header}】`,
    `总收入：${formatYuanPlain(summary.totalIncomeCents)}元 | 总支出：${formatYuanPlain(summary.totalExpenseCents)}元`,
    `当前班费剩余：${formatYuanPlain(summary.balanceCents)}元`,
    "",
  ];

  entries.forEach((e, idx) => {
    const sign = e.kind === "income" ? "+" : "-";
    lines.push(`${idx + 1}. ${e.title}（${e.occurredOn}） ${sign}${formatYuanPlain(e.totalCents)}元`);
    if (e.items.length > 1 || e.items.some((it) => formatItemCalc(it) || it.payer)) {
      e.items.forEach((it, j) => {
        const parts: string[] = [];
        if (it.payer) parts.push(`${it.payer}垫付`);
        const calc = formatItemCalc(it);
        if (calc) parts.push(`${calc} = ${formatYuanPlain(it.amountCents)}元`);
        else parts.push(`${formatYuanPlain(it.amountCents)}元`);
        lines.push(`   ${j + 1}) ${it.title}：${parts.join("，")}`);
      });
    }
    lines.push(`   班费剩余：${formatYuanPlain(e.runningBalanceCents)}元`);
  });

  return lines.join("\n");
}
