import type { JSX } from 'react';

// Brand art: the pixel capitol mark and an engraving-style capitol
// illustration built from line work (rays, ribs, columns and hatching).

const MARK = [
  '................',
  '................',
  '.......oo.......',
  '......OOOO......',
  '......OBBO......',
  '....OOOOOOOO....',
  '...oOOOOOOOOO...',
  '..oOOOOOOOOOOO..',
  '..oOOOOOOOOOOO..',
  '.BBBBBBBBBBBBBB.',
  '..O.O.O..O.O.O..',
  '..O.O.O..O.O.O..',
  '..O.O.O..O.O.O..',
  '.OOOOOOOOOOOOOO.',
  'BBBBBBBBBBBBBBBB',
  '................',
];

const FILL: Record<string, string> = { o: '#F4A261', O: '#E8742A', B: '#8A5530' };

export function PixelMark({ size = 28 }: { size?: number }) {
  const rects: JSX.Element[] = [];
  MARK.forEach((row, y) => {
    for (let x = 0; x < row.length; x++) {
      const c = FILL[row[x]];
      if (c) rects.push(<rect key={`${x}-${y}`} x={x} y={y} width={1.02} height={1.02} fill={c} />);
    }
  });
  return (
    <svg width={size} height={size} viewBox="0 1.5 16 14" shapeRendering="crispEdges" aria-hidden="true">
      {rects}
    </svg>
  );
}

// Deterministic pseudo-random for stable line lengths.
function rand(i: number) {
  const x = Math.sin(i * 12.9898) * 43758.5453;
  return x - Math.floor(x);
}

// Engraving draws the capitol. It is `width` wide at most; with `fit`, as an
// item of a column flex box, it also shrinks to the height left for it, and
// is always drawn whole, never cropped.
export function Engraving({ width = 560, bg = 'var(--bg)', fit = false }: { width?: number; bg?: string; fit?: boolean }) {
  const cx = 300, cy = 190;
  const ink = '#E8742A', soft = '#8A5530', light = '#F4A261';

  // Sun rays fan out over the upper half from behind the dome. The view box
  // is sized from where they end, so every ray is drawn whole.
  const rays: JSX.Element[] = [];
  let minX = 0, maxX = 600, minY = 0;
  for (let i = 0; i < 120; i++) {
    const a = Math.PI + (i / 119) * Math.PI; // upper half
    const major = i % 4 === 0;
    const r0 = 120 + rand(i) * 20;
    const r1 = 200 + rand(i + 7) * 85 + (major ? 25 : 0);
    const x2 = cx + Math.cos(a) * r1, y2 = cy + Math.sin(a) * r1;
    minX = Math.min(minX, x2);
    maxX = Math.max(maxX, x2);
    minY = Math.min(minY, y2);
    rays.push(
      <line key={i} x1={cx + Math.cos(a) * r0} y1={cy + Math.sin(a) * r0} x2={x2} y2={y2}
        stroke={major ? ink : soft} strokeWidth={major ? 1.1 : 0.8} opacity={major ? 0.85 : 0.7} />,
    );
  }
  // Centered on the dome, with room around the longest rays; the ground lines
  // end at y=414.
  const pad = 16;
  const half = Math.max(cx - minX, maxX - cx) + pad;
  const top = minY - pad;
  const viewBox = `${cx - half} ${top} ${2 * half} ${430 - top}`;

  // dome: half ellipse from x=210..390 at base y=230, top y=140
  const domeL = 212, domeR = 388, domeBase = 232, domeTop = 138;
  const domePath = `M ${domeL} ${domeBase} C ${domeL} ${domeTop + 18}, ${cx - 50} ${domeTop}, ${cx} ${domeTop} C ${cx + 50} ${domeTop}, ${domeR} ${domeTop + 18}, ${domeR} ${domeBase} Z`;
  const ribs: JSX.Element[] = [];
  for (let i = 1; i < 10; i++) {
    const t = i / 10;
    const xb = domeL + (domeR - domeL) * t;
    const bend = (xb - cx) * 0.45;
    ribs.push(<path key={i} d={`M ${xb} ${domeBase} Q ${cx + bend} ${domeTop + 8}, ${cx} ${domeTop + 2}`} stroke={ink} strokeWidth={0.9} fill="none" />);
  }
  const hatch: JSX.Element[] = [];
  for (let i = 0; i < 26; i++) {
    const x = cx + 8 + i * 5;
    hatch.push(<line key={i} x1={x} y1={domeBase} x2={x + 30} y2={domeTop - 10} stroke={soft} strokeWidth={0.8} />);
  }

  const drumCols: JSX.Element[] = [];
  for (let i = 0; i <= 14; i++) {
    const x = 218 + i * (164 / 14);
    drumCols.push(<line key={i} x1={x} y1={238} x2={x} y2={268} stroke={ink} strokeWidth={1} />);
  }

  const portCols: JSX.Element[] = [];
  for (let i = 0; i <= 10; i++) {
    const x = 236 + i * (128 / 10);
    portCols.push(<line key={i} x1={x} y1={300} x2={x} y2={346} stroke={ink} strokeWidth={1.3} />);
  }

  const wing = (x0: number, dir: number) => {
    const els: JSX.Element[] = [];
    const w = 150;
    const x = dir > 0 ? x0 : x0 - w;
    els.push(<rect key="body" x={x} y={302} width={w} height={46} fill={bg} stroke={ink} strokeWidth={1.1} />);
    els.push(<line key="cornice" x1={x - 4} y1={300} x2={x + w + 4} y2={300} stroke={ink} strokeWidth={1.4} />);
    for (let i = 0; i < 9; i++) {
      const wx = x + 8 + i * 15.5;
      els.push(<rect key={`w${i}`} x={wx} y={312} width={6} height={10} fill="none" stroke={soft} strokeWidth={0.9} />);
      els.push(<rect key={`v${i}`} x={wx} y={330} width={6} height={10} fill="none" stroke={soft} strokeWidth={0.9} />);
    }
    return els;
  };

  const steps: JSX.Element[] = [];
  for (let i = 0; i < 6; i++) {
    const y = 350 + i * 5;
    const half = 80 + i * 10;
    steps.push(<line key={i} x1={cx - half} y1={y} x2={cx + half} y2={y} stroke={i % 2 ? soft : ink} strokeWidth={1} />);
  }
  const ground: JSX.Element[] = [];
  for (let i = 0; i < 5; i++) {
    const y = 386 + i * 7;
    const half = 270 - i * 40;
    ground.push(<line key={i} x1={cx - half} y1={y} x2={cx + half} y2={y} stroke={soft} strokeWidth={0.8} opacity={1 - i * 0.15} />);
  }

  return (
    <svg width={fit ? undefined : width} viewBox={viewBox} role="img" aria-label="Engraving of a capitol building"
      style={fit ? { display: 'block', width: '100%', maxWidth: width, height: 'auto', flex: '0 1 auto', minHeight: 0 } : { display: 'block', maxWidth: '100%', height: 'auto' }}>
      <defs>
        <clipPath id="domeClip"><path d={domePath} /></clipPath>
      </defs>
      <g>{rays}</g>
      {/* wings */}
      {wing(cx + 72, 1)}
      {wing(cx - 72, -1)}
      {/* central block */}
      <rect x={226} y={290} width={148} height={58} fill={bg} stroke={ink} strokeWidth={1.2} />
      <line x1={220} y1={290} x2={380} y2={290} stroke={ink} strokeWidth={1.6} />
      <line x1={224} y1={296} x2={376} y2={296} stroke={soft} strokeWidth={1} />
      {portCols}
      {/* pediment */}
      <path d={`M 230 290 L ${cx} 268 L 370 290 Z`} fill={bg} stroke={ink} strokeWidth={1.3} />
      <path d={`M 246 287 L ${cx} 273 L 354 287`} fill="none" stroke={soft} strokeWidth={0.9} />
      {/* drum */}
      <rect x={214} y={236} width={172} height={34} fill={bg} stroke={ink} strokeWidth={1.2} />
      {drumCols}
      <line x1={208} y1={236} x2={392} y2={236} stroke={ink} strokeWidth={1.6} />
      <line x1={210} y1={270} x2={390} y2={270} stroke={ink} strokeWidth={1.4} />
      {/* dome */}
      <path d={domePath} fill={bg} stroke={ink} strokeWidth={1.5} />
      <g clipPath="url(#domeClip)">{hatch}</g>
      {ribs}
      <path d={`M ${domeL + 14} ${domeBase - 26} Q ${cx} ${domeBase - 44}, ${domeR - 14} ${domeBase - 26}`} stroke={soft} strokeWidth={1} fill="none" />
      {/* lantern and statue */}
      <rect x={cx - 15} y={domeTop - 30} width={30} height={30} fill={bg} stroke={ink} strokeWidth={1.3} />
      {[0, 1, 2, 3].map((i) => (
        <line key={i} x1={cx - 9 + i * 6} y1={domeTop - 26} x2={cx - 9 + i * 6} y2={domeTop - 4} stroke={ink} strokeWidth={1} />
      ))}
      <path d={`M ${cx - 19} ${domeTop - 30} L ${cx} ${domeTop - 44} L ${cx + 19} ${domeTop - 30} Z`} fill={bg} stroke={ink} strokeWidth={1.3} />
      <line x1={cx} y1={domeTop - 44} x2={cx} y2={domeTop - 62} stroke={light} strokeWidth={1.6} />
      <circle cx={cx} cy={domeTop - 66} r={3.5} fill={bg} stroke={light} strokeWidth={1.4} />
      {steps}
      {ground}
    </svg>
  );
}
