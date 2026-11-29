import type { ReactNode } from 'react';

interface WinProps {
  title: ReactNode;
  right?: ReactNode;
  children?: ReactNode;
  className?: string;
}

// Terminal-style panel with a title bar
export default function Win({ title, right, children, className = '' }: WinProps) {
  return (
    <div className={'win ' + className}>
      <div className="wt">
        <span>{title}</span>
        <span className="dim">{right}</span>
      </div>
      {children}
    </div>
  );
}
