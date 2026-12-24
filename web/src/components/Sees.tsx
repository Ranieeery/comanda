import { Icon } from './icons'

/** What someone will see, and what stays hidden. */
export const Sees = ({ title, yes = [], no = [] }: { title?: string; yes?: string[]; no?: string[] }) => (
  <div className="sees">
    {title && <b>{title}</b>}
    <ul>
      {yes.map((text) => <li key={text}><Icon name="check" size={20} /><span>{text}</span></li>)}
      {no.map((text) => <li key={text} className="soft"><Icon name="close" size={20} /><span>{text}</span></li>)}
    </ul>
  </div>
)
