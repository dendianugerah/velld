"use client";

import { useEffect, useId, useRef, useState } from "react";
import { Check } from "lucide-react";
import { BackupFigure } from "./backup-figure";
import styles from "./backup-story.module.css";

const stages = ["Connect", "Dump", "Upload", "Verify"];
// Let the verified result settle before the next backup begins.
const stageDurations = [4200, 4200, 4200, 6000];

// Illustrates the real engine-specific paths; no backup operations are run here.
const engines = {
  all: {
    host: "database host", artifact: "backup.gz",
    connect: "Directly or through an SSH tunnel.",
    dump: "Native database tools write a compressed backup to your server.",
    verify: "Restore into a disposable database and check the data.",
  },
  postgres: {
    host: "PostgreSQL", artifact: "app.sql.gz",
    connect: "Connect to PostgreSQL directly or through an SSH tunnel.",
    dump: "pg_dump writes a compressed SQL backup to your server.",
    verify: "With Docker access, restore into temporary PostgreSQL and check tables and rows.",
  },
  mysql: {
    host: "MySQL", artifact: "app.sql.gz",
    connect: "Connect to MySQL directly or through an SSH tunnel.",
    dump: "The MariaDB client tools write a compressed SQL backup to your server.",
    verify: "With Docker access, restore into a temporary database and check tables and rows.",
  },
  mongodb: {
    host: "MongoDB", artifact: "app.archive.gz",
    connect: "Connect to MongoDB directly or through an SSH tunnel.",
    dump: "mongodump writes a compressed archive to your server.",
    verify: "With Docker access, restore into temporary MongoDB and check collections and documents.",
  },
  d1: {
    host: "Cloudflare D1", artifact: "app.sql.gz",
    connect: "Connect through Cloudflare’s API. No host, port or SSH tunnel.",
    dump: "Cloudflare’s export API writes a compressed SQL backup to your server.",
    verify: "Import into temporary SQLite and check integrity, tables and rows. No Docker needed.",
  },
};

type BackupEngine = keyof typeof engines;

export function BackupStory({ engine = "all" }: { engine?: BackupEngine }) {
  const [active, setActive] = useState(0);
  const [reducedMotion, setReducedMotion] = useState(true);
  const [visible, setVisible] = useState(true);
  const [paused, setPaused] = useState(false);
  const [staticFrame, setStaticFrame] = useState(false);
  const [revision, setRevision] = useState(0);
  const animationKey = `${active}-${revision}`;
  const clock = useRef({ key: animationKey, remaining: stageDurations[active] });
  const motionHintId = useId();
  const playing = !reducedMotion && visible && !paused;
  const profile = engines[engine];
  const stageNames = engine === "d1" ? ["Connect", "Export", "Upload", "Verify"] : stages;
  const stageTitles = ["Start with your data.", engine === "d1" ? "Export your SQL." : "Make the backup file.", "Keep a second copy.", "Try the restore."];
  const descriptions = [profile.connect, profile.dump, `${profile.artifact} stays on your server. An optional copy goes to S3 or R2.`, profile.verify];

  useEffect(() => {
    const query = window.matchMedia("(prefers-reduced-motion: reduce)");
    const updatePreference = () => {
      setReducedMotion(query.matches);
      setStaticFrame(false);
      setRevision((value) => value + 1);
    };
    const updateVisibility = () => setVisible(!document.hidden);
    updatePreference();
    updateVisibility();
    query.addEventListener("change", updatePreference);
    document.addEventListener("visibilitychange", updateVisibility);
    return () => {
      query.removeEventListener("change", updatePreference);
      document.removeEventListener("visibilitychange", updateVisibility);
    };
  }, []);

  useEffect(() => {
    if (clock.current.key !== animationKey) {
      clock.current = { key: animationKey, remaining: stageDurations[active] };
    }
    if (!playing) return;
    const startedAt = performance.now();
    const timer = window.setTimeout(() => {
      setActive((step) => (step + 1) % stages.length);
    }, clock.current.remaining);
    return () => {
      window.clearTimeout(timer);
      clock.current.remaining = Math.max(0, clock.current.remaining - (performance.now() - startedAt));
    };
  }, [active, animationKey, playing]);

  function togglePause() {
    if (paused && staticFrame) {
      setStaticFrame(false);
      setRevision((value) => value + 1);
    }
    setPaused((value) => !value);
  }

  function selectStep(index: number) {
    setActive(index);
    setStaticFrame(paused);
    setRevision((value) => value + 1);
  }

  return (
    <section id="backup-walkthrough" className={styles.story} data-playing={playing} data-static={reducedMotion || staticFrame} aria-label="How backups work" onKeyDown={(event) => { if (event.key === "Escape" && !reducedMotion) setPaused(true); }}>
      <figure id="backup-flow" className={styles.drawing} aria-label={`${profile.host} backup flow highlighting step ${active + 1}: ${stageNames[active]}`}>
        <figcaption className={styles.sceneCaption}>
          <span className={styles.sceneIndex}>0{active + 1} / 04</span>
          <h2>{stageTitles[active]}</h2>
          <p>{descriptions[active]}</p>
        </figcaption>
        <div className={styles.scene}>
          <BackupFigure active={active} animationKey={animationKey} hostLabel={profile.host} artifactLabel={profile.artifact} motionEnabled={!reducedMotion && !staticFrame} />
          {!reducedMotion && <button type="button" className={styles.motionToggle} aria-label={paused ? "Resume backup animation" : "Pause backup animation"} aria-describedby={motionHintId} aria-controls="backup-flow" data-label={paused ? "Resume animation" : "Pause animation"} onClick={togglePause} />}
        </div>
      </figure>
      {!reducedMotion && <span id={motionHintId} className="sr-only">Click or tap the illustration, or press Enter or Space while it is focused, to pause or resume. Escape pauses the animation.</span>}
      <div className={styles.timeline}>
        <input className={styles.scrubber} style={{ backgroundImage: `linear-gradient(to right, var(--accent) ${active / 3 * 100}%, #dce3eb ${active / 3 * 100}%)` }} type="range" min={0} max={3} step={1} value={active} onChange={(event) => selectStep(Number(event.target.value))} aria-label="Backup walkthrough stage" aria-valuetext={`${active + 1} of 4: ${stageNames[active]}`} aria-controls="backup-flow" />
        <ol className={styles.steps} aria-label="Explore the backup flow">
          {stageNames.map((stage, index) => (
            <li key={stage}>
              <button type="button" className={styles.step} aria-pressed={active === index} aria-controls="backup-flow" onClick={() => selectStep(index)}>
                <span className={styles.stepNumber} aria-hidden="true">{index < active ? <Check size={11} /> : `0${index + 1}`}</span>
                <span>{stage}</span>
              </button>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}
