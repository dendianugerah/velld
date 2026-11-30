"use client";

import { useEffect, useRef, useState } from "react";
import { BackupFigure } from "./backup-figure";
import styles from "./backup-story.module.css";

// Follows apps/api/internal/backup: backup_cmd.go, backup_postgres.go,
// backup_service.go, s3_storage.go and restore_check.go.
const stages = [
  { name: "Connect", lede: "Directly or through an SSH tunnel." },
  { name: "Dump", lede: "Native database tools write a compressed backup to your server." },
  { name: "Upload", lede: "Optionally copy it to S3-compatible storage or Cloudflare R2." },
  { name: "Verify", lede: "With Docker access, restore into a temporary database and check the data." },
];

export function BackupStory() {
  const [active, setActive] = useState(0);
  const story = useRef<HTMLElement>(null);
  const steps = useRef<HTMLOListElement>(null);
  const manualScrollPosition = useRef<number | null>(null);

  useEffect(() => {
    const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");
    let frame = 0;

    const update = () => {
      frame = 0;
      const bounds = story.current?.getBoundingClientRect();
      if (!bounds) return;
      if (bounds.bottom <= 0 || bounds.top >= window.innerHeight) {
        manualScrollPosition.current = null;
        return;
      }
      if (reducedMotion.matches) return;
      if (manualScrollPosition.current !== null) {
        if (Math.abs(window.scrollY - manualScrollPosition.current) < 80) return;
        manualScrollPosition.current = null;
      }

      const rows = steps.current?.children;
      const last = rows?.item(stages.length - 1)?.getBoundingClientRect();
      if (!rows || !last) return;

      // Keep the last step reachable even when the story ends the page.
      const tail = bounds.bottom - (last.top + last.height / 2);
      const readingLine = window.innerHeight - tail + 2;
      let index = 0;
      Array.from(rows).forEach((row, i) => {
        const rect = row.getBoundingClientRect();
        if (rect.top + rect.height / 2 <= readingLine) index = i;
      });
      setActive(index);
    };

    const scheduleUpdate = () => {
      if (!frame) frame = window.requestAnimationFrame(update);
    };

    scheduleUpdate();
    window.addEventListener("scroll", scheduleUpdate, { passive: true });
    window.addEventListener("resize", scheduleUpdate);
    reducedMotion.addEventListener("change", scheduleUpdate);
    return () => {
      window.removeEventListener("scroll", scheduleUpdate);
      window.removeEventListener("resize", scheduleUpdate);
      reducedMotion.removeEventListener("change", scheduleUpdate);
      window.cancelAnimationFrame(frame);
    };
  }, []);

  return (
    <section ref={story} className={styles.story} aria-labelledby="backup-story-title">
      <header className={styles.intro}>
        <p className={styles.eyebrow}>PostgreSQL · MySQL · MongoDB</p>
        <h2 id="backup-story-title">From database to verified backup.</h2>
      </header>

      <div className={styles.sequence}>
        <figure
          className={styles.drawing}
          aria-label={`Backup flow diagram highlighting step ${active + 1}: ${stages[active].name}`}
        >
          <BackupFigure active={active} />
        </figure>

        <ol ref={steps} className={styles.steps} aria-label="Backup steps">
          {stages.map((stage, index) => (
            <li key={stage.name}>
              <button
                type="button"
                className={styles.step}
                aria-pressed={active === index}
                onClick={() => { manualScrollPosition.current = window.scrollY; setActive(index); }}
              >
                <span className={styles.stepNumber} aria-hidden="true">0{index + 1}</span>
                <span className={styles.stepContent}>
                  <span className={styles.stepName}>{stage.name}</span>
                  <span className={styles.stepDescription}>{stage.lede}</span>
                </span>
                <span className={styles.stepArrow} aria-hidden="true">→</span>
              </button>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}
