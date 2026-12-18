import * as React from 'react';
import { openFolder } from '../lib/backend';
import { Button } from './ui/button';
import { Card } from './ui/card';

export function ExternalRulesPanel({
  directory,
  onError,
}: {
  directory: string;
  onError: (message: string) => void;
}): React.JSX.Element {
  return (
    <Card className="space-y-4 p-6">
      <h2 className="text-xl font-bold">Creative Rules independente</h2>
      <p>
        A biblioteca fornece as instruções criativas ao agente conectado. Peça
        ao agente para consultar as regras antes de preparar uma produção e para
        editar os formatos quando necessário.
      </p>
      <p className="break-all text-sm text-muted-foreground">{directory}</p>
      <p>
        As produções guardam os prompts finais. Alterações nas regras valem para
        novas preparações.
      </p>
      <Button
        variant="outline"
        onClick={() =>
          void openFolder('library').catch((error: unknown) =>
            onError(
              error instanceof Error
                ? error.message
                : 'Não foi possível abrir a biblioteca.',
            ),
          )
        }
      >
        Abrir pasta da biblioteca
      </Button>
    </Card>
  );
}
