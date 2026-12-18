"use client";

import { useEffect, useId, useState, type CSSProperties } from "react";
import styles from "./backup-story.module.css";

// A small physical world, rather than a diagram of every implementation detail.
// The blue cartridge is the same backup in all three places.
function Slab({ w, d, h = 14, className = "" }: { w: number; d: number; h?: number; className?: string }) {
  return <g className={className}>
    <path className={styles.slabLeft} d={`M${-w} 0L0 ${d}V${d + h}L${-w} ${h}Z`} />
    <path className={styles.slabRight} d={`M0 ${d}L${w} 0V${h}L0 ${d + h}Z`} />
    <path className={styles.slabTop} d={`M0 ${-d}L${w} 0L0 ${d}L${-w} 0Z`} />
  </g>;
}

function Database({ restored = false }: { restored?: boolean }) {
  return <g className={restored ? styles.blueDatabase : styles.databaseBody}>
    <path className={styles.cylinderSide} d="M-49 -80V-7C-49 26 49 26 49 -7V-80Z" />
    <path className={styles.cylinderBand} d="M-49 -55C-49 -23 49 -23 49 -55M-49 -30C-49 2 49 2 49 -30" />
    <ellipse className={styles.cylinderTop} cy={-80} rx={49} ry={25} />
    <ellipse className={styles.diskInset} cy={-80} rx={34} ry={17} />
    <path className={styles.diskGlint} d="M-34 -84C-27 -98 10 -102 27 -91" />
    <circle className={styles.indicator} cx={24} cy={7} r={3} />
  </g>;
}

function Cartridge() {
  return <g className={styles.cartridge}>
    <Slab w={55} d={30} h={18} />
    <path className={styles.cartridgeInset} d="M0 -23L41 0L0 23L-41 0Z" />
    <path className={styles.cartridgeStripe} d="M-21 -18L34 12V28L25 33V17L-30 -13Z" />
    <path className={styles.cartridgeMark} d="M-19 -2L-8 4L7 -5M-19 4L-8 10L7 1" />
    <path className={styles.cartridgeRidge} d="M-45 9L-11 28M10 33L44 14" />
  </g>;
}

function CheckSeal() {
  return <g className={styles.seal}>
    <circle className={styles.sealOuter} r={29} />
    <circle className={styles.sealInner} r={22} />
    <path className={styles.sealTick} d="M-9 0L-3 6L10 -8" />
  </g>;
}

const paths = {
  data: "M169 242L217 269Q227 275 237 269L295 236L350 204",
  upload: "M350 204L479 130Q490 124 490 111L490 35",
  restore: "M350 204L389 226Q400 232 411 226L446 206Q457 200 468 206L555 256",
};

function useReducedMotion() {
  const [reduced, setReduced] = useState(true);
  useEffect(() => {
    const query = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReduced(query.matches);
    update();
    query.addEventListener("change", update);
    return () => query.removeEventListener("change", update);
  }, []);
  return reduced;
}

export function BackupFigure({ active, animationKey, hostLabel, artifactLabel }: {
  active: number;
  animationKey: string;
  hostLabel: string;
  artifactLabel: string;
}) {
  const reduced = useReducedMotion();
  const id = useId().replace(/:/g, "");
  const paint = (name: string) => `url(#${id}-${name})`;

  return <div className={styles.sceneWorld}><svg className={styles.svg} viewBox="0 -50 720 495" data-stage={active} aria-hidden="true" style={{
    "--metal-top": paint("top"), "--metal-left": paint("left"), "--metal-right": paint("right"),
    "--blue-top": paint("blueTop"), "--blue-left": paint("blueLeft"), "--blue-right": paint("blueRight"),
    "--cylinder": paint("cylinder"), "--blue-cylinder": paint("blueCylinder"),
  } as CSSProperties}>
    <defs>
      <linearGradient id={`${id}-top`} x1="0" y1="0" x2="1" y2="1"><stop stopColor="#fff" /><stop offset="1" stopColor="#e9f0f8" /></linearGradient>
      <linearGradient id={`${id}-left`} x1="0" y1="0" x2="1" y2="1"><stop stopColor="#eef3f9" /><stop offset="1" stopColor="#d3deeb" /></linearGradient>
      <linearGradient id={`${id}-right`} x1="0" y1="0" x2="0" y2="1"><stop stopColor="#bdcddd" /><stop offset="1" stopColor="#e5ecf4" /></linearGradient>
      <linearGradient id={`${id}-cylinder`}><stop stopColor="#c7d5e5" /><stop offset=".28" stopColor="#f7faff" /><stop offset=".62" stopColor="#e9f0f9" /><stop offset="1" stopColor="#aebfd3" /></linearGradient>
      <linearGradient id={`${id}-blueTop`} x1="0" y1="0" x2="1" y2="1"><stop className={styles.blueLightStop} /><stop offset="1" className={styles.blueStop} /></linearGradient>
      <linearGradient id={`${id}-blueLeft`} x1="0" y1="0" x2="1" y2="1"><stop className={styles.blueStop} /><stop offset="1" className={styles.blueDarkStop} /></linearGradient>
      <linearGradient id={`${id}-blueRight`} x1="0" y1="0" x2="0" y2="1"><stop className={styles.blueDarkStop} /><stop offset="1" className={styles.blueStop} /></linearGradient>
      <linearGradient id={`${id}-blueCylinder`}><stop className={styles.blueDarkStop} /><stop offset=".35" className={styles.blueLightStop} /><stop offset="1" className={styles.blueStop} /></linearGradient>
    </defs>

    <ellipse className={styles.worldShadow} cx={348} cy={337} rx={275} ry={54} />
    <path className={styles.groundLine} d="M64 291L346 128L656 307M143 337L428 173M225 385L510 220" />

    {/* Connections are behind the objects, never drawn through a stored copy. */}
    {Object.entries(paths).map(([name, d]) => <g key={name} className={styles.route} data-active={name === "data" ? active < 2 : name === "upload" ? active === 2 : active === 3}>
      <path className={styles.routeBed} d={d} />
      <path className={styles.routeRail} d={d} />
      <path className={`${styles.routeSignal} ${styles.sceneMotion}`} d={d} />
    </g>)}

    {/* The remote vault sits behind the server. Its archive never replaces the local one. */}
    <g className={styles.vault} data-active={active === 2} data-filled={active >= 2}>
      <g transform="translate(490 148)"><Slab w={90} d={49} h={13} /></g>
      <path className={styles.vaultLeft} d="M412 115L490 160V88L412 43Z" />
      <path className={styles.vaultRight} d="M490 160L568 115V43L490 88Z" />
      <path className={styles.vaultRim} d="M412 43L490 -2L568 43L490 88Z" />
      <path className={styles.vaultInside} d="M428 43L490 7L552 43L490 79Z" />
      <path className={styles.vaultSlot} d="M505 119L549 94M505 127L549 102M505 135L535 118" />
      {active < 2 ? <g transform="translate(490 43)"><Slab w={78} d={43} h={9} /></g> : <g key={animationKey}>
        <path className={`${styles.slabLeft} ${styles.lidLeft} ${styles.sceneMotion}`} d="M412 43L412 -3L406 -6L406 40Z" />
        <path className={`${styles.slabRight} ${styles.lidRight} ${styles.sceneMotion}`} d="M412 -3L490 -46L484 -49L406 -6Z" />
        <path className={`${styles.slabTop} ${styles.lidTop} ${styles.sceneMotion}`} d="M412 43L490 0L490 -46L412 -3Z" />
      </g>}
      {active >= 2 && <g transform="translate(490 35)"><g key={animationKey} className={active === 2 ? `${styles.remoteCopy} ${styles.sceneMotion}` : undefined}><Cartridge /></g></g>}
    </g>

    <g className={styles.source} data-active={active < 2}>
      <g transform="translate(118 266)"><Slab w={83} d={45} h={14} /></g>
      <g transform="translate(118 246)"><Database /></g>
      <g transform="translate(118 154)"><g key={animationKey} className={`${styles.sourceCrown} ${styles.sceneMotion}`}>
        <ellipse className={styles.sourceHalo} rx={58} ry={30} />
        <ellipse className={styles.sourceDisk} rx={42} ry={21} />
        <path className={styles.sourceData} d="M-19 -3L-2 6L20 -7M-19 4L-2 13L20 0" />
      </g></g>
    </g>

    {/* A machined server plinth holds the one local archive. */}
    <g className={styles.server} data-active={active === 1}>
      <g transform="translate(350 300)"><Slab w={130} d={71} h={12} /></g>
      <g transform="translate(350 281)"><Slab w={119} d={65} h={16} /></g>
      <g transform="translate(350 260)"><Slab w={119} d={65} h={18} /></g>
      <path className={styles.serverSeam} d="M242 268L350 330L458 268" />
      {[0, 1, 2, 3, 4, 5].map((i) => <path key={i} className={styles.serverVent} d={`M${372 + i * 12} ${315 - i * 7}v9`} />)}
      <circle className={styles.serverLed} cx={262} cy={303} r={3} />
      <circle className={styles.serverLedDim} cx={273} cy={309} r={3} />
      <path className={styles.socket} d="M350 204L430 250L350 296L270 250Z" />
      <g transform="translate(350 247)"><g key={animationKey} className={`${styles.archiveLayers} ${styles.sceneMotion}`}>
        <Slab w={69} d={38} h={5} />
        <g transform="translate(0 -12)" className={`${styles.layerMiddle} ${styles.sceneMotion}`}><Slab w={69} d={38} h={5} /></g>
        <g transform="translate(0 -24)" className={`${styles.layerTop} ${styles.sceneMotion}`}><Slab w={69} d={38} h={5} /></g>
      </g></g>
      {active >= 1 && <g transform="translate(350 204)"><g key={animationKey} className={active === 1 ? `${styles.fileBirth} ${styles.sceneMotion}` : undefined}><Cartridge /></g></g>}
    </g>

    {/* A visibly separate, disposable database — not the source database. */}
    <g className={styles.restoreTarget} data-active={active === 3}>
      <path className={styles.testBoundary} d="M461 353L555 299L649 353L555 407Z" />
      <g transform="translate(555 353)"><Slab w={83} d={45} h={14} /></g>
      <g transform="translate(555 335)"><Database /></g>
      {active === 3 && <g key={animationKey}>
        <g transform="translate(555 335)"><g className={`${styles.restored} ${styles.sceneMotion}`}><Database restored /></g></g>
        <g transform="translate(595 220)"><g className={`${styles.restoreSeal} ${styles.sceneMotion}`}><CheckSeal /></g></g>
      </g>}
    </g>

    {!reduced && <g key={animationKey}>
      {active < 2 ? [0, 1, 2].map((index) => <g key={index} className={`${styles.dataStream} ${styles.sceneMotion}`} style={{ offsetPath: `path("${paths.data}")`, animationDelay: `${index * .65}s` }}>
        <path className={styles.dataTile} d="M-10 -6L0 -12L10 -6L0 0Z" />
        <path className={styles.dataTileSide} d="M-10 -6L0 0L10 -6V1L0 7L-10 1Z" />
      </g>) : <g className={`${styles.journeyPacket} ${styles.sceneMotion}`} style={{ offsetPath: `path("${active === 2 ? paths.upload : paths.restore}")` }}><Cartridge /></g>}
    </g>}
    {/* Labels stay outside the moving object's silhouette, even at phone scale. */}
    <text className={styles.objectLabel} x={118} y={350} textAnchor="middle">{hostLabel === "database host" ? "Database" : hostLabel}</text>
    <text className={styles.objectLabel} x={640} y={105} textAnchor="middle">Off-site copy</text>
    <text className={styles.objectLabel} x={555} y={436} textAnchor="middle">Test restore</text>
    <text className={styles.objectLabel} x={350} y={404} textAnchor="middle">Your server</text>
  </svg><div className={styles.archiveIdentity} data-visible={active >= 1} aria-hidden={active < 1}>
    <span><i aria-hidden="true" /><code>{artifactLabel}</code></span>
  </div></div>;
}
