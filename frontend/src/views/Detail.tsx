import { useEffect, useRef, useState } from 'react';
import { useApp } from '../App';
import { api, errorText, on } from '../api';
import type { Policy, Turn } from '../types';
import { Engraving } from '../components/Art';
import { Prose } from '../components/Prose';
import {
  IconBookmark, IconBookmarkFilled, IconChat, IconExternal, IconMegaphone, IconRefresh, IconSend, IconStop,
} from '../components/Icons';
import { hearingWhen, kindLabel, shortDate } from '../util';
import { BillRecord } from '../components/BillRecord';

// policy id -> conversation id, kept for the session
const policyChats = new Map<string, string>();

const QUICK = ['Who does this affect?', 'What changes, concretely?', 'When does it take effect?', 'What are the arguments for and against?'];

export function Detail({ id, onUpdated }: { id: string | null; onUpdated: (p: Policy) => void }) {
  const { model, stateName, demand, go, toast } = useApp();
  const [p, setP] = useState<Policy | null>(null);
  const [err, setErr] = useState('');
  const [stream, setStream] = useState<string | null>(null);
  const [prefill, setPrefill] = useState<{ done: number; total: number } | null>(null);
  const [turns, setTurns] = useState<Turn[]>([]);
  const [question, setQuestion] = useState('');
  const [answer, setAnswer] = useState<string | null>(null);
  const [askPrefill, setAskPrefill] = useState<{ done: number; total: number } | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);
  const idRef = useRef(id);
  idRef.current = id;

  useEffect(() => {
    setErr(''); setStream(null); setPrefill(null); setAnswer(null); setAskPrefill(null); setTurns([]);
    if (!id) { setP(null); return; }
    let alive = true;
    api.policy(id).then((d) => { if (alive) setP(d.policy); }).catch((e) => alive && setErr(errorText(e)));
    const conv = policyChats.get(id);
    if (conv) api.conversation(conv).then((c) => alive && setTurns(c.turns ?? [])).catch(() => {});
    scrollRef.current?.scrollTo({ top: 0 });
    // a bill found by search gets its history a moment after it is opened
    const off = on.policy((pid) => {
      if (pid !== id) return;
      api.policy(id).then((d) => { if (alive) { setP(d.policy); onUpdated(d.policy); } }).catch(() => {});
    });
    return () => { alive = false; off(); };
  }, [id]);

  useEffect(() => {
    const offT = on.token((e) => {
      if (e.key === idRef.current && e.kind === 'summary') setStream((s) => (s ?? '') + (e.text ?? ''));
      if (e.kind === 'chat' && e.key === policyChats.get(idRef.current ?? '')) setAnswer((s) => (s ?? '') + (e.text ?? ''));
    });
    const offP = on.prefill((e) => {
      if (e.key === idRef.current && e.kind === 'summary') setPrefill({ done: e.done ?? 0, total: e.total ?? 0 });
      if (e.kind === 'chat' && e.key === policyChats.get(idRef.current ?? '')) setAskPrefill({ done: e.done ?? 0, total: e.total ?? 0 });
    });
    return () => { offT(); offP(); };
  }, []);

  if (!id || (!p && !err)) {
    return (
      <section className="detail">
        <div className="empty-detail">
          <Engraving width={460} />
          <h3>Read any policy in plain language</h3>
          <p>Pick an item from the feed. The local model reads the official text on this computer and explains what it does, who it affects and what happens next.</p>
        </div>
      </section>
    );
  }
  if (err || !p) return <section className="detail"><div className="detail-inner"><div className="error-box">{err}</div></div></section>;

  const summarizing = model.busy === 'summary' && model.busyKey === p.id;
  const asking = model.busy === 'chat' && model.busyKey === policyChats.get(p.id);
  const ready = model.state === 'ready';

  const summarize = async () => {
    setStream(''); setPrefill(null);
    try {
      const s = await api.summarize(p.id);
      if (s) {
        const np = { ...p, summary: s };
        setP(np); onUpdated(np);
      }
    } catch (e) {
      const m = errorText(e);
      if (!/cancel/i.test(m)) toast(m);
    } finally {
      setStream(null); setPrefill(null);
    }
  };

  const ask = async (text: string) => {
    const q = text.trim();
    if (!q) return;
    setQuestion('');
    let conv = policyChats.get(p.id);
    if (!conv) {
      const c = await api.newConversation(p.id);
      conv = c.id;
      policyChats.set(p.id, conv);
    }
    setTurns((t) => [...t, { role: 'user', content: q, at: new Date().toISOString() }]);
    setAnswer(''); setAskPrefill(null);
    try {
      const turn = await api.ask(conv, q);
      setTurns((t) => [...t, turn]);
    } catch (e) {
      toast(errorText(e));
      setTurns((t) => t.slice(0, -1));
      setQuestion(q);
    } finally {
      setAnswer(null); setAskPrefill(null);
    }
  };

  const toggleStar = async () => {
    await api.star(p.id, !p.starred);
    const np = { ...p, starred: !p.starred };
    setP(np); onUpdated(np);
  };

  const summaryText = stream ?? p.summary?.text ?? '';
  const level = p.level === 'state' ? stateName(p.state) : p.level === 'local' ? p.locality || 'Local' : 'Federal';

  return (
    <section className="detail scroll" ref={scrollRef}>
      <div className="detail-inner">
        <div className="row wrap" style={{ gap: 7 }}>
          <span className="tag kind">{kindLabel(p.kind)}</span>
          {p.level === 'state' ? <span className="tag state">{level}</span>
            : p.level === 'local' ? <span className="tag local">{p.locality || 'Local'}</span> : <span className="tag">Federal</span>}
          {p.level === 'state' && p.locality && <span className="tag local">{p.locality}</span>}
          {p.states?.filter((s) => s !== p.state).map((s) => <span key={s} className="tag">Names {stateName(s)}</span>)}
          <span className="mono muted" style={{ fontSize: 11.5, marginLeft: 'auto' }}>{shortDate(p.published)}</span>
        </div>
        <h2>{p.title}</h2>

        <div className="actions">
          <button className="btn demand" onClick={() => demand({ policy: p })}>
            <IconMegaphone size={17} /> Demand change from your representative!
          </button>
          <button className="btn" onClick={toggleStar}>
            {p.starred ? <IconBookmarkFilled size={16} /> : <IconBookmark size={16} />} {p.starred ? 'Saved' : 'Save'}
          </button>
          <button className="btn" onClick={() => api.openURL(p.url)}><IconExternal size={16} /> Official page</button>
        </div>

        <dl className="meta-grid">
          {p.number && <><dt>Identifier</dt><dd className="mono">{p.number}</dd></>}
          {p.docket && <><dt>Docket</dt><dd className="mono">{p.docket}</dd></>}
          {p.agency && <><dt>Issued by</dt><dd>{p.agency}</dd></>}
          {p.hearingAt && <><dt>Hearing</dt><dd>{hearingWhen(p.hearingAt, true)}</dd></>}
          {p.status && <><dt>Status</dt><dd>{p.status}</dd></>}
          {p.effectiveOn && <><dt>Effective</dt><dd>{shortDate(p.effectiveOn)}</dd></>}
          {p.commentsClose && <><dt>Comments close</dt><dd>{shortDate(p.commentsClose)}</dd></>}
          <><dt>Source</dt><dd>{p.sourceName}</dd></>
        </dl>

        <div className="summary-box">
          <div className="head">
            <span className="label">Summary</span>
            {p.summary && stream === null && <span className="model">{p.summary.model} · {shortDate(p.summary.createdAt)}</span>}
            {stream === null && (
              <button className="btn small" style={{ marginLeft: p.summary ? 8 : 'auto' }} disabled={!ready || model.busy !== ''} onClick={summarize}>
                {p.summary ? <><IconRefresh size={14} /> Rewrite</> : 'Summarize'}
              </button>
            )}
            {summarizing && <button className="btn small" style={{ marginLeft: 'auto' }} onClick={() => api.stop()}><IconStop size={12} /> Stop</button>}
          </div>
          {summarizing && prefill && prefill.done < prefill.total && stream === '' && (
            <div className="col" style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <span className="mono muted" style={{ fontSize: 11 }}>Reading the document · {prefill.done.toLocaleString()} / {prefill.total.toLocaleString()} tokens</span>
              <div className="progress"><div style={{ width: `${(prefill.done / Math.max(1, prefill.total)) * 100}%` }} /></div>
            </div>
          )}
          {summarizing && !prefill && stream === '' && <span className="row muted" style={{ fontSize: 13 }}><span className="spinner" /> Fetching the official text…</span>}
          {summaryText ? (
            <Prose text={summaryText} streaming={stream !== null} />
          ) : !summarizing && (
            <p className="muted" style={{ margin: 0, fontSize: 13.5 }}>
              {ready ? 'Not summarized yet. The model reads the official text and explains what it does, who it affects and how it could harm people.' : model.state === 'loading' ? 'The model is loading…' : 'Set up the local model in Settings to get summaries.'}
            </p>
          )}
        </div>

        {p.abstract && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            <h4 className="section-title">Official abstract</h4>
            <p className="abstract">{p.abstract}</p>
          </div>
        )}

        <BillRecord p={p} />

        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <h4 className="section-title">Ask about this {kindLabel(p.kind).toLowerCase()}</h4>
          {turns.length > 0 && (
            <div className="thread">
              {turns.map((t, i) => (
                <div key={i} className={`msg ${t.role}`}>
                  {t.role === 'user' ? <div className="bubble">{t.content}</div> : <div className="bubble"><Prose text={t.content} /></div>}
                </div>
              ))}
            </div>
          )}
          {answer !== null && (
            <div className="msg assistant">
              {answer === '' ? (
                <span className="row muted" style={{ fontSize: 13 }}>
                  <span className="spinner" />
                  {askPrefill && askPrefill.total > 0 ? `Reading · ${askPrefill.done.toLocaleString()} / ${askPrefill.total.toLocaleString()} tokens` : 'Finding the relevant passages…'}
                </span>
              ) : <div className="bubble"><Prose text={answer} streaming /></div>}
            </div>
          )}
          {turns.length === 0 && answer === null && (
            <div className="chips">
              {QUICK.map((q) => <button key={q} className="chip" disabled={!ready || model.busy !== ''} onClick={() => ask(q)}>{q}</button>)}
            </div>
          )}
          <div className="composer">
            <textarea className="textarea" rows={1} placeholder={ready ? `Ask a question about this ${kindLabel(p.kind).toLowerCase()}…` : 'The local model is not ready yet'}
              value={question} disabled={!ready}
              onChange={(e) => setQuestion(e.target.value)}
              onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); if (model.busy === '') ask(question); } }} />
            {asking ? (
              <button className="btn icon" onClick={() => api.stop()} title="Stop"><IconStop size={13} /></button>
            ) : (
              <button className="btn primary icon" disabled={!ready || model.busy !== '' || !question.trim()} onClick={() => ask(question)} title="Send"><IconSend size={16} /></button>
            )}
          </div>
          {policyChats.get(p.id) && (
            <button className="btn small ghost" style={{ alignSelf: 'flex-start' }} onClick={() => go('chat', { conversation: policyChats.get(p.id)! })}>
              <IconChat size={14} /> Continue in Policy chat
            </button>
          )}
          <span className="hint">Answers draw on the official text and are generated entirely on this computer. They are not legal advice.</span>
        </div>
      </div>
    </section>
  );
}
