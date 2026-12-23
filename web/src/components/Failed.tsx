export const Failed = ({ retry }: { retry: () => unknown }) => (
  <div className="empty" role="alert">
    <p>Não consegui falar com o servidor. Confira a conexão.</p>
    <button className="btn quiet" onClick={() => void retry()}>
      Tentar de novo
    </button>
  </div>
)
