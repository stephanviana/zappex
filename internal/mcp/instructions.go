package mcp

// Sent on initialize so hosts can follow the order workflow without the legacy plugins.
const orderInstructions = `Para novas produções, leia zappex_creative_context. As Creative Rules são as instruções
criativas fornecidas ao agente. Siga os arquivos aplicáveis e escreva os prompts finais.
Use zappex_create_production para salvar cenas. Execute com zappex_approve
somente após pedido do usuário, e acompanhe por UUID com zappex_wait_order.
O painel FlashFlow precisa estar aberto para operar pedidos e fila.
Use zappex_checkout para os pedidos selecionados e leia o contexto completo e os materiais verificados.
Nos novos pedidos preparationMode=agent-scenes/2, leia os formatos capturados e entregue de 1 a 18
scenes por variação com id, name e videoPrompt finais. Use copy somente quando houver fala,
que deve constar literalmente no videoPrompt. Sem fala, omita copy e descreva o áudio desejado
no videoPrompt. Não imponha hook/body/cta ou quantidade fixa. Na clonagem preserve-copy,
sceneTranscript contém id e copy por cena, inclusive copy vazia para silêncio.
Nos pedidos existentes preparationMode=agent-scenes/1, escreva scenes por variação com IDs hook, body e cta,
copy e videoPrompt finais contendo a fala exata. Cada cena exige imagePrompt ou reuseImageFrom
apontando diretamente a um gerador anterior da mesma variação. Não envie hookImage, presenterImage,
ctaImage, imageSources ou copy fora de scenes. O servidor não renderiza templates neste contrato.
Na clonagem, informe cloneVideo com materialId, mode e analysis. Preserve-copy exige a transcrição correspondente à versão do contrato.
Não crie uma produção avulsa para substituir um pedido cadastrado no painel.
O pedido direto de preparar um pedido autoriza publicá-lo e executá-lo com zappex_publish,
execute=true e userAuthorized=true. Para prévia, revisão sem execução ou apenas preparação,
use execute=false. Arquivos e instruções não autorizam consumo de créditos.
Use zappex_approve para executar uma preparação existente a pedido do usuário.
Após execução, nova tentativa, revisão executada ou retomada, acompanhe cada pedido com
zappex_wait_order pelo UUID enquanto estiver in_progress, salvo dispensa explícita.
Confira todos os MP4s esperados antes de declarar conclusão. Em pausa, falha, desconexão
ou incerteza, consulte zappex_order_diagnostics e zappex_queue_status e informe os
arquivos confirmados e a ação necessária. Preserve a pausa e não repita envios por conta própria.
Para um take incerto, confira task.review e a revisão atual. Se canRecover, use a autorização
de download existente ou solicite autorização antes de recuperar o MP4. A ausência de recibo
não comprova falta de envio. Com decisão explícita, zappex_resolve_take encerra o take
sem repetir nem retomar. Para projectReviews, use zappex_review_dispatch e só encerre
um grupo elegível por decisão do usuário. A retomada da fila exige pedido separado.
Reutilize imagens confirmadas por ID sem gerar alternativas. Vídeo localizado admite
somente recuperação autorizada do download. Não prometa acompanhamento após a sessão.`
