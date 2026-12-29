import type * as React from 'react';
export function MarkdownPreview({
  text,
  omitTitle = false,
}: {
  text: string;
  omitTitle?: boolean;
}): React.JSX.Element {
  let inCode = false;
  const firstTitle = text.split('\n').findIndex((line) => /^#\s/.test(line));
  return (
    <div className="markdown-preview">
      {text.split('\n').map((line, index) => {
        if (omitTitle && index === firstTitle) return null;
        if (line.startsWith('```')) {
          inCode = !inCode;
          return null;
        }
        if (inCode) return <pre key={index}>{line || ' '}</pre>;
        const heading = /^(#{1,6})\s+(.+)$/.exec(line);
        if (heading)
          return heading[1].length === 1 ? (
            <h2 key={index}>{heading[2]}</h2>
          ) : (
            <h3 key={index}>{heading[2]}</h3>
          );
        if (!line.trim()) return <div key={index} className="h-3" />;
        return <p key={index}>{line}</p>;
      })}
    </div>
  );
}
