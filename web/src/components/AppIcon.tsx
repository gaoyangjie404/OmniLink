import { useState } from "react";
import type { AppInfo } from "../api";

function hue(s: string) {
  let h = 0;
  for (const c of s) h = (h * 31 + c.charCodeAt(0)) % 360;
  return h;
}

// AppIcon shows the app's own icon (read by Linker from the app bundle or
// .exe), or a letter tile for programs without one.
export function AppIcon({ app, size = 36 }: { app: AppInfo; size?: number }) {
  const [failed, setFailed] = useState(false);
  if (!failed)
    return (
      <img
        src={`/v1/apps/icon?path=${encodeURIComponent(app.path)}`}
        alt=""
        draggable={false}
        onError={() => setFailed(true)}
        className="shrink-0 object-contain"
        style={{ width: size, height: size }}
      />
    );
  return (
    <span
      className="flex shrink-0 items-center justify-center rounded-[28%] font-semibold text-bg"
      style={{ width: size, height: size, fontSize: size * 0.4, background: `hsl(${hue(app.name)} 12% 46%)` }}
    >
      {app.name[0]?.toUpperCase()}
    </span>
  );
}
