# Produto

O que o Comanda faz e as regras que valem em todo lugar. Os motivos estão em
[DECISIONS.md](DECISIONS.md).

## Objetivo

Ferramenta de uso diário do autor e, por consequência, peça de portfólio. Quando os dois
objetivos entram em conflito, o uso diário ganha.

O app deve responder, em 5 segundos:

1. Quanto ainda posso gastar neste ciclo?
2. Quanto do meu gasto é fixo, parcelado ou ocasional?
3. O que no meu cartão é de outra pessoa, e quanto ela me deve?
4. Que parcelas vêm por aí, e quando acabam?

**Usuários:** o autor e, depois, amigos convidados. Não é um produto comercial.

## Vocabulário

| Termo | Significado |
| --- | --- |
| **Ciclo** | Período entre um fechamento da fatura e o seguinte. É o "mês" do app. |
| **Posso gastar** | Quanto resta do orçamento do ciclo. |
| **Limite livre** | Quanto resta do limite do cartão. |
| **Pessoa** | Alguém que usou seu cartão ou divide um gasto. Não precisa ter conta no app. |
| **Comanda** | A conta aberta com uma pessoa: o que ela consumiu, o que já pagou e o que deve. |
| **Comanda ligada** | A comanda que a outra pessoa também vê, no app dela. |
| **Meta** | Algo para o que se junta dinheiro, com valor e, se quiser, prazo. |
| **Sem meta** | O que foi guardado e ainda não tem destino. |
| **Gasto fixo** | Recorrente, com valor certo ou estimado. |
| **Gasto parcelado** | Compra dividida em parcelas, uma por ciclo. |
| **Gasto ocasional** | Todo o resto. |

## Regras

### Ciclo

- O fechamento do cartão principal define o ciclo, inclusive para Pix e débito. O principal é o
  mais antigo com vencimento informado.
- A fatura fecha 7 dias antes do vencimento. Importar uma fatura ensina o vencimento e as datas
  certas, e o fechamento do ciclo atual também pode ser editado.
- O vencimento que cai em fim de semana ou feriado nacional passa para o próximo dia útil do banco. O
  fechamento não muda, porque conta do dia de sempre. Vale para as telas, os avisos, o limite e as
  comandas.
- Uma compra feita no dia do fechamento já pesa no ciclo seguinte.
- Quando o banco põe a compra numa fatura, vale a fatura, não a data. Cada parcela futura do
  cartão fica na sua própria fatura.
- Sem vencimento informado, o ciclo é o mês do calendário.

### Posso gastar

```
renda − valor a guardar − gastos fixos − parcelas do ciclo − gastos ocasionais − comandas a pagar
```

- A renda é fixa e o valor a guardar é configurável. Os dois valem a partir do ciclo em que são
  mudados, sem mexer nos anteriores. As entradas lançadas são só informação.
- Um estorno reduz o tipo de gasto que ele desfaz.
- As comandas a pagar só entram se a pessoa quiser. Ver [Comandas ligadas](#comandas-ligadas).
- O que uma meta paga fica fora, porque esse dinheiro foi guardado antes.
- Só entra a sua parte de cada gasto. O que está na comanda de outra pessoa fica fora.
- A compra pesa quando é feita, não quando a fatura vence.
- Pagamento de fatura e movimento entre contas próprias são transferências, nunca gastos.
- Uma tela separada mostra o que sai da conta e quando, incluindo as faturas, até o fim do
  próximo ciclo.
- Ao lançar uma compra, o app mostra antes quanto ainda dará para gastar.

### Ritmo de gastos

- Compara os gastos ocasionais até hoje com gastar o mesmo valor todo dia, do começo ao fim do ciclo.
- O total é o que sobra da renda depois de guardar, dos gastos fixos e das parcelas.
- Fixos e parcelas ficam fora, porque já estão comprometidos e caem em dias próprios. O que uma meta paga
  também fica.
- Não aparece sem renda informada, nem quando não sobra nada para gastos ocasionais.

**Virada do ciclo.** O número recomeça do zero. A sobra soma ao que foi guardado e o estouro
desconta dele. Exemplo, com R$ 700 para gastar e R$ 500 a guardar:

| Gasto ocasional | Resultado | Guardado de verdade |
| --- | --- | --- |
| R$ 550 | sobra de R$ 150 | R$ 650 |
| R$ 850 | estouro de R$ 150 | R$ 350 |

### Limite do cartão

- O usuário informa o limite, porque ele não vem no OFX.
- Tudo o que está no cartão ocupa o limite, inclusive parcelas futuras e compras de outras
  pessoas.
- Uma fatura fechada ocupa o limite até o vencimento. Depois dele, o app a considera paga.
- Para uma compra no crédito, vale o menor entre "posso gastar" e "limite livre".

### Total da fatura

O app soma como o banco, para o total ser o mesmo:

```
compras − estornos − pagamentos adiantados ± o que veio da fatura anterior
```

- Um pagamento feito até 3 dias depois do vencimento é da fatura anterior. Os seguintes são adiantados e
  abatem a fatura aberta. Os 3 dias existem porque um boleto pode demorar a cair no cartão.
- O que veio da fatura anterior sai do saldo que o banco escreve no OFX da fatura aberta: um estorno
  que ela recebeu depois de fechar, centavos que faltaram ou um valor pago a mais.
- Sem importar a fatura aberta, o app não tem esse saldo e considera a anterior paga.
- Nada disso muda o "posso gastar", porque pagar a fatura não é gasto.

### Conferir a fatura

- O usuário digita o total que o banco mostra, e o app diz se bate até o centavo. Nada é gravado.
- Se não bate, o app procura o que sozinho explica a diferença: compra perto do fechamento que o banco
  pôs em outra fatura, lançamento repetido, parcela só prevista ou sinal trocado.
- São pistas, não correções. O app não muda nenhum lançamento.

### Parcelas

- O usuário informa o total e o número de parcelas, e o app cria as futuras.
- Dá para cadastrar uma compra em andamento, por exemplo "estou na 4/10".
- Cada compra mostra a data da última parcela e quanto libera por ciclo quando acabar.
- A tela abre na próxima fatura. As parcelas da atual têm outro nome, porque o total dela, no cartão,
  inclui também as compras à vista.
- A fatura atual traz só a parcela do mês, e o app prevê as seguintes com o mesmo valor. A primeira
  pode ser maior, porque leva os centavos que sobram da divisão e às vezes mais que isso.
- Importar uma **fatura que ainda não abriu** corrige a previsão pelo que o banco tem: valores que mudam,
  parcelas que ele não vai cobrar e compras novas. A correção vale daquele mês em diante. Nada fica
  confirmado, e dá para manter uma parcela que o banco não tem.
- Se a fatura de um mês já foi importada e não trouxe uma parcela prevista, o app avisa no início e em
  Faturas. Ele não encerra nada sozinho: a compra pode ter sido cancelada, antecipada ou só atrasada.
  Até a pessoa decidir, a parcela continua contando.
- Os meses são um seletor: escolher outra fatura troca o total e a lista na mesma tela, até a última
  parcela. O total mostra quanto muda em relação ao mês anterior.
- Estorno e antecipação fazem parte da v1.

### Gastos fixos

- Podem ter valor certo ou estimado, como a conta de luz.
- O valor previsto conta desde o início do ciclo, até o real ser lançado e tomar o lugar dele.
- O app sugere o gasto fixo pela última escolha naquela loja ou pelo nome, uma vez por ciclo.
- Mudar o valor ou encerrar vale do ciclo atual em diante.

### Metas

- A pessoa cria as metas que quiser. Sem nenhuma, o app não pergunta nada sobre o que foi guardado.
- **Nenhum dinheiro entra ou sai de uma meta sem confirmação.** Criar uma meta também não separa nada. O que
  a pessoa já tinha antes do app é informado na criação.
- Quando um ciclo fecha, o que foi guardado de verdade, com a sobra, fica **sem meta**. O início pergunta uma
  vez se vai para alguma meta, e dá para deixar como está.
- O estouro do ciclo sai do que ele ia guardar e depois do que está sem meta. Se ainda faltar, o app avisa e
  a pessoa escolhe de qual meta tirar. Corrigir uma compra antiga refaz essa conta.
- Um gasto pode ser pago por uma meta. Ele entra no extrato, na categoria e na fatura, mas não muda o "posso
  gastar". Numa compra parcelada, a meta paga a compra inteira de uma vez.
- O que a meta já pagou continua contando no caminho dela: usar o dinheiro da viagem na viagem não afasta a
  meta.
- Se ela paga mais do que tinha, fica negativa até receber mais. O excesso não vai para o "posso gastar".
- O prazo é um mês do calendário. O app divide o que falta pelos ciclos até ele, arredonda para reais inteiros
  e mostra como referência. Não prevê nada para uma meta sem prazo.
- Excluir uma meta devolve o que ela tem para "sem meta". O que ela já pagou continua fora dos ciclos.

### Comandas

- Não há limite de pessoas.
- Uma compra pode ir inteira para a comanda de alguém ou ser dividida entre várias pessoas.
- "Dividir" começa em partes iguais, e os centavos que sobram ficam com o dono. Dá para digitar
  a parte de cada um.
- Numa compra parcelada, a dívida entra na comanda uma parcela por ciclo, na mesma proporção.
  Mudar a divisão de uma parcela muda também as previstas.
- O pagamento da pessoa abate a comanda e não conta como renda. Pode ser parcial ou adiantado, e
  quita primeiro o mais antigo.
- O pagamento é um lançamento na conta em que o dinheiro entrou, então a importação do extrato o
  reconhece em vez de duplicar.
- Um estorno pode ir para a comanda e diminui o que a pessoa deve.
- O total da fatura continua inteiro, porque quem paga o banco é o dono do cartão.
- O que não foi pago até o vencimento da fatura está atrasado. O app mostra o valor e desde
  quando, sem reduzir o "posso gastar".
- Na v1, cada pessoa tem uma única comanda, que continua aberta entre os ciclos.
- Uma comanda só fecha quando não há nada a pagar, nem nos próximos ciclos. O histórico fica, e
  um lançamento novo a reabre.

Na interface, o verbo é literal: "Abrir uma comanda com a Ana", "Pôr na comanda da Ana",
"Fechar a comanda".

### Comandas ligadas

- Quem tem a comanda convida, e a outra pessoa aceita no app dela. O convite é um código que serve uma vez e
  vale 7 dias. Antes de aceitar, só aparece quem convidou.
- **Quem deve vê** a comanda inteira: cada item com o nome, a data e a sua parte, os pagamentos, o vencimento e
  os próximos ciclos. "Conferir a conta" soma compras, estornos e pagamentos até o que falta.
- **Quem deve não vê** o total de uma compra dividida, quem mais entrou nela, a conta, a categoria, nem nada mais
  do outro app. Quem tem a comanda só vê o nome da conta de quem aceitou.
- Só o dono da comanda muda o que está nela.
- **"Já paguei" não abate nada.** É um aviso, um por vez. O pagamento só entra na comanda quando o dono diz que
  recebeu, e o app sugere o lançamento que já veio no extrato. Se ele não encontrar, quem pagou fica sabendo.
- **Contar no "posso gastar" é escolha de quem deve**, e começa desligado. Ligado, cada compra pesa no dia dela, a
  partir do ciclo atual, e o Pix para o dono vira movimento entre contas, para não contar duas vezes. Desligado,
  o que pesa é o Pix.
- **Quem deve escolhe quando ver o valor:** sempre, ou só quando a fatura fechar. A pergunta vem antes do primeiro
  valor aparecer, e quem ligou a comanda antes de ela existir responde ao abrir.
    - Oculta, a comanda continua em todas as telas, com os nomes e as datas. Somem os valores das faturas ainda
      abertas e dos próximos ciclos. Os pagamentos aparecem, porque são de quem os fez.
    - O valor aparece no fechamento da fatura do dono, ou antes, se ele tocar em "Avisar o valor agora". O que
      entrar depois disso volta a esperar. O dono só vê esse botão, e a data, enquanto houver algo oculto.
    - Quem deve abre o olho quando quiser, com uma confirmação, porque não dá para desver.
    - O "posso gastar" continua certo e diz que conta uma comanda oculta. Dá para deduzir o valor pela diferença.
- Qualquer um dos dois desliga quando quiser. A comanda continua com o dono. O que já contou no "posso gastar"
  de quem devia continua contando, também se o dono limpar os lançamentos ou excluir a conta.
- Cada pessoa liga uma só comanda de cada dono.

### Categorias

- O app lembra a última categoria usada em cada loja e a aplica.
- Cada categoria tem um ícone com uma cor. As iniciais já vêm com o seu, e uma nova começa com a etiqueta.
- Cada uma é comparada com o ciclo anterior na mesma altura, ou seja, faltando os mesmos dias para o
  fechamento. As parcelas contam inteiras nos dois.
- Sem comparação quando o ciclo anterior foi lançado só pela metade, como no primeiro mês de uso.
- Tocar em uma categoria mostra os gastos dela no ciclo. A busca do extrato olha os últimos 12 meses.
- A pessoa é só sugerida, porque a mesma loja pode ser sua ou de outra pessoa.

### Bloqueio do app

- Opcional, por aparelho. Pede digital, rosto ou o código do aparelho ao abrir o app e depois de 5
  minutos sem uso.
- Bloqueado, o app não mostra nenhum número, mas ainda lança compras. Elas esperam no aparelho até
  o desbloqueio.
- Quem não consegue desbloquear encerra a sessão por outro aparelho, ou apaga os dados do site e entra
  de novo.

### Avisos

- Cada aparelho liga os seus em Ajustes. No iPhone, só com o app instalado.
- Um dia antes de algo sair da conta: faturas, gastos fixos e parcelas. Se o aviso da véspera
  falhar, ele chega no dia.
- No dia seguinte ao vencimento de uma dívida de comanda, e de novo a cada mês sem pagamento.
- Comandas ligadas: na véspera do vencimento, para quem deve e ainda não avisou que pagou, e quando a fatura fecha
  e mostra um valor oculto. Na hora, quando alguém avisa que pagou, quando o pagamento não foi encontrado e quando
  o dono avisa o valor.
- O aviso diz o que é e de quem, mas não quanto, porque aparece na tela bloqueada.
- Encerrar a sessão de um aparelho encerra também os avisos dele.

### Seus dados

- Exportar gera um JSON com tudo ou uma planilha CSV com os lançamentos.
- Limpar os lançamentos serve para recomeçar. Saem os lançamentos, as parcelas, as importações, o que
  está nas comandas e os ciclos anteriores. Ficam as contas, as categorias, as pessoas, os fechamentos,
  a renda, o valor a guardar e os gastos fixos ainda ativos. As metas voltam ao que tinham no começo. A categoria lembrada de cada loja se perde.
- Excluir a conta apaga tudo, inclusive o acesso.
- Os dois valem na hora e não têm volta. As cópias de segurança cifradas ainda guardam os dados por até
  90 dias.

## Interface

A aparência e os padrões estão em [DESIGN.md](DESIGN.md). O que é regra do produto:

- "Posso gastar" domina a tela inicial, com quanto dá por dia até o fechamento.
- Logo depois, o app separa o que está na fatura, o que já ocupa as próximas, o limite livre e o que
  saiu direto da conta. Esses valores são inteiros, com a parte de outras pessoas indicada.
- Dá para esconder os valores. A escolha vale para o aparelho e continua depois de fechar o app.
- Sem renda informada, a tela inicial mostra os gastos do ciclo e convida a informar a renda.

## Fora da v1

Imposto de renda, investimentos, várias moedas, renda variável,
Open Finance, CSV e histórico anterior à fatura aberta. A ordem está no
[roadmap](ROADMAP.md#depois-da-v1).
