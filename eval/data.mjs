import {readFileSync} from 'node:fs';

export const read = path => readFileSync(path, 'utf8').trim().split('\n').filter(Boolean).map(JSON.parse);
export const key = text => text.toLowerCase().replaceAll('ё', 'е').replace(/[^\p{L}\p{N}\p{M}]+/gu, ' ').trim();
const pii = /[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}|(?:\+\d[ ()-]*)?(?:\d[ ()-]*){10,}|\/(?:Users|home)\/[^ /]+\/|\b[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\b|\p{Cc}/iu;
export const forbidden = text => pii.test(text) || [...text.matchAll(/\b\d{1,3}(?:\.\d{1,3}){3}\b/g)].some(([ip]) => !['192.0.2.', '198.51.100.', '203.0.113.'].some(prefix => ip.startsWith(prefix)));
