# Design

Como o Comanda deve parecer e se comportar. As regras do que ele calcula estão em
[PRODUCT.md](PRODUCT.md), e os valores de cores e tamanhos, só em
[styles.css](../web/src/styles.css).

## Princípios

1. **Um número domina a tela.** No início, é o "posso gastar". A resposta vem antes de qualquer toque.
2. **Comparar vale mais que informar.** Um valor sozinho diz pouco. Diga se está acima ou abaixo do
   esperado, ou do ciclo anterior.
3. **Mesma tela, outros dados.** Trocar de mês, de categoria ou de fatura muda o conteúdo no lugar.
4. **O que parece dado se toca.** Valor, barra e linha levam ao detalhe.
5. **Pouco texto.** Se o número e o rótulo bastam, não há frase.

A referência é um app de fintech, como Visor e Nubank: número grande, superfícies claras, cantos
arredondados e quase nenhuma decoração. A diferença do Comanda é o papel.

## O papel

A comanda de papel, com a borda picotada, é a marca do app e o único elemento grande com cor.

- **Amarelo:** só o "posso gastar". Uma vez por tela.
- **Rosa, azul e verde:** a comanda de cada pessoa.
- Nunca em botões, avisos, gráficos ou fundos.

## Superfícies

- Fundo cinza claro, ou quase preto no tema escuro. O conteúdo fica em cartões, um assunto em cada.
- Dentro do cartão, linhas finas separam os itens. Não há cartão dentro de cartão: o detalhe que abre
  usa o cinza do fundo.
- Sombra só no que flutua sobre a tela, como o menu e o convite para instalar.

## Cores

| Cor | Papel |
| --- | --- |
| Tinta | Texto, gráficos, barras e o botão principal |
| Tinta suave | Rótulos e detalhes |
| Verde e vermelho | Melhorou ou piorou, sempre com seta e palavra |
| Papéis | Só as comandas |
| Cor da categoria | Só o quadrado do ícone dela |

Gráficos e barras usam a tinta e tons de cinza, não uma cor por item. Quem não distingue cores precisa
entender a tela do mesmo jeito.

## Ícones das categorias

- Cada categoria tem um ícone, escolhido em Ajustes, e a cor vem junto. É uma escolha só.
- O ícone é um traço simples dentro de um quadrado claro. Emoji não, porque muda de desenho em cada
  aparelho e disputa atenção com os números.
- Todas as cores têm a mesma força, clara no fundo e escura no traço. Só o matiz muda.
- O nome sempre aparece ao lado. O que não é categoria, como uma transferência, usa o quadrado cinza.

## Quando usar cada coisa

| Situação | Use |
| --- | --- |
| Ver outro mês, categoria ou fatura | Seletor na própria tela |
| Alternar entre assuntos parecidos | Seletor de duas a quatro opções, no topo do cartão |
| Ver o que compõe um valor | Abrir embaixo dele |
| Criar, corrigir ou confirmar | Janela |
| Contar que algo deu certo | Aviso que some, com "Desfazer" quando possível |
| Contar que algo falhou | Texto junto do que falhou, com o que fazer |
| Não há nada para mostrar | Uma frase e o botão do próximo passo |

## Números e gráficos

- Valores com centavos. Só o esperado e as diferenças, que são estimativas, vão sem eles.
- Barras de uma mesma lista começam no mesmo ponto e têm o mesmo comprimento máximo.
- O esperado é uma linha tracejada, com nome e valor. O real é uma linha cheia.
- Todo gráfico tem o resumo em texto ao lado, para quem não o vê.
- O olho no topo esconde os valores do app inteiro, inclusive o sinal. O que se está digitando aparece.
- O olho dentro de uma comanda vale só para ela, até a fatura fechar. Um valor oculto é sempre "••••", nunca zero,
  e diz quando aparece.
- Nenhum valor aparece em aviso do sistema, porque a tela bloqueada o mostra.

## Textos

Português do Brasil, direto, sem culpar a pessoa e sem comemorar. O verbo diz o que acontece.

| Evite | Prefira |
| --- | --- |
| Operação realizada com sucesso | Lançado |
| Você estourou seu orçamento! | Passei do que podia gastar |
| Erro ao processar a requisição | Não consegui salvar. Confira a conexão. |
| Comanda da Ana | Comanda de Ana |

O app fala do dinheiro na voz de quem o usa ("posso gastar"), porque é a pergunta que a pessoa se faz.
Títulos não têm artigo antes de nomes, já que o app não sabe o gênero de ninguém.

## Celular e computador

- O celular vem primeiro, e tudo precisa caber em 320 px.
- O computador tem um arranjo próprio, em duas colunas, com o menu ao lado.
- Alvos de toque com pelo menos 44 px. Nada depende de passar o mouse.
- Temas claro e escuro têm o mesmo peso. Movimento some para quem pede menos movimento.
