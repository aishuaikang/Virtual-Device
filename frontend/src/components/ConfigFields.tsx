import type { ReactNode } from "react";
import { Collapse, Switch } from "antd";
import { useTranslation } from "react-i18next";
import { ClearableNumberInput, ClearableTextInput } from "./ClearableInput";

export function Field({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <label className="field">
      <span className="field-label">{label}</span>
      {children}
    </label>
  );
}

export function NumberField({
  label,
  value,
  onChange,
  min,
  max,
  step = 1,
  disabled,
}: {
  label: string;
  value: number;
  onChange: (value: number) => void;
  min?: number;
  max?: number;
  step?: number | "any";
  disabled?: boolean;
}) {
  return (
    <Field label={label}>
      <ClearableNumberInput
        aria-label={label}
        value={value}
        onValueChange={onChange}
        min={min}
        max={max}
        step={step}
        disabled={disabled}
      />
    </Field>
  );
}

export function TextField({
  label,
  value,
  onChange,
  disabled,
  placeholder,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  placeholder?: string;
}) {
  return (
    <Field label={label}>
      <ClearableTextInput
        aria-label={label}
        value={value}
        onValueChange={onChange}
        disabled={disabled}
        placeholder={placeholder}
        spellCheck={false}
      />
    </Field>
  );
}

export function Toggle({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean;
  onChange: (checked: boolean) => void;
  label: string;
  disabled?: boolean;
}) {
  return (
    <Switch className="module-switch" size="small" title={label} aria-label={label}
      checked={checked} onChange={onChange} disabled={disabled} />
  );
}

export function Advanced({ children }: { children: ReactNode }) {
  const { t } = useTranslation();
  return (
    <Collapse className="advanced" ghost items={[{
      key: "advanced", label: t("config.advanced"),
      children: <div className="form-grid">{children}</div>,
    }]} />
  );
}
