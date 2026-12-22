[English](README.md) | **Português**

# Comanda

App de finanças pessoais que responde a uma pergunta: **quanto ainda posso gastar neste mês?**

Ele segue o ciclo da fatura do cartão em vez do mês do calendário, sabe quando cada
parcelamento termina e mantém uma comanda para cada pessoa que comprou algo no seu cartão.

**Status:** planejamento. Ainda não há código. Veja o [roadmap](docs/ROADMAP.md).

## O que ele vai fazer

- **Posso gastar:** renda menos valor a guardar, gastos fixos, parcelas e o que já foi gasto
  no ciclo.
- **Parcelas:** o que vem pela frente, quando cada uma acaba e quanto libera por mês.
- **Comandas:** atribua uma compra, inteira ou em parte, a outra pessoa e acompanhe o que ela
  deve, parcela por parcela.
- **Importação:** arquivos OFX do Nubank, do cartão e da conta, com revisão antes de gravar.
- **Lançamento offline:** registre uma compra sem conexão e envie depois.

## Tecnologias planejadas

| Camada | Escolha |
| --- | --- |
| Back-end | Go, um único serviço |
| Banco de dados | PostgreSQL |
| Front-end | PWA com React, Vite e TypeScript, embutido no binário Go |
| Hospedagem | Cloud Run e Neon, com backup criptografado no Cloudflare R2 |

## Documentação

- [Produto](docs/PRODUCT.md): escopo, vocabulário e regras
- [Arquitetura](docs/ARCHITECTURE.md): componentes, importação, offline e segurança
- [Decisões](docs/DECISIONS.md): o que foi escolhido e por quê
- [Roadmap](docs/ROADMAP.md): entregas, pontos em aberto e o que vem depois

## Licença

[MIT](LICENSE). O software é fornecido como está, sem garantia. Quem hospeda uma instância é
responsável pelos dados que guarda nela.
