"use client";

import { useState } from "react";
import { BackupFigure } from "./backup-figure";
import styles from "./backup-story.module.css";

// Follows the API's connection, native dump, optional upload and restore check.
const stages = [
  { name: "Connect", lede: "Directly or through an SSH tunnel." },
  { name: "Dump", lede: "Native database tools write a compressed backup to your server." },
  { name: "Upload", lede: "Optionally copy it to S3-compatible storage or Cloudflare R2." },
  { name: "Verify", lede: "With Docker access, restore into a temporary database and check the data." },
];

export function BackupStory() {
  const [active, setActive] = useState(0);

  return (
    <section className={styles.story} aria-label="How backups work">
      <figure id="backup-flow" className={styles.drawing} aria-label={`Backup flow diagram highlighting step ${active + 1}: ${stages[active].name}`}>
        <BackupFigure active={active} />
      </figure>
      <ol className={styles.steps} aria-label="Explore the backup flow">
        {stages.map((stage, index) => (
          <li key={stage.name}>
            <button type="button" className={styles.step} aria-pressed={active === index} aria-controls="backup-flow" onClick={() => setActive(index)}>
              <span className={styles.stepNumber} aria-hidden="true">0{index + 1}</span>
              <span>{stage.name}</span>
            </button>
          </li>
        ))}
      </ol>
      <p className={styles.description} role="status">{stages[active].lede}</p>
    </section>
  );
}
