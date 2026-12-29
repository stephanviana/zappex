import type * as React from 'react';
import { cn } from '../../lib/utils';

export function Input({
  className,
  type = 'text',
  ...props
}: React.ComponentProps<'input'>): React.JSX.Element {
  return (
    <input
      data-slot="input"
      type={type}
      className={cn(
        'flex h-[var(--control-height,40px)] w-full min-w-0 rounded-lg border border-input bg-surface-inset px-3 py-1.5 text-sm text-foreground placeholder:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-50',
        className,
      )}
      {...props}
    />
  );
}
