// The role matrix: for each role, which resources it may view, create,
// update, delete and run actions on. Only the super role opens it.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { LoaderCircle, ShieldCheck } from 'lucide-react';
import { useEffect, useMemo, useState } from 'react';

import { Centered, ErrorState } from './App';
import { ApiError, fetchRoles, saveRoles, type RoleMatrix } from './api';
import { useHeld } from './held';
import { t } from './i18n';
import { PageTitle } from './PageTitle';
import { Checkbox } from './ResourceList';
import { useUnsavedGuard } from './router';

type Grants = Record<string, Record<string, string[]>>;

export function RolesPage({ path, notify }: { path: string; notify: (msg: string) => void }) {
    const data = useQuery({ queryKey: ['roles'], queryFn: () => fetchRoles(path) });
    if (data.isPending) return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    if (data.isError) return <ErrorState error={data.error} onRetry={() => data.refetch()} />;
    return <Matrix path={path} notify={notify} matrix={data.data} />;
}

const grantsOf = (m: RoleMatrix): Grants => Object.fromEntries(m.roles.map((r) => [r.name, r.grants]));

function Matrix({ path, notify, matrix: latest }: { path: string; notify: (msg: string) => void; matrix: RoleMatrix }) {
    const queries = useQueryClient();
    const { data: matrix, setTyped } = useHeld(latest);
    const [role, setRole] = useState(matrix.roles[0]?.name ?? '');
    const saved = useMemo(() => grantsOf(matrix), [matrix]);
    const [grants, setGrants] = useState<Grants>(saved);
    useEffect(() => setGrants(saved), [saved]);
    const dirty = JSON.stringify(grants) !== JSON.stringify(saved);

    useUnsavedGuard(dirty);
    useEffect(() => setTyped(dirty), [dirty, setTyped]);

    // again begins with the grants as they are stored now.
    const again = async () => {
        await queries.invalidateQueries({ queryKey: ['roles'] });
        setTyped(false);
    };
    const save = useMutation({
        mutationFn: () => {
            const changed = Object.keys(grants).filter((r) => JSON.stringify(grants[r]) !== JSON.stringify(saved[r]));
            const only = (all: Grants): Grants => Object.fromEntries(changed.map((r) => [r, all[r] ?? {}]));
            return saveRoles(path, only(grants), only(saved));
        },
        onError: async (e) => {
            if (e instanceof ApiError && e.status === 409) await again();
        },
        onSuccess: async () => {
            await again();
            notify(t.saved);
        },
    });

    const has = (res: string, op: string) => grants[role]?.[res]?.includes(op) ?? false;
    const set = (res: string, ops: string[], on: boolean) =>
        setGrants((g) => {
            const current = new Set(g[role]?.[res] ?? []);
            for (const op of ops) {
                if (on) current.add(op);
                else current.delete(op);
            }
            // Keep the matrix's column order, so equal grants compare equal.
            return { ...g, [role]: { ...g[role], [res]: matrix.ops.filter((o) => current.has(o)) } };
        });
    const column = (op: string) => matrix.resources.map((r) => has(r.slug, op));

    if (matrix.roles.length === 0) return <Centered><p className="text-ink-muted">{t.noRoles}</p></Centered>;
    const current = matrix.roles.find((r) => r.name === role)!;

    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-4xl px-8 pt-8 pb-16 max-md:px-4 max-md:pt-5">
                <PageTitle>{t.roles}</PageTitle>
                <p className="mt-0.5 mb-6 text-sm text-ink-muted">{t.rolesIntro(matrix.super)}</p>

                <div role="tablist" aria-label={t.roles} className="mb-4 flex flex-wrap gap-1 border-b border-line">
                    {matrix.roles.map((r) => (
                        <button
                            key={r.name}
                            role="tab"
                            type="button"
                            aria-selected={r.name === role}
                            onClick={() => setRole(r.name)}
                            className={`-mb-px border-b-2 px-3 pb-2.5 text-sm transition-colors ${
                                r.name === role ? 'border-accent font-medium text-ink' : 'border-transparent text-ink-muted hover:text-ink'
                            }`}
                        >
                            {r.label}
                        </button>
                    ))}
                </div>

                <div className="overflow-hidden adm-card rounded-xl border border-line bg-surface shadow-card">
                    <div className="overflow-x-auto">
                        <table className="adm-table w-full text-sm">
                            <thead>
                                <tr className="border-b border-line bg-surface-sunken/60">
                                    <th scope="col" className="h-10 px-5 text-start text-xs font-medium text-ink-muted">{t.resource}</th>
                                    {matrix.ops.map((op) => {
                                        const ticks = column(op);
                                        return (
                                            <th key={op} scope="col" className="h-10 px-3 text-center text-xs font-medium whitespace-nowrap text-ink-muted">
                                                <label className="inline-flex cursor-pointer flex-col items-center gap-1.5">
                                                    {t.opLabel(op)}
                                                    <Checkbox
                                                        label={t.allFor(t.opLabel(op))}
                                                        checked={ticks.every(Boolean)}
                                                        mixed={ticks.some(Boolean) && !ticks.every(Boolean)}
                                                        disabled={save.isPending}
                                                        onChange={(on) => matrix.resources.forEach((r) => set(r.slug, [op], on))}
                                                    />
                                                </label>
                                            </th>
                                        );
                                    })}
                                </tr>
                            </thead>
                            <tbody>
                                {matrix.resources.map((r) => {
                                    const ticks = matrix.ops.map((op) => has(r.slug, op));
                                    return (
                                        <tr key={r.slug} className="border-b border-line last:border-0 hover:bg-surface-sunken/40">
                                            <th scope="row" className="h-11 px-5 text-start font-normal">
                                                <label className="flex cursor-pointer items-center gap-3">
                                                    <Checkbox
                                                        label={t.allFor(r.label)}
                                                        checked={ticks.every(Boolean)}
                                                        mixed={ticks.some(Boolean) && !ticks.every(Boolean)}
                                                        disabled={save.isPending}
                                                        onChange={(on) => set(r.slug, matrix.ops, on)}
                                                    />
                                                    <span className="font-medium">{r.label}</span>
                                                    {r.group && <span className="text-xs text-ink-faint">{r.group}</span>}
                                                </label>
                                            </th>
                                            {matrix.ops.map((op) => (
                                                <td key={op} className="h-11 px-3 text-center">
                                                    <Checkbox label={`${r.label}: ${t.opLabel(op)}`} checked={has(r.slug, op)} disabled={save.isPending} onChange={(on) => set(r.slug, [op], on)} />
                                                </td>
                                            ))}
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    </div>
                    <footer className="flex items-center justify-between gap-4 border-t border-line px-5 py-3">
                        <p className="flex items-center gap-2 text-sm text-ink-muted">
                            <ShieldCheck className="size-4 text-ink-faint" />
                            {t.rolesNote(current.label)}
                        </p>
                        <button
                            type="button"
                            disabled={!dirty || save.isPending}
                            onClick={() => save.mutate()}
                            className="inline-flex h-9 shrink-0 items-center gap-2 rounded-md bg-ink px-4 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-50"
                        >
                            {save.isPending && <LoaderCircle className="size-4 animate-spin" />}
                            {t.save}
                        </button>
                    </footer>
                </div>
                {save.isError && <p role="alert" className="mt-3 text-sm text-danger">{save.error.message}</p>}
            </div>
        </div>
    );
}
