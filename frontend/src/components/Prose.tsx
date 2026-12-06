// Renders the model's light markdown: paragraphs, bullet and numbered lists,
// **bold**, leading labels such as "In short:" and [n] citations.
import { Fragment, type ReactNode } from 'react';

function inline(text: string, onCite?: (n: number) => void): ReactNode[] {
  const out: ReactNode[] = [];
  const re = /\*\*([^*]+)\*\*|\[(\d{1,2})\]|\*([^*\s][^*]*?)\*/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let k = 0;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    if (m[1] !== undefined) {
      out.push(<strong key={k++}>{m[1]}</strong>);
    } else if (m[3] !== undefined) {
      out.push(<em key={k++}>{m[3]}</em>);
    } else {
      const n = Number(m[2]);
      out.push(
        <button key={k++} className="cite" onClick={() => onCite?.(n)} title={`Source ${n}`}>{n}</button>,
      );
    }
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
}

const LEAD = /^(In short|Key points|Possible harms|What happens next|Bottom line|Summary)\s*:\s*/i;

export function Prose({ text, streaming, onCite }: { text: string; streaming?: boolean; onCite?: (n: number) => void }) {
  const lines = text.replace(/\r/g, '').split('\n');
  const blocks: ReactNode[] = [];
  let list: { ordered: boolean; items: string[] } | null = null;
  let para: string[] = [];
  let key = 0;

  const flushPara = () => {
    if (!para.length) return;
    const t = para.join(' ');
    const m = LEAD.exec(t);
    blocks.push(
      <p key={key++}>
        {m ? <><strong className="lead">{m[1]}:</strong> {inline(t.slice(m[0].length), onCite)}</> : inline(t, onCite)}
      </p>,
    );
    para = [];
  };
  const flushList = () => {
    if (!list) return;
    const items = list.items.map((it, i) => <li key={i}>{inline(it, onCite)}</li>);
    blocks.push(list.ordered ? <ol key={key++}>{items}</ol> : <ul key={key++}>{items}</ul>);
    list = null;
  };

  for (const raw of lines) {
    const line = raw.trim();
    const bullet = /^[-*•]\s+(.*)$/.exec(line);
    const num = /^\d{1,2}[.)]\s+(.*)$/.exec(line);
    const heading = /^#{1,4}\s+(.*)$/.exec(line);
    if (!line) { flushPara(); flushList(); continue; }
    if (bullet || num) {
      flushPara();
      const ordered = !!num;
      if (!list || list.ordered !== ordered) { flushList(); list = { ordered, items: [] }; }
      list.items.push((bullet ?? num)![1]);
      continue;
    }
    flushList();
    if (heading) { flushPara(); blocks.push(<p key={key++}><strong>{heading[1]}</strong></p>); continue; }
    if (LEAD.test(line)) flushPara(); // a label such as "Possible harms:" starts a new paragraph
    para.push(line);
  }
  flushPara();
  flushList();
  return (
    <div className="prose">
      {blocks.length ? blocks.map((b, i) => <Fragment key={i}>{b}</Fragment>) : null}
      {streaming && <span className="caret" />}
    </div>
  );
}
