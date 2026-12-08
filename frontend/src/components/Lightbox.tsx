import { useEffect } from "react";
import { useBodyScrollLock } from "../hooks/useBodyScrollLock";

interface Props {
  src: string | null;
  alt?: string;
  onClose: () => void;
}

export function Lightbox({ src, alt, onClose }: Props) {
  useBodyScrollLock(!!src);
  useEffect(() => {
    if (!src) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [src, onClose]);

  if (!src) return null;
  return (
    <div className="lightbox" onClick={onClose} role="dialog" aria-modal="true">
      <img src={src} alt={alt || "凭证"} onClick={(e) => e.stopPropagation()} />
    </div>
  );
}
