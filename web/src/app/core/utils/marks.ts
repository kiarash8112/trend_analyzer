import { TimelineEvent } from '../models/report';
import { dayLabel, dayParts } from './dates';

export interface DateMark {
  kind: 'date';
  /** Opening punctuation kept on the same line as the mark. */
  lead: string;
  label: string;
  /** Machine-readable value for <time>; null when the text gives no year. */
  datetime: string | null;
  /** Null when the text gives no year. */
  year: number | null;
  month: number;
  day: number | null;
  /** Last day of a range such as "Oct 28–29". */
  endDay: number | null;
}

export interface VersionMark {
  kind: 'version';
  /** Opening punctuation kept on the same line as the mark. */
  lead: string;
  /** One version, or the two ends of "v15.0 to v15.7". */
  versions: string[];
}

export type TextPart = string | DateMark | VersionMark;

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const MONTH =
  'Jan(?:uary)?|Feb(?:ruary)?|Mar(?:ch)?|Apr(?:il)?|May|June?|July?|Aug(?:ust)?|Sep(?:t(?:ember)?|tember)?|Oct(?:ober)?|Nov(?:ember)?|Dec(?:ember)?';

const MARK = new RegExp(
  [
    // URLs are matched first so that nothing inside one is ever marked.
    '(?<url>https?://\\S+)',
    '(?<iso>(?<![\\w/-])20\\d\\d-(?:0[1-9]|1[0-2])(?:-(?:0[1-9]|[12]\\d|3[01]))?(?![\\w-]))',
    `(?<monthYear>\\b(?:${MONTH})\\.?\\s+20\\d\\d\\b)`,
    `(?<monthDay>\\b(?:${MONTH})\\.?\\s+\\d{1,2}(?:st|nd|rd|th)?(?:[–-]\\d{1,2})?(?:,?\\s+20\\d\\d)?(?![\\w%]))`,
    '(?<tagged>(?<![\\w.\\-/])[vV]\\d+(?:\\.(?:\\d+|x))*(?:-[a-z]+(?:\\.\\d+)?)?(?!\\w))',
    '(?<bare>(?<![\\w.\\-/$~+])\\d+\\.(?:\\d+|x)(?:\\.(?:\\d+|x))*(?:-[a-z]+(?:\\.\\d+)?)?(?![\\w%]|\\.\\d))',
  ].join('|'),
  'g',
);

/** After a number these make it an amount, even when it looks like x.y.z. */
const AMOUNT_AFTER =
  /^\s*(?:million|billion|thousand|trillion|K\b|M\b|stars|points|percent|x\b|×)/i;
/** Follows a version already found nearby: "following 4.6 (Oct 15) and 4.7". */
const CONTINUES_LIST = /(?:\band|\bor|\bto|\bthrough|following|,)\s+$/;
const CONTINUES_WITHIN = 40;
const OPENING_PUNCTUATION = /[(\[“~]+$/;

function versionWords(repoName: string): RegExp {
  const name = repoName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
  return new RegExp(
    `(?:versions?(?: up to)?|releases?|Skill/CLI${name ? `|${name}` : ''})\\s+$`,
    'i',
  );
}

function isoMark(raw: string): DateMark {
  const { year, month, day } = dayParts(raw)!;
  return {
    kind: 'date',
    lead: '',
    label: dayLabel(raw),
    datetime: raw.slice(0, 10),
    year,
    month,
    day,
    endDay: null,
  };
}

function monthYearMark(raw: string): DateMark {
  const month = MONTHS.indexOf(raw.slice(0, 3));
  const year = +raw.slice(-4);
  return {
    kind: 'date',
    lead: '',
    label: `${MONTHS[month]} ${year}`,
    datetime: `${year}-${String(month + 1).padStart(2, '0')}`,
    year,
    month,
    day: null,
    endDay: null,
  };
}

function monthDayMark(raw: string): DateMark | null {
  const m = /^(\w+)\.?\s+(\d+)(?:st|nd|rd|th)?(?:[–-](\d+))?(?:,?\s+(\d{4}))?$/.exec(raw);
  if (!m || +m[2] < 1 || +m[2] > 31) return null;
  const month = MONTHS.indexOf(m[1].slice(0, 3));
  const day = +m[2];
  const endDay = m[3] ? +m[3] : null;
  const year = m[4] ? +m[4] : null;
  return {
    kind: 'date',
    lead: '',
    // A date written without a year stays without one: guessing would claim more than the source.
    label: `${MONTHS[month]} ${day}${endDay ? `–${endDay}` : ''}${year ? `, ${year}` : ''}`,
    datetime:
      year && !endDay
        ? `${year}-${String(month + 1).padStart(2, '0')}-${String(day).padStart(2, '0')}`
        : null,
    year,
    month,
    day,
    endDay,
  };
}

/** Written the same way everywhere: "15.7.0" and "V2" become "v15.7.0" and "v2". */
function versionLabel(raw: string): string {
  return `v${raw.replace(/^[vV]/, '')}`;
}

/**
 * Splits analysis text into plain strings and date and version marks. Anything unsure stays plain:
 * licenses ("Apache-2.0"), other projects' specs ("AG-UI 1.0"), amounts ("8.77 million") and dates
 * with neither a day nor a year ("late March").
 */
export function markText(text: string, repoName = ''): TextPart[] {
  const parts: TextPart[] = [];
  const words = versionWords(repoName);
  let at = 0;
  let lastVersionEnd = -Infinity;

  for (const match of text.matchAll(MARK)) {
    const { iso, monthYear, monthDay, tagged, bare } = match.groups!;
    const raw = match[0];
    const end = match.index + raw.length;
    let mark: DateMark | VersionMark | null = null;

    if (iso) mark = isoMark(raw);
    else if (monthYear) mark = monthYearMark(raw);
    else if (monthDay) mark = monthDayMark(raw);
    else if (tagged) mark = { kind: 'version', lead: '', versions: [versionLabel(raw)] };
    else if (bare && !AMOUNT_AFTER.test(text.slice(end))) {
      const before = text.slice(0, match.index);
      const continues =
        match.index - lastVersionEnd < CONTINUES_WITHIN && CONTINUES_LIST.test(before);
      if (/^\d+\.\d+\.\d+/.test(raw) || words.test(before) || continues) {
        mark = { kind: 'version', lead: '', versions: [versionLabel(raw)] };
      }
    }
    if (!mark) continue;

    const between = text.slice(at, match.index);
    const previous = parts.at(-1);
    at = end;
    if (mark.kind === 'version') lastVersionEnd = end;

    // "v15.0 to v15.7" is one range, so it reads as one mark.
    if (
      mark.kind === 'version' &&
      between === ' to ' &&
      typeof previous === 'object' &&
      previous.kind === 'version' &&
      previous.versions.length === 1
    ) {
      previous.versions.push(...mark.versions);
      continue;
    }
    mark.lead = OPENING_PUNCTUATION.exec(between)?.[0] ?? '';
    const plain = between.slice(0, between.length - mark.lead.length);
    if (plain) parts.push(plain);
    parts.push(mark);
  }

  const tail = text.slice(at);
  if (tail) parts.push(tail);
  return parts;
}

/** A timeline's own date value, such as "2026-08-11 (approx.)", as a mark; null when it is not a date. */
export function markDay(value: string): DateMark | null {
  const parts = dayParts(value);
  if (!parts) return null;
  return {
    kind: 'date',
    lead: '',
    label: dayLabel(value),
    datetime: value.slice(0, parts.day === null ? 7 : 10),
    ...parts,
    endDay: null,
  };
}

/** The route event a date points at; the latest one when the text gives no year. */
export function eventForDate(mark: DateMark, timeline: TimelineEvent[]): TimelineEvent | null {
  for (let i = timeline.length - 1; i >= 0; i--) {
    const e = dayParts(timeline[i].date);
    if (!e || e.month !== mark.month || (mark.year !== null && e.year !== mark.year)) continue;
    if (mark.day === null) return timeline[i];
    if (e.day === null) continue;
    if (e.day >= mark.day && e.day <= (mark.endDay ?? mark.day)) return timeline[i];
  }
  return null;
}
