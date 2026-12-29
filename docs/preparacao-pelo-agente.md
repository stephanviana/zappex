# Preparação de pedidos com Markdown e cenas prontas

Novos pedidos do painel usam preparationMode=agent-scenes/2. O usuário cria um
formato escrevendo um único Markdown e o agente entrega os textos exatos que o
Zappex enviará ao Flow. Pedidos existentes preservam seus contratos.

## O que já existe

O fluxo direto com `zappex_create_production` recebe cenas e valida prompts
e reutilizações em [production.go](../internal/orders/production.go). Ele cria
uma produção com uma referência principal. Um pedido do painel pode ter vários
produtos, referências, variações e modos de clonagem. Criar uma produção avulsa
para cada variação perderia o vínculo com o pedido original.

Novos pedidos compartilham a validação de cenas com a produção direta e mantêm
o ciclo de cadastro, reserva e publicação do painel. O compilador de templates
foi removido. Capturas e manifestos históricos continuam disponíveis para leitura.
Preparações antigas sem manifesto executável exigem cadastrar um novo pedido.

## Cenas e fala definidas pelo formato

O Markdown orienta o agente sobre quantidade, nomes, ordem, imagens e fala.
O motor aceita entre 1 e 18 cenas por variação como limite técnico.
O catálogo não atribui uma quantidade fixa a cada formato. O preparo congela as
cenas finais e calcula o total exato de imagens e vídeos a executar.

Cada cena contém id único, name, videoPrompt e imagePrompt ou reuseImageFrom.
Copy é opcional. Quando presente, precisa aparecer literalmente no videoPrompt.
Omitir copy indica ausência de fala no plano. O prompt deve explicitar o áudio
desejado, pois a qualidade do resultado depende do gerador.
Revisões também aceitam copy vazia e preservam a imagem confirmada.

Os pedidos existentes com agent-scenes/1 preservam hook, body e cta com fala.
O sistema não migra seus dados. A clonagem preserve-copy em agent-scenes/2 usa
cloneVideo.sceneTranscript com id e copy por cena, inclusive sem fala.
As falas ficam protegidas entre variações e revisões.

Por exemplo, um formato pessoal pode conter apenas Markdown livre.

```markdown
# Produto Cinemático

Crie uma única cena chamada Produto, com uma imagem nova.
Mostre o produto em movimento suave sobre a bancada.
Use som ambiente, sem falas ou narração.
```

O agente converte essas instruções para uma cena final no preparo.
O aplicativo não interpreta campos, títulos ou templates desse documento.

## Da escolha do formato ao download

1. O painel lista `formatos/<id>.md` do pacote e da pasta pessoal. Em caso
   de IDs locais iguais, ambos continuam disponíveis com identidades
   `official/<id>` e `personal/<id>`. Personalizar cria uma cópia pessoal
   independente e preserva a seleção dos outros grupos.
   O nome do arquivo e a origem fornecem o ID estável. IDs antigos sem
   origem mantêm compatibilidade.
   O primeiro título de nível 1 fornece o nome de exibição, com o ID como
   alternativa. Alterar o título preserva o ID. O cadastro guarda o formato,
   as quantidades, os materiais, a referência principal e os modelos escolhidos.
   A clonagem continua exigindo o MP4 e o modo escolhido pelo usuário.
2. Na reserva, `zappex_checkout` lê `base.md` e os MDs dos formatos
   selecionados. O app valida caminhos, limites e presença de texto. Ele
   registra os caminhos e o conteúdo exato no SQLite, identifica a captura
   pelo hash e a vincula à reserva na mesma transação. Uma instrução obrigatória
   ausente deve identificar o arquivo e impedir a reserva. Renovar a reserva
   mantém a captura.
3. O MCP entrega os textos, os materiais verificados e as variações esperadas.
   O agente interpreta as regras, escolhe a composição e escreve cada fala e
   cada prompt final. Decide quais takes compartilham a imagem. Templates
   podem continuar como exemplos nos MDs, sem títulos ou marcadores exigidos
   pelo compilador. Uma ambiguidade criativa que afete o pedido deve ser
   resolvida pelo agente antes da publicação.
4. O agente envia a preparação diretamente a `zappex_publish`. O app
   valida a reserva e o plano, calcula as gerações e guarda os manifestos
   imutáveis do contrato `zappex/1` (ou `flashflow/1` em planos históricos).
   Autorização, orçamento e executor
   pertencem à operação de execução. Uma instrução no Markdown nunca pode
   autorizar gastos.
5. A fila usa os manifestos registrados, mesmo que os MDs mudem ou fiquem
   indisponíveis. O agente acompanha o pedido por UUID. Uma revisão de take
   consulta a captura e os prompts originais. Uma nova reserva pode usar
   a edição mais recente.

## Exemplo de uma variação Full POV

Em `formatos/pov.md`, o usuário pode escrever em linguagem natural que os
três takes começam na mesma foto, com voz fora da câmera. O agente traduz essa
orientação em três cenas, identificadas neste formato como hook, body e cta.

| Cena   | Imagem inicial                      | Conteúdo enviado pelo agente           |
| ------ | ----------------------------------- | -------------------------------------- |
| `hook` | Gera com `imagePrompt`              | Fala e prompt final de vídeo do Gancho |
| `body` | `reuseImageFrom` aponta para `hook` | Fala e prompt final de vídeo do Body   |
| `cta`  | `reuseImageFrom` aponta para `hook` | Fala e prompt final de vídeo do CTA    |

O app calcula uma geração de imagem e três de vídeo. Se o CTA apontar para o
Body, o app rejeita a cadeia de reutilizações. Se o agente enviar duas imagens
independentes, o plano pode ser tecnicamente válido e ainda contrariar o MD.
Por isso o agente deve conferir a composição antes de publicar. Um teto adicional de imagens por pedido é uma extensão futura. Atualmente o
app contabiliza as gerações do plano e vincula o orçamento à autorização.

## Contrato e compatibilidade

- Identificar a modalidade de preparação no cadastro e na reserva. Versões
  anteriores continuam usando seus contratos. A presença ou ausência de um
  JSON no disco não deve mudar o significado de um pedido existente.
- Manter produtos e variações em `zappex_publish`. Cada variação nova leva
  uma lista `scenes` com `id`, `name`, `videoPrompt`, `copy` opcional e exatamente um entre
  `imagePrompt` e `reuseImageFrom`. A referência aponta diretamente para um
  gerador anterior da mesma variação. O servidor define os IDs de execução,
  nomes dos arquivos e vínculos com os materiais a partir do pedido.
- Conferir cobertura exata dos produtos e variações, ordem e quantidade das cenas previstas pelo formato,
  fala literal no prompt, limites de tamanho e campos pendentes. Preservar o
  vínculo do MP4, a análise e a transcrição conferida de `preserve-copy`,
  inclusive nas revisões e entre variações do mesmo vídeo no produto.
- A biblioteca editável contém só Markdown. O transporte MCP e o banco
  continuam com dados estruturados. O histórico fica fora da pasta editável.
  O hash sozinho não permite recuperar o texto de uma revisão.
- Oferecer a nova edição separadamente. Revisar as instruções que ainda
  mandam preencher campos antigos ou delegam a montagem ao compilador.
  Preservar bibliotecas instaladas, reservas em andamento e manifestos
  anteriores, sem conversão automática.

## Validação do contrato

1. Criar um formato inédito apenas com Markdown e vê-lo em **Atualizar formatos**
   sem recompilar. Cadastrar e preparar um pedido com a pasta em modo somente leitura.
2. Alterar o MD depois da reserva e confirmar que a publicação, aprovação e
   revisão ainda usam a captura correta. Uma nova reserva recebe a alteração.
3. Conferir, com dados sintéticos, a igualdade dos prompts entre o agente e
   o manifesto, inclusive com vários produtos, clonagem e imagens reutilizadas.
4. Rejeitar uma referência cruzada, fala protegida alterada, variação omitida
   ou execução sem autorização. Verificar que a fila preserva os pedidos antigos.
