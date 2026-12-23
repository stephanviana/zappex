import type * as React from 'react';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '../../lib/utils';

const badgeVariants = cva(
  'inline-flex max-w-full items-center whitespace-normal break-words rounded-md border px-2.5 py-0.5 text-xs font-semibold',
  {
    variants: {
      variant: {
        default: 'border-[#3a7066] bg-[#143731] text-primary',
        secondary: 'border-border bg-surface-raised text-muted-foreground',
        success: 'border-[#2f6b53] bg-[#123326] text-success',
        warning: 'border-[#6d5924] bg-[#2e2611] text-warning',
        destructive: 'border-[#71444e] bg-[#35232c] text-destructive',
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
