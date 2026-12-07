import { KIND_LABELS, type Policy } from './types';

export function kindLabel(k: string) {
  return KIND_LABELS[k] ?? k;
}

export function parseDate(s?: string) {
  if (!s || s.startsWith('0001-')) return null;
  // A plain date is a calendar day where it applies, not midnight in London:
  // read as UTC it would show as the day before across the Americas. Dates
  // without a time come from the backend as exactly midnight UTC.
  const day = /^(\d{4})-(\d{2})-(\d{2})(?:T00:00:00(?:\.0+)?Z)?$/.exec(s);
  if (day) return new Date(+day[1], +day[2] - 1, +day[3]);
  const d = new Date(s);
  return isNaN(d.getTime()) ? null : d;
}

export function shortDate(s?: string) {
  const d = parseDate(s);
  if (!d) return '';
  return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });
}

// When a hearing meets: "Thu, Dec 10, 9:00 AM", or with the year and the
// full weekday when long.
export function hearingWhen(s?: string, long = false) {
  const d = parseDate(s);
  if (!d) return '';
  return d.toLocaleString(undefined, long
    ? { weekday: 'long', month: 'long', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit' }
    : { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' });
}

export function ago(s?: string) {
  const d = parseDate(s);
  if (!d) return 'never';
  const sec = Math.max(0, (Date.now() - d.getTime()) / 1000);
  if (sec < 60) return 'just now';
  if (sec < 3600) return `${Math.floor(sec / 60)} min ago`;
  if (sec < 86400) return `${Math.floor(sec / 3600)} h ago`;
  return `${Math.floor(sec / 86400)} d ago`;
}

export function bytes(n: number) {
  if (!n) return '0 B';
  const u = ['B', 'KB', 'MB', 'GB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n.toFixed(i >= 2 ? 1 : 0)} ${u[i]}`;
}

export function levelLabel(p: Policy, stateName: (c: string) => string) {
  return p.level === 'state' ? stateName(p.state) : 'Federal';
}

export function cls(...xs: (string | false | null | undefined)[]) {
  return xs.filter(Boolean).join(' ');
}

// The style of a vote: yes, no, or anything else (absent, not voting).
export function voteClass(option: string) {
  const o = option.toLowerCase();
  return o === 'yes' ? 'yes' : o === 'no' ? 'no' : 'other';
}

export function initials(name: string) {
  const parts = name.replace(/[^A-Za-z .'-]/g, '').split(' ').filter(Boolean);
  return ((parts[0]?.[0] ?? '') + (parts[parts.length - 1]?.[0] ?? '')).toUpperCase();
}
