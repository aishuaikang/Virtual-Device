import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import Icon, { type IconName } from "./Icon";
import { NumberField } from "./ConfigFields";

interface SectionProps {
  icon: IconName;
  title: string;
  children: ReactNode;
  actions?: ReactNode;
  className?: string;
}

export default function ConfigSection({ icon, title, children, actions, className = "" }: SectionProps) {
  return (
    <section className={`surface module-editor ${className}`} aria-label={title}>
      <header className="section-heading">
        <h2><Icon name={icon} />{title}</h2>
        {actions}
      </header>
      {children}
    </section>
  );
}

export function ConnectionSection({ children, actions }: Pick<SectionProps, "children" | "actions">) {
  const { t } = useTranslation();
  return (
    <ConfigSection icon="network" title={t("workspace.transport")} actions={actions}>
      <div className="form-grid connection-fields">{children}</div>
    </ConfigSection>
  );
}

export function PortField({ value, onChange, disabled, label }: {
  value: number;
  onChange: (port: number) => void;
  disabled: boolean;
  label?: string;
}) {
  const { t } = useTranslation();
  return <NumberField label={label ?? t("config.port")} value={value}
    min={1} max={65535} disabled={disabled} onChange={onChange} />;
}
