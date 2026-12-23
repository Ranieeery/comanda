# Produção

Como o app roda em <https://comanda.raniery.dev> e o que fazer quando algo dá errado. Os motivos
estão em [DECISIONS.md](DECISIONS.md).

| Peça | Onde | O que faz |
| --- | --- | --- |
| Worker `comanda` | Cloudflare | Recebe o domínio e repassa ao serviço, com um segredo |
| Serviço `comanda` | Cloud Run, São Paulo | O app, com no máximo uma instância |
| Job `comanda-migrate` | Cloud Run | Aplica as migrações, com a credencial do dono do banco |
| Job `comanda-backup` | Cloud Run, todo dia às 3h30 | Copia o banco, cifra e envia ao R2 |
| Job `comanda-notify` | Cloud Run, todo dia às 9h | Envia os avisos aos aparelhos |
| Banco | Neon, São Paulo | PostgreSQL 18 |
| Bucket `comanda-backups` | Cloudflare R2 | Guarda cada cópia por 90 dias, e nada pode ser apagado nos primeiros 30 |

Os segredos ficam no Secret Manager do Google, e cada conta de serviço lê só os que usa. A cota
gratuita é de 6 versões ativas. Ao trocar um segredo, destrua a versão antiga.

## Publicar uma versão

Cada envio ao `main` é publicado sozinho quando o CI passa. O GitHub não guarda senha do Google:
ele prova qual é o repositório e o branch, e o Google só aceita o `main` deste. O passo `deploy`
de [ci.yml](../.github/workflows/ci.yml) mostra os comandos.

A migração vem antes do serviço, então ela precisa funcionar também com a versão anterior do app.
Se a versão nova não iniciar, a anterior continua no ar. Para voltar a uma versão:

```sh
gcloud run revisions list --service comanda --region southamerica-east1
gcloud run services update-traffic comanda --region southamerica-east1 --to-revisions REVISAO=100
```

Depois disso, os próximos envios não recebem acessos até você rodar o último comando com
`--to-latest`.

O Worker muda pouco: `npx wrangler deploy`, dentro de `deploy`.

## Quem pode entrar

A lista fica no segredo `allowed-emails`, separada por vírgulas. Crie uma versão nova dele com a
lista inteira, destrua a antiga e reinicie o serviço, que só lê os segredos ao iniciar:

```sh
gcloud run services update comanda --region southamerica-east1 --update-labels lista=$(date +%s)
```

Quem saiu da lista perde o acesso no primeiro pedido que fizer. Quem entra precisa estar também
entre os usuários de teste do projeto no Google.

## Avisos nos aparelhos

O job `comanda-notify` usa a imagem, a conta de serviço e os segredos do serviço, com o comando
`notify`. Rodar de novo no mesmo dia não repete avisos:

```sh
gcloud run jobs execute comanda-notify --region southamerica-east1 --wait
```

Numa cópia local, agende `docker compose run --rm app notify` uma vez por dia.

## Aviso de backup

O Google Cloud manda um e-mail ao dono se passar 25 horas sem uma cópia bem-sucedida, seja por
falha da tarefa ou do agendador.

## Restaurar um backup

A cópia só abre com a chave `backup-key.txt`, que fica com o dono, fora do repositório e da nuvem
onde o app roda. **Sem ela, nenhum backup serve.**

1. Baixe o arquivo `.dump.age` do bucket `comanda-backups`.
2. Crie um banco vazio, com os papéis `comanda_owner` e `comanda_app`.
3. Restaure, com o endereço do dono em `DATABASE_URL`:

```sh
docker build -t comanda-backup deploy/backup
docker run --rm --user root -v ./copia.dump.age:/file:ro -v ./backup-key.txt:/key:ro \
  -e DATABASE_URL --entrypoint sh comanda-backup /restore.sh
```

É tudo ou nada: se algo falhar, o banco continua vazio. Depois, aponte o segredo `database-url`
para o novo banco e publique o serviço de novo.

O CI repete uma cópia e uma restauração com dados fictícios a cada mudança. Em 23/12/2026, uma
cópia real foi restaurada fora do Neon e conferida.
