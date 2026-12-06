import { useState } from 'react';
import { useApp } from '../App';
import type { Official, Policy, Sponsor, Vote } from '../types';
import { personFromRef, samePerson } from '../follow';
import { cls, shortDate, voteClass } from '../util';

// The legislative record of a bill: who sponsored it, the roll-call votes and
// its history, marking the legislators the user follows and their own.
export function BillRecord({ p }: { p: Policy }) {
  const sponsors = p.sponsors ?? [];
  const votes = [...(p.votes ?? [])].reverse();
  const actions = [...(p.actions ?? [])].reverse();
  if (!sponsors.length && !votes.length && !actions.length) return null;
  return (
    <>
      {sponsors.length > 0 && <Sponsors p={p} sponsors={sponsors} />}
      {votes.length > 0 && (
        <section className="record-section">
          <h4 className="section-title">Roll-call votes</h4>
          {votes.slice(0, 6).map((v, i) => <VoteBlock key={i} v={v} p={p} />)}
          {votes.length > 6 && <span className="hint">{votes.length - 6} earlier votes are on the official page.</span>}
        </section>
      )}
      {actions.length > 0 && <History actions={actions} />}
    </>
  );
}

// Who a person is to the user: one of their own legislators, or one they follow.
function useMarks(state: string) {
  const { follow, reps } = useApp();
  const mine = (reps?.officials ?? []).filter((o) => o.level === 'state' && (o.state || reps?.districts?.state) === state);
  return (personId: string | undefined, name: string) => {
    const own: Official | undefined = mine.find((o) => samePerson({ id: o.id, maCode: o.maCode, name: o.name }, personId, name));
    const fol = follow.legislators.find((l) => l.state === state && samePerson(l, personId, name));
    return { own, fol };
  };
}

function Sponsors({ p, sponsors }: { p: Policy; sponsors: Sponsor[] }) {
  const { profile } = useApp();
  const marks = useMarks(p.state);
  const [all, setAll] = useState(false);
  const ranked = sponsors.map((s, i) => {
    const m = marks(s.personId, s.name);
    return { s, m, rank: (s.primary ? 0 : 4) + (m.own ? 0 : 1) + (m.fol ? 0 : 1), i };
  }).sort((a, b) => a.rank - b.rank || a.i - b.i);
  const shown = all ? ranked : ranked.slice(0, 12);
  const co = sponsors.filter((s) => !s.primary).length;
  const canOpen = p.level === 'state' && !!p.state;
  return (
    <section className="record-section">
      <h4 className="section-title">Sponsors</h4>
      <div className="people">
        {shown.map(({ s, m }) => (
          <button key={s.name + (s.personId ?? '')} className={cls('person', (m.own || m.fol) && 'marked')} disabled={!canOpen}
            onClick={() => profile(personFromRef(s.personId, s.name, p.state))} title={canOpen ? 'Open their profile' : undefined}>
            <span className="who">{s.name}</span>
            {s.primary && <span className="tag state">Sponsor</span>}
            {m.own && <span className="tag kind">{/senat|upper/i.test(m.own.office + m.own.chamber) ? 'Your senator' : 'Your representative'}</span>}
            {m.fol && <span className="tag ok">Following</span>}
          </button>
        ))}
      </div>
      {ranked.length > 12 && (
        <button className="btn small ghost" style={{ alignSelf: 'flex-start' }} onClick={() => setAll(!all)}>
          {all ? 'Show fewer' : `Show all ${co} co-sponsors`}
        </button>
      )}
    </section>
  );
}

function VoteBlock({ v, p }: { v: Vote; p: Policy }) {
  const { profile } = useApp();
  const marks = useMarks(p.state);
  const [open, setOpen] = useState(false);
  const total = Math.max(1, v.yes + v.no + v.other);
  const voters = v.voters ?? [];
  const yours = voters.map((x) => ({ x, ...marks(x.personId, x.name) })).filter((r) => r.own || r.fol);
  const groups: Record<string, string[]> = {};
  for (const x of voters) (groups[x.option] ??= []).push(x.name);
  const result = v.result === 'pass' ? 'Passed' : v.result === 'fail' ? 'Failed' : v.result;
  return (
    <div className="vote">
      <div className="row wrap" style={{ gap: 8 }}>
        <span className="mono muted" style={{ fontSize: 11.5 }}>{[shortDate(v.date), v.org].filter(Boolean).join(' · ')}</span>
        {result && <span className={cls('tag', v.result === 'pass' ? 'ok' : v.result === 'fail' ? 'err' : '')}>{result}</span>}
        <span className="mono" style={{ fontSize: 11.5, marginLeft: 'auto' }}>{v.yes} yes · {v.no} no{v.other ? ` · ${v.other} other` : ''}</span>
      </div>
      <div className="motion">{v.motion || 'Roll call'}</div>
      <div className="tally" aria-hidden="true">
        <div className="yes" style={{ width: `${(v.yes / total) * 100}%` }} />
        <div className="no" style={{ width: `${(v.no / total) * 100}%` }} />
        <div className="other" style={{ width: `${(v.other / total) * 100}%` }} />
      </div>
      {yours.length > 0 && (
        <div className="your-votes">
          {yours.map(({ x, own, fol }) => (
            <button key={x.name + (x.personId ?? '')} className="person marked" onClick={() => profile(personFromRef(x.personId, x.name, p.state))}>
              <span className={cls('vote-opt', voteClass(x.option))}>{x.option}</span>
              <span className="who">{x.name}</span>
              {own && <span className="tag kind">{/senat|upper/i.test(own.office + own.chamber) ? 'Your senator' : 'Your representative'}</span>}
              {!own && fol && <span className="tag ok">Following</span>}
            </button>
          ))}
        </div>
      )}
      {voters.length > 0 && (
        <button className="linklike" style={{ alignSelf: 'flex-start' }} onClick={() => setOpen(!open)}>{open ? 'Hide the roll call' : `Show how all ${voters.length} members voted`}</button>
      )}
      {open && (
        <div className="roll">
          {Object.entries(groups).map(([opt, names]) => (
            <p key={opt}><span className={cls('vote-opt', voteClass(opt))}>{opt}</span> <b>{names.length}</b> {names.join(', ')}</p>
          ))}
        </div>
      )}
    </div>
  );
}

function History({ actions }: { actions: { date: string; org?: string; text: string }[] }) {
  const [all, setAll] = useState(false);
  const shown = all ? actions : actions.slice(0, 6);
  return (
    <section className="record-section">
      <h4 className="section-title">History</h4>
      <ol className="history">
        {shown.map((a, i) => (
          <li key={i}>
            <span className="when mono">{shortDate(a.date)}</span>
            <span className="what">{a.org && <span className="org">{a.org}</span>}{a.text}</span>
          </li>
        ))}
      </ol>
      {actions.length > 6 && (
        <button className="btn small ghost" style={{ alignSelf: 'flex-start' }} onClick={() => setAll(!all)}>{all ? 'Show fewer' : `Show all ${actions.length} actions`}</button>
      )}
    </section>
  );
}
