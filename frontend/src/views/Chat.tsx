import { useEffect, useRef, useState } from 'react';
import { useApp } from '../App';
import { api, errorText, on } from '../api';
import type { Conversation, Turn } from '../types';
import { Engraving } from '../components/Art';
import { Prose } from '../components/Prose';
import { IconPlus, IconSend, IconStop, IconTrash } from '../components/Icons';
import { ago, cls, kindLabel } from '../util';

export function ChatView() {
  const { settings, stateName, model, chatTarget, go, toast } = useApp();
  const [convs, setConvs] = useState<Conversation[]>([]);
  const [current, setCurrent] = useState<Conversation | null>(null);
  const [text, setText] = useState('');
  const [answer, setAnswer] = useState<string | null>(null);
  const [prefill, setPrefill] = useState<{ done: number; total: number } | null>(null);
  const [pending, setPending] = useState<string | null>(null);
  const endRef = useRef<HTMLDivElement>(null);
  const curRef = useRef<string | null>(null);
  curRef.current = current?.id ?? null;

  const loadList = () => api.conversations().then(setConvs);

  useEffect(() => {
    loadList();
    const offT = on.token((e) => { if (e.kind === 'chat' && e.key === curRef.current) setAnswer((s) => (s ?? '') + (e.text ?? '')); });
    const offP = on.prefill((e) => { if (e.kind === 'chat' && e.key === curRef.current) setPrefill({ done: e.done ?? 0, total: e.total ?? 0 }); });
    return () => { offT(); offP(); };
  }, []);

  useEffect(() => {
    if (chatTarget) open(chatTarget);
  }, [chatTarget]);

  useEffect(() => { endRef.current?.scrollIntoView({ block: 'end' }); }, [current?.turns?.length, answer, pending]);

  const open = (id: string) => api.conversation(id).then(setCurrent).catch((e) => toast(errorText(e)));

  const send = async (q: string) => {
    q = q.trim();
    if (!q || model.busy !== '') return;
    let conv = current;
    if (!conv) {
      conv = await api.newConversation('');
      setCurrent({ ...conv, turns: [] });
      curRef.current = conv.id;
    }
    setText('');
    setPending(q);
    setAnswer(''); setPrefill(null);
    try {
      await api.ask(conv.id, q);
      const fresh = await api.conversation(conv.id);
      setCurrent(fresh);
      loadList();
    } catch (e) {
      toast(errorText(e));
      setText(q);
    } finally {
      setPending(null); setAnswer(null); setPrefill(null);
    }
  };

  const remove = async (id: string) => {
    await api.deleteConversation(id);
    if (current?.id === id) setCurrent(null);
    loadList();
  };

  const st = stateName(settings.state);
  const suggestions = [
    `What changed for ${st} residents this week?`,
    'Which proposed rules are open for public comment?',
    'Explain the newest executive actions in plain terms.',
    'What bills did Congress publish recently about health care?',
  ];
  const turns: Turn[] = current?.turns ?? [];
  const ready = model.state === 'ready';
  const busyHere = model.busy === 'chat' && model.busyKey === current?.id;

  return (
    <div className="chat-layout">
      <aside className="conv-list">
        <div className="head">
          <button className="btn" style={{ width: '100%' }} onClick={() => { setCurrent(null); go('chat', { conversation: '' }); }}>
            <IconPlus size={15} /> New chat
          </button>
        </div>
        <div className="scroll" style={{ flex: 1 }}>
          {convs.length === 0 && <div className="empty" style={{ fontSize: 13 }}>Your conversations appear here.</div>}
          {convs.map((c) => (
            <div key={c.id} className={cls('conv-item', current?.id === c.id && 'active')} onClick={() => open(c.id)} role="button">
              <div className="grow">
                <div className="t">{c.title}</div>
                <div className="d">{c.policyId ? 'About one policy · ' : ''}{ago(c.updated)}</div>
              </div>
              <button className="btn small ghost icon" title="Delete" onClick={(e) => { e.stopPropagation(); remove(c.id); }}><IconTrash size={14} /></button>
            </div>
          ))}
        </div>
      </aside>

      <section className="chat-main">
        <div className="chat-scroll">
          <div className="chat-inner">
            {turns.length === 0 && !pending ? (
              <div className="chat-hero">
                <Engraving width={340} />
                <h2>Ask about the law</h2>
                <p>Questions are answered by {model.name || 'the local model'} running on this computer, using the federal and {st} documents in your feed. Nothing you type leaves your machine.</p>
                <div className="suggestions">
                  {suggestions.map((s) => <button key={s} className="suggestion" disabled={!ready} onClick={() => send(s)}>{s}</button>)}
                </div>
              </div>
            ) : (
              <div className="thread">
                {turns.map((t, i) => <Message key={i} t={t} />)}
                {pending && <div className="msg user"><span className="who">You</span><div className="bubble">{pending}</div></div>}
                {answer !== null && (
                  <div className="msg assistant">
                    <span className="who">Policy Watch</span>
                    {answer === '' ? (
                      <span className="row muted" style={{ fontSize: 13 }}><span className="spinner" />
                        {prefill && prefill.total > 0 ? `Reading your feed · ${prefill.done.toLocaleString()} / ${prefill.total.toLocaleString()} tokens` : 'Searching your feed…'}
                      </span>
                    ) : <div className="bubble"><Prose text={answer} streaming /></div>}
                  </div>
                )}
              </div>
            )}
            <div ref={endRef} />
          </div>
        </div>
        <div className="chat-foot">
          <div className="inner">
            <div className="composer">
              <textarea className="textarea" rows={2} value={text} disabled={!ready}
                placeholder={ready ? `Ask about federal or ${st} policy…` : model.state === 'loading' ? 'The model is loading…' : 'Set up the local model in Settings first'}
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); send(text); } }} />
              {busyHere ? (
                <button className="btn icon" onClick={() => api.stop()} title="Stop"><IconStop size={13} /></button>
              ) : (
                <button className="btn primary icon" disabled={!ready || model.busy !== '' || !text.trim()} onClick={() => send(text)} title="Send"><IconSend size={16} /></button>
              )}
            </div>
            <span className="hint">Enter to send, Shift+Enter for a new line. Answers cite the documents they used; check the official text before acting on them.</span>
          </div>
        </div>
      </section>
    </div>
  );
}

function Message({ t }: { t: Turn }) {
  const { go } = useApp();
  if (t.role === 'user') {
    return <div className="msg user"><span className="who">You</span><div className="bubble">{t.content}</div></div>;
  }
  const cite = (n: number) => {
    const s = t.sources?.find((x) => x.n === n);
    if (s) go('feed', { policy: s.id });
  };
  return (
    <div className="msg assistant">
      <span className="who">Policy Watch</span>
      <div className="bubble"><Prose text={t.content} onCite={cite} /></div>
      {t.sources && t.sources.length > 0 && (
        <div className="sources">
          {t.sources.map((s) => (
            <button key={s.n} className="src-chip" onClick={() => go('feed', { policy: s.id })} title={s.title}>
              <span className="n">{s.n}</span>
              <span className="t">{s.number && !s.number.startsWith('FR Doc.') ? `${s.number} · ` : ''}{s.title}</span>
              <span className="muted mono" style={{ fontSize: 10 }}>{kindLabel(s.kind)}</span>
            </button>
          ))}
        </div>
      )}
      {t.stats && t.stats.generatedTokens > 0 && (
        <span className="stats">
          {t.stats.generatedTokens} tokens · {t.stats.genTps.toFixed(1)} tok/s
          {t.stats.cachedTokens > 0 ? ` · ${t.stats.cachedTokens.toLocaleString()} reused from cache` : ''}
        </span>
      )}
    </div>
  );
}
