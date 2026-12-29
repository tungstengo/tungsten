// MediaInput edits a Media field: the record's files in a collection, in
// order, each picture with its alt text. Files upload as soon as they are
// picked or dropped; the save then sends the list, kept files by id and
// new ones by the path the upload returned.

import { useMutation } from '@tanstack/react-query';
import { ChevronLeft, ChevronRight, FileText, ImagePlus, LoaderCircle, Upload, X } from 'lucide-react';
import { useRef, useState } from 'react';

import { ApiError, uploadFile, type FieldSpec } from './api';
import { t } from './i18n';
import { useUploadKey, useWaiting } from './uploads';

export interface MediaValue {
    id?: number;
    path?: string;
    name: string;
    alt?: string;
    mime?: string;
    size?: number;
    url?: string;
    thumb?: string;
}

export function mediaOf(value: unknown): MediaValue[] {
    return Array.isArray(value) ? (value as MediaValue[]) : [];
}

// A picture browsers draw: a HEIC or a TIFF is an image too, and would show
// as a broken one.
const isPicture = (m: MediaValue) => !!m.thumb || /^image\/(png|jpeg|gif|webp|avif|bmp|svg\+xml|x-icon|vnd\.(microsoft\.icon|mozilla\.apng))$/.test(m.mime ?? '') || /\.(png|jpe?g|gif|webp|avif|bmp)$/i.test(m.path ?? m.name);

export function MediaInput({ field, id, value, onChange, invalid, describedBy, path, slug }: {
    field: FieldSpec;
    id: string;
    value: unknown;
    onChange: (value: unknown) => void;
    invalid: boolean;
    describedBy?: string;
    path: string;
    slug: string;
}) {
    const items = mediaOf(value);
    const limit = field.multiple ? field.max_files ?? Infinity : 1;
    const room = limit - items.length;
    const [error, setError] = useState<string>();
    const [over, setOver] = useState(false);
    const picker = useRef<HTMLInputElement>(null);

    const upload = useMutation({
        mutationKey: useUploadKey(),
        mutationFn: async (list: File[]) => {
            const done: MediaValue[] = [];
            for (const f of list) {
                const r = await uploadFile(path, slug, field.name, f);
                done.push({ path: r.path, url: r.url, name: f.name, mime: f.type, size: f.size, alt: '' });
            }
            return done;
        },
        onSuccess: (done) => {
            // A single-file field replaces its file.
            onChange(limit === 1 ? done.slice(0, 1) : [...items, ...done]);
        },
        onError: (err) => {
            const first = err instanceof ApiError ? err.errors.file?.[0] : undefined;
            setError(first ? t.rule(first.rule, first.value) : err.message);
        },
    });

    const start = (list: File[]) => {
        const chosen = list.slice(0, limit === 1 ? 1 : Math.max(0, room));
        if (chosen.length < list.length) setError(t.itemsFull(limit));
        if (chosen.length) upload.mutate(chosen);
    };
    const setWaiting = useWaiting(upload.isPending, start);
    const pick = (list: FileList | null) => {
        if (!list?.length) return;
        const files = [...list];
        if (upload.isPending) {
            // Of a single-file field, the last ones count.
            setWaiting((w) => (limit === 1 ? files : [...w, ...files]));
            return;
        }
        // Said until the next pick: the upload of those that fit must not take it away.
        setError(undefined);
        start(files);
    };
    const move = (i: number, by: number) => {
        const next = [...items];
        [next[i], next[i + by]] = [next[i + by], next[i]];
        onChange(next);
    };
    const set = (i: number, alt: string) => onChange(items.map((m, j) => (j === i ? { ...m, alt } : m)));

    return (
        <div id={id} role="group" aria-describedby={describedBy} aria-invalid={invalid || undefined} className="flex flex-col gap-2">
            {items.length > 0 && (
                <ul className="grid grid-cols-[repeat(auto-fill,minmax(9.5rem,1fr))] gap-3">
                    {items.map((m, i) => {
                        const picture = isPicture(m);
                        return (
                            <li key={m.id ?? m.path} className="group flex flex-col overflow-hidden rounded-md border border-line bg-surface">
                                <div className="relative aspect-[4/3] bg-surface-sunken">
                                    {picture && (m.thumb || m.url) ? (
                                        <img src={m.thumb || m.url} alt="" className="size-full object-cover" />
                                    ) : (
                                        <span className="flex size-full flex-col items-center justify-center gap-1 p-2 text-center">
                                            <FileText className="size-6 text-ink-faint" aria-hidden />
                                            <span className="line-clamp-2 text-[11px] break-all text-ink-muted">{m.name}</span>
                                        </span>
                                    )}
                                    {i === 0 && field.multiple && <span className="absolute top-1.5 start-1.5 rounded bg-black/65 px-1.5 py-0.5 text-[10px] font-medium text-white">{t.cover}</span>}
                                    <div className="absolute inset-x-1.5 top-1.5 flex justify-end gap-0.5 opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 max-md:opacity-100">
                                        {field.multiple && (
                                            <>
                                                <button type="button" aria-label={t.moveLeft} disabled={i === 0} onClick={() => move(i, -1)} className="grid size-6 place-items-center rounded bg-surface/90 text-ink shadow-sm disabled:opacity-30"><ChevronLeft className="size-3.5 rtl:-scale-x-100" /></button>
                                                <button type="button" aria-label={t.moveRight} disabled={i === items.length - 1} onClick={() => move(i, 1)} className="grid size-6 place-items-center rounded bg-surface/90 text-ink shadow-sm disabled:opacity-30"><ChevronRight className="size-3.5 rtl:-scale-x-100" /></button>
                                            </>
                                        )}
                                        <button type="button" aria-label={t.removeMedia(m.name)} onClick={() => onChange(items.filter((_, j) => j !== i))} className="grid size-6 place-items-center rounded bg-surface/90 text-danger shadow-sm"><X className="size-3.5" /></button>
                                    </div>
                                </div>
                                {picture || m.mime?.startsWith('image/') ? (
                                    <label className="border-t border-line">
                                        <span className="sr-only">{t.altFor(m.name)}</span>
                                        <input
                                            type="text"
                                            value={m.alt ?? ''}
                                            maxLength={300}
                                            placeholder={t.altPlaceholder}
                                            onChange={(e) => set(i, e.target.value)}
                                            className="h-8 w-full bg-transparent px-2 text-xs placeholder:text-ink-faint focus:outline-none focus-visible:bg-surface-sunken"
                                        />
                                    </label>
                                ) : (
                                    <span className="truncate border-t border-line px-2 py-1.5 text-xs text-ink-muted">{m.size ? fileSize(m.size) : m.name}</span>
                                )}
                            </li>
                        );
                    })}
                </ul>
            )}
            {(room > 0 || limit === 1) && (
                <button
                    type="button"
                    disabled={upload.isPending}
                    onClick={() => picker.current?.click()}
                    onDragOver={(e) => {
                        e.preventDefault();
                        setOver(true);
                    }}
                    onDragLeave={() => setOver(false)}
                    onDrop={(e) => {
                        e.preventDefault();
                        setOver(false);
                        pick(e.dataTransfer.files);
                    }}
                    className={`flex h-20 items-center justify-center gap-2 rounded-md border border-dashed text-sm transition-colors ${
                        over ? 'border-accent bg-accent-soft text-ink' : invalid ? 'border-danger text-ink-muted' : 'border-line-strong text-ink-muted hover:border-ink-faint hover:text-ink'
                    }`}
                >
                    {upload.isPending ? <LoaderCircle className="size-5 animate-spin" /> : field.image ? <ImagePlus className="size-5" /> : <Upload className="size-5" />}
                    {upload.isPending ? t.uploading : limit === 1 && items.length ? t.replaceFile : t.dropFiles(field.image)}
                </button>
            )}
            <input ref={picker} type="file" multiple={limit > 1} accept={field.image ? 'image/*' : undefined} className="sr-only" tabIndex={-1} aria-hidden="true" onChange={(e) => { pick(e.target.files); e.target.value = ''; }} />
            {field.multiple && field.max_files ? <p className="text-xs text-ink-faint">{t.filesLimit(items.length, field.max_files)}</p> : null}
            {error && <p role="alert" className="text-sm text-danger">{error}</p>}
        </div>
    );
}

export function fileSize(bytes: number): string {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}
