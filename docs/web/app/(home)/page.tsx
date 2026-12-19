"use client";

import {
  Code2,
  Database,
  PenTool,
  Rocket,
} from "lucide-react";
import Link from "next/link";
import Image from "next/image";
import { useState } from "react";
import { BackupStory } from "@/components/backup-story";
import { Dither } from "@/components/ui/dither";
import styles from "./page.module.css";

const repository = "https://github.com/dendianugerah/velld";
const databaseWords = ["databases.", "Postgres.", "MySQL.", "MongoDB.", "D1."];
const databaseIcons = [null, "/images/postgresql.svg", "/images/mysql.svg", "/images/mongodb.svg", null];
const databaseEngines = ["all", "postgres", "mysql", "mongodb", "d1"] as const;
const activities = [
  { word: "building.", icon: Code2 },
  { word: "shipping.", icon: Rocket },
  { word: "creating.", icon: PenTool },
];

export default function HomePage() {
  const [databaseIndex, setDatabaseIndex] = useState(0);
  const [activityIndex, setActivityIndex] = useState(0);

  return (
    <div className={styles.home}>
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:start-3 focus:top-3 focus:z-20 focus:rounded-lg focus:bg-white focus:p-3">
        Skip to content
      </a>
      <header className={styles.header}>
        <nav className={styles.navigation} aria-label="Main navigation">
          <Link href="/" className="text-[29px] leading-none font-[750] tracking-[-1.8px] max-[600px]:text-[27px]" aria-label="Velld home">
            velld
          </Link>
          <Link href="/docs" className="ms-auto py-3 text-[#50565a] transition-colors duration-150 hover:text-[#161616]">
            Documentation
          </Link>
          <a
            href={repository}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-[7px] py-3 text-[#646b70] transition-colors duration-150 hover:text-[#161616]"
          >
            GitHub
          </a>
        </nav>
      </header>

      <main id="main" tabIndex={-1} className="relative isolate">
        <section className={styles.hero} aria-labelledby="hero-title">
          {/* Keep the page fade independent of the renderer's fallback styles. */}
          <div className={styles.pageDither} aria-hidden="true">
            <Dither
              pattern="clouds"
              colors="oklch(0.5772 0.2324 260)"
              intensity={0.6}
              speed={0.15}
              dotSize={2}
              interactive
            />
          </div>
          <h1 id="hero-title" className={styles.title}>
            <span className="block">
              Back up{" "}
              <span className="relative inline-block">
                <button
                  type="button"
                  className={`${styles.wordChip} ${styles.databaseChip}`}
                  onClick={() =>
                    setDatabaseIndex((index) => (index + 1) % databaseWords.length)
                  }
                  aria-label={`${databaseWords[databaseIndex]} Swap database`}
                  aria-controls="backup-walkthrough"
                >
                  <span className={styles.chipIcon} aria-hidden="true">
                    {databaseIcons[databaseIndex] ? (
                      <Image src={databaseIcons[databaseIndex]!} alt="" width={24} height={24} className="absolute h-[57%] w-[57%] brightness-0 invert" />
                    ) : <Database />}
                  </span>
                  <span className={styles.wordStack} aria-hidden="true">
                    {databaseWords.map((word, index) => (
                      <span key={word} data-active={index === databaseIndex}>
                        {word}
                      </span>
                    ))}
                  </span>
                </button>
              </span>
            </span>
            <span className="mt-2 block">
              Get back to{" "}
              <button
                type="button"
                className={`${styles.wordChip} ${styles.buildingChip}`}
                onClick={() =>
                  setActivityIndex((index) => (index + 1) % activities.length)
                }
                aria-label={`${activities[activityIndex].word} Swap activity`}
              >
                <span className={styles.chipIcon} aria-hidden="true">
                  {activities.map(({ word, icon: Icon }, index) => (
                    <Icon key={word} data-active={index === activityIndex} />
                  ))}
                </span>
                <span className={styles.wordStack} aria-hidden="true">
                  {activities.map(({ word }, index) => (
                    <span key={word} data-active={index === activityIndex}>
                      {word}
                    </span>
                  ))}
                </span>
              </button>
            </span>
          </h1>
          <p className={styles.description}>
            <span className={styles.highlight}>Open source. On your own server.</span>
          </p>
          <BackupStory key={databaseIndex} engine={databaseEngines[databaseIndex]} />
        </section>
      </main>

    </div>
  );
}
