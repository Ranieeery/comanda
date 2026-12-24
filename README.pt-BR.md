[English](README.md) | **Português**

# Comanda

App de finanças pessoais que responde a uma pergunta: **quanto ainda posso gastar neste mês?**

Ele segue o ciclo da fatura do cartão em vez do mês do calendário, sabe quando cada
parcelamento termina e mantém uma comanda para cada pessoa que comprou algo no seu cartão.

**Status:** em desenvolvimento. Já dá para registrar o que entra e o que sai, por
conta e categoria, com telas para celular e computador, importar extratos do Nubank, acompanhar
parcelas, ver quanto ainda dá para gastar no ciclo e dividir compras em comandas. Funciona no
celular sem conexão, e os dados podem ser exportados ou excluídos. Veja o [roadmap](docs/ROADMAP.md).

## O que ele vai fazer

- **Posso gastar:** renda menos valor a guardar, gastos fixos, parcelas e o que já foi gasto
  no ciclo.
- **Parcelas:** o que vem pela frente, quando cada uma acaba e quanto libera por mês.
- **Comandas:** atribua uma compra, inteira ou em parte, a outra pessoa e acompanhe o que ela
  deve, parcela por parcela. Com um convite, ela vê a mesma comanda no próprio app.
- **Metas:** decida, quando o ciclo fecha, para que serve o que você guardou.
- **Importação:** arquivos OFX do Nubank, do cartão e da conta, com revisão antes de gravar.
- **Avisos no aparelho:** na véspera de um vencimento, quando uma comanda atrasa e quando a outra
  pessoa de uma comanda avisa alguma coisa.
- **Lançamento offline:** registre uma compra sem conexão e envie depois.

## Tecnologias planejadas

| Camada | Escolha |
| --- | --- |
| Back-end | Go, um único serviço |
| Banco de dados | PostgreSQL |
| Front-end | PWA com React, Vite e TypeScript, embutido no binário Go |
| Hospedagem | Cloud Run e Neon, com backup criptografado no Cloudflare R2 |

## Como rodar

Requer Docker.

```sh
docker compose up -d --build --wait
```

Depois, abra <http://localhost:8090>.

Essa cópia não tem senha e só responde na sua máquina. Não abra a porta dela para a rede.

### Login com Google

Opcional na sua máquina. Copie `.env.example` para `.env`, preencha como o arquivo explica e suba
o app de novo. O Git ignora o `.env`.

## Testes

Requer Go 1.27 e Docker. Os testes de integração sobem o próprio PostgreSQL.

```sh
go test ./...
```

O front-end requer Node 26. Os testes de navegador sobem a própria cópia do app, separada da que
você usa:

```sh
cd web
npm ci
npm test
npx playwright install chromium
npm run e2e
```

Para mexer nas telas, deixe o app rodando e use `npm run dev`.

A API está descrita em [api/openapi.yaml](api/openapi.yaml). Depois de mudar esse arquivo,
rode `npm run api` em `web` para atualizar os tipos do front-end.

## Documentação

- [Produto](docs/PRODUCT.md): escopo, vocabulário e regras
- [Design](docs/DESIGN.md): aparência, padrões das telas e tom dos textos
- [Arquitetura](docs/ARCHITECTURE.md): componentes, importação, offline e segurança
- [Decisões](docs/DECISIONS.md): o que foi escolhido e por quê
- [Produção](docs/DEPLOY.md): como publicar uma versão e restaurar um backup
- [Roadmap](docs/ROADMAP.md): entregas, pontos em aberto e o que vem depois

## Licença

[MIT](LICENSE). O software é fornecido como está, sem garantia. Quem hospeda uma instância é
responsável pelos dados que guarda nela.
