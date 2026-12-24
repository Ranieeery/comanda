# Decisões

Decisões tomadas no planejamento, em 22/12/2026. Para mudar uma, acrescente uma nova entrada e
marque a antiga como substituída.

## Produto

### D1. Uso diário antes de portfólio
**Por quê:** o uso real gera problemas reais, que valem mais numa entrevista do que recursos
feitos para impressionar. Apps como o Visor já cobrem boa parte do escopo. O que justifica este
são as comandas, o ciclo pelo fechamento, o custo zero e o controle dos próprios dados.

### D2. O mês vai de um fechamento ao outro
**Descartado:** mês do calendário e mês do vencimento da fatura.
**Por quê:** a compra pesa na hora em que é feita, e o total do ciclo no cartão pode ser
comparado com a fatura.

### D3. O ciclo começa do zero
**Descartado:** levar a sobra ou o estouro para o ciclo seguinte.
**Por quê:** o número continua simples. O estouro não some: aparece como dinheiro que deixou de
ser guardado.

### D4. Dois números para o cartão
**Por quê:** a compra de outra pessoa não consome seu orçamento, mas ocupa seu limite. Um número
só esconderia uma das duas coisas.

### D5. A comanda é o centro da divisão de gastos
**Por quê:** dá nome ao app e descreve a relação inteira com uma pessoa, em vez de dívidas
soltas. Pessoas não precisam de conta, mas podem ser ligadas a uma (D29).

### D6. Entrada manual e OFX
**Descartado na v1:** CSV, Open Finance e leitura de notificações do banco.
**Por quê:** o lançamento manual cobre a hora da compra, e o OFX corrige o que faltou. Ler notificações
exigiria um app nativo.

**Open Finance, revisto em 23/12/2026:** continua fora. Pela Pluggy, o
[plano comercial](https://www.pluggy.ai/en/pricing) não cabe no orçamento, e o
[acesso pessoal](https://www.pluggy.ai/meu-pluggy) é gratuito, mas só para as contas do próprio CPF. Ele
serviria ao autor, não aos convidados, e passaria os dados por mais uma empresa. A escolha é esperar o
[MCP do Nubank](https://nu-mcp.nubank.com.br/), que está sendo liberado aos poucos. Falta saber se ele
aceita um app próprio, e não só assistentes de IA, e se traz fatura e parcelas.

### D7. O nome é Comanda
**Contra:** a palavra é comum em sistemas para restaurantes.
**Por quê:** é concreta, fácil de lembrar e vira linguagem dentro do app. Não foi feita pesquisa
de marca.

## Técnica

### D8. PWA em vez de app nativo
**Por quê:** um código só para computador, Android e iOS. Instalar um app nativo no iPhone de
amigos exigiria, na prática, o programa pago da Apple. Na tela de início, o PWA do iOS
[aceita push](https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/).

### D9. Só Go, num único serviço
**Descartado:** Java, e Java com Go.
**Por quê:** inicia rápido e usa pouca memória, o que ajuda num plano gratuito que desliga
quando está parado. Dois serviços para poucos usuários seriam complexidade sem motivo.

### D10. React embutido no binário
**Por quê:** um deploy e uma origem. O autor já usa React, Vite e TypeScript em outro PWA.

### D11. Offline só para ver e lançar
**Descartado:** sincronização completa.
**Por quê:** só inserir evita conflitos de edição. A conciliação já resolve compras repetidas.

### D12. Google com lista de e-mails
**Descartado:** chave de convite e, por ora, login próprio.
**Por quê:** o Google já comprova o e-mail, então a chave seria redundante. O login próprio
entra depois sem migração, porque usuário e forma de login ficam separados.

### D13. Sessão no banco em vez de JWT
**Por quê:** há um só cliente, na mesma origem. A sessão no banco pode ser encerrada na hora e
dispensa a rotação de tokens.

### D14. Cloud Run e Neon
**Descartado:** VM gratuita da Oracle, mantida como plano B.
**Por quê:** não há servidor para administrar. A Oracle
[pode recuperar VMs gratuitas ociosas](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm),
que é o perfil deste app.

### D15. Row-Level Security além do filtro no código
**Por quê:** um filtro esquecido numa consulta mostraria os dados financeiros de outra pessoa.
O banco é a segunda barreira.

### D16. Repositório público com licença MIT
**Por quê:** a segurança não depende de esconder o código. A licença exclui garantia e
responsabilidade sobre o software, mas não sobre os dados de amigos na instância do autor. Por
isso, convites só depois da entrega 5.

### D17. O contrato da API vem antes do código
**Descartado:** gerar o servidor a partir do contrato, ou o contrato a partir do servidor.
**Por quê:** um arquivo só descreve a API para os dois lados. Os testes acusam qualquer resposta
fora dele, sem código gerado no serviço.

### D18. Poucas dependências no front-end
**Escolhido:** React, TanStack Query e CSS puro. As telas ficam depois do `#` da URL.
**Descartado:** biblioteca de componentes, de rotas e de formulários.
**Por quê:** são poucas telas. O TanStack Query relê os dados quando o app volta ao primeiro plano,
o que mantém celular e computador iguais.

### D19. Um Worker do Cloudflare na frente do Cloud Run
**Descartado:** domínio próprio do Cloud Run, que não existe em São Paulo e ainda é prévia, e o
balanceador do Google, que é cobrado à parte.
**Por quê:** o plano gratuito cobre 100 mil requisições por dia. O serviço só aceita quem traz o
segredo do Worker, então ninguém o alcança por fora. Em troca, o Cloudflare vê o tráfego.

### D20. O ciclo é calculado, não gravado
**Descartado:** gravar o total de cada ciclo quando ele fecha.
**Por quê:** corrigir uma compra antiga corrige o resultado sem nenhum passo extra. São algumas
centenas de lançamentos por ciclo, então somar tudo de novo não pesa.

### D21. A renda vem do plano, não das entradas lançadas
**Descartado:** somar o que entrou na conta.
**Por quê:** o salário cai num dia do ciclo, e antes dele o app diria que não dá para gastar nada.
Entradas avulsas, como um reembolso, também não devem virar gasto sem decisão.

### D22. O pagamento da comanda é um lançamento comum
**Descartado:** uma tabela só de pagamentos.
**Por quê:** o Pix da pessoa também vem no extrato. Como lançamento, ele passa pela mesma
conciliação das compras. Em troca, todo pagamento precisa de uma conta. Quem recebe em dinheiro
pode criar a conta "Dinheiro".

### D23. Offline sem bibliotecas novas
**Descartado:** Workbox e um banco de dados no navegador.
**Por quê:** o service worker só guarda sete arquivos, e os dados cabem com folga no
`localStorage`. A fila aceita só lançamentos novos, então não há conflito de edição a resolver.

### D24. Avisos por Web Push, sem biblioteca e sem valores
**Descartado:** e-mail, que exigiria guardar o endereço, e uma biblioteca de Web Push.
**Por quê:** o padrão funciona no Android, no iPhone e no computador, sem custo. O Go já traz toda a
criptografia, e o exemplo oficial da norma está nos testes. O aviso não mostra valores porque
aparece na tela bloqueada.

### D25. Bloqueio por sessão com WebAuthn, sem trocar o login
**Descartado:** usar a passkey como login, uma biblioteca de WebAuthn e um código próprio do app.
**Por quê:** o login com Google já funciona, e o que faltava era proteger o celular já desbloqueado.
Um código próprio seria mais fraco que o do aparelho. Como a chave só precisa provar que é o mesmo
aparelho, não há atestado para conferir, e o que sobra cabe em um arquivo.

### D26. O ícone da categoria traz a cor
**Descartado:** emoji, e escolher ícone e cor separados.
**Por quê:** emoji muda de desenho em cada aparelho e pesa mais que os números. Com a cor no ícone, é um
toque só, e ninguém monta uma combinação ilegível. O banco guarda só o nome do ícone, então mudar o
desenho ou a cor não mexe nos dados. Um ícone novo precisa entrar no contrato, no servidor e no app.

### D27. O dinheiro só vai para uma meta com confirmação
**Descartado:** dividir sozinho o que foi guardado, por ordem de prioridade ou por um valor fixo de cada meta.
**Por quê:** uma meta é uma escolha da pessoa, e o app mudaria valores que ela não pediu. Sem divisão automática
também não é preciso decidir quem perde quando falta. Em troca, é um passo a mais por ciclo, que o início lembra.

### D28. "Sem meta" é calculado, e uma meta excluída fica no banco
**Descartado:** gravar o saldo guardado, e apagar a meta de vez.
**Por quê:** o saldo sai dos ciclos que já fecharam, como tudo no app (D20), então corrigir uma compra antiga o
corrige. Se a meta sumisse do banco, o que ela pagou voltaria a pesar nos ciclos, e o "posso gastar" mudaria.

### D29. A comanda ligada é vista, não copiada
**Descartado:** gravar em cada conta uma cópia dos lançamentos, e um espaço comum aos dois.
**Por quê:** com uma fonte só, corrigir uma compra corrige os dois lados, e não há o que sincronizar. Quem usou o
cartão não muda a comanda, porque quem paga o banco é o dono. O convite é um código, e não um e-mail, porque o
app não guarda endereços.

### D30. O pagamento avisado só vale quando confirmado
**Descartado:** abater na hora em que a pessoa diz que pagou.
**Por quê:** a comanda é a conta do dono, e só ele sabe se o dinheiro entrou. A confirmação também encontra o Pix que
já veio no extrato, em vez de duplicar. Em troca, o saldo dos dois lados demora um toque a mais.

### D31. O que se deve só conta no "posso gastar" de quem escolher
**Descartado:** contar sempre, e nunca contar.
**Por quê:** quem lança o Pix como gasto já tem o valor no ciclo, e contar a compra também o dobraria. Quem prefere ver
o peso na hora da compra liga a opção, e o Pix passa a ser só movimento de dinheiro.

### D32. Quem deve pode não ver o valor, mas sempre vê a dívida
**Descartado:** esconder a comanda inteira, perguntar só depois de ela aparecer, e configurar quantos dias antes mostrar.
**Por quê:** quem esquece a dívida toma um susto no vencimento, e quem já viu o valor não tem mais o que esconder.
No fechamento o valor praticamente para de mudar, e ainda sobram dias para pagar. O dono sabe da escolha, porque
senão pensaria que a pessoa já viu quanto deve.
