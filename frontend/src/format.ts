import type { LedgerDetail } from "./types";

export const EXPENSE_CATEGORIES = ["活动演出", "学习用品", "班级物资", "节日礼品", "餐饮零食", "其他"];
export const INCOME_CATEGORIES = ["班费收取", "学科余额", "上期结转", "退款返现", "其他"];

export function todayISO(): string {
  const d = new Date();
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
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

// Client-side safe arithmetic parser matching backend/formula.go
export function evalFormulaCents(raw: string): { cents: number | null; error?: string } {
  const s = raw
    .replace(/[×xX]/g, "*")
    .replace(/÷/g, "/")
    .replace(/（/g, "(")
    .replace(/）/g, ")")
    .replace(/＋/g, "+")
    .replace(/－/g, "-")
    .replace(/[,，¥￥元]/g, "")
    .trim();

  if (!s) return { cents: null };

  let pos = 0;
  const skip = () => {
    while (pos < s.length && /\s/.test(s[pos])) pos++;
  };

  const parseExpr = (): number => {
    let left = parseTerm();
    for (;;) {
      skip();
      if (pos >= s.length) break;
      const op = s[pos];
      if (op !== "+" && op !== "-") break;
      pos++;
      const right = parseTerm();
      left = op === "+" ? left + right : left - right;
    }
    return left;
  };

  const parseTerm = (): number => {
    let left = parseUnary();
    for (;;) {
      skip();
      if (pos >= s.length) break;
      const op = s[pos];
      if (op !== "*" && op !== "/") break;
      pos++;
      const right = parseUnary();
      if (op === "/") {
        if (right === 0) throw new Error("除数不能为 0");
        left /= right;
      } else {
        left *= right;
      }
    }
    return left;
  };

  const parseUnary = (): number => {
    skip();
    if (pos < s.length && (s[pos] === "+" || s[pos] === "-")) {
      const op = s[pos++];
      const v = parseUnary();
      return op === "-" ? -v : v;
    }
    return parsePrimary();
  };

  const parsePrimary = (): number => {
    skip();
    if (pos >= s.length) throw new Error("算式不完整");
    if (s[pos] === "(") {
      pos++;
      const v = parseExpr();
      skip();
      if (pos >= s.length || s[pos] !== ")") throw new Error("缺少右括号");
      pos++;
      return v;
    }
    const start = pos;
    let hasDot = false;
    while (pos < s.length) {
      const ch = s[pos];
      if (ch >= "0" && ch <= "9") pos++;
      else if (ch === "." && !hasDot) {
        hasDot = true;
        pos++;
      } else break;
    }
    if (start === pos) throw new Error("包含无效字符");
    const num = Number(s.slice(start, pos));
    if (!Number.isFinite(num)) throw new Error("数字无效");
    return num;
  };

  try {
    const val = parseExpr();
    skip();
    if (pos !== s.length) return { cents: null, error: "算式格式不正确" };
    if (!Number.isFinite(val)) return { cents: null, error: "结果无效" };
    if (val < 0) return { cents: null, error: "金额不能为负数" };
    if (val > 1e9) return { cents: null, error: "金额超出范围" };
    return { cents: Math.round(val * 100) };
  } catch (e) {
    return { cents: null, error: e instanceof Error ? e.message : "算式错误" };
  }
}

export function formatWechatReport(detail: LedgerDetail): string {
  const { ledger, summary, entries } = detail;
  const header = ledger.term ? `${ledger.name}（${ledger.term}）班费明细` : `${ledger.name} 班费明细`;
  const lines: string[] = [
    `【${header}】`,
    `总收入：${formatYuanPlain(summary.totalIncomeCents)}元 | 总支出：${formatYuanPlain(summary.totalExpenseCents)}元`,
    `当前班费剩余：${formatYuanPlain(summary.balanceCents)}元`,
    "",
  ];

  entries.forEach((e, idx) => {
    const sign = e.kind === "income" ? "+" : "-";
    lines.push(`${idx + 1}. ${e.title}（${e.occurredOn}） ${sign}${formatYuanPlain(e.totalCents)}元`);
    if (e.items.length > 1 || (e.items.length === 1 && (e.items[0].formula || e.items[0].payer))) {
      e.items.forEach((it, j) => {
        const parts: string[] = [];
        if (it.payer) parts.push(`${it.payer}垫付`);
        if (it.formula) parts.push(`${it.formula} = ${formatYuanPlain(it.amountCents)}元`);
        else parts.push(`${formatYuanPlain(it.amountCents)}元`);
        lines.push(`   ${j + 1}) ${it.title}：${parts.join("，")}`);
      });
    }
    lines.push(`   班费剩余：${formatYuanPlain(e.runningBalanceCents)}元`);
  });

  return lines.join("\n");
}
