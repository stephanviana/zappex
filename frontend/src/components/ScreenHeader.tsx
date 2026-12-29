import type * as React from 'react';
export function ScreenHeader({
  title,
  badge,
  children,
}: {
  title: string;
  badge?: React.ReactNode;
  children?: React.ReactNode;
}): React.JSX.Element {
  return (
    <header className="screen-header">
      <h1>{title}</h1>
      {badge}
      <div className="screen-header-actions">{children}</div>
    </header>
  );
}
