import { GRADE_OPTIONS } from "./format";
import type { TermWithSummary } from "./types";

export interface NewTermSuggestion {
  periodKey: string;
  kind: "year" | "semester";
  label: string; // "新学年" | "新学期"
  suggestedGrade: string;
  suggestedSemester: string;
  carryFromTerm: TermWithSummary;
}

export function nextGradeOf(grade: string): string {
  const idx = GRADE_OPTIONS.indexOf(grade);
  if (idx >= 0 && idx + 1 < GRADE_OPTIONS.length) {
    return GRADE_OPTIONS[idx + 1];
  }
  return grade || "一年级";
}

function getChineseLunarMonthDay(date: Date): { month: number; day: number } | null {
  try {
    const parts = new Intl.DateTimeFormat("en-u-ca-chinese", {
      month: "numeric",
      day: "numeric",
    }).formatToParts(date);
    const mStr = parts.find((p) => p.type === "month")?.value ?? "";
    const dStr = parts.find((p) => p.type === "day")?.value ?? "";
    // Leap months in en-u-ca-chinese may look like "2bis" -> parseInt gives 2
    const month = parseInt(mStr, 10);
    const day = parseInt(dStr, 10);
    if (Number.isFinite(month) && Number.isFinite(day) && month >= 1 && day >= 1) {
      return { month, day };
    }
  } catch {
    // Fallback below
  }
  return null;
}

/**
 * 按照中国传统校历判断当前是否处于新学年（9月1日之后）或新学期（农历正月十五之后）：
 * - 公历 9 月 1 日 ~ 12 月 31 日：新学年（上学期）
 * - 公历 1 月 1 日 ~ 8 月 31 日：
 *   - 若农历正月十五（含）之后：新学期（下学期）
 *   - 若农历正月十五之前：仍属上一秋季学年（上学期）
 */
export function getNewTermSuggestion(
  terms: TermWithSummary[],
  now: Date = new Date(),
): NewTermSuggestion | null {
  if (terms.length === 0) return null;

  const latest = terms[0]; // terms 按最新在前排序
  const year = now.getFullYear();
  const month = now.getMonth() + 1; // 1..12

  if (month >= 9) {
    // 9月1日之后：新学年（上学期）
    const periodKey = `${year}-fall`;
    const periodStart = new Date(year, 8, 1); // Sep 1
    const latestCreated = new Date(latest.createdAt);
    if (latest.semester === "上学期" && !Number.isNaN(latestCreated.getTime()) && latestCreated >= periodStart) {
      return null;
    }
    const suggestedGrade = nextGradeOf(latest.grade);
    const suggestedSemester = "上学期";
    if (terms.some((t) => t.grade === suggestedGrade && t.semester === suggestedSemester)) {
      return null;
    }
    return {
      periodKey,
      kind: "year",
      label: "新学年",
      suggestedGrade,
      suggestedSemester,
      carryFromTerm: latest,
    };
  }

  // 1月 ~ 8月：判断是否已过农历正月十五
  const lunar = getChineseLunarMonthDay(now);
  const afterLanternFestival = lunar
    ? lunar.month > 1 || (lunar.month === 1 && lunar.day >= 15)
    : month >= 3; // 降级兜底：3月后视为下学期

  if (afterLanternFestival) {
    // 农历正月十五之后：新学期（下学期）
    const periodKey = `${year}-spring`;
    if (latest.semester === "下学期") {
      return null;
    }
    const suggestedGrade = latest.grade || "一年级";
    const suggestedSemester = "下学期";
    if (terms.some((t) => t.grade === suggestedGrade && t.semester === suggestedSemester)) {
      return null;
    }
    return {
      periodKey,
      kind: "semester",
      label: "新学期",
      suggestedGrade,
      suggestedSemester,
      carryFromTerm: latest,
    };
  }

  return null;
}

function dismissKey(classId: string, periodKey: string): string {
  return `classfee_dismiss_term_prompt_${classId}_${periodKey}`;
}

export function isTermPromptDismissed(classId: string, periodKey: string): boolean {
  try {
    return localStorage.getItem(dismissKey(classId, periodKey)) === "1";
  } catch {
    return false;
  }
}

export function dismissTermPrompt(classId: string, periodKey: string): void {
  try {
    localStorage.setItem(dismissKey(classId, periodKey), "1");
  } catch {
    // ignore storage errors
  }
}
