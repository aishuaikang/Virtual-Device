import { AutoComplete, Input, type InputRef } from "antd";
import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { hostAtCaret, splitHosts } from "../addresses";
import { Field } from "./ConfigFields";
import Icon from "./Icon";

interface Props {
  label: string;
  addresses: string[];
  value: string;
  onChange: (value: string) => void;
  disabled: boolean;
  automatic?: string;
  multiple?: boolean;
}

export default function AddressField({ label, addresses, value, onChange, disabled, automatic, multiple }: Props) {
  const { t } = useTranslation();
  const input = useRef<InputRef>(null);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const options = addresses.filter(address => address.toLowerCase().includes(query))
    .map(address => ({ value: address, label: address }));
  if (automatic && !query) options.unshift({ value: "", label: automatic });
  const show = open && !disabled && options.length > 0;

  return (
    <Field label={label}>
      <AutoComplete<string> className="address-select" value={value} disabled={disabled}
        options={options} open={show} filterOption={false} defaultActiveFirstOption={false}
        onSelect={address => {
          const caret = input.current?.input?.selectionStart ?? undefined;
          onChange(multiple ? hostAtCaret(value, caret).replace(address) : address);
        }}
        onOpenChange={next => {
          setOpen(next);
          if (!next) setQuery("");
        }}
        onBlur={() => { setOpen(false); setQuery(""); }}>
        {/* A native search input clears its value when Escape closes the menu. */}
        <Input ref={input} type="text" aria-label={label} spellCheck={false} autoComplete="off"
          placeholder={automatic ?? (multiple ? "192.168.1.10, 192.168.1.11" : undefined)}
          onPaste={event => {
            if (!multiple) return;
            const pasted = event.clipboardData.getData("text");
            // Single-line inputs silently concatenate addresses copied from separate lines.
            if (!/[\r\n]/.test(pasted)) return;
            event.preventDefault();
            const field = event.currentTarget;
            field.setRangeText(pasted.replace(/[\r\n]+/g, ", "), field.selectionStart ?? 0, field.selectionEnd ?? 0, "end");
            setQuery("");
            onChange(field.value);
          }}
          onChange={({ target }) => {
            const text = target.value;
            const term = multiple ? hostAtCaret(text, target.selectionStart ?? undefined).host : text;
            setQuery(term.toLowerCase());
            onChange(text);
          }}
          allowClear={{ clearIcon: <span aria-label={t("app.clearInput")}>×</span> }}
          suffix={
            <button type="button" className="address-arrow" disabled={disabled} tabIndex={-1}
              aria-label={t("config.chooseIP")} title={t("config.chooseIP")} aria-expanded={show}
              onMouseDown={event => { event.preventDefault(); event.stopPropagation(); }}
              onClick={event => {
                event.stopPropagation();
                input.current?.focus();
                setQuery("");
                setOpen(!show || !!query);
              }}>
              <Icon name="chevron" width={14} height={14} />
            </button>
          } />
      </AutoComplete>
    </Field>
  );
}

export function HostsField({ value, addresses, disabled, onChange }: {
  value: string[];
  addresses: string[];
  disabled: boolean;
  onChange: (value: string[]) => void;
}) {
  const { t } = useTranslation();
  // Keep separators while typing, but always publish the actual server list.
  const [draft, setDraft] = useState<string>();
  return (
    <div className="hosts-field" onBlur={() => setDraft(undefined)}>
      <AddressField label={t("config.servers")} addresses={addresses} multiple
        value={draft ?? value.join(", ")} disabled={disabled} onChange={next => {
          setDraft(next);
          onChange(splitHosts(next));
        }} />
    </div>
  );
}
