// Helpers for following legislators, topics and councils.
import { api } from './api';
import type { Follow, FollowedLegislator, Official, Policy, Topic } from './types';

export const emptyFollow = (): Follow => ({ legislators: [], topics: [], legistar: '', locality: '' });

export function normalizeFollow(f?: Follow | null): Follow {
  if (!f) return emptyFollow();
  return { ...f, legislators: f.legislators ?? [], topics: f.topics ?? [], legistar: f.legistar ?? '', locality: f.locality ?? '' };
}

export function followed(f: Follow, id: string): FollowedLegislator | undefined {
  return f.legislators.find((l) => l.id === id);
}

// A legislator to follow, with their bills and votes on by default.
// Co-sponsored bills are off: some legislators co-sponsor hundreds.
export function fromOfficial(o: Official, state: string): FollowedLegislator {
  return {
    id: o.id, name: o.name, state: o.state || state, chamber: o.chamber, district: o.district, party: o.party,
    maCode: o.maCode, sponsored: true, cosponsored: false, votes: true,
  };
}

export function chamberName(chamber: string) {
  if (chamber === 'upper' || chamber === 'senate') return 'Senate';
  if (chamber === 'lower' || chamber === 'house') return 'House';
  if (chamber === 'legislature' || chamber === 'joint') return 'Joint';
  return chamber;
}

// The sitting legislators of each state, read once per session.
const legislators = new Map<string, Promise<Official[]>>();

export function stateLegislators(state: string): Promise<Official[]> {
  let p = legislators.get(state);
  if (!p) {
    p = api.stateLegislators(state);
    p.catch(() => legislators.delete(state));
    legislators.set(state, p);
  }
  return p;
}

// Who a sponsor or voter is: an Open States person id, a Massachusetts member
// code ("ma:CSC0"), or only a name.
export interface Person { id?: string; maCode?: string; name: string; state: string }

export function personFromRef(personId: string | undefined, name: string, state: string): Person {
  if (personId?.startsWith('ma:')) return { maCode: personId.slice(3), name, state };
  return { id: personId || undefined, name, state };
}

export function samePerson(a: { id?: string; maCode?: string; name: string }, personId: string | undefined, name: string) {
  if (personId) {
    if (a.id && personId === a.id) return true;
    if (a.maCode && personId.toLowerCase() === 'ma:' + a.maCode.toLowerCase()) return true;
    return false;
  }
  return name.trim().toLowerCase() === a.name.trim().toLowerCase();
}

export async function resolvePerson(p: Person): Promise<Official | null> {
  const all = await stateLegislators(p.state);
  return all.find((o) => (p.id && o.id === p.id) || (p.maCode && o.maCode?.toLowerCase() === p.maCode.toLowerCase()))
    ?? all.find((o) => o.name.toLowerCase() === p.name.toLowerCase())
    ?? null;
}

// Topics: the same word-start matching the backend uses, so the feed can show
// which followed topics an item is on.
function wordSpaces(s: string) {
  return s.toLowerCase().replace(/[^a-z0-9 ]/g, ' ');
}

export function topicWords(name: string, presets: Topic[]): string[] {
  const t = presets.find((x) => x.name.toLowerCase() === name.toLowerCase());
  if (t) return t.words;
  const w = name.trim().toLowerCase();
  return w ? [w] : [];
}

export function matchTopics(p: Policy, topics: string[], presets: Topic[]): string[] {
  if (!topics.length) return [];
  let text = ` ${p.title} ${p.abstract} ${(p.topics ?? []).join(' ')} ${p.agency} `;
  if (p.summary?.text) text += p.summary.text.split('\n')[0] + ' ';
  text = wordSpaces(text);
  return topics.filter((name) => topicWords(name, presets).some((w) => text.includes(' ' + wordSpaces(w))));
}
