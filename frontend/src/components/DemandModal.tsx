import { useEffect, useMemo, useRef, useState } from 'react';
import { useApp } from '../App';
import { api, errorText, on } from '../api';
import type { LetterRequest, Official, Policy } from '../types';
import { IconClose, IconCopy, IconForm, IconMail, IconMegaphone, IconSend, IconStop } from './Icons';
import { cls, kindLabel } from '../util';

type Stance = LetterRequest['stance'];
const STANCES: { id: Stance; label: string }[] = [
  { id: 'amend', label: 'Change it' },
  { id: 'oppose', label: 'Oppose it' },
  { id: 'support', label: 'Support it' },
  { id: 'concerned', label: 'Ask questions' },
];

function salutationFor(list: Official[]) {
  if (list.length === 1) return { name: list[0].name, office: list[0].office };
  if (list.length === 0) return { name: '', office: '' };
  const short = (o: Official) => {
    const last = o.name.split(' ').slice(-1)[0];
    if (/senator/i.test(o.office)) return `Senator ${last}`;
    if (/representative|delegate/i.test(o.office)) return `Representative ${last}`;
    return o.name;
  };
  const parts = list.map(short);
  return { name: parts.slice(0, -1).join(', ') + ' and ' + parts[parts.length - 1], office: '' };
}

export function DemandModal({ target, onClose }: { target: { policy?: Policy | null; official?: Official | null }; onClose: () => void }) {
  const { boot, settings, reps, setReps, model, stateName, toast, go } = useApp();
  const [policy, setPolicy] = useState<Policy | null>(target.policy ?? null);
  const [choices, setChoices] = useState<Policy[]>([]);
  const [stance, setStance] = useState<Stance>('amend');
  const [selected, setSelected] = useState<string[]>(target.official ? [target.official.id] : []);
  const [others, setOthers] = useState('');
  const [points, setPoints] = useState('');
  const [subject, setSubject] = useState('');
  const [body, setBody] = useState('');
  const [dirty, setDirty] = useState(false);
  const [drafting, setDrafting] = useState(false);
  const [sending, setSending] = useState(false);
  const [err, setErr] = useState('');
  const [loadingReps, setLoadingReps] = useState(!reps);
  const draftRef = useRef('');

  const officials = reps?.officials ?? [];
  const chosen = officials.filter((o) => selected.includes(o.id));

  useEffect(() => {
    if (!reps) api.reps().then(setReps).catch(() => {}).finally(() => setLoadingReps(false));
    if (!target.policy) {
      Promise.all([
        api.list({ state: settings.state, level: '', kinds: [], query: '', starred: true, limit: 30 }),
        api.list({ state: settings.state, level: '', kinds: [], query: '', starred: false, limit: 40 }),
      ]).then(([a, b]) => {
        const seen = new Set<string>();
        setChoices([...a, ...b].filter((p) => !seen.has(p.id) && seen.add(p.id)));
      });
    }
    const off = on.token((e) => {
      if (e.kind === 'letter') {
        draftRef.current += e.text ?? '';
        setBody(draftRef.current);
      }
    });
    const esc = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', esc);
    return () => { off(); window.removeEventListener('keydown', esc); };
  }, []);

  // Default recipients: the official passed in, else the chamber that acts on this policy.
  useEffect(() => {
    if (target.official || selected.length || !officials.length) return;
    const lvl = policy?.level ?? 'federal';
    let pick = officials.filter((o) => o.level === lvl);
    if (!pick.length) pick = officials;
    setSelected(pick.slice(0, 3).map((o) => o.id));
  }, [officials.length, policy?.id]);

  const request = (): LetterRequest => {
    const s = salutationFor(chosen);
    return {
      policyId: policy?.id ?? '', stance, points, recipientName: s.name, recipientOffice: s.office,
      senderName: settings.name, senderAddress: settings.address,
    };
  };

  // Template letter whenever inputs change, until the user edits the text.
  useEffect(() => {
    if (dirty || drafting) return;
    if (!policy) {
      const s = salutationFor(chosen);
      const hello = s.name ? (s.office ? `Dear ${s.office.replace(/^U\.S\. /, '')} ${s.name.split(' ').slice(-1)[0]}` : `Dear ${s.name}`) : 'Dear Representative';
      setSubject('A message from your constituent');
      setBody(`${hello},\n\nAs your constituent, I am writing to ask you to act on an issue that matters to me.\n\n${points ? points + '\n\n' : ''}I would appreciate a reply explaining where you stand.\n\nSincerely,\n${settings.name}${settings.address ? '\n' + settings.address : ''}`);
      return;
    }
    api.letterTemplate(request()).then((d) => { setSubject(d.subject); setBody(d.body); }).catch(() => {});
  }, [policy?.id, stance, selected.join(','), points, dirty]);

  const draftAI = async () => {
    if (!policy) return;
    setErr(''); setDrafting(true); draftRef.current = ''; setBody('');
    try {
      const d = await api.draftLetter(request());
      setSubject(d.subject);
      if (d.body) setBody(d.body);
      setDirty(true);
    } catch (e) {
      setErr(errorText(e));
    } finally {
      setDrafting(false);
    }
  };

  const emails = useMemo(() => {
    const list = chosen.filter((o) => o.email).map((o) => o.email);
    for (const x of others.split(/[,;\s]+/)) if (x.includes('@')) list.push(x.trim());
    return Array.from(new Set(list));
  }, [chosen, others]);
  const forms = chosen.filter((o) => !o.email && (o.contactForm || o.website));
  const message = { to: emails, cc: [] as string[], subject, body };

  const openMailApp = async () => {
    setErr('');
    try {
      await api.openMail(message);
      toast('Opened in your mail app');
    } catch (e) { setErr(errorText(e)); }
  };
  const sendSMTP = async () => {
    setErr(''); setSending(true);
    try {
      await api.sendEmail(message);
      toast(`Sent to ${emails.length} recipient${emails.length === 1 ? '' : 's'}`);
      onClose();
    } catch (e) { setErr(errorText(e)); } finally { setSending(false); }
  };
  const copyLetter = async () => {
    await api.copy(`Subject: ${subject}\n\n${body}`);
    toast('Letter copied');
  };
  const openForm = async (o: Official) => {
    await api.copy(body);
    await api.openURL(o.contactForm || o.website);
    toast(o.contactForm ? `Letter copied. Paste it into ${o.name}'s form.` : `Letter copied. Use the contact page on ${o.name}'s website.`);
  };

  return (
    <div className="overlay" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div className="modal" role="dialog" aria-modal="true" aria-labelledby="demand-title">
        <div className="modal-head">
          <IconMegaphone size={26} style={{ color: 'var(--orange)', marginTop: 2 }} />
          <div className="grow">
            <h2 id="demand-title">Demand change from your representative</h2>
            <div className="sub">
              {policy ? <>{kindLabel(policy.kind)}{policy.number && !policy.number.startsWith('FR Doc.') ? ` ${policy.number}` : ''} · {policy.title}</> : 'Write to the people who represent you.'}
            </div>
          </div>
          <button className="btn ghost icon" onClick={onClose} aria-label="Close"><IconClose size={18} /></button>
        </div>

        <div className="modal-body">
          {!target.policy && (
            <div className="field">
              <label>About</label>
              <select className="select" value={policy?.id ?? ''} onChange={(e) => setPolicy(choices.find((c) => c.id === e.target.value) ?? null)}>
                <option value="">No specific policy</option>
                {choices.map((c) => <option key={c.id} value={c.id}>{c.starred ? 'Saved · ' : ''}{kindLabel(c.kind)} · {c.title.slice(0, 110)}</option>)}
              </select>
            </div>
          )}

          <div className="grid2">
            <div className="field">
              <label>Your position</label>
              <div className="seg">
                {STANCES.map((s) => (
                  <button key={s.id} className={cls(stance === s.id && 'on')} onClick={() => { setStance(s.id); setDirty(false); }}>{s.label}</button>
                ))}
              </div>
            </div>
            <div className="field">
              <label>From</label>
              <div className="row" style={{ fontSize: 13, minHeight: 34 }}>
                {settings.name ? <span>{settings.name}{settings.address ? <span className="muted"> · {settings.address}</span> : null}</span>
                  : <button className="btn small" onClick={() => { onClose(); go('settings'); }}>Add your name and address</button>}
              </div>
            </div>
          </div>

          <div className="field">
            <label>To</label>
            {loadingReps ? <div className="row muted"><span className="spinner" /> Finding your representatives…</div> : officials.length === 0 ? (
              <div className="note-box">No representatives loaded. <button className="btn small" onClick={() => { onClose(); go('reps'); }}>Look them up</button></div>
            ) : (
              <div className="recipients">
                {officials.map((o) => (
                  <label key={o.id} className="recipient">
                    <input type="checkbox" checked={selected.includes(o.id)}
                      onChange={(e) => { setSelected((s) => (e.target.checked ? [...s, o.id] : s.filter((x) => x !== o.id))); setDirty(false); }} />
                    <span className="who">{o.name} <span className="muted">· {o.office}{o.level === 'state' ? `, ${stateName(settings.state)}` : ''}</span></span>
                    <span className="how">{o.email ? o.email : o.contactForm ? 'website form' : o.website ? 'via website' : 'phone / mail only'}</span>
                  </label>
                ))}
              </div>
            )}
            <input className="input" placeholder="Other email addresses (optional, comma separated)" value={others} onChange={(e) => setOthers(e.target.value)} />
            {forms.length > 0 && <span className="hint">Members of Congress take email through forms on their websites. Use the buttons below; your letter is copied so you can paste it.</span>}
            {!reps?.districts && officials.length > 0 && <span className="hint">Only your senators are listed. <a href="#" onClick={(e) => { e.preventDefault(); onClose(); go('reps'); }}>Add your address</a> to include your House member and state legislators.</span>}
          </div>

          <div className="field">
            <label>In your own words (optional)</label>
            <textarea className="textarea" rows={2} placeholder="Why does this matter to you, your family, your work or your town?" value={points}
              onChange={(e) => { setPoints(e.target.value); setDirty(false); }} />
          </div>

          <div className="field">
            <div className="row">
              <label className="label grow">Message</label>
              {drafting ? (
                <button className="btn small" onClick={() => api.stop()}><IconStop size={12} /> Stop</button>
              ) : (
                <button className="btn small" disabled={!policy || model.state !== 'ready' || model.busy !== ''} onClick={draftAI}
                  title={model.state !== 'ready' ? 'The local model is not loaded' : 'Rewrite the letter with the local model'}>
                  Draft with local AI
                </button>
              )}
            </div>
            <input className="input" value={subject} onChange={(e) => { setSubject(e.target.value); setDirty(true); }} aria-label="Subject" />
            <textarea className="textarea" rows={11} value={body} onChange={(e) => { setBody(e.target.value); setDirty(true); }} aria-label="Message" />
          </div>
          {err && <div className="error-box">{err}</div>}
        </div>

        <div className="modal-foot">
          <button className="btn primary" disabled={!emails.length || drafting} onClick={openMailApp}><IconMail size={16} /> Open in mail app</button>
          {boot.smtpReady && <button className="btn" disabled={!emails.length || drafting || sending} onClick={sendSMTP}>{sending ? <span className="spinner" /> : <IconSend size={15} />} Send now</button>}
          {forms.map((o) => <button key={o.id} className="btn" onClick={() => openForm(o)} disabled={drafting}><IconForm size={15} /> {o.name.split(' ').slice(-1)[0]}{o.contactForm ? "'s form" : "'s website"}</button>)}
          <div className="grow" />
          <button className="btn ghost" onClick={copyLetter} disabled={drafting}><IconCopy size={15} /> Copy letter</button>
        </div>
      </div>
    </div>
  );
}
