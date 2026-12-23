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

const ICON_PATHS: Record<IconName, string[]> = {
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
  book: ['M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1 0-5H20'],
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
  name: IconName;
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
