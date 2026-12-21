import { ChevronLeft, ChevronRight, ExternalLink, X } from 'lucide-react';
import { useEffect, useRef, useState, type ReactNode } from 'react';

import { t } from './i18n';

export interface Photo {
    src: string;
    alt: string;
    caption?: string;
}

// Lightbox shows one of photos large, over the page, in a native <dialog>:
// Escape and a click beside the picture close it, the arrow keys and the
// buttons step through the others. The original stays one link away.
export function Lightbox({ photos, index, onIndex, onClose }: { photos: Photo[]; index: number | null; onIndex: (i: number) => void; onClose: () => void }) {
    const ref = useRef<HTMLDialogElement>(null);
    const open = index !== null && photos[index] !== undefined;
    useEffect(() => {
        if (open) {
            if (!ref.current?.open) ref.current?.showModal();
        } else ref.current?.close();
    }, [open]);

    const many = photos.length > 1;
    const step = (by: number) => {
        if (index !== null && many) onIndex((index + by + photos.length) % photos.length);
    };
    const photo = open ? photos[index] : undefined;

    return (
        <dialog
            ref={ref}
            aria-label={photo?.alt || photo?.caption || t.photo}
            onClose={onClose}
            onKeyDown={(e) => {
                // Right to left, the next picture is to the left.
                const back = document.documentElement.dir === 'rtl' ? 1 : -1;
                if (e.key === 'ArrowLeft') step(back);
                if (e.key === 'ArrowRight') step(-back);
            }}
            // A click on the dialog itself, not on the picture or a button, is
            // a click on the backdrop.
            onClick={(e) => {
                if (e.target === e.currentTarget) onClose();
            }}
            className="lightbox m-auto max-h-none max-w-none bg-transparent p-0"
        >
            {photo && (
                <figure
                    className="flex h-dvh w-dvw flex-col items-center justify-center gap-3 p-4 sm:p-10"
                    onClick={(e) => {
                        if (e.target === e.currentTarget) onClose();
                    }}
                >
                    <img src={photo.src} alt={photo.alt} className="max-h-[calc(100dvh-7rem)] max-w-full rounded-md object-contain shadow-pop" />
                    <figcaption className="flex max-w-full items-center gap-3 text-sm text-white/85">
                        {(photo.caption || photo.alt) && <span className="truncate">{photo.caption || photo.alt}</span>}
                        {many && <span className="shrink-0 tabular-nums text-white/60">{t.photoOf(index! + 1, photos.length)}</span>}
                        <a href={photo.src} target="_blank" rel="noopener noreferrer" className="inline-flex shrink-0 items-center gap-1 text-white/85 underline-offset-2 hover:text-white hover:underline">
                            <ExternalLink className="size-3.5" aria-hidden="true" />
                            {t.openOriginal}
                        </a>
                    </figcaption>
                </figure>
            )}
            <LightboxButton label={t.close} onClick={onClose} className="top-3 end-3" autoFocus>
                <X className="size-5" />
            </LightboxButton>
            {many && (
                <>
                    <LightboxButton label={t.previous} onClick={() => step(-1)} className="top-1/2 start-3 -translate-y-1/2">
                        <ChevronLeft className="size-6 rtl:-scale-x-100" />
                    </LightboxButton>
                    <LightboxButton label={t.next} onClick={() => step(1)} className="top-1/2 end-3 -translate-y-1/2">
                        <ChevronRight className="size-6 rtl:-scale-x-100" />
                    </LightboxButton>
                </>
            )}
        </dialog>
    );
}

function LightboxButton({ label, onClick, className, autoFocus, children }: { label: string; onClick: () => void; className: string; autoFocus?: boolean; children: ReactNode }) {
    return (
        <button
            type="button"
            aria-label={label}
            title={label}
            autoFocus={autoFocus}
            onClick={onClick}
            className={`fixed inline-flex size-11 items-center justify-center rounded-full bg-black/45 text-white transition-colors hover:bg-black/70 focus-visible:outline-2 focus-visible:outline-white ${className}`}
        >
            {children}
        </button>
    );
}

// useLightbox keeps which photo is open, for a component that lists them.
export function useLightbox(photos: Photo[]) {
    const [index, setIndex] = useState<number | null>(null);
    return {
        open: (i: number) => setIndex(i),
        lightbox: <Lightbox photos={photos} index={index} onIndex={setIndex} onClose={() => setIndex(null)} />,
    };
}
