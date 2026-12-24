# Arquitetura

Desenho do app. O que já existe está marcado no [roadmap](ROADMAP.md). As regras de negócio estão em [PRODUCT.md](PRODUCT.md) e
os motivos, em [DECISIONS.md](DECISIONS.md).

## Visão geral

```mermaid
flowchart LR
  P["PWA<br/>celular e computador"]
  G["Google<br/>login"]
  subgraph CR["Cloud Run"]
    S["Serviço Go<br/>API + arquivos do PWA"]
  end
  D[("Neon<br/>PostgreSQL")]
  J["Backup diário"]
  R[("R2<br/>backup criptografado")]

  P -- "mesma origem, HTTPS" --> S
  P -- "prova de identidade" --> G
  S -- "valida o login" --> G
  S --> D
  J -- "lê" --> D
  J -- "cifra e envia" --> R
```

O binário Go serve a API e os arquivos do front-end, que o Vite gera em `web/dist`. Há um deploy só, uma origem só e nenhum
CORS. Para rodar por conta própria, bastam o app e um PostgreSQL.

A API é descrita em [openapi.yaml](../api/openapi.yaml), escrito à mão. Dele saem os tipos do
cliente TypeScript, e os testes de integração conferem cada resposta do serviço contra ele.

## Convenções de dados

- **Dinheiro** é inteiro em centavos. Nunca ponto flutuante. Saída é negativa e entrada é
  positiva, como no OFX.
- **Datas de compra e de fechamento** são datas de calendário, sem hora, no fuso do usuário
  (padrão `America/Sao_Paulo`).
- **Instantes**, como criação e alteração, são gravados em UTC.
- **Divisão com resto:** os centavos que sobram vão para a primeira parcela ou parte, e a soma
  sempre bate com o total. A importação corrige o valor se o banco dividir de outro jeito.
- **Toda tabela com dados de usuário** tem `user_id`, inclusive na chave e nas referências. O
  PostgreSQL confere referências sem aplicar o Row-Level Security, então uma referência só pelo
  ID poderia apontar para o registro de outra pessoa.
- **Usuário e forma de login** ficam em tabelas separadas, para aceitar outro login no futuro.

## Importação de OFX

```mermaid
flowchart LR
  A["Arquivo OFX"] --> B["Ler em memória"]
  B --> C["Limpar dados<br/>de terceiros"]
  C --> D["Descartar<br/>já importados"]
  D --> E["Conciliar"]
  E --> F["Revisão do usuário"]
  F --> G["Gravar tudo<br/>ou nada"]
```

O arquivo original nunca é gravado. Uma importação inteira pode ser desfeita.

### Como é o OFX do Nubank

Observado em arquivos reais de dezembro de 2026:

| Fato | Consequência |
| --- | --- |
| A fatura aberta pode ser exportada | Importar o mesmo ciclo várias vezes é o uso normal |
| As faturas futuras também podem ser exportadas | Elas corrigem a previsão, sem gravar lançamentos nem chaves. Só viram importação quando abrem |
| A primeira parcela pode ser bem maior que as outras | Loja e número bastam para conciliar, com confirmação do usuário |
| O `FITID` se repete: IOF, estorno e crédito podem usar o da compra | O `FITID` sozinho não serve como chave única |
| As parcelas trazem `Parcela 2/12` no texto | A primeira importação já cria as parcelas futuras |
| O período da fatura vai de um fechamento ao outro, 7 dias antes de cada vencimento | A importação ensina o vencimento e os fechamentos |
| Uma compra da véspera da abertura pode vir na fatura | Vale a fatura em que o banco a pôs, não a data |
| Parcelas de ciclos anteriores vêm com a data de abertura do ciclo | A data não serve para conciliar parcelas |
| O pagamento da fatura aparece na conta e no cartão | Cada lado é marcado como transferência, e nenhum conta como gasto |
| O saldo da fatura aberta conta tudo desde antes dela: pagamentos, estornos e o que ficou da anterior | Saldo menos lançamentos dá quanto se devia na abertura, e o total bate com o do banco |
| O Pix traz nome, CPF parcial ou CNPJ, banco, agência e conta | O texto é limpo antes de gravar, e só o nome fica |
| A razão social de um MEI costuma terminar com o CPF inteiro | Números longos saem de qualquer lugar do texto |
| O arquivo do cartão declara `USASCII`/`1252`, mas o conteúdo é UTF-8 | A codificação declarada não é confiável |
| O CSV da conta tem os mesmos identificadores do OFX | O CSV não acrescenta nada para o Nubank |

### Deduplicação

A chave é um hash de `FITID` + valor + texto original, por conta. O hash não guarda dados de
terceiros, e usar o texto original permite melhorar a limpeza sem perder a deduplicação. A chave
fica guardada mesmo que o lançamento seja deixado de fora ou excluído, para ele não voltar.

### Conciliação com o lançamento manual

| Situação | O que o app faz |
| --- | --- |
| Mesmo valor e até 3 dias de diferença | Vincula e mantém a descrição, a categoria e a comanda |
| Mesma loja com valor até 20% diferente, ou mesmo valor em até 7 dias | Pergunta se é a mesma compra. O padrão é sim, com o valor importado |
| "São duas compras" | Mantém as duas |
| Parcela prevista | Concilia por loja, valor e número da parcela, com até 45 dias de diferença |
| Sem par | Entra como lançamento novo |

As parcelas futuras são lançamentos comuns, marcados como previstos desde o início. A importação
confirma uma por vez. Desfazer uma importação apaga o que ela criou e devolve o que foi lançado à
mão ao que era. Só a mais recente de cada conta pode ser desfeita, porque uma posterior pode ter
confirmado parcelas criadas por ela.

O app nunca soma dois lançamentos sozinho. Nada é gravado antes da revisão.

## Ciclo

O pacote `budget` calcula o ciclo sem conhecer o banco de dados. O resultado nunca é gravado: cada
consulta soma os lançamentos de novo, então uma correção vale em todo lugar na hora.

- **Nome do ciclo:** o mês em que a fatura vence. `2027-01` é o ciclo da fatura que vence em
  janeiro. Sem cartão, é o mês seguinte ao do calendário, pela mesma conta.
- **Fechamento:** os conhecidos ficam em `closings`. Os outros saem do dia do vencimento, menos 7 dias.
- **Vencimento:** o dia informado, ou o próximo dia útil. Os feriados nacionais são calculados em
  `date/business.go`, sem consultar nada fora. Um feriado novo por lei precisa entrar ali.
- **Ciclo do lançamento:** `transactions.cycle` guarda a fatura dada pelo banco, ou a prevista de
  uma parcela. Vazio, a data decide. Só a data não basta: a fatura traz compras de antes da
  abertura, e duas parcelas da mesma compra podem cair entre os mesmos dois fechamentos.
- **Valores com início:** renda, valor a guardar e gastos fixos são gravados com o ciclo em que
  passam a valer.
- **Hoje** vem do aparelho, que sabe onde a pessoa está.

## Metas

- **O que fica gravado:** a meta, com o que a pessoa já tinha, e cada confirmação em `goal_moves`. Uma
  confirmação que mexe em várias metas tem um só ID e vale inteira ou não vale.
- **Sem meta** é a soma do que foi guardado nos ciclos que já fecharam, menos o que foi posto nas metas.
- **Gasto pago por uma meta:** `transactions.goal_id`, ou `plans.goal_id` para a compra parcelada inteira. O
  ciclo o ignora, e a fatura e o limite não.
- **Meta excluída** continua no banco com `ended`, para o que ela pagou seguir fora dos ciclos.
- `users.goals_seen` guarda o último ciclo sobre o qual a pessoa já decidiu.

## Comandas

- **Parte de cada pessoa:** a tabela `shares` guarda, por lançamento, só a parte dos outros. O resto
  é do dono. Assim a fatura usa o valor inteiro, e o "posso gastar" desconta as partes.
- **Parcelas:** cada uma tem as próprias partes, inclusive as previstas. O arredondamento é feito
  dentro da parcela, então a soma das partes nunca passa do valor dela.
- **Pagamento:** é um lançamento do tipo `repayment`, com a pessoa. Num cartão, conta como pagamento
  da fatura.
- **Saldo e atraso** são calculados a cada consulta, como o ciclo. Nada fica gravado.

### Comandas ligadas

- A tabela `links` junta a pessoa de uma comanda à conta de quem aceitou o convite. Guarda também o pagamento
  avisado, que só vira lançamento quando o dono confirma.
- **Leitura:** a função `owed`, em `store/links.go`, é o único lugar em que o app lê em nome de outra pessoa. O
  dono e a comanda saem de um vínculo que o banco só entrega a quem o aceitou, e o que sai dela é uma lista
  fechada de campos, sem IDs do dono.
- **Valor oculto:** o servidor não envia os valores que a pessoa ainda não quer ver, em vez de o app escondê-los.
  Assim nenhuma tela, nem os dados guardados no aparelho, pode mostrá-los. O que está oculto é calculado a cada
  consulta, pelo fechamento da fatura e por quando o dono avisou o valor pela última vez.
- **No ciclo de quem deve,** a função `linked_debts` do banco devolve só dias e valores do que a pessoa conta.
- `link_counting` guarda desde quando a comanda conta, então mudar de ideia não mexe nos ciclos que fecharam.
- `kept_debts` guarda o que já contou quando o vínculo acaba. É a única conta que fica gravada: a comanda deixa
  de estar ao alcance, e sem a cópia os ciclos anteriores de quem devia mudariam.

## Offline

Sem conexão, o app faz só duas coisas: mostra os últimos dados e lança compras.

- Cada compra recebe um UUID no aparelho. Reenviar a mesma compra não a duplica nem desfaz uma
  edição feita depois em outro aparelho.
- A fila é enviada quando o app abre ou volta à tela com conexão, e a cada 20 segundos enquanto
  houver algo nela. O desenho não depende da Background Sync API, que tem suporte limitado entre
  navegadores.
- Compras pendentes aparecem marcadas até o servidor confirmar, e já contam no "posso gastar".
- Corrigir uma compra pendente cria outro UUID e remove antes a versão anterior, que pode ter
  chegado ao servidor sem o aparelho saber. Excluir também a remove de lá.
- O servidor guarda os IDs do que foi excluído, também ao limpar os lançamentos. Um reenvio atrasado
  não traz de volta o que foi excluído em outro aparelho.
- O que o servidor recusar fica na fila, marcado, para a pessoa corrigir.
- Se a sessão expirar, a fila espera o próximo login do mesmo usuário.
- Os arquivos do app ficam no aparelho por um service worker, que nunca guarda dados. Os dados
  ficam no `localStorage`, sem cifra: quem os protege é o bloqueio do aparelho.
- O navegador só procura uma versão nova ao carregar a página, e um app instalado pode ficar dias
  aberto. Por isso o app também procura quando a pessoa volta a ele, no máximo a cada 10 minutos. A
  troca espera se houver algo sendo digitado.
- Bloqueadores como o AdGuard apagam o `<link rel="manifest">` de quase todos os sites e podem
  esvaziar o cache. Sem o manifesto, o Android instala só uma página com barra de navegador. O app
  repõe os dois ao abrir.
- Sair da conta apaga os dados do aparelho. Se houver compras pendentes, o app avisa antes.

## Avisos

- O comando `comanda notify` roda uma vez por dia e usa as mesmas contas da tela inicial. Rodar de
  novo no mesmo dia só alcança os aparelhos em que falhou.
- O que uma pessoa faz numa comanda ligada avisa a outra na hora, dentro do próprio pedido, porque o Cloud Run
  para o processador depois da resposta. Uma falha só vai para o log: o que aconteceu já está gravado e aparece
  no app. Reenviar o mesmo pedido não repete o aviso.
- O pacote `push` cifra a mensagem para o aparelho (RFC 8291) e a assina (RFC 8292) só com a
  biblioteca padrão do Go. O serviço do navegador, do Google, da Apple ou da Mozilla, sabe que houve
  um aviso, mas não lê o conteúdo.
- Cada usuário tem a própria chave de assinatura, criada no primeiro uso. Não há nada a configurar,
  e o navegador recusa avisos de outro usuário no mesmo aparelho.
- O endereço de entrega vem do navegador, então só são aceitos os serviços conhecidos. Sem isso, o
  servidor poderia ser usado para chamar endereços internos.
- O aparelho fica preso à sessão no banco. Sair, encerrar a sessão ou sair da lista de e-mails para
  os avisos.

## Segurança

**Acesso**
- Login com Google, restrito a uma lista de e-mails guardada em secret. O usuário é
  identificado pelo `sub` do Google, não pelo e-mail.
- O login usa o fluxo de código com PKCE, `state` e `nonce`, presos ao navegador por um cookie de
  10 minutos. O e-mail precisa estar verificado e é conferido a cada login, sem ser gravado. Se a
  conta do Google não tiver nome, o e-mail aparece no lugar dele.
- Sessão opaca no banco, só com o hash do token, em cookie `HttpOnly`, `Secure` e `SameSite`.
- Tela de sessões ativas, com o navegador e o sistema de cada uma e a opção de encerrar.
- Exportar, limpar ou excluir dados exige um login de menos de 10 minutos. O Google pode não pedir a senha
  de novo, então isso protege uma sessão copiada ou esquecida aberta, não um celular desbloqueado.
- Cada sessão guarda um HMAC do e-mail que a autorizou, com o segredo do Google como chave. Quem sai
  da lista perde o acesso no pedido seguinte, e o e-mail continua fora do banco. Trocar esse segredo
  encerra todas as sessões.
- O modo local sem Google precisa ser ligado por variável. O app não inicia se ele estiver
  ligado com endereço público, no Cloud Run ou com a porta aberta para a rede.

**Bloqueio do app**
- Usa WebAuthn. O aparelho guarda a chave privada e assina um desafio que vale uma vez. O app nunca
  recebe a digital nem o rosto. O pacote `passkey` confere a assinatura com a biblioteca padrão.
- Quem bloqueia é o servidor: sem o desbloqueio, tudo responde 423, menos o próprio desbloqueio e a
  identificação do usuário. O app conta 5 minutos e o servidor 7, porque só sabe do uso uma vez
  por minuto.
- Sair fica bloqueado, e entrar de novo no mesmo navegador mantém o bloqueio. Sem isso, bastaria o
  login com Google, que pode não pedir senha num celular já conectado à conta.
- **O que ele não impede:** quem sabe o código do aparelho entra, e quem apaga os dados do site e
  entra com o Google também. Sem conexão, só o aparelho confere, e os dados guardados nele não são
  cifrados.

**Isolamento**
- Toda consulta filtra por usuário no código, e o PostgreSQL confere de novo com Row-Level
  Security.
- O app se conecta com um papel que não é dono das tabelas, porque o dono ignora as políticas
  por padrão. O usuário atual é definido por transação.
- As migrações rodam num comando à parte, `comanda migrate`, com a credencial do dono. O serviço
  nunca recebe essa credencial.
- O app não inicia se o seu papel puder ignorar o Row-Level Security ou se faltar migração.
- Login e reconhecimento da sessão acontecem antes de se saber quem é o usuário, e a tarefa dos
  avisos não tem usuário. Três funções no banco passam pela barreira para isso: `auth_sign_in`,
  `auth_session` e `push_users`, que devolve apenas os IDs de quem ligou os avisos.
- Outras quatro ligam duas pessoas, e conferem quem pede: `invitation` diz quem convidou a quem tem o código,
  `accept_invitation` cria o vínculo, `linked_debts` soma o que a pessoa conta, e `keep_debts` guarda isso
  antes de o vínculo acabar.
- Quem aceitou alcança a linha do vínculo por políticas próprias, mas não pode criar uma nem trocar quem está
  nela: essas colunas não têm permissão, e só `accept_invitation` as grava.
- O código do convite tem 40 bits, serve uma vez e vence em 7 dias. Só quem já entrou no app pode tentá-lo.

**Dados**
- O app não pede CPF, senha de banco nem número de cartão.
- De outras pessoas, guarda só o nome. Uma comanda ligada mostra a cada lado o nome da conta do outro.
- Logs não trazem valores, descrições nem e-mails.
- Os testes usam só dados fictícios. O `.gitignore` recusa extratos, e o CI procura segredos.

**Borda**
- Limite de requisições no login, limite de tamanho do arquivo e Content Security Policy.

## Hospedagem e custo

Meta de R$ 0 por mês e teto de R$ 30. Limites consultados em 22/12/2026:

| Serviço | Plano gratuito |
| --- | --- |
| [Cloud Run](https://cloud.google.com/run/pricing) | 2 milhões de requisições, 180 mil vCPU-segundos e 360 mil GiB-segundos por mês |
| [Neon](https://neon.com/pricing) | 1 GB e 100 CU-horas por projeto. Suspende após 5 min parado e restaura só as últimas 6 horas |

- A cota do Cloud Run é um desconto calculado pelo preço de Iowa. Em São Paulo, que custa mais, os 180 mil
  vCPU-segundos rendem cerca de 128 mil. Medido em 24/12/2026: dois dias com 26 envios gastaram menos de
  6 mil, incluindo as tarefas de migração, backup e avisos.
- No máximo uma instância e alerta de orçamento.
- O primeiro acesso depois de um tempo parado é mais lento. O PWA mostra os últimos dados
  enquanto espera.
- O app roda em qualquer lugar com Docker e PostgreSQL. A Oracle Cloud é o plano B.

### Backup

- Diário, cifrado antes de sair do ambiente que o gera, com destino a um bucket privado no R2.
- A chave privada fica só com o dono, fora do GitHub e da nuvem.
- Nunca é publicado como artefato do GitHub, porque o repositório é público.
- Só conta como pronto depois de uma restauração testada. O passo a passo está em
  [DEPLOY.md](DEPLOY.md).
