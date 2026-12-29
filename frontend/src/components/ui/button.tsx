import * as React from 'react';
import { Slot } from '@radix-ui/react-slot';
import { cva, type VariantProps } from 'class-variance-authority';
import { cn } from '../../lib/utils';

const buttonVariants = cva(
  'inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-lg text-sm font-semibold transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-45',
  {
    variants: {
      variant: {
        default: 'bg-primary text-primary-foreground hover:bg-[#896bff]',
        outline:
          'border border-input bg-surface-raised text-foreground hover:border-muted-foreground hover:bg-[#272b39]',
        secondary:
          'border border-input bg-surface-raised text-foreground hover:border-muted-foreground hover:bg-[#272b39]',
        destructive:
          'border border-transparent bg-[#311e2a] text-destructive hover:border-destructive hover:bg-[#422332]',
        ghost: 'text-[var(--link)] hover:bg-accent hover:text-[#c5baff]',
      },
      size: {
        default: 'h-[var(--control-height,38px)] px-3.5 py-2',
        sm: 'h-[var(--control-height,36px)] rounded-lg px-3 text-[13px]',
        icon: 'h-9 w-9 p-0',
      },
    },
    defaultVariants: { variant: 'default', size: 'default' },
  },
);

export function Button({
  className,
  variant,
  size,
  asChild = false,
  type = 'button',
  ...props
}: React.ComponentProps<'button'> &
  VariantProps<typeof buttonVariants> & {
    asChild?: boolean;
  }): React.JSX.Element {
  const Comp = asChild ? Slot : 'button';
  return (
    <Comp
      data-slot="button"
      type={asChild ? undefined : type}
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  );
}
