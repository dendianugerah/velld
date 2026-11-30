'use client';

import { Check, ChevronDown, Copy, FileText } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import styles from './layout.module.css';

export function CopyPage({ markdown, href }: { markdown: string; href: string }) {
  const disclosure = useRef<HTMLDetailsElement>(null);
  const trigger = useRef<HTMLElement>(null);
  const copyButton = useRef<HTMLButtonElement>(null);
  const [status, setStatus] = useState<'idle' | 'copied' | 'failed'>('idle');

  useEffect(() => {
    const menu = disclosure.current;
    if (!menu) return;

    function dismiss(event: PointerEvent) {
      if (menu?.open && event.target instanceof Node && !menu.contains(event.target)) {
        menu.open = false;
      }
    }

    document.addEventListener('pointerdown', dismiss);
    return () => document.removeEventListener('pointerdown', dismiss);
  }, []);

  async function copy(fromMenu = false) {
    if (disclosure.current) disclosure.current.open = false;
    if (fromMenu) copyButton.current?.focus();

    try {
      await navigator.clipboard.writeText(markdown);
      setStatus('copied');
    } catch {
      setStatus('failed');
    }
  }

  const CopyIcon = status === 'copied' ? Check : Copy;

  return (
    <div className={styles.copyPage}>
      <button ref={copyButton} type="button" onClick={() => void copy()}>
        <CopyIcon size={14} aria-hidden="true" />
        {status === 'copied' ? 'Copied!' : 'Copy page'}
      </button>
      <details
        ref={disclosure}
        onKeyDown={event => {
          if (event.key !== 'Escape' || !event.currentTarget.open) return;
          event.preventDefault();
          event.currentTarget.open = false;
          trigger.current?.focus();
        }}
        onBlur={event => {
          if (!event.currentTarget.contains(event.relatedTarget)) event.currentTarget.open = false;
        }}
      >
        <summary ref={trigger} aria-label="Copy page options"><ChevronDown size={14} aria-hidden="true" /></summary>
        <div className={styles.copyOptions}>
          <button type="button" onClick={() => void copy(true)}>
            <Copy size={15} aria-hidden="true" />
            <span>Copy page<span>Copy this guide as Markdown</span></span>
          </button>
          <a href={href}>
            <FileText size={15} aria-hidden="true" />
            <span>View as Markdown<span>Open this guide as plain text</span></span>
          </a>
        </div>
      </details>
      <span role="status" className={status === 'failed' ? styles.copyError : 'sr-only'}>
        {status === 'copied' && 'Page copied as Markdown.'}
        {status === 'failed' && <>Couldn’t copy. <a href={href}>View as Markdown</a></>}
      </span>
    </div>
  );
}
