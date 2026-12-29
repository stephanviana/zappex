import * as React from 'react';
import changelog from '../../../CHANGELOG.md?raw';
import { Button } from './ui/button';
import { MarkdownPreview } from './MarkdownPreview';
import { Icon } from './icons';

export function AboutDialog(): React.JSX.Element {
  const dialog = React.useRef<HTMLDialogElement>(null);
  return (
    <>
      <Button variant="outline" onClick={() => dialog.current?.showModal()}>
        Sobre o Zappex
      </Button>
      <dialog
        ref={dialog}
        className="document-dialog"
        aria-label="Sobre o Zappex"
      >
        <header className="panel-heading">
          <h2>Zappex · {__APP_VERSION__}</h2>
          <Button
            variant="ghost"
            size="icon"
            aria-label="Fechar histórico de alterações"
            onClick={() => dialog.current?.close()}
          >
            <Icon name="close" />
          </Button>
        </header>
        <div className="scroll-area">
          <MarkdownPreview text={changelog} />
        </div>
      </dialog>
    </>
  );
}
