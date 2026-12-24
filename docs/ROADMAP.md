# Roadmap

Cinco entregas até a v1, sem datas. Cada uma termina em produção e utilizável.

## v1

**Pronta quando** o autor passar um ciclo inteiro só com o app e o total do ciclo no cartão
bater com a fatura do Nubank, centavo por centavo.

### 1. Base em produção
- [x] Serviço Go com PostgreSQL e migrações
- [x] Isolamento por usuário no código e no banco
- [x] Sessões e modo local
- [x] Front-end embutido
- [x] Login com Google e lista de e-mails
- [x] Limite de requisições no login
- [x] API de contas, categorias e lançamento manual
- [x] Telas de contas, categorias e lançamento manual
- [x] CI e alerta de orçamento
- [x] Produção no Cloud Run, com domínio
- [x] Backup diário, com restauração testada
- [x] Aviso quando o backup falhar
- [x] Deploy automático

**Pronta quando** um lançamento feito no celular aparece no computador, um usuário não lê os
dados de outro nem com o filtro do código removido, e um backup foi restaurado.

### 2. Importação e parcelas
- [x] OFX do Nubank, do cartão e da conta
- [x] Limpeza de dados de terceiros e deduplicação
- [x] Revisão, conciliação e opção de desfazer
- [x] Parcelas, com término, estorno e antecipação
- [x] Transferências e pagamento de fatura
- [x] Categoria lembrada por loja

**Pronta quando** importar o mesmo arquivo duas vezes não muda nada, e a primeira importação
mostra as parcelas futuras e quando cada uma acaba.

### 3. Posso gastar
- [x] Ciclo e fechamento editável
- [x] Conferir no banco que o tipo do lançamento combina com o sinal
- [x] Renda, valor a guardar e gastos fixos
- [x] "Posso gastar" e "limite livre" na tela inicial
- [x] Fixo, parcelado e ocasional
- [x] Previsão do que sai da conta
- [x] Resultado do ciclo no histórico

**Pronta quando** a tela inicial responde quanto ainda dá para gastar sem nenhum toque.

### 4. Comandas
- [x] Pessoas e comandas
- [x] Compra inteira ou dividida, com parcelas
- [x] Pagamentos, inclusive parciais
- [x] Aviso de atraso

**Pronta quando** o app mostra quanto cada pessoa deve agora e nos próximos ciclos.

### 5. Offline e controle dos dados
- [x] Últimos dados e lançamento de compras sem conexão
- [x] Exportação, limpeza dos lançamentos e exclusão da conta
- [x] Sessões ativas e novo login para ações sensíveis
- [x] Tirar alguém da lista de e-mails encerra as sessões dessa pessoa

**Pronta quando** uma compra lançada em modo avião chega ao servidor uma única vez. A partir
daqui, amigos podem ser convidados.

## Pontos em aberto

| Ponto | Como resolver | Até |
| --- | --- | --- |
| O que é o saldo do OFX numa fatura já fechada? O app só usa o da aberta | Comparar com a fatura fechada | Fim do ciclo |
| O `FITID` da parcela se mantém entre os ciclos? | Comparar duas faturas seguidas | Fim do ciclo seguinte |
| A compra do dia do fechamento cai mesmo na fatura seguinte? O app assume que sim | Conferir na fatura fechada | Fim do ciclo |
| O MCP do Nubank aceita um app próprio, e traz fatura e parcelas? | Testar quando o acesso for liberado | Sem data |
| Quanto da cota gratuita do Cloud Run vale em São Paulo? | Medir no primeiro deploy | Entrega 1 |

## Depois da v1

1. [x] Avisos de vencimento e de comanda em atraso
2. [x] Metas
3. CSV de outros bancos
4. Dados direto do Nubank, quando o MCP dele for liberado (D6)
5. Amigos ligados às suas comandas
6. [x] Bloqueio do app por biometria, e depois login próprio
7. Investimentos
8. Imposto de renda
9. Várias moedas
10. Renda variável
