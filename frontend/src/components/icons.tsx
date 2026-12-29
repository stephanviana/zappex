import type * as React from 'react';

export type IconName =
  | 'package'
  | 'image'
  | 'paperclip'
  | 'video'
  | 'plus'
  | 'trash'
  | 'refresh'
  | 'chevron'
  | 'down'
  | 'check'
  | 'book'
  | 'folder'
  | 'warning'
  | 'upload'
  | 'download'
  | 'plug'
  | 'play'
  | 'pause'
  | 'terminal';
export type NavigationIcon =
  | 'layers'
  | 'queue'
  | 'settings'
  | 'panel'
  | 'search'
  | 'copy'
  | 'close'
  | 'file'
  | 'edit'
  | 'clapperboard'
  | 'confirmed'
  | 'clock'
  | 'activity'
  | 'shield'
  | 'globe'
  | 'bolt'
  | 'bell'
  | 'minus'
  | 'more'
  | 'archive';

const ICON_PATHS: Record<IconName | NavigationIcon, string[]> = {
  layers: ['m12 3 10 5-10 5L2 8Z', 'm2 12 10 5 10-5M2 16l10 5 10-5'],
  queue: ['M3 5h18M3 12h8M3 19h8', 'm15 10 6 4-6 4Z'],
  settings: ['M3 6h7m4 0h7M3 18h11m4 0h3', 'M10 3v6M14 15v6'],
  panel: [
    'M4 3h16a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1ZM9 3v18',
    'm16 9-3 3 3 3',
  ],
  search: ['M21 21l-5-5', 'M18 10a8 8 0 1 1-16 0 8 8 0 0 1 16 0Z'],
  copy: ['M9 9h12v12H9Z', 'M5 15H3V3h12v2'],
  close: ['m6 6 12 12M6 18 18 6'],
  file: ['M14 2H5v20h14V7Z', 'M14 2v5h5M8 12h8M8 16h6'],
  edit: ['m16 3 5 5-12 12-6 1 1-6Z', 'm14 5 5 5'],
  clapperboard: [
    'm3 10-1-4 18-4 1 4-18 4ZM3 10h18v10a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1Z',
    'm7 5 3 3m3-4 3 3',
  ],
  confirmed: ['M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0Z', 'm8 12 3 3 5-6'],
  clock: ['M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0Z', 'M12 6v6l4 2'],
  activity: ['M2 12h5l3-9 4 18 3-9h5'],
  shield: ['m12 2 9 4v6c0 5-9 10-9 10S3 17 3 12V6Z', 'm8 12 3 3 5-6'],
  globe: [
    'M22 12a10 10 0 1 1-20 0 10 10 0 0 1 20 0ZM2 12h20',
    'M12 2a20 20 0 0 1 0 20 20 20 0 0 1 0-20Z',
  ],
  bolt: ['m13 2-9 12h7l-1 8 10-13h-7Z'],
  bell: ['M18 8a6 6 0 0 0-12 0c0 7-3 7-3 9h18c0-2-3-2-3-9M10 21h4'],
  minus: ['M5 12h14'],
  more: ['M5 12h.01M12 12h.01M19 12h.01'],
  archive: ['M3 3h18v4H3ZM5 7v14h14V7M10 12h4'],
  package: ['m12 2 9 5v10l-9 5-9-5V7Z', 'm3 7 9 5 9-5M12 12v10M7.5 4.5l9 5v5'],
  image: [
    'M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2Z',
    'm3 17 5-5 4 4 4-6 5 7',
    'M8 7h.01',
  ],
  paperclip: [
    'm8 12 7-7a4 4 0 0 1 6 6L10 22a6 6 0 0 1-8-8L13 3a2 2 0 0 1 3 3L5 17',
  ],
  video: [
    'M15 9l6-4v14l-6-4M4 5h9a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2Z',
    'm7 9 4 3-4 3Z',
  ],
  plus: ['M12 5v14M5 12h14'],
  trash: ['M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7M14 10v7'],
  refresh: [
    'M20 7v5h-5M4 17v-5h5M6 6a8 8 0 0 1 13 2l1 4M4 12l1 4a8 8 0 0 0 13 2',
  ],
  chevron: ['m8 4 8 8-8 8'],
  down: ['m6 9 6 6 6-6'],
  check: ['m5 12 4 4L19 6'],
  book: [
    'M12 5C10 3 5 3 2 4v16c3-1 8-1 10 1 2-2 7-2 10-1V4c-3-1-8-1-10 1Zm0 0v16',
  ],
  folder: [
    'M4 20h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.93a2 2 0 0 1-1.66-.9l-.82-1.2A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13c0 1.1.9 2 2 2Z',
  ],
  warning: [
    'm10.3 3.9-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.7-3.1l-8-14a2 2 0 0 0-3.4 0Z',
    'M12 9v4M12 17h.01',
  ],
  upload: ['M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M17 8l-5-5-5 5M12 3v12'],
  download: ['M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3'],
  plug: ['M12 22v-5M9 8V2M15 8V2M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z'],
  play: ['M6 4l14 8-14 8Z'],
  pause: ['M6 4h4v16H6ZM14 4h4v16h-4Z'],
  terminal: ['m4 17 6-6-6-6M12 19h8'],
};

export function Icon({
  name,
  className = 'h-4 w-4 shrink-0',
}: {
  name: IconName | NavigationIcon;
  className?: string;
}): React.JSX.Element {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={1.75}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
      className={className}
    >
      {ICON_PATHS[name].map((d, index) => (
        <path key={index} d={d} />
      ))}
    </svg>
  );
}
