// What to tell a user when a request failed. A server that has no more to say
// than its status says it in English, in every language: "Server Error",
// "Not Found". Those become a sentence of the panel's; any other message was
// written for the user, by the panel or the app, and stays. So does what debug
// mode says of an error, which is for the developer.

const bare = new Set([
    'Server Error',
    'Internal Server Error',
    'Not Found',
    'Forbidden',
    'This action is unauthorized.',
    'Method Not Allowed',
    'Content Too Large',
    'Request Entity Too Large',
    'Too Many Requests',
    'Bad Gateway',
    'Service Unavailable',
    'Gateway Timeout',
]);

export interface Words {
    gone: string;
    notAllowed: string;
    tooLarge: string;
    tooMany: string;
    serverFailed: string;
}

export function wording(status: number, message: string | undefined, t: Words): string {
    if (message && !bare.has(message)) return message;
    switch (status) {
        case 403: return t.notAllowed;
        case 404: return t.gone;
        case 413: return t.tooLarge;
        case 429: return t.tooMany;
    }
    return t.serverFailed;
}
