import { useMutation } from '@tanstack/react-query';
import { Clock, Eye, EyeOff, LoaderCircle, TriangleAlert } from 'lucide-react';
import { useState } from 'react';

import { ApiError, type Banner, login, loginTwoFactor } from './api';
import { BannerBar } from './BannerBar';
import { BrandMark } from './Brand';
import { t } from './i18n';
import { PageTitle, titleStyle } from './PageTitle';
import { PanelVersion } from './PanelVersion';
import { AuthCard, authInput, ResetDone } from './PasswordPages';

const resets = document.getElementById('admin')?.dataset.reset !== undefined;
const idleTimeout = Number(document.getElementById('admin')?.dataset.idle) > 0;

// demoAccounts are Config.DemoAccounts: a public demo's accounts, shown so
// visitors need not guess.
const demoAccounts: { label: string; email: string; password: string }[] = (() => {
    try {
        return JSON.parse(document.getElementById('admin')?.dataset.demo ?? '[]');
    } catch {
        return [];
    }
})();

// banners are the plugins' lines for who is signed in and owes a code: an
// admin who impersonates someone and has no code of theirs goes back by one.
const banners: Banner[] = (() => {
    try {
        return JSON.parse(document.getElementById('admin')?.dataset.banners ?? '[]');
    } catch {
        return [];
    }
})();

function Banners() {
    const [error, setError] = useState('');
    if (banners.length === 0) return null;
    return (
        <div className="absolute inset-x-0 top-0">
            {banners.map((b, i) => <BannerBar key={i} banner={b} notify={setError} />)}
            {error && <p role="alert" className="bg-danger-soft px-4 py-2 text-sm text-danger sm:px-6">{error}</p>}
        </div>
    );
}

// LoginPage signs a user in with the app's own accounts (auth.Attempt on the
// server), then returns them to the page they asked for.
export function LoginPage({ path, brand }: { path: string; brand: string }) {
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [remember, setRemember] = useState(false);
    const [reveal, setReveal] = useState(false);
    const next = new URLSearchParams(window.location.search).get('next') ?? path;

    // Signed in some other way but never showed a code: start on the code step.
    const [twoStep, setTwoStep] = useState(new URLSearchParams(window.location.search).has('two_factor') || banners.length > 0);
    const submit = useMutation({
        mutationFn: () => login(path, { email, password, remember, next }),
        // A full load, so the panel starts with the new session's CSRF token.
        onSuccess: (res) => (res.two_factor ? setTwoStep(true) : window.location.assign(res.redirect!)),
    });

    const err = submit.error instanceof ApiError ? submit.error : undefined;
    const fieldError = (name: string) => {
        const first = err?.errors[name]?.[0];
        return first ? t.rule(first.rule, first.value) : undefined;
    };
    const banner = err?.status === 403 ? t.noAccess : err?.onFields ? undefined : submit.error?.message;
    // On a developer's machine, why a new app's panel is locked.
    const hint = err?.status === 403 && typeof err.data.hint === 'string' ? err.data.hint : undefined;
    const emailError = fieldError('email');
    const passwordError = fieldError('password');

    if (twoStep) {
        return (
            <>
                <Banners />
                <CodeStep path={path} brand={brand} next={next} onRestart={() => { setTwoStep(false); setPassword(''); submit.reset(); }} />
            </>
        );
    }

    const input = (bad: boolean) =>
        `h-10 w-full rounded-md border bg-surface px-3 text-sm focus:ring-2 focus:outline-none ${
            bad ? 'border-danger focus:ring-danger/60' : 'border-line-strong focus:border-accent focus:ring-accent/70'
        }`;

    return (
        <main className="grid min-h-full place-items-center px-4 py-12">
            <Banners />
            <div className="w-full max-w-sm animate-rise">
                <div className="mb-6 flex items-center justify-center gap-2.5">
                    <BrandMark brand={brand} size="size-8" />
                    <span className="text-[15px] font-semibold tracking-tight">{brand}</span>
                </div>
                <div className="adm-card rounded-xl border border-line bg-surface p-8 shadow-card max-sm:p-6">
                    <PageTitle className={`mb-6 ${titleStyle}`}>{t.signInTitle}</PageTitle>

                    <form
                        noValidate
                        onSubmit={(e) => {
                            e.preventDefault();
                            submit.mutate();
                        }}
                        className="flex flex-col gap-4"
                    >
                        {!err && new URLSearchParams(window.location.search).has('reset') && <ResetDone />}
                        {!err && new URLSearchParams(window.location.search).has('idle') && (
                            <p role="status" className="flex items-start gap-2 rounded-md bg-surface-sunken px-3 py-2.5 text-sm text-ink-muted">
                                <Clock className="mt-0.5 size-4 shrink-0" />
                                {t.idleSignedOut}
                            </p>
                        )}
                        {banner && (
                            <p role="alert" className="flex items-start gap-2 rounded-md bg-danger-soft px-3 py-2.5 text-sm text-danger">
                                <TriangleAlert className="mt-0.5 size-4 shrink-0" />
                                <span>
                                    {banner}
                                    {hint && <span className="mt-1 block text-ink-muted">{hint}</span>}
                                </span>
                            </p>
                        )}

                        <div className="flex flex-col gap-1.5">
                            <label htmlFor="login-email" className="text-sm font-medium">{t.email}</label>
                            <input
                                id="login-email"
                                type="email"
                                autoComplete="username"
                                autoFocus
                                value={email}
                                onChange={(e) => setEmail(e.target.value)}
                                aria-invalid={!!emailError || undefined}
                                aria-describedby={emailError ? 'login-email-error' : undefined}
                                className={input(!!emailError)}
                            />
                            {emailError && <p id="login-email-error" className="text-sm text-danger">{emailError}</p>}
                        </div>

                        <div className="flex flex-col gap-1.5">
                            <div className="flex items-baseline justify-between">
                                <label htmlFor="login-password" className="text-sm font-medium">{t.password}</label>
                                {resets && <a href={`${path}/forgot-password`} className="text-sm text-accent hover:underline">{t.forgotPassword}</a>}
                            </div>
                            <div className="relative">
                                <input
                                    id="login-password"
                                    type={reveal ? 'text' : 'password'}
                                    autoComplete="current-password"
                                    value={password}
                                    onChange={(e) => setPassword(e.target.value)}
                                    aria-invalid={!!passwordError || undefined}
                                    aria-describedby={passwordError ? 'login-password-error' : undefined}
                                    // Edge adds an eye of its own beside ours.
                                    className={`${input(!!passwordError)} pe-10 [&::-ms-reveal]:hidden`}
                                />
                                <button
                                    type="button"
                                    onClick={() => setReveal(!reveal)}
                                    aria-label={reveal ? t.hidePassword : t.showPassword}
                                    title={reveal ? t.hidePassword : t.showPassword}
                                    className="absolute top-1/2 end-1 grid size-8 -translate-y-1/2 place-items-center rounded text-ink-faint hover:text-ink"
                                >
                                    {reveal ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                                </button>
                            </div>
                            {passwordError && <p id="login-password-error" className="text-sm text-danger">{passwordError}</p>}
                        </div>

                        {/* With an idle timeout no cookie may outlast it (Config.IdleTimeout). */}
                        {!idleTimeout && (
                            <label className="flex items-center gap-2 text-sm text-ink-muted">
                                <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} className="size-4" />
                                {t.remember}
                            </label>
                        )}

                        <button
                            type="submit"
                            disabled={submit.isPending}
                            className="mt-2 inline-flex h-10 items-center justify-center gap-2 rounded-md bg-ink text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60"
                        >
                            {submit.isPending && <LoaderCircle className="size-4 animate-spin" />}
                            {submit.isPending ? t.signingIn : t.signIn}
                        </button>
                    </form>
                </div>
                {demoAccounts.length > 0 && (
                    <section aria-labelledby="demo-heading" className="adm-card mt-4 rounded-xl border border-line bg-surface p-5 shadow-card">
                        <h2 id="demo-heading" className="text-sm font-semibold">{t.demoAccounts}</h2>
                        <p className="mt-0.5 mb-3 text-[13px] text-ink-muted">{t.demoAccountsIntro}</p>
                        <ul className="flex flex-col gap-2">
                            {demoAccounts.map((a) => (
                                <li key={a.email}>
                                    <button
                                        type="button"
                                        onClick={() => {
                                            setEmail(a.email);
                                            setPassword(a.password);
                                            submit.reset();
                                        }}
                                        className="flex w-full items-center gap-3 rounded-md border border-line px-3 py-2 text-start text-sm hover:border-line-strong hover:bg-surface-sunken"
                                    >
                                        <span className="min-w-0 flex-1">
                                            <span className="block font-medium">{a.label}</span>
                                            <span className="block truncate font-mono text-xs text-ink-muted">{a.email} · {a.password}</span>
                                        </span>
                                        <span className="text-xs font-medium text-accent">{t.useAccount}</span>
                                    </button>
                                </li>
                            ))}
                        </ul>
                        <PanelVersion className="mt-3 inline-block hover:underline" />
                    </section>
                )}
            </div>
        </main>
    );
}

// CodeStep is the sign-in's second step for a user with two-factor on: the
// code from their authenticator app, or one of their recovery codes.
function CodeStep({ path, brand, next, onRestart }: { path: string; brand: string; next: string; onRestart: () => void }) {
    const [recovery, setRecovery] = useState(false);
    const [code, setCode] = useState('');
    const verify = useMutation({
        mutationFn: () => loginTwoFactor(path, recovery ? { recovery_code: code, next } : { code, next }),
        onSuccess: (res) => window.location.assign(res.redirect),
        onError: (error) => {
            // The pending sign-in ran out (five minutes): start over.
            if (error instanceof ApiError && (error.data as { restart?: string } | undefined)?.restart) onRestart();
        },
    });
    const err = verify.error instanceof ApiError ? verify.error : undefined;
    const first = err?.errors[recovery ? 'recovery_code' : 'code']?.[0];
    const error = first ? t.rule(first.rule, first.value) : err?.onFields ? undefined : verify.error?.message;
    return (
        <AuthCard brand={brand} title={t.twoFactorTitle} intro={recovery ? t.recoveryCodeIntro : t.twoFactorIntro}>
            <form
                noValidate
                onSubmit={(e) => {
                    e.preventDefault();
                    verify.mutate();
                }}
                className="flex flex-col gap-4"
            >
                <div className="flex flex-col gap-1.5">
                    <label htmlFor="login-code" className="text-sm font-medium">{recovery ? t.recoveryCode : t.code}</label>
                    <input
                        key={recovery ? 'recovery' : 'code'}
                        id="login-code"
                        inputMode={recovery ? 'text' : 'numeric'}
                        autoComplete="one-time-code"
                        autoFocus
                        value={code}
                        onChange={(e) => setCode(e.target.value)}
                        aria-invalid={!!error || undefined}
                        aria-describedby={error ? 'login-code-error' : undefined}
                        className={`${authInput(!!error)} font-mono tracking-[0.3em]`}
                    />
                    {error && <p id="login-code-error" className="text-sm text-danger">{error}</p>}
                </div>
                <button
                    type="submit"
                    disabled={verify.isPending || code.trim() === ''}
                    className="mt-2 inline-flex h-10 items-center justify-center gap-2 rounded-md bg-ink text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60"
                >
                    {verify.isPending && <LoaderCircle className="size-4 animate-spin" />}
                    {t.verify}
                </button>
                <button
                    type="button"
                    onClick={() => {
                        setRecovery(!recovery);
                        setCode('');
                        verify.reset();
                    }}
                    className="text-center text-sm text-accent hover:underline"
                >
                    {recovery ? t.useAppCode : t.useRecoveryCode}
                </button>
            </form>
        </AuthCard>
    );
}
