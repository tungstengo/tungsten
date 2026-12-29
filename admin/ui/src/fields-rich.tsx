// A gallery for File fields that hold many images, and the rich text editor.

import { useMutation } from '@tanstack/react-query';
import { type LucideIcon, Bold, ChevronLeft, ChevronRight, Heading2, ImagePlus, Italic, Link2, List, ListOrdered, LoaderCircle, Quote, RemoveFormatting, X } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';

import { ApiError, uploadFile, type FieldSpec } from './api';
import { t } from './i18n';
import { useUploadKey, useWaiting } from './uploads';

interface Props {
    field: FieldSpec;
    id: string;
    value: unknown;
    onChange: (value: unknown) => void;
    onBlur: () => void;
    invalid: boolean;
    describedBy?: string;
    path: string;
    slug: string;
    urls?: Record<string, string>;
}

// filesOf reads a Multiple File value: the stored JSON text, or the list.
export function filesOf(value: unknown): string[] {
    let v = value;
    if (typeof v === 'string') {
        if (!v.startsWith('[')) return v ? [v] : [];
        try {
            v = JSON.parse(v);
        } catch {
            return [];
        }
    }
    return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string' && x !== '') : [];
}

// plainText is rich text's words, a space between blocks, for tables and
// the activity log.
export function plainText(html: string): string {
    const doc = new DOMParser().parseFromString(html.replace(/></g, '> <'), 'text/html');
    return (doc.body.textContent ?? '').replace(/\s+/g, ' ').trim();
}

// Gallery uploads each chosen file at once and keeps the stored paths in
// order; arrows move a picture, the cross removes it.
export function Gallery({ field, id, value, onChange, invalid, describedBy, path, slug, urls }: Props) {
    const files = filesOf(value);
    const [seen, setSeen] = useState<Record<string, string>>(() => {
        const out: Record<string, string> = {};
        for (const [k, url] of Object.entries(urls ?? {})) if (k.startsWith(`${field.name}|`)) out[k.slice(field.name.length + 1)] = url;
        return out;
    });
    const [error, setError] = useState<string>();
    const picker = useRef<HTMLInputElement>(null);
    const room = field.max_files ? field.max_files - files.length : Infinity;

    const upload = useMutation({
        mutationKey: useUploadKey(),
        mutationFn: async (list: File[]) => {
            const done: { path: string; url: string }[] = [];
            for (const f of list) done.push(await uploadFile(path, slug, field.name, f));
            return done;
        },
        onSuccess: (done) => {
            setSeen((s) => ({ ...s, ...Object.fromEntries(done.map((d) => [d.path, d.url])) }));
            onChange([...files, ...done.map((d) => d.path)]);
        },
        onError: (err) => {
            const first = err instanceof ApiError ? err.errors.file?.[0] : undefined;
            setError(first ? t.rule(first.rule, first.value) : err.message);
        },
    });
    const move = (i: number, by: number) => {
        const next = [...files];
        [next[i], next[i + by]] = [next[i + by], next[i]];
        onChange(next);
    };
    const start = (list: File[]) => {
        const chosen = list.slice(0, Math.max(0, room));
        if (chosen.length < list.length) setError(t.itemsFull(field.max_files!));
        if (chosen.length) upload.mutate(chosen);
    };
    const setWaiting = useWaiting(upload.isPending, start);
    const pick = (list: FileList | null) => {
        if (!list?.length) return;
        const chosen = [...list];
        if (upload.isPending) {
            setWaiting((w) => [...w, ...chosen]);
            return;
        }
        // Said until the next pick: the upload of those that fit must not take it away.
        setError(undefined);
        start(chosen);
    };

    return (
        <div id={id} role="group" aria-describedby={describedBy} aria-invalid={invalid || undefined} className="flex flex-col gap-2">
            <ul className="grid grid-cols-[repeat(auto-fill,minmax(6.5rem,1fr))] gap-2">
                {files.map((p, i) => (
                    <li key={p} className="group relative aspect-square overflow-hidden rounded-md border border-line bg-surface-sunken">
                        {seen[p] ? <img src={seen[p]} alt="" className="size-full object-cover" /> : <span className="grid size-full place-items-center p-1 text-center text-[11px] break-all text-ink-faint">{p.split('/').pop()}</span>}
                        {i === 0 && <span className="absolute top-1 start-1 rounded bg-black/65 px-1.5 py-0.5 text-[10px] font-medium text-white">{t.cover}</span>}
                        <div className="absolute inset-x-1 bottom-1 flex justify-between opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100 max-md:opacity-100">
                            <span className="flex gap-0.5">
                                <button type="button" aria-label={t.moveLeft} disabled={i === 0} onClick={() => move(i, -1)} className="grid size-6 place-items-center rounded bg-surface/90 text-ink shadow-sm disabled:opacity-30"><ChevronLeft className="size-3.5 rtl:-scale-x-100" /></button>
                                <button type="button" aria-label={t.moveRight} disabled={i === files.length - 1} onClick={() => move(i, 1)} className="grid size-6 place-items-center rounded bg-surface/90 text-ink shadow-sm disabled:opacity-30"><ChevronRight className="size-3.5 rtl:-scale-x-100" /></button>
                            </span>
                            <button type="button" aria-label={t.removeImage(i + 1)} onClick={() => onChange(files.filter((x) => x !== p))} className="grid size-6 place-items-center rounded bg-surface/90 text-danger shadow-sm"><X className="size-3.5" /></button>
                        </div>
                    </li>
                ))}
                {room > 0 && (
                    <li className="aspect-square">
                        <button
                            type="button"
                            disabled={upload.isPending}
                            onClick={() => picker.current?.click()}
                            onDragOver={(e) => e.preventDefault()}
                            onDrop={(e) => { e.preventDefault(); pick(e.dataTransfer.files); }}
                            className={`flex size-full flex-col items-center justify-center gap-1 rounded-md border border-dashed text-xs text-ink-muted hover:border-ink-faint hover:text-ink ${invalid ? 'border-danger' : 'border-line-strong'}`}
                        >
                            {upload.isPending ? <LoaderCircle className="size-5 animate-spin" /> : <ImagePlus className="size-5" />}
                            {upload.isPending ? t.uploading : t.addImages}
                        </button>
                    </li>
                )}
            </ul>
            <input ref={picker} type="file" multiple accept={field.image ? 'image/*' : undefined} className="sr-only" tabIndex={-1} aria-hidden="true" onChange={(e) => { pick(e.target.files); e.target.value = ''; }} />
            <p className="text-xs text-ink-faint">{field.max_files ? t.imagesLimit(files.length, field.max_files) : null}</p>
            {error && <p role="alert" className="text-sm text-danger">{error}</p>}
        </div>
    );
}

// RichText is a small formatting editor on a contentEditable area. The
// browser's editing commands make the HTML; the server keeps only the tags
// the toolbar can make, so pasted styles and scripts do not survive.
export function RichText({ field, id, value, onChange, onBlur, invalid, describedBy }: Props) {
    const area = useRef<HTMLDivElement>(null);
    const [empty, setEmpty] = useState(!value);
    // The area owns its HTML once mounted; only an outside value replaces it.
    useEffect(() => {
        const el = area.current;
        const html = typeof value === 'string' ? value : '';
        if (el && el.innerHTML !== html && document.activeElement !== el) {
            el.innerHTML = html;
            setEmpty(!el.textContent?.trim());
        }
    }, [value]);

    const changed = () => {
        const el = area.current;
        if (!el) return;
        const text = el.textContent?.trim() ?? '';
        setEmpty(!text);
        onChange(text ? el.innerHTML : '');
    };
    const run = (command: string, arg?: string) => {
        area.current?.focus();
        document.execCommand(command, false, arg);
        changed();
    };
    const link = () => {
        const url = window.prompt(t.linkPrompt, 'https://');
        if (url && /^(https?:|mailto:)/i.test(url)) run('createLink', url);
    };
    const tools: [string, LucideIcon, () => void][] = [
        [t.bold, Bold, () => run('bold')],
        [t.italic, Italic, () => run('italic')],
        [t.heading, Heading2, () => run('formatBlock', 'h2')],
        [t.list, List, () => run('insertUnorderedList')],
        [t.numberedList, ListOrdered, () => run('insertOrderedList')],
        [t.quote, Quote, () => run('formatBlock', 'blockquote')],
        [t.link, Link2, link],
        [t.clearFormat, RemoveFormatting, () => { run('removeFormat'); run('formatBlock', 'p'); }],
    ];

    return (
        <div className={`adm-input overflow-hidden rounded-md border bg-surface focus-within:ring-2 ${invalid ? 'border-danger focus-within:ring-danger/60' : 'border-line-strong focus-within:border-accent focus-within:ring-accent/70'}`}>
            <div role="toolbar" aria-label={t.formatting} className="flex flex-wrap gap-0.5 border-b border-line bg-surface-sunken/50 p-1">
                {tools.map(([label, Icon, action]) => (
                    <button key={label} type="button" aria-label={label} title={label} onMouseDown={(e) => e.preventDefault()} onClick={action} className="grid size-7 place-items-center rounded text-ink-muted hover:bg-surface hover:text-ink">
                        <Icon className="size-4" />
                    </button>
                ))}
            </div>
            <div className="relative">
                {empty && <span aria-hidden="true" className="pointer-events-none absolute top-2.5 start-3 text-sm text-ink-faint">{field.placeholder ?? t.writeHere}</span>}
                <div
                    ref={area}
                    id={id}
                    role="textbox"
                    aria-multiline="true"
                    aria-label={field.label}
                    aria-describedby={describedBy}
                    aria-invalid={invalid || undefined}
                    contentEditable
                    suppressContentEditableWarning
                    onInput={changed}
                    onBlur={onBlur}
                    onPaste={(e) => {
                        // Paste as plain text; formatting comes from the toolbar.
                        e.preventDefault();
                        document.execCommand('insertText', false, e.clipboardData.getData('text/plain'));
                    }}
                    className="prose-admin min-h-36 px-3 py-2 text-sm focus:outline-none"
                />
            </div>
        </div>
    );
}
