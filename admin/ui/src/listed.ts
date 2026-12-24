import type { ResourceSchema } from './api';

// listed are the resources with a place in the menu. One without (InMenu) is
// reached from the records it belongs to, or by its address.
export function listed(resources: ResourceSchema[]): ResourceSchema[] {
    return resources.filter((r) => !r.unlisted);
}

// phoneMenu is a picker, which has to hold the page it stands on: the one on
// screen is in it, listed or not.
export function phoneMenu(resources: ResourceSchema[], current?: ResourceSchema): ResourceSchema[] {
    return resources.filter((r) => !r.unlisted || r.slug === current?.slug);
}
