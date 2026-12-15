import { useEffect, useState, type ReactNode } from "react";
import { Clipboard } from "@wailsio/runtime";
import { useTranslation } from "react-i18next";
import Icon from "./Icon";

export default function CopyAddress({ value, hint, className, copied, children }: {
  value: string;
  hint: string;
  className: string;
  copied?: string;
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const [feedback, setFeedback] = useState<"copied" | "copyError" | null>(null);
  useEffect(() => {
    if (!feedback) return;
    const timer = window.setTimeout(() => setFeedback(null), 2000);
    return () => window.clearTimeout(timer);
  }, [feedback]);

  const copy = async () => {
    try {
      await Clipboard.SetText(value);
      setFeedback("copied");
    } catch {
      setFeedback("copyError");
    }
  };

  return (
    <button type="button" className={`copy-address ${className}`} aria-label={hint} title={hint}
      onClick={() => void copy()} disabled={!value}>
      {children}
      {value && <code>{value}</code>}
      {value && <Icon name={feedback === "copied" ? "check" : "copy"} width={15} height={15} />}
      {feedback && <span className="copy-feedback" role="status">
        {feedback === "copied" && copied ? copied : t("app." + feedback)}
      </span>}
    </button>
  );
}
