// match is the language among codes for a language tag, or undefined when
// none fits: an exact match first (pt-BR), then the same language in
// another region (de-AT → de, pt → pt-BR). Case does not matter.
export function match<C extends string>(tag: string | null | undefined, codes: readonly C[]): C | undefined {
    if (!tag) return undefined;
    const want = tag.toLowerCase();
    const exact = codes.find((c) => c.toLowerCase() === want);
    if (exact) return exact;
    const base = want.split('-')[0];
    return codes.find((c) => c.toLowerCase().split('-')[0] === base);
}
