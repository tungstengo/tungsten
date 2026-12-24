// RelatedForm opens a related record's form over its parent's page: a new
// company from its category, or one of its rows to edit. Saving or
// deleting closes it and the list beside it refreshes; closing asks first
// when there are unsaved changes (the form's own Cancel decides).

import { X } from 'lucide-react';
import { useEffect, useRef } from 'react';

import type { ResourceSchema } from './api';
import { t } from './i18n';
import type { ParentRef } from './parent';
import { RecordForm } from './RecordForm';

export function RelatedForm({ path, resource, id, parent, navigate, notify, onClose }: {
    path: string;
    resource: ResourceSchema;
    id?: string;
    parent: ParentRef;
    navigate: (to: string) => void;
    notify: (message: string) => void;
    onClose: () => void;
}) {
    const ref = useRef<HTMLDialogElement>(null);
    useEffect(() => ref.current?.showModal(), []);
    // Escape and the close button go through the form's Cancel, which asks
    // before throwing changes away.
    const cancel = () => ref.current?.querySelector<HTMLElement>('[data-cancel]')?.click();
    const title = id ? t.editRecord : resource.singular ? t.create(resource.singular) : t.newRecord;

    return (
        <dialog
            ref={ref}
            aria-labelledby="related-form-title"
            onCancel={(e) => { e.preventDefault(); cancel(); }}
            className="m-auto max-h-[calc(100%-3rem)] w-[min(48rem,calc(100%-2rem))] overflow-hidden adm-card rounded-xl border border-line bg-surface p-0 text-ink shadow-pop"
        >
            <div className="flex max-h-[calc(100vh-3rem)] flex-col">
                <header className="flex items-center justify-between gap-3 border-b border-line px-5 py-3.5">
                    <h2 id="related-form-title" className="text-base font-semibold tracking-tight">{title}</h2>
                    <button type="button" onClick={cancel} aria-label={t.close} className="grid size-8 place-items-center rounded-md text-ink-muted hover:bg-surface-sunken hover:text-ink">
                        <X className="size-4" />
                    </button>
                </header>
                <div className="min-h-0 overflow-y-auto">
                    <RecordForm
                        path={path}
                        resource={resource}
                        id={id}
                        navigate={navigate}
                        notify={notify}
                        embedded={{ parent, onDone: onClose, onCancel: onClose }}
                    />
                </div>
            </div>
        </dialog>
    );
}
