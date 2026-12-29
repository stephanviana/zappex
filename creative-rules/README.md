# Creative Rules

Pacote de instruções Markdown independente do Zappex. O agente lê base.md e
os formatos escolhidos antes de escrever as falas e os prompts finais. O motor
Go valida, registra e executa o plano técnico autorizado.

A biblioteca editável contém base.md e formatos/<id>.md. O nome do arquivo é o
ID do formato e o primeiro título de nível 1 fornece o nome no painel. Para
adicionar um formato, crie um MD e clique em Atualizar formatos. Não há definição
JSON por formato nem templates interpretados pelo motor.

Configure ZAPPEX_LIBRARY_DIR no ambiente nativo do aplicativo. O padrão é
`~/.zappex/biblioteca`. O Zappex lê os formatos oficiais diretamente de
`creative-rules/` ao lado do executável ou de `ZAPPEX_RULES_PACKAGE` (pasta
ou ZIP). Reserve outra pasta para as edições pessoais. Os formatos oficiais e pessoais coexistem mesmo com IDs locais iguais, incluindo
as instruções de clonagem. Quando existem ambas, o pedido permite escolher a origem
da clonagem sem trocar o MP4. Pedidos antigos mantêm o identificador `clone`.
O catálogo usa IDs completos como `official/fabrica-padrao` e
`personal/fabrica-padrao`. Esses caminhos são virtuais no contexto entregue ao
agente. Na pasta pessoal, o arquivo continua em `formatos/fabrica-padrao.md`.
O editor de regras gerais permite usar a base oficial, complementar essa base
ou usar apenas a base pessoal. A escolha fica no SQLite e a pasta editável
continua contendo apenas instruções. Pedidos antigos sem origem preservam seus
identificadores e a resolução usada anteriormente. Capturas já realizadas
continuam imutáveis.

A cópia integral via `--seed` é opcional e exige pasta nova ou estrutura
inicial vazia. As consultas sem `--directory` usam o mesmo catálogo do
aplicativo. O empacotamento lê apenas a pasta indicada ou a pasta pessoal.

```sh
zappex --library catalog
zappex --seed CAMINHO_DA_BIBLIOTECA
zappex --library status --directory BIBLIOTECA
zappex --library validate --directory BIBLIOTECA
zappex --library catalog --directory BIBLIOTECA
zappex --library package --directory BIBLIOTECA --file creative-rules.zip
```

O ZIP inclui checksums para conferir os textos. O manifesto e os checksums são
arquivos de distribuição e não são instalados na biblioteca editável. Atualizar
o aplicativo preserva as instruções locais.

O MCP zappex_creative_context entrega os arquivos e seu hash. O agente pode
usar zappex_library_read e zappex_library_save ou editar a pasta local.
Ao reservar um pedido do painel, zappex_checkout captura base.md e os MDs
selecionados no SQLite. A publicação usa a captura da reserva, mesmo após
alterações locais. Não é necessária publicação manual da biblioteca.

O agente define a quantidade e a ordem das cenas conforme o formato. Cada cena
recebe id, name, videoPrompt final, copy opcional e imagePrompt ou reuseImageFrom.
Uma variação pode conter uma única cena sem fala. Reutilizações apontam diretamente para o take
gerador original da mesma variação. Os exemplos de templates nos documentos
orientam a escrita pelo agente. Instruções nunca autorizam execução ou gastos.

Capturas e manifestos anteriores são preservados. Conversões, importação de
backups e recompilação de templates antigos foram retiradas da arquitetura.

Pacotes oficiais instalados com `checksums.json` usam sua lista exata de
arquivos. Documentos antigos que permaneçam na pasta após uma atualização não
entram no catálogo. Nenhum arquivo antigo é apagado pela leitura. Arquivos
oficiais listados precisam existir e corresponder aos hashes. Pacotes em pasta
sem checksums mantêm a leitura compatível. ZIP exige checksums e rejeita
arquivos de instruções adicionais que não façam parte do manifesto.

## Instalação e atualização pela interface

Na Biblioteca, abra Pacote Creative Rules e selecione um ZIP de até 16 MB.
A prévia confere os checksums, a versão e a quantidade de formatos. Instalar
pacote grava a versão em `ZAPPEX_HOME/rules-packages/` e ativa essa origem no
SQLite. A biblioteca pessoal permanece intacta. Versões anteriores são mantidas.
Uma falha de validação mantém o pacote ativo. A seleção persistida prevalece
sobre o pacote ao lado do executável e sobre ZAPPEX_RULES_PACKAGE.

O `manifest.json` do pacote pode fornecer uma versão independente. ZIPs sem esse
manifesto recebem a identificação `local-<hash>`. Não há download automático.

Para empacotar as instruções oficiais durante o desenvolvimento, use
`pnpm package:rules`. O comando gera `release/Creative-Rules-<versão>.zip` com
Markdown, manifesto e checksums, sem compilar o aplicativo desktop. Um destino
existente é preservado. Esse comando só deve ser executado quando houver pedido
de gerar o pacote. A manutenção pelo aplicativo continua disponível em
`zappex --library package --directory PASTA --file DESTINO.zip`.

O instalador distribui um ZIP com versão e hash no nome. O arquivo de seleção
`creative-rules-package.json` aponta para esse ZIP. Pastas antigas e pacotes
anteriores permanecem intactos nas atualizações. Remover o aplicativo preserva
os arquivos dos pacotes e a biblioteca pessoal. O pacote selecionado pelo usuário
na interface continua tendo prioridade sobre a origem distribuída.
