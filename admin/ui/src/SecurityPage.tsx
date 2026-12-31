// The signed-in user's Security page: turn two-factor sign-in on with an
// authenticator app, see how many recovery codes are left, make new ones,
// or turn it off. Every change asks for the password first.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import qrcode from 'qrcode-generator';
import { Copy, Download, KeyRound, LoaderCircle, ShieldCheck, ShieldOff } from 'lucide-react';
import { useMemo, useState } from 'react';

import { Centered, ErrorState } from './App';
import { ApiError, confirmTwoFactor, disableTwoFactor, enableTwoFactor, fetchTwoFactor, newRecoveryCodes } from './api';
import { t } from './i18n';
import { PageTitle } from './PageTitle';
import { authInput } from './PasswordPages';

type Step = { kind: 'idle' } | { kind: 'password'; after: 'enable' | 'disable' | 'recovery' } | { kind: 'scan'; secret: string; uri: string } | { kind: 'codes'; codes: string[] };

const errorOf = (error: unknown, name: string) => {
    const first = error instanceof ApiError ? error.errors[name]?.[0] : undefined;
    return first ? t.rule(first.rule, first.value) : undefined;
};

const primary = 'inline-flex h-9 items-center gap-2 rounded-md bg-ink px-4 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60';
const secondary = 'inline-flex h-9 items-center gap-2 rounded-md border border-line-strong bg-surface px-3 text-sm font-medium hover:bg-surface-sunken';

export function SecurityPage({ path, notify }: { path: string; notify: (msg: string) => void }) {
    const queries = useQueryClient();
    const status = useQuery({ queryKey: ['two-factor'], queryFn: () => fetchTwoFactor(path) });
    const [step, setStep] = useState<Step>({ kind: 'idle' });
    const done = async (message?: string) => {
        await queries.invalidateQueries({ queryKey: ['two-factor'] });
        if (message) notify(message);
    };

    if (status.isPending) return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    if (status.isError) return <ErrorState error={status.error} onRetry={() => status.refetch()} />;
    const on = status.data.enabled;

    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-2xl px-8 pt-8 pb-16 max-md:px-4 max-md:pt-5">
                <PageTitle>{t.security}</PageTitle>
                <p className="mt-0.5 mb-6 text-sm text-ink-muted">{t.securityIntro}</p>

                <section className="adm-card rounded-xl border border-line bg-surface shadow-card">
                    <header className="flex items-start gap-4 p-5">
                        <span className={`grid size-10 shrink-0 place-items-center rounded-lg ${on ? 'bg-positive-soft text-positive' : 'bg-surface-sunken text-ink-faint'}`}>
                            {on ? <ShieldCheck className="size-5" /> : <ShieldOff className="size-5" />}
                        </span>
                        <div className="min-w-0 flex-1">
                            <h2 className="text-[15px] font-semibold tracking-tight">{t.twoFactor}</h2>
                            <p className="mt-0.5 text-sm text-ink-muted">{on ? t.twoFactorOn(status.data.recovery_left) : t.twoFactorOff}</p>
                        </div>
                        {step.kind === 'idle' && !on && <button type="button" className={primary} onClick={() => setStep({ kind: 'password', after: 'enable' })}>{t.turnOn}</button>}
                    </header>

                    {step.kind === 'idle' && on && (
                        <footer className="flex flex-wrap justify-end gap-2 border-t border-line px-5 py-3">
                            <button type="button" className={secondary} onClick={() => setStep({ kind: 'password', after: 'recovery' })}>
                                <KeyRound className="size-4" />
                                {t.newRecoveryCodes}
                            </button>
                            <button type="button" className={`${secondary} text-danger`} onClick={() => setStep({ kind: 'password', after: 'disable' })}>{t.turnOff}</button>
                        </footer>
                    )}

                    {step.kind === 'password' && (
                        <PasswordStep
                            path={path}
                            after={step.after}
                            onCancel={() => setStep({ kind: 'idle' })}
                            onDone={async (result) => {
                                if (step.after === 'enable') setStep({ kind: 'scan', ...(result as { secret: string; uri: string }) });
                                else if (step.after === 'recovery') setStep({ kind: 'codes', codes: (result as { recovery_codes: string[] }).recovery_codes });
                                else {
                                    setStep({ kind: 'idle' });
                                    await done(t.twoFactorTurnedOff);
                                }
                            }}
                        />
                    )}
                    {step.kind === 'scan' && (
                        <ScanStep
                            path={path}
                            secret={step.secret}
                            uri={step.uri}
                            onCancel={() => setStep({ kind: 'idle' })}
                            onDone={async (codes) => {
                                setStep({ kind: 'codes', codes });
                                await done(t.twoFactorTurnedOn);
                            }}
                        />
                    )}
                    {step.kind === 'codes' && (
                        <CodesStep
                            codes={step.codes}
                            onDone={async () => {
                                setStep({ kind: 'idle' });
                                await done();
                            }}
                        />
                    )}
                </section>
            </div>
        </div>
    );
}

function PasswordStep({ path, after, onCancel, onDone }: { path: string; after: 'enable' | 'disable' | 'recovery'; onCancel: () => void; onDone: (result: unknown) => void }) {
    const [password, setPassword] = useState('');
    const run = useMutation({
        mutationFn: () => (after === 'enable' ? enableTwoFactor(path, password) : after === 'disable' ? disableTwoFactor(path, password) : newRecoveryCodes(path, password)),
        onSuccess: onDone,
    });
    const error = errorOf(run.error, 'password');
    return (
        <form
            noValidate
            onSubmit={(e) => {
                e.preventDefault();
                run.mutate();
            }}
            className="flex flex-col gap-3 border-t border-line p-5"
        >
            <label htmlFor="confirm-password" className="text-sm font-medium">{t.confirmWithPassword}</label>
            <input id="confirm-password" type="password" autoComplete="current-password" autoFocus value={password} onChange={(e) => setPassword(e.target.value)} aria-invalid={!!error || undefined} className={authInput(!!error)} />
            {error && <p className="text-sm text-danger">{error}</p>}
            {run.error && !error && <p role="alert" className="text-sm text-danger">{run.error.message}</p>}
            <div className="flex justify-end gap-2">
                <button type="button" className={secondary} onClick={onCancel}>{t.cancel}</button>
                <button type="submit" disabled={run.isPending} className={after === 'disable' ? `${primary} bg-danger` : primary}>
                    {run.isPending && <LoaderCircle className="size-4 animate-spin" />}
                    {after === 'disable' ? t.turnOff : t.continue}
                </button>
            </div>
        </form>
    );
}

// QR draws the otpauth URI as squares; no image or inline style is made, so
// the page's CSP stays strict.
function QR({ text }: { text: string }) {
    const cells = useMemo(() => {
        const q = qrcode(0, 'M');
        q.addData(text);
        q.make();
        const n = q.getModuleCount();
        const out: [number, number][] = [];
        for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) if (q.isDark(y, x)) out.push([x, y]);
        return { n, out };
    }, [text]);
    return (
        <svg viewBox={`-2 -2 ${cells.n + 4} ${cells.n + 4}`} className="size-44 rounded-lg border border-line bg-white" role="img" aria-label={t.qrLabel} shapeRendering="crispEdges">
            {cells.out.map(([x, y]) => <rect key={`${x},${y}`} x={x} y={y} width={1} height={1} fill="#000" />)}
        </svg>
    );
}

function ScanStep({ path, secret, uri, onCancel, onDone }: { path: string; secret: string; uri: string; onCancel: () => void; onDone: (codes: string[]) => void }) {
    const [code, setCode] = useState('');
    const confirm = useMutation({ mutationFn: () => confirmTwoFactor(path, code), onSuccess: (res) => onDone(res.recovery_codes) });
    const error = errorOf(confirm.error, 'code');
    return (
        <div className="border-t border-line p-5">
            <ol className="flex flex-col gap-5 text-sm">
                <li>
                    <p className="font-medium">{t.scanStep}</p>
                    <div className="mt-3 flex flex-wrap items-center gap-5">
                        <QR text={uri} />
                        <div className="min-w-0 flex-1">
                            <p className="text-ink-muted">{t.orEnterKey}</p>
                            <code className="mt-1.5 block rounded-md bg-surface-sunken px-3 py-2 font-mono text-[13px] tracking-wider break-all select-all">{secret.match(/.{1,4}/g)?.join(' ')}</code>
                        </div>
                    </div>
                </li>
                <li>
                    <form
                        noValidate
                        onSubmit={(e) => {
                            e.preventDefault();
                            confirm.mutate();
                        }}
                        className="flex flex-col gap-2"
                    >
                        <label htmlFor="confirm-code" className="font-medium">{t.enterAppCode}</label>
                        <div className="flex gap-2">
                            <input
                                id="confirm-code"
                                inputMode="numeric"
                                autoComplete="one-time-code"
                                maxLength={7}
                                value={code}
                                onChange={(e) => setCode(e.target.value)}
                                aria-invalid={!!error || undefined}
                                className={`${authInput(!!error)} max-w-40 font-mono tracking-[0.3em]`}
                            />
                            <button type="submit" disabled={confirm.isPending || code.replace(/\s/g, '').length !== 6} className={primary}>
                                {confirm.isPending && <LoaderCircle className="size-4 animate-spin" />}
                                {t.turnOn}
                            </button>
                        </div>
                        {error && <p className="text-danger">{error}</p>}
                        {confirm.error && !error && <p role="alert" className="text-danger">{confirm.error.message}</p>}
                    </form>
                </li>
            </ol>
            <div className="mt-4 flex justify-end">
                <button type="button" className="text-sm text-ink-muted hover:text-ink hover:underline" onClick={onCancel}>{t.cancel}</button>
            </div>
        </div>
    );
}

function CodesStep({ codes, onDone }: { codes: string[]; onDone: () => void }) {
    const text = codes.join('\n');
    const download = useMemo(() => URL.createObjectURL(new Blob([text + '\n'], { type: 'text/plain' })), [text]);
    return (
        <div className="border-t border-line p-5">
            <p className="text-sm font-medium">{t.recoveryTitle}</p>
            <p className="mt-0.5 text-sm text-ink-muted">{t.recoveryIntro}</p>
            <ul className="mt-4 grid grid-cols-2 gap-2 rounded-lg bg-surface-sunken p-4 font-mono text-sm tracking-wider max-sm:grid-cols-1">
                {codes.map((c) => <li key={c}>{c}</li>)}
            </ul>
            <div className="mt-4 flex flex-wrap justify-end gap-2">
                <button type="button" className={secondary} onClick={() => navigator.clipboard?.writeText(text)}>
                    <Copy className="size-4" />
                    {t.copy}
                </button>
                <a className={secondary} href={download} download="recovery-codes.txt">
                    <Download className="size-4" />
                    {t.download}
                </a>
                <button type="button" className={primary} onClick={onDone}>{t.savedThem}</button>
            </div>
        </div>
    );
}
