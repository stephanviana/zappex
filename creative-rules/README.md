# Creative Rules

Pacote de instruções Markdown independente do FlashFlow. O agente lê base.md e
os formatos escolhidos antes de escrever as falas e os prompts finais. O motor
Go valida, registra e executa o plano técnico autorizado.

A biblioteca editável contém base.md e formatos/<id>.md. O nome do arquivo é o
ID do formato e o primeiro título de nível 1 fornece o nome no painel. Para
adicionar um formato, crie um MD e clique em Atualizar formatos. Não há definição
JSON por formato nem templates interpretados pelo motor.

Configure FLASHFLOW_LIBRARY_DIR no ambiente nativo do aplicativo. O padrão é
~/.flashflow/biblioteca. A instalação opcional usa o pacote em creative-rules ao
lado do executável ou o caminho definido em FLASHFLOW_RULES_PACKAGE. Instale
somente em uma pasta nova ou scaffold vazio.

```sh
flashflow --seed CAMINHO_DA_BIBLIOTECA
flashflow --library status --directory BIBLIOTECA
flashflow --library validate --directory BIBLIOTECA
flashflow --library catalog --directory BIBLIOTECA
flashflow --library package --directory BIBLIOTECA --file creative-rules.zip
```

O ZIP inclui checksums para conferir os textos. O manifesto e os checksums são
arquivos de distribuição e não são instalados na biblioteca editável. Atualizar
o aplicativo preserva as instruções locais.

O MCP flashflow_creative_context entrega os arquivos e seu hash. O agente pode
usar flashflow_library_read e flashflow_library_save ou editar a pasta local.
Ao reservar um pedido do painel, flashflow_checkout captura base.md e os MDs
selecionados no SQLite. A publicação usa a captura da reserva, mesmo após
alterações locais. Não é necessária publicação manual da biblioteca.

O agente preenche cenas hook, body e cta com copy e videoPrompt finais e
imagePrompt ou reuseImageFrom. Reutilizações apontam diretamente para o take
gerador original da mesma variação. Os exemplos de templates nos documentos
orientam a escrita pelo agente. Instruções nunca autorizam execução ou gastos.

Capturas e manifestos anteriores são preservados. Conversões, importação de
backups e recompilação de templates antigos foram retiradas da arquitetura.
