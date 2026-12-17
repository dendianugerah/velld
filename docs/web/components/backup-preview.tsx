"use client";

import { useState } from "react";
import Image from "next/image";
import { ArrowUpRight, Check, CheckCheck, ChevronRight, Database, HardDrive, ShieldCheck } from "lucide-react";
import styles from "./backup-preview.module.css";

// Illustrative data only. This component never connects to a user's databases.
const examples = [
  { name: "app_production", engine: "PostgreSQL", icon: "postgresql", file: "app_production.sql.gz", size: "128 MB", duration: "24s", time: "02:00", tables: 32 },
  { name: "storefront", engine: "MySQL", icon: "mysql", file: "storefront.sql.gz", size: "86 MB", duration: "18s", time: "02:05", tables: 24 },
  { name: "events", engine: "MongoDB", icon: "mongodb", file: "events.archive.gz", size: "214 MB", duration: "41s", time: "02:10", tables: 12 },
];

export function BackupPreview() {
  const [selected, setSelected] = useState(0);
  const backup = examples[selected];

  return (
    <div className={styles.preview} role="group" aria-label="Interactive example backup history">
      <div className={styles.toolbar}>
        <div className={styles.breadcrumb}><span>velld</span><ChevronRight aria-hidden="true" size={13} />History</div>
        <span className={styles.example}>Interactive example</span>
      </div>
      <div className={styles.workspace}>
        <div className={styles.history}>
          <div className={styles.heading}><span>Recent backups</span><span>Today</span></div>
          <div className={styles.rows}>
            {examples.map((item, index) => (
              <button key={item.name} type="button" aria-pressed={selected === index} aria-controls="backup-preview-detail" onClick={() => setSelected(index)} className={styles.row}>
                <span className={styles.engine}><Image src={`/images/${item.icon}.svg`} alt="" width={21} height={21} /></span>
                <span className={styles.identity}><span>{item.name}</span><span>{item.engine}<span className={styles.rowTime}><span aria-hidden="true"> · </span>{item.time}</span></span></span>
                <span className={styles.result}><Check size={12} aria-hidden="true" />Completed</span>
                <ChevronRight className={styles.rowArrow} aria-hidden="true" size={15} />
              </button>
            ))}
          </div>
          <div className={styles.historyFooter}><span className={styles.statusDot} />Your server. Your backups.</div>
        </div>
        <div id="backup-preview-detail" className={styles.detail} aria-live="polite" aria-atomic="true">
          <div className={styles.detailHeading}><span className={styles.fileIcon}><Database size={17} aria-hidden="true" /></span><span>{backup.name}</span><span className={styles.detailTime}>{backup.duration}</span></div>
          <dl className={styles.facts}>
            <div><dt>Backup</dt><dd title={backup.file}>{backup.file}</dd></div>
            <div><dt>Size</dt><dd>{backup.size}</dd></div>
            <div><dt>Storage</dt><dd><HardDrive size={13} aria-hidden="true" />Local + S3</dd></div>
          </dl>
          <div className={styles.pipeline} aria-label="Dump, upload and restore check completed">
            <span><Check aria-hidden="true" />Dump</span><span><Check aria-hidden="true" />Upload</span><span><Check aria-hidden="true" />Verify</span>
          </div>
          <div className={styles.verified}><ShieldCheck size={19} aria-hidden="true" /><div><span>Restore check passed</span><span>{backup.tables} {backup.engine === "MongoDB" ? "collections" : "tables"} checked in a temporary database</span></div><CheckCheck size={17} aria-hidden="true" /></div>
        </div>
      </div>
      <div className={styles.caption}><span>Backups are only useful if they restore.</span><a href="/docs/restore-check">About restore checks<ArrowUpRight size={13} aria-hidden="true" /></a></div>
    </div>
  );
}
