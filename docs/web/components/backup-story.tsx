"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Check, Pause, Play, RotateCcw } from "lucide-react";
import { BackupFigure } from "./backup-figure";
import styles from "./backup-story.module.css";

const stages = ["Connect", "Dump", "Upload", "Verify"];
const stageDuration = 4200;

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
  const [playing, setPlaying] = useState(false);
  const [started, setStarted] = useState(false);
  const [finished, setFinished] = useState(false);
  const remaining = useRef(stageDuration);
  const startedAt = useRef(0);
  const profile = engines[engine];
  const stageNames = engine === "d1" ? ["Connect", "Export", "Upload", "Verify"] : stages;
  const stageTitles = ["Start with your data.", engine === "d1" ? "Export your SQL." : "Make the backup file.", "Keep a second copy.", "Try the restore."];
  const descriptions = [profile.connect, profile.dump, `${profile.artifact} stays on your server. An optional copy goes to S3 or R2.`, profile.verify];
  const playbackLabel = playing ? "Pause walkthrough" : finished ? "Replay walkthrough" : started ? "Continue walkthrough" : "Play walkthrough";
  const PlaybackIcon = playing ? Pause : finished ? RotateCcw : Play;

  const pausePlayback = useCallback(() => {
    if (!playing) return;
    remaining.current = Math.max(0, remaining.current - (performance.now() - startedAt.current));
    setPlaying(false);
  }, [playing]);

  useEffect(() => {
    if (!playing) return;
    startedAt.current = performance.now();
    const timer = window.setTimeout(() => {
      remaining.current = stageDuration;
      if (active === stages.length - 1) {
        setPlaying(false);
        setFinished(true);
      } else {
        setActive((step) => step + 1);
      }
    }, remaining.current);
    return () => window.clearTimeout(timer);
  }, [active, playing]);

  useEffect(() => {
    const pauseWhenHidden = () => { if (document.hidden) pausePlayback(); };
    document.addEventListener("visibilitychange", pauseWhenHidden);
    return () => document.removeEventListener("visibilitychange", pauseWhenHidden);
  }, [pausePlayback]);

  function togglePlayback() {
    if (playing) {
      pausePlayback();
      return;
    }
    if (finished) {
      remaining.current = stageDuration;
      setActive(0);
      setFinished(false);
    }
    setStarted(true);
    setPlaying((value) => !value);
  }

  function selectStep(index: number) {
    remaining.current = stageDuration;
    setPlaying(false);
    setStarted(false);
    setFinished(false);
    setActive(index);
  }

  return (
    <section id="backup-walkthrough" className={styles.story} data-playing={playing} data-complete={finished} data-manual={!started} aria-label="How backups work" onKeyDown={(event) => { if (event.key === "Escape") pausePlayback(); }}>
      <figure id="backup-flow" className={styles.drawing} aria-label={`${profile.host} backup flow highlighting step ${active + 1}: ${stageNames[active]}`}>
        <figcaption className={styles.sceneCaption} role="status">
          <span className={styles.sceneIndex}>0{active + 1} / 04</span>
          <h2>{stageTitles[active]}</h2>
          <p>{descriptions[active]}{finished && <span className="sr-only"> Walkthrough complete.</span>}</p>
        </figcaption>
        <BackupFigure active={active} animationKey={`${active}-${started}`} hostLabel={profile.host} artifactLabel={profile.artifact} />
      </figure>
      <div className={styles.transport}>
        <button type="button" className={styles.playback} onClick={togglePlayback} aria-controls="backup-flow" aria-label={playbackLabel} title={playbackLabel}>
          <PlaybackIcon size={17} aria-hidden="true" />
        </button>
        <div className={styles.chapters}>
          <input className={styles.scrubber} style={{ backgroundImage: `linear-gradient(to right, var(--accent) ${active / 3 * 100}%, #dce3eb ${active / 3 * 100}%)` }} type="range" min={0} max={3} step={1} value={active} onChange={(event) => selectStep(Number(event.target.value))} aria-label="Backup walkthrough stage" aria-valuetext={`${active + 1} of 4: ${stageNames[active]}`} aria-controls="backup-flow" />
          <ol className={styles.steps} aria-label="Explore the backup flow">
            {stageNames.map((stage, index) => (
              <li key={stage}>
                <button type="button" className={styles.step} aria-pressed={active === index} aria-controls="backup-flow" onClick={() => selectStep(index)}>
                  <span className={styles.stepNumber} aria-hidden="true">{started && (index < active || finished) ? <Check size={11} /> : `0${index + 1}`}</span>
                  <span>{stage}</span>
                </button>
              </li>
            ))}
          </ol>
        </div>
        <span className={styles.playbackHint}>{playing ? "Playing" : finished ? "Replay" : started ? "Paused" : "Play the journey"}</span>
      </div>
    </section>
  );
}
