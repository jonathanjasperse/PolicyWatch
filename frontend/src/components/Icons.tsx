// A small line-icon set drawn on a 20px grid with square-ish joins, so the UI
// does not rely on emoji or a generic icon font.
import type { ReactNode, SVGProps } from 'react';

type P = SVGProps<SVGSVGElement> & { size?: number };

function Svg({ size = 18, children, ...rest }: P & { children: ReactNode }) {
  return (
    <svg width={size} height={size} viewBox="0 0 20 20" fill="none" stroke="currentColor"
      strokeWidth={1.5} strokeLinecap="square" strokeLinejoin="miter" aria-hidden="true" {...rest}>
      {children}
    </svg>
  );
}

export const IconSun = (p: P) => (
  <Svg {...p}><circle cx="10" cy="10" r="3.2" /><path d="M10 2v2.2M10 15.8V18M2 10h2.2M15.8 10H18M4.3 4.3l1.6 1.6M14.1 14.1l1.6 1.6M4.3 15.7l1.6-1.6M14.1 5.9l1.6-1.6" /></Svg>
);
export const IconMoon = (p: P) => (
  <Svg {...p}><path d="M15.5 12.6A6.5 6.5 0 0 1 7.4 4.5 6.5 6.5 0 1 0 15.5 12.6z" /></Svg>
);
export const IconFeed = (p: P) => (
  <Svg {...p}><path d="M3 4.5h14M3 10h14M3 15.5h9" /></Svg>
);
export const IconEye = (p: P) => (
  <Svg {...p}><path d="M2 10c1.8-3.4 4.6-5.2 8-5.2s6.2 1.8 8 5.2c-1.8 3.4-4.6 5.2-8 5.2S3.8 13.4 2 10z" /><circle cx="10" cy="10" r="2.4" /></Svg>
);
export const IconUser = (p: P) => (
  <Svg {...p}><circle cx="10" cy="6.5" r="3" /><path d="M4 17c.5-3.6 2.8-5.5 6-5.5s5.5 1.9 6 5.5" /></Svg>
);
export const IconBuilding = (p: P) => (
  <Svg {...p}><path d="M3 17h14M4.5 17V8.5M15.5 17V8.5M8 17v-5h4v5M3 8.5L10 3.5l7 5z" /></Svg>
);
export const IconBookmark = (p: P) => (
  <Svg {...p}><path d="M5.5 3h9v14l-4.5-3.2L5.5 17z" /></Svg>
);
export const IconBookmarkFilled = (p: P) => (
  <Svg {...p}><path d="M5.5 3h9v14l-4.5-3.2L5.5 17z" fill="currentColor" /></Svg>
);
export const IconChat = (p: P) => (
  <Svg {...p}><path d="M3 4h14v9.5H8.5L5 16.5v-3H3z" /><path d="M6.5 7.5h7M6.5 10h4.5" /></Svg>
);
export const IconPeople = (p: P) => (
  <Svg {...p}><circle cx="7.5" cy="6.5" r="2.5" /><path d="M2.5 16.5c.4-3 2.4-4.5 5-4.5s4.6 1.5 5 4.5" /><path d="M13 4.5a2.3 2.3 0 0 1 0 4.4M14.5 12.2c1.6.6 2.7 2 3 4.3" /></Svg>
);
export const IconSources = (p: P) => (
  <Svg {...p}><path d="M4 16a12 12 0 0 0 0 0" /><circle cx="4.5" cy="15.5" r="1" fill="currentColor" stroke="none" /><path d="M3.5 9.5a7 7 0 0 1 7 7M3.5 4a12.5 12.5 0 0 1 12.5 12.5" /></Svg>
);
export const IconSettings = (p: P) => (
  <Svg {...p}><path d="M3 6h8M15 6h2M3 14h2M9 14h8" /><rect x="11" y="4" width="4" height="4" /><rect x="5" y="12" width="4" height="4" /></Svg>
);
export const IconSearch = (p: P) => (
  <Svg {...p}><circle cx="8.5" cy="8.5" r="5" /><path d="M12.5 12.5L17 17" /></Svg>
);
export const IconRefresh = (p: P) => (
  <Svg {...p}><path d="M16 10a6 6 0 1 1-1.8-4.3" /><path d="M16.5 3v3.5H13" /></Svg>
);
export const IconExternal = (p: P) => (
  <Svg {...p}><path d="M11 3.5h5.5V9M16.5 3.5L9 11" /><path d="M14 12v4.5H3.5V6H8" /></Svg>
);
export const IconSend = (p: P) => (
  <Svg {...p}><path d="M3 10l14-6.5L13 17l-3-5.5z" /><path d="M10 11.5l7-8" /></Svg>
);
export const IconStop = (p: P) => (
  <Svg {...p}><rect x="5" y="5" width="10" height="10" fill="currentColor" /></Svg>
);
export const IconMail = (p: P) => (
  <Svg {...p}><rect x="2.5" y="4.5" width="15" height="11" /><path d="M2.5 5l7.5 6 7.5-6" /></Svg>
);
export const IconCopy = (p: P) => (
  <Svg {...p}><rect x="6.5" y="6.5" width="10" height="10" /><path d="M13.5 6.5v-3h-10v10h3" /></Svg>
);
export const IconClose = (p: P) => (
  <Svg {...p}><path d="M5 5l10 10M15 5L5 15" /></Svg>
);
export const IconChevron = (p: P) => (
  <Svg {...p}><path d="M7.5 4.5L13 10l-5.5 5.5" /></Svg>
);
export const IconDown = (p: P) => (
  <Svg {...p}><path d="M5 7.5l5 5 5-5" /></Svg>
);
export const IconPlus = (p: P) => (
  <Svg {...p}><path d="M10 4v12M4 10h12" /></Svg>
);
export const IconCheck = (p: P) => (
  <Svg {...p}><path d="M4 10.5l4 4 8-9" /></Svg>
);
export const IconAlert = (p: P) => (
  <Svg {...p}><path d="M10 3l8 14H2z" /><path d="M10 8v4.5" /><circle cx="10" cy="14.8" r=".6" fill="currentColor" /></Svg>
);
export const IconDownload = (p: P) => (
  <Svg {...p}><path d="M10 3v10M5.5 8.5L10 13l4.5-4.5M3.5 17h13" /></Svg>
);
export const IconChip = (p: P) => (
  <Svg {...p}><rect x="5" y="5" width="10" height="10" /><rect x="8" y="8" width="4" height="4" /><path d="M8 2.5V5M12 2.5V5M8 15v2.5M12 15v2.5M2.5 8H5M2.5 12H5M15 8h2.5M15 12h2.5" /></Svg>
);
export const IconTrash = (p: P) => (
  <Svg {...p}><path d="M3.5 5.5h13M8 5.5V3.5h4v2M5 5.5l1 11h8l1-11" /></Svg>
);
export const IconMegaphone = (p: P) => (
  <Svg {...p}><path d="M3 8v4h3l7 4V4L6 8z" /><path d="M6 12l1.2 4.5h2.3L8.5 12.6" /><path d="M16 8.2v3.6" /></Svg>
);
export const IconPhone = (p: P) => (
  <Svg {...p}><path d="M4 3h3.5l1.5 4-2 1.3a9 9 0 0 0 4.7 4.7L13 11l4 1.5V16a1 1 0 0 1-1 1C9 17 3 11 3 4a1 1 0 0 1 1-1z" /></Svg>
);
export const IconGlobe = (p: P) => (
  <Svg {...p}><circle cx="10" cy="10" r="7" /><path d="M3 10h14M10 3c2 2 2.8 4.4 2.8 7S12 15 10 17c-2-2-2.8-4.4-2.8-7S8 5 10 3z" /></Svg>
);
export const IconForm = (p: P) => (
  <Svg {...p}><rect x="3.5" y="2.5" width="13" height="15" /><path d="M6.5 6.5h7M6.5 9.5h7M6.5 12.5h4" /></Svg>
);
export const IconPin = (p: P) => (
  <Svg {...p}><path d="M10 17.5s5.5-5.2 5.5-9.5a5.5 5.5 0 0 0-11 0c0 4.3 5.5 9.5 5.5 9.5z" /><circle cx="10" cy="8" r="2" /></Svg>
);
export const IconDoc = (p: P) => (
  <Svg {...p}><path d="M5 2.5h7l3.5 3.5v11.5H5z" /><path d="M12 2.5V6h3.5M7.5 10h5.5M7.5 13h5.5" /></Svg>
);
