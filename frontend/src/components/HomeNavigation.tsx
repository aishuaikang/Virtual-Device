import { useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Dropdown } from "antd";
import { useTranslation } from "react-i18next";
import { deviceEndpoint, deviceState, type PageId } from "../devices";
import { HOME_PAGES, pageLabel, visiblePageCount } from "../homeNavigation";
import type { config, engine } from "../models";
import Icon from "./Icon";

interface Props {
  cfg: config.Config;
  status: engine.Status;
  page: PageId;
  disabled: boolean;
  onSelect: (page: PageId) => void;
}

export default function HomeNavigation({ cfg, status, page, disabled, onSelect }: Props) {
  const { t } = useTranslation();
  const strip = useRef<HTMLElement>(null);
  const more = useRef<HTMLButtonElement>(null);
  const [count, setCount] = useState<number>(HOME_PAGES.length);
  const [open, setOpen] = useState(false);

  useLayoutEffect(() => {
    const row = strip.current!;
    const menu = more.current!;
    const tabs = Array.from(row.querySelectorAll<HTMLButtonElement>("[data-page]"));
    // Off-row tabs keep their intrinsic width, even after a language or font change.
    const measure = () => {
      const gap = parseFloat(getComputedStyle(row).columnGap) || 0;
      const widths = tabs.map(tab => tab.getBoundingClientRect().width);
      return visiblePageCount(row.clientWidth, widths, menu.getBoundingClientRect().width, gap);
    };
    let visible = measure();
    setCount(visible);
    const observer = new ResizeObserver(() => {
      const next = measure();
      if (next === visible) return;
      visible = next;
      const focused = document.activeElement;
      // Commit a changed row before the browser paints the narrower window.
      flushSync(() => {
        setCount(next);
        if (next === tabs.length) setOpen(false);
      });
      if (tabs.slice(next).some(tab => tab === focused)) menu.focus();
      if (next === tabs.length && (focused === menu || focused?.closest(".module-menu"))) {
        row.querySelector<HTMLButtonElement>("[data-page][aria-current]")?.focus();
      }
    });
    for (const item of [row, ...tabs, menu]) observer.observe(item);
    return () => observer.disconnect();
  }, []);

  const pages = HOME_PAGES.map(({ id, icon }) => {
    const label = t(pageLabel(id));
    const state = id === "drones" ? null : deviceState(cfg, id, status);
    const title = id === "drones" ? label : [label, t(`states.${state}`), deviceEndpoint(cfg, id)].filter(Boolean).join(" · ");
    return { id, icon, label, state, title };
  });
  const extra = pages.slice(count);
  const current = extra.find(item => item.id === page);

  return (
    <div className="home-navigation">
      <nav ref={strip} className="home-tabs" aria-label={t("app.modules")}>
        {pages.map(({ id, icon, label, state, title }, index) => (
          <button key={id} type="button" className="home-tab" data-page={id}
            data-overflow={index >= count || undefined} data-state={state}
            aria-current={page === id ? "page" : undefined} disabled={disabled} title={title}
            onClick={() => onSelect(id)}>
            <Icon name={icon} width={17} height={17} />
            {label}
          </button>
        ))}
        <Dropdown trigger={["click"]} placement="bottomRight" autoFocus
          open={!!extra.length && open && !disabled} onOpenChange={setOpen}
          disabled={!extra.length || disabled} overlayClassName="module-menu"
          menu={{
            selectedKeys: [page],
            items: extra.map(({ id, icon, label, title, state }) => ({
              key: id,
              icon: <Icon name={icon} />,
              label: <span title={title}>{label}<i className={`state-dot state-${state}`} /></span>,
            })),
            onClick: ({ key, domEvent }) => {
              // Enter would otherwise activate the trigger again after focus returns.
              domEvent.preventDefault();
              const item = extra.find(entry => entry.id === key);
              if (item) onSelect(item.id);
              setOpen(false);
              more.current?.focus();
            },
          }}>
          <button type="button" ref={more} className="home-tab more-tab"
            data-overflow={!extra.length || undefined} aria-current={current ? "page" : undefined}
            aria-haspopup="menu" aria-expanded={open} disabled={disabled}
            title={current?.label ?? t("workspace.devices")}>
            {t("home.more")}<Icon name="chevron" width={14} height={14} />
          </button>
        </Dropdown>
      </nav>
    </div>
  );
}
