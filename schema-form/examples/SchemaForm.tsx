import { useId, useMemo, type ReactNode } from 'react'
import {
  choices, control, defaults, get, keys, newItem, placeholder, pointer, update,
  type Errors, type Model, type Path, type Schema
} from './core.js'

export interface SchemaFormProps {
  schema: Schema
  value: Model
  onChange(value: Model): void
  disabled?: boolean
  errors?: Errors
  className?: string
}

export default function SchemaForm({schema,value,onChange,disabled,errors={},className}:SchemaFormProps) {
  const prefix = useId()
  const model = useMemo(() => defaults(schema,value) as Model,[schema,value])

  function field(s:Schema,path:Path,required=false):ReactNode {
    const key = pointer(path)
    const id = prefix + encodeURIComponent(key)
    const val = get(model,path)
    const list = Array.isArray(val) ? val : []
    const type = control(s)
    const opts = choices(s)
    const change = (next:unknown) => { if (!disabled) onChange(update(model,path,next)) }
    const title = s.title ?? path.at(-1)
    const props = {id,disabled,'aria-required':required,'aria-invalid':!!errors[key],placeholder:placeholder(s)}
    let node: ReactNode
    if (s.type === 'object') {
      node = keys(s).map(k => field(s.properties![k],[...path,k],s.required?.includes(k)))
    } else if (s.type === 'array' && type !== 'checkbox' && s.items) {
      node = <>
        {list.map((_,i) => <div key={i}>
          {field(s.items!,[...path,i])}
          <button type="button" disabled={disabled} onClick={() => change(list.filter((_,j)=>i!==j))}>删除</button>
        </div>)}
        <button type="button" disabled={disabled} onClick={() => change([...list,newItem(s.items!)])}>新增一项</button>
      </>
    } else if (type === 'radio' || (type === 'checkbox' && s.type === 'array')) {
      node = opts.map(({value:v,label},i) => <label key={i}>
        <input type={type} name={id} disabled={disabled}
          checked={type==='radio' ? val===v : list.includes(v)}
          onChange={e=>change(type==='radio' ? v : e.target.checked ? [...list,v] : list.filter(x=>x!==v))} />
        {label}
      </label>)
    } else if (type === 'switch' || type === 'checkbox') {
      node = <input {...props} type="checkbox" checked={val===true} onChange={e=>change(e.target.checked)} />
    } else if (type === 'select') {
      node = <select {...props} value={opts.findIndex(o=>o.value===val)}
        onChange={e=>change(opts[Number(e.target.value)]?.value)}>
        <option value={-1}>{placeholder(s) || '请选择'}</option>
        {opts.map((o,i)=><option key={i} value={i}>{o.label}</option>)}
      </select>
    } else if (type === 'textarea') {
      node = <textarea {...props} rows={s['x-ui']?.rows ?? 4} spellCheck={false}
        value={String(val??'')} onChange={e=>change(e.target.value)} />
    } else {
      node = <input {...props} type={type} value={String(val??'')}
        autoComplete={s.writeOnly?'new-password':'off'}
        onChange={e=>change(type==='number' ? (e.target.value==='' ? undefined : e.target.valueAsNumber) : e.target.value)} />
    }
    return <div key={key} className="grid min-w-0 gap-2" data-field={key}>
      {title!=null && <label htmlFor={id}>{title}{required?' *':''}</label>}
      {node}
      {errors[key] ? <small role="alert">{errors[key]}</small> : s.description && <small>{s.description}</small>}
    </div>
  }
  return <div className={className}>{field(schema,[])}</div>
}
