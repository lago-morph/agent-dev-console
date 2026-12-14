// Shared form inputs (04 §3.1 "Shared form controls"; UI-50…UI-53). Every
// form is built from these, so each rule holds on every screen. Ported from
// prototype/devconsole/src/client/dom.ts.
import { DNS_LABEL_RULE, restrict, urlRest } from './text.ts'
import { useId, type ChangeEvent, type InputHTMLAttributes, type ReactNode } from 'react'

type BaseInputProps = Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange' | 'type'>

export interface RestrictedInputProps extends BaseInputProps {
  readonly value: string
  readonly onChange: (value: string) => void
  /** One allowed character. */
  readonly allowed: RegExp
  readonly lowercase?: boolean
}

/**
 * A text input that takes only the allowed characters: uppercase becomes
 * lowercase when `lowercase` is set, others are dropped as typed or pasted,
 * and the caret stays where it was (UI-51).
 */
export function RestrictedInput({ value, onChange, allowed, lowercase = false, className, ...rest }: RestrictedInputProps) {
  const handle = (e: ChangeEvent<HTMLInputElement>) => {
    const input = e.target
    const raw = input.value
    const clean = restrict(raw, allowed, lowercase)
    if (clean !== raw) {
      const caret = input.selectionStart ?? raw.length
      const at = restrict(raw.slice(0, caret), allowed, lowercase).length
      input.value = clean
      input.setSelectionRange(at, at)
    }
    onChange(clean)
  }
  return (
    <input
      type="text"
      autoCapitalize="off"
      autoCorrect="off"
      autoComplete="off"
      spellCheck={false}
      className={className}
      {...rest}
      value={value}
      onChange={handle}
    />
  )
}

/** Input for an object name or Connection origin name (UI-51, FR-030), with the rule beside it. */
export function DnsLabelInput(props: Omit<RestrictedInputProps, 'allowed' | 'lowercase'>) {
  const ruleId = useId()
  return (
    <>
      <RestrictedInput
        maxLength={63}
        {...props}
        className={`mono ${props.className ?? ''}`.trim()}
        allowed={/[a-z0-9-]/}
        lowercase
        aria-describedby={ruleId}
      />
      <span id={ruleId} className="muted small-text type-note">
        {DNS_LABEL_RULE}
      </span>
    </>
  )
}

export interface UrlFieldProps extends BaseInputProps {
  /** The whole URL (`https://…`), or undefined when empty. */
  readonly value: string | undefined
  readonly onChange: (url: string | undefined) => void
}

/**
 * URL input behind a fixed, non-editable `https://` label (UI-50): a typed or
 * pasted leading `https://` is dropped; the value is `https://` + input, or
 * undefined when the input is empty.
 */
export function UrlField({ value, onChange, className, ...rest }: UrlFieldProps) {
  return (
    <span className="url-field">
      <span className="url-prefix mono" aria-hidden="true">
        https://
      </span>
      <input
        type="text"
        autoCapitalize="off"
        autoCorrect="off"
        autoComplete="off"
        spellCheck={false}
        className={`mono ${className ?? ''}`.trim()}
        {...rest}
        value={urlRest(value)}
        onChange={(e) => {
          const raw = e.target.value
          let rest = raw.replace(/^\s+/, '')
          while (/^https:\/\//i.test(rest)) rest = rest.replace(/^https:\/\//i, '')
          if (rest !== raw) e.target.value = rest
          onChange(rest === '' ? undefined : `https://${rest}`)
        }}
      />
    </span>
  )
}

export interface CheckboxProps extends Omit<BaseInputProps, 'checked'> {
  readonly checked: boolean
  readonly onChange?: (checked: boolean) => void
  readonly children: ReactNode
  /** Extra class on the label, e.g. `relate`. */
  readonly labelClassName?: string
  readonly title?: string
}

/** A checkbox whose label text is greyed out with the box when disabled (UI-52). */
export function Checkbox({ checked, onChange, children, labelClassName, title, disabled, ...rest }: CheckboxProps) {
  const cls = ['check', labelClassName, disabled === true ? 'disabled' : undefined].filter(Boolean).join(' ')
  return (
    <label className={cls} title={title}>
      <input
        type="checkbox"
        {...rest}
        disabled={disabled}
        aria-disabled={disabled === true ? true : undefined}
        checked={checked}
        onChange={(e) => onChange?.(e.target.checked)}
      />{' '}
      {children}
    </label>
  )
}

export interface RowProps {
  readonly label: string
  /** Marks the label with `*` (UI-53). */
  readonly required?: boolean
  /** id of the control the label names. */
  readonly htmlFor?: string
  readonly children: ReactNode
}

/** A labelled form row. */
export function Row({ label, required = false, htmlFor, children }: RowProps) {
  return (
    <div className="row">
      <label className="row-label" htmlFor={htmlFor}>
        {label}
        {required && ' *'}
      </label>
      <div className="row-controls">{children}</div>
    </div>
  )
}

/** The note every form with a required field shows (UI-53). */
export function RequiredNote() {
  return <p className="hint required-note">* required</p>
}
