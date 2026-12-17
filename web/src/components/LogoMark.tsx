// The OmniLink mark: three nested O rings (1024-unit grid).
export const LOGO_PATH =
  "M 182.0 512 a 330.0 330.0 0 1 0 660.0 0 a 330.0 330.0 0 1 0 -660.0 0 M 228.0 512 a 284.0 284.0 0 1 1 568.0 0 a 284.0 284.0 0 1 1 -568.0 0 M 269.0 512 a 243.0 243.0 0 1 0 486.0 0 a 243.0 243.0 0 1 0 -486.0 0 M 315.0 512 a 197.0 197.0 0 1 1 394.0 0 a 197.0 197.0 0 1 1 -394.0 0 M 356.0 512 a 156.0 156.0 0 1 0 312.0 0 a 156.0 156.0 0 1 0 -312.0 0 M 402.0 512 a 110.0 110.0 0 1 1 220.0 0 a 110.0 110.0 0 1 1 -220.0 0 ";

export function LogoMark({ size = 16, className = "" }: { size?: number; className?: string }) {
  return (
    <svg width={size} height={size} viewBox="0 0 1024 1024" className={className} aria-hidden>
      <path d={LOGO_PATH} fill="currentColor" fillRule="evenodd" />
    </svg>
  );
}
