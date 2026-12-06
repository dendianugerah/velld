import { cn } from "@/lib/utils";

// The same isometric, blue-on-paper language as the public homepage.
export function BackupIllustration({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 260 190"
      aria-hidden="true"
      className={cn("database-illustration", className)}
    >
      <g stroke="currentColor" strokeWidth="1" strokeLinejoin="round">
        <path
          d="m32 133 91-48 106 54-91 48Z"
          className="figure-side"
          strokeOpacity=".12"
        />
        <path
          d="m32 127 91-48 106 54-91 48Z"
          className="figure-top"
          strokeOpacity=".2"
        />
        <path
          d="m32 127 0 6 106 54 91-48v-6M138 181v6"
          fill="none"
          strokeOpacity=".12"
        />
      </g>
      <g stroke="currentColor" strokeWidth="1.2">
        <path
          d="M65 63v62c0 12 23 22 52 22s52-10 52-22V63"
          className="figure-side"
        />
        <path
          d="M65 83c0 12 23 22 52 22s52-10 52-22M65 104c0 12 23 22 52 22s52-10 52-22"
          fill="none"
          strokeOpacity=".45"
        />
        <ellipse cx="117" cy="63" rx="52" ry="22" className="figure-top" />
        <ellipse
          cx="117"
          cy="63"
          rx="34"
          ry="13"
          fill="none"
          strokeOpacity=".2"
        />
        <path
          d="m79 113 10 4m-10-25 10 4"
          fill="none"
          strokeLinecap="round"
          strokeOpacity=".6"
        />
      </g>
      <g stroke="currentColor" strokeWidth="1.2" strokeLinejoin="round">
        <path d="m164 87 35 18 0 48-35-18Z" className="figure-top" />
        <path d="m199 105 9-5v48l-9 5Z" className="figure-side" />
        <path d="m164 87 9-5 35 18-9 5Z" className="figure-side" />
        <path
          d="m175 108 13 7m-13 1 13 7m-13 1 8 4"
          fill="none"
          strokeOpacity=".45"
          strokeLinecap="round"
        />
      </g>
    </svg>
  );
}
