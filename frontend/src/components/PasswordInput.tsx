import {useState} from 'react';
import type {ComponentProps} from 'react';
import {Eye, EyeOff} from 'lucide-react';

export interface PasswordInputProps extends Omit<
  ComponentProps<'input'>,
  'type'
> {
  label?: string;
  error?: string;
}

export function PasswordInput({
  label,
  error,
  className = '',
  id,
  ...props
}: PasswordInputProps) {
  const [visible, setVisible] = useState(false);

  return (
    <div className="space-y-1">
      {label && (
        <label htmlFor={id} className="text-sm font-medium">
          {label}
        </label>
      )}
      <label className="input input-bordered flex items-center gap-2 pr-0 w-full">
        <input
          id={id}
          type={visible ? 'text' : 'password'}
          className={`grow ${className}`}
          {...props}
        />
        <button
          type="button"
          className="btn btn-ghost btn-sm btn-circle"
          onClick={() => setVisible(!visible)}
          aria-label={visible ? 'Hide password' : 'Show password'}
        >
          {visible ? (
            <EyeOff className="h-5 w-5 opacity-70" />
          ) : (
            <Eye className="h-5 w-5 opacity-70" />
          )}
        </button>
      </label>
      {error && <p className="text-sm text-error">{error}</p>}
    </div>
  );
}
