import React, { useEffect, useState } from 'react';
import { useAccessibleDialog } from './useAccessibleDialog.ts';

export type PromptField = {
  label: string;
  initialValue?: string;
  type?: 'text' | 'number' | 'textarea';
  required?: boolean;
  inputMode?: 'text' | 'decimal';
  maxLength?: number;
};

export type PromptFormOptions = {
  title: string;
  message: string;
  submitLabel?: string;
  fields: PromptField[];
};

export function PromptFormModal({
  options,
  onSubmit,
  onCancel,
}: {
  options: PromptFormOptions | null;
  onSubmit: (values: string[]) => void;
  onCancel: () => void;
}) {
  const [values, setValues] = useState<string[]>([]);
  const dialogRef = useAccessibleDialog<HTMLFormElement>(options !== null, onCancel);
  useEffect(() => {
    setValues(options?.fields.map((field) => field.initialValue ?? '') ?? []);
  }, [options]);

  if (!options) return null;
  const currentValues = values.length === options.fields.length
    ? values
    : options.fields.map((field) => field.initialValue ?? '');

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    if (options.fields.some((field, index) => field.required && !currentValues[index].trim())) return;
    onSubmit(currentValues);
    setValues([]);
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/50 p-4 backdrop-blur-xs">
      <form ref={dialogRef} role="dialog" aria-modal="true" aria-labelledby="prompt-form-title" aria-describedby="prompt-form-description" tabIndex={-1} onSubmit={submit} className="w-full max-w-lg space-y-4 rounded-lg border border-slate-200 bg-white p-5 shadow-xl">
        <div>
          <h2 id="prompt-form-title" className="text-sm font-bold text-slate-900">{options.title}</h2>
          <p id="prompt-form-description" className="mt-1 text-xs leading-relaxed text-slate-600">{options.message}</p>
        </div>
        <div className="space-y-3">
          {options.fields.map((field, index) => (
            <label key={field.label} className="block text-xs font-semibold text-slate-700">
              <span>{field.label}{field.required ? ' *' : ''}</span>
              {field.type === 'textarea' ? (
                <textarea required={field.required} maxLength={field.maxLength} value={currentValues[index]} onChange={(event) => setValues((current) => {
                  const next = current.length === options.fields.length ? [...current] : currentValues.slice();
                  next[index] = event.target.value;
                  return next;
                })} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100" />
              ) : (
                <input required={field.required} type={field.type === 'number' ? 'number' : 'text'} inputMode={field.inputMode} maxLength={field.maxLength} value={currentValues[index]} onChange={(event) => setValues((current) => {
                  const next = current.length === options.fields.length ? [...current] : currentValues.slice();
                  next[index] = event.target.value;
                  return next;
                })} className="mt-1 w-full rounded-md border border-slate-300 px-3 py-2 text-sm font-normal focus:border-indigo-500 focus:outline-none focus:ring-2 focus:ring-indigo-100" />
              )}
            </label>
          ))}
        </div>
        <div className="flex justify-end gap-2 border-t border-slate-100 pt-3">
          <button type="button" onClick={() => { setValues([]); onCancel(); }} className="rounded-md border border-slate-300 px-3 py-2 text-xs font-semibold text-slate-700">Cancel</button>
          <button type="submit" className="rounded-md bg-slate-900 px-3 py-2 text-xs font-semibold text-white">{options.submitLabel ?? 'Continue'}</button>
        </div>
      </form>
    </div>
  );
}
