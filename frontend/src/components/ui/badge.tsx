import type * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '../../lib/utils';

const badgeVariants = cva(
  'inline-flex max-w-full items-center whitespace-normal break-words rounded-md border border-transparent px-2 py-0.5 text-xs font-semibold',
  {
    variants: {
      variant: {
        default: 'bg-accent text-[var(--link)]',
        secondary: 'bg-surface-raised text-muted-foreground',
        success: 'bg-[#15312c] text-success',
        warning: 'bg-[#382c19] text-warning',
        destructive: 'bg-[#311e2a] text-destructive',
      },
    },
    defaultVariants: { variant: 'secondary' },
  },
);

export function Badge({
  className,
  variant,
  ...props
}: React.ComponentProps<'span'> &
  VariantProps<typeof badgeVariants>): React.JSX.Element {
  return (
    <span
      data-slot="badge"
      className={cn(badgeVariants({ variant, className }))}
      {...props}
    />
  );
}
